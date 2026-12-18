package claw

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

const (
	replyUnsupported = "这一版只接收文字消息。"
	replyEmpty       = "没有读到文字，请发文本。"
	replyTooLong     = "这条消息太长了，请缩短后再发。"
	replyBusy        = "上一条还在处理，请稍后再发。"
	replyModelFail   = "模型暂时没有回应，请稍后再试。"
	replyModelEmpty  = "模型没有返回文字。"
	replyConfirmAsk  = "需要你确认后才会执行：\n%s\n\n回复「确认」继续，回复「取消」放弃。"
	replyConfirmOK   = "已执行。\n%s"
	replyConfirmFail = "确认后的命令执行失败：%s"
	replyCancelled   = "已取消刚才的操作。"
	replyNoPending   = "当前没有等待确认的操作。"
)

type completer interface {
	Complete(ctx context.Context, messages []chatMessage, withTools bool) (turnResult, error)
}

// Bot 先确认飞书事件，再在后台调用模型；模型可通过受控 CLI 工具操作飞书。
type Bot struct {
	log    *slog.Logger
	cfg    Config
	model  completer
	reply  replier
	cli    cliRunner
	memory *memoryStore
	dedup  *deduper
	sem    chan struct{}
	base   context.Context
	wg     sync.WaitGroup
}

func New(base context.Context, cfg Config, log *slog.Logger, model completer, reply replier) *Bot {
	return NewWithCLI(base, cfg, log, model, reply, newLarkCLI(cfg))
}

func NewWithCLI(base context.Context, cfg Config, log *slog.Logger, model completer, reply replier, cli cliRunner) *Bot {
	if base == nil {
		base = context.Background()
	}
	if log == nil {
		log = slog.Default()
	}
	if cfg.ModelTimeout <= 0 {
		cfg.ModelTimeout = defaultModelTimeout
	}
	if cfg.ToolMaxRounds <= 0 {
		cfg.ToolMaxRounds = defaultMaxRounds
	}
	return &Bot{
		log:    log,
		cfg:    cfg,
		model:  model,
		reply:  reply,
		cli:    cli,
		memory: newMemoryStore(),
		dedup:  newDeduper(10 * time.Minute),
		sem:    make(chan struct{}, 1),
		base:   base,
	}
}

// Wait 等到已经收下的消息处理完。
func (b *Bot) Wait() { b.wg.Wait() }

type incoming struct {
	openID      string
	senderType  string
	messageID   string
	chatID      string
	chatType    string
	messageType string
	content     string
	mentions    []Mention
}

// OnMessage 是飞书 im.message.receive_v1 的回调。不在允许名单里的人直接忽略，不调用模型。
func (b *Bot) OnMessage(_ context.Context, event *larkim.P2MessageReceiveV1) error {
	in, ok := parseEvent(event)
	if !ok {
		return nil
	}
	if in.senderType != "user" {
		b.log.Debug("忽略非用户消息", "sender_type", in.senderType, "message_id", in.messageID)
		return nil
	}
	if !b.cfg.Allows(in.openID) {
		b.log.Info("忽略未授权消息", "open_id", in.openID, "message_id", in.messageID, "chat_type", in.chatType, "allowed", b.cfg.AllowedCount())
		return nil
	}
	if in.messageID == "" {
		b.log.Warn("消息缺少 message_id")
		return nil
	}
	if !b.dedup.First(in.messageID, time.Now()) {
		b.log.Info("忽略重复消息", "message_id", in.messageID)
		return nil
	}
	if b.base.Err() != nil {
		return nil
	}
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		defer func() {
			if r := recover(); r != nil {
				b.log.Error("处理消息异常", "message_id", in.messageID, "err", r)
			}
		}()
		b.handle(in)
	}()
	return nil
}

