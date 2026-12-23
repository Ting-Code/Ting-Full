package claw

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Message 是任意对话渠道交给助理核心的一条用户消息。
// 飞书长连接、未来的浏览器页或其它 Agent 应用都应把收到的内容转成 Message，再调用 Bot.Accept。
// 助理核心不依赖具体渠道的 SDK 类型。
type Message struct {
	UserID    string // 渠道内的用户标识（飞书为 open_id）
	SessionID string // 会话标识（飞书为 chat_id）
	MessageID string
	ChatType  string // 如 p2p、group；其它渠道可自定义
	Text      string
	Kind      TextKind
}

// Accept 是助理核心入口：对话、确认门、模型循环与回复都从这里走。
// 渠道适配层负责鉴权、去重与把原始事件转成 Message。
func (b *Bot) Accept(msg Message) {
	switch msg.Kind {
	case KindOK:
	case KindEmpty:
		b.send(msg, replyEmpty)
		return
	case KindTooLong:
		b.send(msg, replyTooLong)
		return
	default:
		b.send(msg, replyUnsupported)
		return
	}

	select {
	case b.sem <- struct{}{}:
		defer func() { <-b.sem }()
	default:
		b.send(msg, replyBusy)
		return
	}

	ctx, cancel := context.WithTimeout(b.base, b.cfg.ModelTimeout)
	defer cancel()

	key := memoryKey(msg.UserID, msg.SessionID)
	now := time.Now()
	if handled := b.handleConfirmation(ctx, msg, key, msg.Text, now); handled {
		return
	}

	b.log.Info("开始处理",
		"message_id", msg.MessageID,
		"chat_type", msg.ChatType,
		"chars", len([]rune(msg.Text)),
		"tools", b.toolsEnabled(),
		"max_rounds", b.cfg.ToolMaxRounds,
	)
	started := time.Now()
	answer, err := b.runTurn(ctx, key, msg.Text, now)
	if err != nil {
		if b.base.Err() != nil {
			b.log.Info("已停止，放弃回复", "message_id", msg.MessageID)
			return
		}
		b.log.Error("模型请求失败", "message_id", msg.MessageID, "err", b.cfg.Redact(err.Error()), "elapsed_ms", time.Since(started).Milliseconds())
		b.send(msg, replyModelFail)
		return
	}
	answer = strings.TrimSpace(answer)
	if answer == "" {
		b.log.Info("回合结束", "message_id", msg.MessageID, "empty", true, "elapsed_ms", time.Since(started).Milliseconds())
		b.send(msg, replyModelEmpty)
		return
	}
	b.log.Info("回合结束",
		"message_id", msg.MessageID,
		"reply_chars", len([]rune(answer)),
		"elapsed_ms", time.Since(started).Milliseconds(),
	)
	b.send(msg, truncateRunes(answer, maxReplyRunes))
}

func (b *Bot) handleConfirmation(ctx context.Context, msg Message, key, text string, now time.Time) bool {
	_, pending := b.memory.snapshot(key, now)
	if pending == nil {
		if isConfirmText(text) || isCancelText(text) {
			b.send(msg, replyNoPending)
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
		b.send(msg, replyCancelled)
		return true
	}
	if !isConfirmText(text) {
		// 新请求取消挂起的写操作。
		b.memory.clearPending(key, now)
		return false
	}

	b.memory.clearPending(key, now)
	toolName := pending.ToolName
	if toolName == "" {
		toolName = toolNameRunLarkCLI
	}
	what := pending.Summary
	if what == "" {
		what = pending.Preview
	}
	p := b.lookupTool(toolName)
	if p == nil {
		fail := fmt.Sprintf(replyConfirmFail, what, "未配置工具 "+toolName)
		b.send(msg, fail)
		return true
	}
	out, err := p.Resume(ctx, pending)
	if err != nil {
		fail := fmt.Sprintf(replyConfirmFail, what, err.Error())
		b.memory.append(key, now,
			chatMessage{Role: "user", Content: text},
			chatMessage{Role: "assistant", Content: fail},
		)
		b.send(msg, truncateRunes(fail, maxReplyRunes))
		return true
	}
	if strings.TrimSpace(out) == "" {
		out = "（命令执行成功，没有输出）"
	}
	ok := fmt.Sprintf(replyConfirmOK, what, truncateRunes(out, 1500))
	b.memory.append(key, now,
		chatMessage{Role: "user", Content: text},
		chatMessage{Role: "assistant", Content: ok},
	)
	b.send(msg, truncateRunes(ok, maxReplyRunes))
	return true
}

func (b *Bot) send(msg Message, text string) {
	if leakedToolCallText(text) {
		// 兜底：任何情况下都不把工具调用标记发给用户。
		b.log.Warn("回复里含工具调用标记，已去掉", "message_id", msg.MessageID)
		text = stripToolMarkup(text)
		if text == "" {
			text = leakedCallNotice
		}
	}
	ctx, cancel := context.WithTimeout(b.base, 15*time.Second)
	defer cancel()
	to := outbound{MessageID: msg.MessageID, ChatID: msg.SessionID, ChatType: msg.ChatType, Text: text}
	if err := b.reply.ReplyText(ctx, to); err != nil {
		b.log.Error("渠道回复失败", "message_id", msg.MessageID, "err", b.cfg.Redact(err.Error()))
	}
}
