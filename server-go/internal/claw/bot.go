package claw

import (
	"context"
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
)

type completer interface {
	Complete(ctx context.Context, userText string) (string, error)
}

// Bot 先确认飞书事件，再在后台调用模型。长连接要求处理函数很快返回。
type Bot struct {
	log   *slog.Logger
	cfg   Config
	model completer
	reply replier
	dedup *deduper
	sem   chan struct{}
	base  context.Context
	wg    sync.WaitGroup
}

func New(base context.Context, cfg Config, log *slog.Logger, model completer, reply replier) *Bot {
	if base == nil {
		base = context.Background()
	}
	if log == nil {
		log = slog.Default()
	}
	if cfg.ModelTimeout <= 0 {
		cfg.ModelTimeout = defaultModelTimeout
	}
	return &Bot{
		log:   log,
		cfg:   cfg,
		model: model,
		reply: reply,
		dedup: newDeduper(10 * time.Minute),
		sem:   make(chan struct{}, 1),
		base:  base,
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
// 单聊和群聊都收。群消息不会因为 chat_type=group 被丢掉；飞书只把 @ 了机器人的群消息推过来。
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
	answer, err := b.model.Complete(ctx, text)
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

func (b *Bot) send(in incoming, text string) {
	ctx, cancel := context.WithTimeout(b.base, 15*time.Second)
	defer cancel()
	to := outbound{MessageID: in.messageID, ChatID: in.chatID, ChatType: in.chatType, Text: text}
	if err := b.reply.ReplyText(ctx, to); err != nil {
		if b.base.Err() != nil {
			return
		}
		b.log.Error("飞书回复失败", "message_id", in.messageID, "chat_type", in.chatType, "err", b.cfg.Redact(err.Error()))
		return
	}
	b.log.Info("已回复", "message_id", in.messageID, "chat_type", in.chatType, "chars", len([]rune(text)))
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