func (b *Bot) handle(in incoming) {
	kind, text := Extract(in.messageType, in.content, in.mentions)
	switch kind {
	case KindOK:
	case KindEmpty:
		b.send(in, replyEmpty)
		return
	case KindTooLong:
		b.send(in, replyTooLong)
		return
	default:
		b.send(in, replyUnsupported)
		return
	}

	select {
	case b.sem <- struct{}{}:
		defer func() { <-b.sem }()
	default:
		b.send(in, replyBusy)
		return
	}

	ctx, cancel := context.WithTimeout(b.base, b.cfg.ModelTimeout)
	defer cancel()

	key := memoryKey(in.openID, in.chatID)
	now := time.Now()
	if handled := b.handleConfirmation(ctx, in, key, text, now); handled {
		return
	}

	answer, err := b.runTurn(ctx, key, text, now)
	if err != nil {
		if b.base.Err() != nil {
			b.log.Info("已停止，放弃回复", "message_id", in.messageID)
			return
		}
		b.log.Error("模型请求失败", "message_id", in.messageID, "err", b.cfg.Redact(err.Error()))
		b.send(in, replyModelFail)
		return
	}
	answer = strings.TrimSpace(answer)
	if answer == "" {
		b.send(in, replyModelEmpty)
		return
	}
	b.send(in, truncateRunes(answer, maxReplyRunes))
}

func (b *Bot) handleConfirmation(ctx context.Context, in incoming, key, text string, now time.Time) bool {
	_, pending := b.memory.snapshot(key, now)
	if pending == nil {
		if isConfirmText(text) || isCancelText(text) {
			b.send(in, replyNoPending)
			return true
		}
		return false
	}
	if isCancelText(text) {
		b.memory.clearPending(key, now)
		b.memory.append(key, now,
			chatMessage{Role: "user", Content: text},
			chatMessage{Role: "assistant", Content: replyCancelled},
		)
		b.send(in, replyCancelled)
		return true
	}
	if !isConfirmText(text) {
		// 新请求取消挂起的写操作。
		b.memory.clearPending(key, now)
		return false
	}

	b.memory.clearPending(key, now)
	if b.cli == nil {
		b.send(in, fmt.Sprintf(replyConfirmFail, "未配置飞书 CLI"))
		return true
	}
	out, err := b.cli.Run(ctx, pending.Args)
	if err != nil {
		msg := fmt.Sprintf(replyConfirmFail, err.Error())
		b.memory.append(key, now,
			chatMessage{Role: "user", Content: text},
			chatMessage{Role: "assistant", Content: msg},
		)
		b.send(in, truncateRunes(msg, maxReplyRunes))
		return true
	}
	msg := fmt.Sprintf(replyConfirmOK, truncateRunes(out, 1500))
	b.memory.append(key, now,
		chatMessage{Role: "user", Content: text},
		chatMessage{Role: "assistant", Content: msg},
	)
	b.send(in, truncateRunes(msg, maxReplyRunes))
	return true
}

func (b *Bot) runTurn(ctx context.Context, key, userText string, now time.Time) (string, error) {
	hist, _ := b.memory.snapshot(key, now)
	msgs := make([]chatMessage, 0, len(hist)+2+b.cfg.ToolMaxRounds*4)
	msgs = append(msgs, chatMessage{Role: "system", Content: b.cfg.SystemPrompt})
	msgs = append(msgs, hist...)
	msgs = append(msgs, chatMessage{Role: "user", Content: userText})

	withTools := b.cfg.ToolsEnabled() && b.cli != nil
	rounds := b.cfg.ToolMaxRounds
	if rounds <= 0 {
		rounds = defaultMaxRounds
	}

	var final string
	for round := 0; round < rounds; round++ {
		turn, err := b.model.Complete(ctx, msgs, withTools)
		if err != nil {
			return "", err
		}
		if len(turn.ToolCalls) == 0 {
			final = turn.Content
			break
		}

		assistant := chatMessage{Role: "assistant", Content: turn.Content, ToolCalls: turn.ToolCalls}
		msgs = append(msgs, assistant)

		stop, confirmPreview, toolMsgs, err := b.applyToolCalls(ctx, key, now, turn.ToolCalls)
		if err != nil {
			return "", err
		}
		msgs = append(msgs, toolMsgs...)
		if stop {
			if confirmPreview != "" {
				final = confirmPreview
			} else if strings.TrimSpace(turn.Content) != "" {
				final = turn.Content
			} else {
				final = replyModelEmpty
			}
			break
		}
		if round == rounds-1 {
			// 最后一轮仍要工具时，再要一次纯文本总结。
			turn2, err := b.model.Complete(ctx, msgs, false)
			if err != nil {
				return "", err
			}
			final = turn2.Content
			if strings.TrimSpace(final) == "" && strings.TrimSpace(turn.Content) != "" {
				final = turn.Content
			}
			break
		}
	}

	final = strings.TrimSpace(final)
	// 只把用户话与最终助手回复写入短历史，避免把 tool 明细撑爆内存。
	b.memory.append(key, now,
		chatMessage{Role: "user", Content: userText},
		chatMessage{Role: "assistant", Content: truncateRunes(final, 1000)},
	)
	return final, nil
}

