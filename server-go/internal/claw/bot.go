package claw

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

const (
	replyUnsupported         = "这一版只接收文字消息。"
	replyEmpty               = "没有读到文字，请发文本。"
	replyTooLong             = "这条消息太长了，请缩短后再发。"
	replyBusy                = "上一条还在处理，请稍后再发。"
	replyModelFail           = "模型暂时没有回应，请稍后再试。"
	replyModelEmpty          = "模型没有返回文字。"
	replyToolRoundsExhausted = "这次需要的查询步骤太多，还没有得到最终结果。请再说一次，或把问题拆小一点。"
	replyConfirmAsk          = "需要你确认后才会执行：\n%s\n\n回复「确认」继续，回复「取消」放弃。"
	replyConfirmOK           = "已执行。\n%s"
	replyConfirmFail         = "确认后的命令执行失败：%s"
	replyCancelled           = "已取消刚才的操作。"
	replyNoPending           = "当前没有等待确认的操作。"
)

type completer interface {
	Complete(ctx context.Context, messages []chatMessage, withTools bool) (turnResult, error)
}

// Bot 是个人云助理的运行时：先确认渠道事件，再在后台调用模型。
// 当前渠道为飞书；模型可通过受控 CLI 工具操作飞书（飞书是功能之一，不是助理的全部定义）。
type Bot struct {
	log    *slog.Logger
	cfg    Config
	model  completer
	reply  replier
	cli    cliRunner
	memory *memoryStore
	long   *longMemory
	risks  *riskCache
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
	mem := newMemoryStore()
	var long *longMemory
	if cfg.DataDir != "" {
		if m, err := newPersistentMemoryStore(cfg.DataDir); err != nil {
			log.Warn("对话记录目录不可写，改为只放内存", "dir", cfg.DataDir, "err", err.Error())
		} else {
			mem = m
		}
		if l, err := newLongMemory(cfg.DataDir); err != nil {
			log.Warn("长期记忆目录不可写，改为只放内存", "dir", cfg.DataDir, "err", err.Error())
			long, _ = newLongMemory("")
		} else {
			long = l
		}
	} else {
		long, _ = newLongMemory("")
	}
	return &Bot{
		log:    log,
		cfg:    cfg,
		model:  model,
		reply:  reply,
		cli:    cli,
		memory: mem,
		long:   long,
		risks:  newRiskCache(),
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

	b.log.Info("开始处理",
		"message_id", in.messageID,
		"chat_type", in.chatType,
		"chars", len([]rune(text)),
		"tools", b.cfg.ToolsEnabled() && b.cli != nil,
		"max_rounds", b.cfg.ToolMaxRounds,
	)
	started := time.Now()
	answer, err := b.runTurn(ctx, key, text, now)
	if err != nil {
		if b.base.Err() != nil {
			b.log.Info("已停止，放弃回复", "message_id", in.messageID)
			return
		}
		b.log.Error("模型请求失败", "message_id", in.messageID, "err", b.cfg.Redact(err.Error()), "elapsed_ms", time.Since(started).Milliseconds())
		b.send(in, replyModelFail)
		return
	}
	answer = strings.TrimSpace(answer)
	if answer == "" {
		b.log.Info("回合结束", "message_id", in.messageID, "empty", true, "elapsed_ms", time.Since(started).Milliseconds())
		b.send(in, replyModelEmpty)
		return
	}
	b.log.Info("回合结束",
		"message_id", in.messageID,
		"reply_chars", len([]rune(answer)),
		"elapsed_ms", time.Since(started).Milliseconds(),
	)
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
	out, err := b.cli.Run(ctx, confirmedArgs(pending))
	if err != nil && exitCodeOf(err) == exitConfirmationRequired && !pending.NeedYes {
		// CLI 自己要求高风险确认：用户已经确认过，按 CLI 提示补上 --yes 再执行一次。
		cp := *pending
		cp.NeedYes = true
		out, err = b.cli.Run(ctx, confirmedArgs(&cp))
	}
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
	// 文档查找说明始终附在系统提示后面，即使 MODEL_SYSTEM_PROMPT 覆盖了默认提示。
	sys := b.cfg.SystemPrompt + "\n\n" + docLookupPrompt
	if notes := b.long.Read(openIDFromKey(key)); notes != "" {
		sys += "\n\n当前用户的长期记忆：\n" + notes
	} else {
		sys += "\n\n当前用户还没有长期记忆。"
	}
	msgs = append(msgs, chatMessage{Role: "system", Content: sys})
	for _, h := range hist {
		// 旧记录里可能存着之前漏出去的工具调用标记，不要再喂给模型。
		if h.Role == "assistant" && hasToolMarkup(h.Content) {
			h.Content = stripToolMarkup(h.Content)
			if h.Content == "" {
				h.Content = leakedCallNotice
			}
		}
		msgs = append(msgs, h)
	}
	msgs = append(msgs, chatMessage{Role: "user", Content: userText})

	withTools := b.cfg.ToolsEnabled() && b.cli != nil
	rounds := b.cfg.ToolMaxRounds
	if rounds <= 0 {
		rounds = defaultMaxRounds
	}

	var final string
	retried := false
	finished := false
	// recoverLeaked 处理模型把工具调用标记写进正文的情况：能解析就转成结构化调用执行；
	// 解析不了就提醒模型重试一次；仍不行就去掉标记，避免把标记发给用户。
	recoverLeaked := func(turn turnResult) turnResult {
		if len(turn.ToolCalls) != 0 || !hasToolMarkup(turn.Content) {
			return turn
		}
		calls, rest, ok := parseLeakedToolCalls(turn.Content)
		if ok && withTools {
			b.log.Info("模型把工具调用写进了正文，已解析后执行", "calls", len(calls))
			turn.ToolCalls, turn.Content = calls, rest
			return turn
		}
		if !retried {
			// 解析不出可执行的调用：重试一次，提醒模型用正式的工具调用。
			retried = true
			b.log.Info("模型把工具调用标记写进了正文且无法解析，重试一次")
			retry := append(append([]chatMessage(nil), msgs...), chatMessage{Role: "user", Content: retryToolMarkupNote})
			if t2, err2 := b.model.Complete(ctx, retry, withTools); err2 == nil {
				turn = t2
				if len(turn.ToolCalls) == 0 && hasToolMarkup(turn.Content) {
					if c2, r2, ok2 := parseLeakedToolCalls(turn.Content); ok2 && withTools {
						turn.ToolCalls, turn.Content = c2, r2
					}
				}
			}
		}
		if len(turn.ToolCalls) == 0 {
			turn.Content = stripToolMarkup(turn.Content)
			if strings.TrimSpace(turn.Content) == "" {
				turn.Content = leakedCallNotice
			}
		}
		return turn
	}
	// 工具轮数用完但模型仍要调用工具时，不再关掉 tools 去要“纯文本总结”：
	// 关掉 tools 后模型只能把调用写成正文标记，标记会被丢掉并换成提示语。
	// 改为继续带 tools 多给同样多的轮数。
	limit := rounds
	extended := false
	for round := 0; round < limit; round++ {
		turn, err := b.model.Complete(ctx, msgs, withTools)
		if err != nil {
			return "", err
		}
		turn = recoverLeaked(turn)
		if len(turn.ToolCalls) == 0 {
			b.log.Info("模型回合", "round", round+1, "tool_calls", 0, "reply_chars", len([]rune(strings.TrimSpace(turn.Content))))
			final = turn.Content
			finished = true
			break
		}

		names := make([]string, 0, len(turn.ToolCalls))
		for _, c := range turn.ToolCalls {
			names = append(names, c.Function.Name)
		}
		b.log.Info("模型回合", "round", round+1, "tool_calls", len(turn.ToolCalls), "tools", strings.Join(names, ","))

		msgs = append(msgs, chatMessage{Role: "assistant", Content: turn.Content, ToolCalls: turn.ToolCalls})

		stop, confirmPreview, toolMsgs, err := b.applyToolCalls(ctx, key, now, turn.ToolCalls)
		if err != nil {
			return "", err
		}
		msgs = append(msgs, toolMsgs...)
		if stop {
			b.log.Info("工具回合停止", "round", round+1, "reason", "confirm_or_gate")
			if confirmPreview != "" {
				final = confirmPreview
			} else if strings.TrimSpace(turn.Content) != "" {
				final = turn.Content
			} else {
				final = replyModelEmpty
			}
			finished = true
			break
		}
		if round == limit-1 && !extended && withTools {
			extended = true
			limit += rounds
			b.log.Info("工具轮数用完但模型仍要调用工具，继续带工具处理", "extra_rounds", rounds)
		}
	}
	if !finished {
		// 延续轮数也用完了：再问一次（仍带 tools），把写进正文的调用解析出来执行。
		b.log.Info("工具轮次用尽，继续带工具再问一次", "rounds", limit)
		turn2, err := b.model.Complete(ctx, msgs, withTools)
		if err != nil {
			return "", err
		}
		turn2 = recoverLeaked(turn2)
		if len(turn2.ToolCalls) > 0 {
			stop, confirmPreview, _, err := b.applyToolCalls(ctx, key, now, turn2.ToolCalls)
			if err != nil {
				return "", err
			}
			if stop && confirmPreview != "" {
				final = confirmPreview
			} else {
				final = replyToolRoundsExhausted
			}
		} else {
			final = turn2.Content
		}
	}

	final = strings.TrimSpace(final)
	if hasToolMarkup(final) {
		final = stripToolMarkup(final)
		if final == "" {
			final = leakedCallNotice
		}
	}
	// G3.2：只在空答、工具调用失败提示、轮数用尽时，最多再做一轮批评再答。
	final, _, notes := b.reflect(ctx, key, now, msgs, final, withTools)
	stored := truncateRunes(final, 1000)
	if len(notes) > 0 {
		// 反思中真正执行过的工具结果写进历史，下一轮用户回复「确认」或追问时模型能看到。
		stored = truncateRunes(final+"\n（上一轮工具返回："+strings.Join(notes, "；")+"）", 1600)
	}
	// 只把用户话与最终助手回复写入短历史，避免把 tool 明细撑爆内存。
	b.memory.append(key, now,
		chatMessage{Role: "user", Content: userText},
		chatMessage{Role: "assistant", Content: stored},
	)
	return final, nil
}

func (b *Bot) applyToolCalls(ctx context.Context, key string, now time.Time, calls []toolCall) (stop bool, confirmPreview string, out []chatMessage, err error) {
	out = make([]chatMessage, 0, len(calls))
	toolMsg := func(id, content string) chatMessage {
		return chatMessage{Role: "tool", ToolCallID: id, Content: redactSecrets(content)}
	}
	for _, call := range calls {
		if call.Function.Name == toolNameMemory {
			b.log.Info("工具", "name", toolNameMemory, "decision", "run")
			out = append(out, toolMsg(call.ID, b.applyMemoryTool(key, call.Function.Arguments)))
			continue
		}
		args, perr := parseToolArgs(call.Function.Name, call.Function.Arguments)
		if perr != nil {
			out = append(out, toolMsg(call.ID, "工具参数错误: "+perr.Error()))
			continue
		}
		ri := b.classify(ctx, args)
		switch ri.Decision {
		case toolDeny:
			b.log.Info("工具", "name", call.Function.Name, "decision", "deny", "reason", ri.Reason, "cmd", formatCLICmd(args))
			out = append(out, toolMsg(call.ID, "拒绝执行："+ri.Reason+"。"))
		case toolConfirm:
			preview := formatCLICmd(args)
			b.log.Info("工具", "name", call.Function.Name, "decision", "confirm", "risk", ri.Risk, "cmd", preview)
			b.memory.setPending(key, now, &pendingAction{Args: args, Preview: preview, NeedYes: ri.NeedYes, CreatedAt: now})
			confirmPreview = fmt.Sprintf(replyConfirmAsk, preview+riskNote(ri))
			out = append(out, toolMsg(call.ID,
				"需要用户确认后才会执行。已向用户发出确认请求，本轮不要假装已经执行。命令: "+preview))
			stop = true
			return stop, confirmPreview, out, nil
		default:
			if b.cli == nil {
				b.log.Info("工具", "name", call.Function.Name, "decision", "deny", "reason", "cli_missing")
				out = append(out, toolMsg(call.ID, "飞书 CLI 未配置"))
				continue
			}
			b.log.Info("工具", "name", call.Function.Name, "decision", "run", "risk", ri.Risk, "cmd", formatCLICmd(args))
			result, rerr := b.cli.Run(ctx, args)
			if rerr != nil && exitCodeOf(rerr) == exitConfirmationRequired {
				// CLI 自己的高风险确认门禁：转为请用户确认，不自行加 --yes。
				preview := formatCLICmd(args)
				b.memory.setPending(key, now, &pendingAction{Args: args, Preview: preview, NeedYes: true, CreatedAt: now})
				confirmPreview = fmt.Sprintf(replyConfirmAsk, preview+"\n（飞书 CLI 标记为 high-risk-write）")
				out = append(out, toolMsg(call.ID,
					"飞书 CLI 要求确认（high-risk-write），尚未执行。已向用户发出确认请求，本轮不要假装已经执行。命令: "+preview))
				stop = true
				return stop, confirmPreview, out, nil
			}
			if rerr != nil {
				out = append(out, toolMsg(call.ID, "执行失败: "+rerr.Error()))
				continue
			}
			if result == "" {
				result = "（命令执行成功，没有输出）"
			}
			out = append(out, toolMsg(call.ID, result))
		}
	}
	return false, "", out, nil
}

func riskNote(ri riskInfo) string {
	switch ri.Risk {
	case "high-risk-write":
		return "\n（飞书 CLI 标记为 high-risk-write）"
	case "write":
		return "\n（飞书 CLI 标记为 write）"
	case "unknown":
		return "\n（未能从飞书 CLI 帮助中确认风险等级，按需要确认处理）"
	}
	return ""
}

func (b *Bot) applyMemoryTool(key, raw string) string {
	var ma memoryArgs
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &ma); err != nil {
		return "工具参数错误: 不是合法 JSON"
	}
	res, err := b.long.Update(openIDFromKey(key), strings.TrimSpace(ma.Action), ma.Text)
	if err != nil {
		return "长期记忆未更新: " + err.Error()
	}
	return res
}

func openIDFromKey(key string) string {
	if i := strings.Index(key, "\x1f"); i >= 0 {
		return key[:i]
	}
	return key
}

func (b *Bot) send(in incoming, text string) {
	if hasToolMarkup(text) {
		// 兜底：任何情况下都不把工具调用标记发给用户。
		b.log.Warn("回复里含工具调用标记，已去掉", "message_id", in.messageID)
		text = stripToolMarkup(text)
		if text == "" {
			text = leakedCallNotice
		}
	}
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