func (b *Bot) applyToolCalls(ctx context.Context, key string, now time.Time, calls []toolCall) (stop bool, confirmPreview string, out []chatMessage, err error) {
	out = make([]chatMessage, 0, len(calls))
	for _, call := range calls {
		args, perr := parseToolArgs(call.Function.Name, call.Function.Arguments)
		if perr != nil {
			out = append(out, chatMessage{
				Role:       "tool",
				ToolCallID: call.ID,
				Content:    "工具参数错误: " + perr.Error(),
			})
			continue
		}
		switch classifyCLIArgs(args) {
		case toolDeny:
			out = append(out, chatMessage{
				Role:       "tool",
				ToolCallID: call.ID,
				Content:    "拒绝执行：该命令不在白名单，或属于删除/改权限/裸 api 等高风险操作。",
			})
		case toolConfirm:
			preview := formatCLICmd(args)
			b.memory.setPending(key, now, &pendingAction{Args: args, Preview: preview, CreatedAt: now})
			confirmPreview = fmt.Sprintf(replyConfirmAsk, preview)
			out = append(out, chatMessage{
				Role:       "tool",
				ToolCallID: call.ID,
				Content:    "需要用户确认后才会执行。已向用户发出确认请求，本轮不要假装已经执行。命令: " + preview,
			})
			stop = true
			return stop, confirmPreview, out, nil
		default:
			if b.cli == nil {
				out = append(out, chatMessage{
					Role:       "tool",
					ToolCallID: call.ID,
					Content:    "飞书 CLI 未配置",
				})
				continue
			}
			result, rerr := b.cli.Run(ctx, args)
			if rerr != nil {
				out = append(out, chatMessage{
					Role:       "tool",
					ToolCallID: call.ID,
					Content:    "执行失败: " + rerr.Error(),
				})
				continue
			}
			out = append(out, chatMessage{
				Role:       "tool",
				ToolCallID: call.ID,
				Content:    result,
			})
		}
	}
	return false, "", out, nil
}

func (b *Bot) send(in incoming, text string) {
	ctx, cancel := context.WithTimeout(b.base, 15*time.Second)
	defer cancel()
	to := outbound{MessageID: in.messageID, ChatID: in.chatID, ChatType: in.chatType, Text: text}
	if err := b.reply.ReplyText(ctx, to); err != nil {
		b.log.Error("飞书回复失败", "message_id", in.messageID, "err", b.cfg.Redact(err.Error()))
	}
}

func parseEvent(event *larkim.P2MessageReceiveV1) (incoming, bool) {
	if event == nil || event.Event == nil || event.Event.Message == nil {
		return incoming{}, false
	}
	msg := event.Event.Message
	in := incoming{
		messageID:   deref(msg.MessageId),
		chatID:      deref(msg.ChatId),
		chatType:    deref(msg.ChatType),
		messageType: deref(msg.MessageType),
		content:     deref(msg.Content),
	}
	if event.Event.Sender != nil {
		in.senderType = deref(event.Event.Sender.SenderType)
		if event.Event.Sender.SenderId != nil {
			in.openID = deref(event.Event.Sender.SenderId.OpenId)
		}
	}
	for _, m := range msg.Mentions {
		if m == nil {
			continue
		}
		in.mentions = append(in.mentions, Mention{Key: deref(m.Key), Name: deref(m.Name)})
	}
	return in, true
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
