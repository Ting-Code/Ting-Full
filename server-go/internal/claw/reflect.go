package claw

import (
	"context"
	"strings"
	"time"
)

// G3.2 反思：只在这一轮的结果失败时，最多再做一轮「批评→再答」。
// 正常回复不反思。反思受 MODEL_TIMEOUT（整轮处理的 ctx）约束，时间不够或反思本身失败时保留原回复。
// 批评内容只在程序内部使用，不会发给用户。

const (
	// reflectMinRemaining 是开始反思前要求的最少剩余时间。
	reflectMinRemaining = 10 * time.Second
	// reflectReserve 是给反思后的工具执行和回复预留的时间。
	reflectReserve = 5 * time.Second

	reflectCritiquePrompt = "请检查你上面的回复：它没有正确完成用户的请求。对照用户的请求和前面的工具返回结果，" +
		"找出问题（例如：该调用工具却把工具调用写成了文本标记、回答为空、工具失败后没有换办法或没有如实说明）。" +
		"然后给出改进后的最终回复：需要工具时用正式的工具调用；工具失败或做不到时如实说明原因。" +
		"只给出给用户看的最终回复，不要输出批评过程，不要在正文里输出工具调用标记。写入、发送等操作仍要等用户确认。"

	maxReflectToolRunes = 600
)

type reflectOutcome int

const (
	reflectNone reflectOutcome = iota
	reflectImproved
	reflectConfirm
)

// reflectTrigger 判断最终回复是否属于失败，返回触发原因；不需要反思时返回空串。
func reflectTrigger(final string) string {
	switch strings.TrimSpace(final) {
	case "":
		return "empty"
	case replyModelEmpty:
		return "empty"
	case leakedCallNotice:
		return "leaked_tool_call"
	case replyToolRoundsExhausted:
		return "rounds_exhausted"
	}
	return ""
}

// reflectTriggerWithMsgs 在固定失败文案之外，若本轮工具全失败且最终回复过于含糊，也触发一次反思。
func reflectTriggerWithMsgs(final string, msgs []chatMessage) string {
	if reason := reflectTrigger(final); reason != "" {
		return reason
	}
	if !allToolResultsFailed(msgs) {
		return ""
	}
	if weakToolFailureReply(final) {
		return "tool_fail_vague"
	}
	return ""
}

func allToolResultsFailed(msgs []chatMessage) bool {
	saw := false
	for _, m := range msgs {
		if m.Role != "tool" {
			continue
		}
		saw = true
		if !toolResultFailed(m.Content) {
			return false
		}
	}
	return saw
}

// weakToolFailureReply 识别「工具其实失败了，但回复没有把原因说清」的短答。
func weakToolFailureReply(final string) bool {
	t := strings.TrimSpace(final)
	if t == "" {
		return true
	}
	if len([]rune(t)) > 80 {
		return false
	}
	// 已经点出失败/权限/原因的不算含糊。
	for _, k := range []string{"失败", "权限", "原因", "token", "无法", "不能", "没有找到", "没有权限", "请提供"} {
		if strings.Contains(t, k) {
			return false
		}
	}
	vague := []string{"好的", "嗯", "收到", "稍等", "我试试", "处理中", "完成了", "已经完成", "搞定"}
	for _, v := range vague {
		if t == v || strings.HasPrefix(t, v) {
			return true
		}
	}
	return false
}

// reflectLimits 按总时限缩放：默认 120s 时为 10s / 5s；总时限很短时按比例缩小，但不少于 2s / 1s。
func (b *Bot) reflectLimits() (minRemaining, reserve time.Duration) {
	minRemaining, reserve = reflectMinRemaining, reflectReserve
	if t := b.cfg.ModelTimeout; t > 0 {
		if t/12 < minRemaining {
			minRemaining = t / 12
		}
		if t/24 < reserve {
			reserve = t / 24
		}
	}
	if minRemaining < 2*time.Second {
		minRemaining = 2 * time.Second
	}
	if reserve < time.Second {
		reserve = time.Second
	}
	return minRemaining, reserve
}

func reflectTimeOK(ctx context.Context, minRemaining time.Duration) bool {
	if ctx.Err() != nil {
		return false
	}
	if dl, ok := ctx.Deadline(); ok && time.Until(dl) < minRemaining {
		return false
	}
	return true
}

// reflect 在结果失败时做最多一轮批评再答。
// 返回：新的回复、结果类型、再答过程中执行工具产生的记录（用于写历史）。
func (b *Bot) reflect(ctx context.Context, key string, now time.Time, msgs []chatMessage, final string, tools []toolDef) (string, reflectOutcome, []string) {
	reason := reflectTriggerWithMsgs(final, msgs)
	if reason == "" {
		return final, reflectNone, nil
	}
	minRemaining, reserve := b.reflectLimits()
	if !reflectTimeOK(ctx, minRemaining) {
		b.log.Info("反思", "trigger", reason, "decision", "skip_time")
		return final, reflectNone, nil
	}
	rctx := ctx
	if dl, ok := ctx.Deadline(); ok {
		var cancel context.CancelFunc
		rctx, cancel = context.WithDeadline(ctx, dl.Add(-reserve))
		defer cancel()
	}

	bad := strings.TrimSpace(final)
	if bad == "" {
		bad = "（空回复）"
	}
	req := append(append([]chatMessage(nil), msgs...),
		chatMessage{Role: "assistant", Content: bad},
		chatMessage{Role: "user", Content: reflectCritiquePrompt},
	)
	turn, err := b.model.Complete(rctx, req, tools)
	if err != nil {
		b.log.Info("反思", "trigger", reason, "decision", "keep_original", "err", b.cfg.Redact(err.Error()))
		return final, reflectNone, nil
	}
	turn = b.recoverReflectLeaks(turn, len(tools) > 0)

	var notes []string
	if len(turn.ToolCalls) > 0 {
		if len(tools) == 0 {
			b.log.Info("反思", "trigger", reason, "decision", "keep_original", "why", "tools_disabled")
			return final, reflectNone, nil
		}
		stop, confirmPreview, toolMsgs, err := b.applyToolCalls(rctx, key, now, turn.ToolCalls)
		if err != nil {
			b.log.Info("反思", "trigger", reason, "decision", "keep_original", "err", b.cfg.Redact(err.Error()))
			return final, reflectNone, nil
		}
		for _, m := range toolMsgs {
			if clean := sanitizeToolNoteForHistory(m.Content); clean != "" {
				notes = append(notes, clean)
			}
		}
		if stop {
			if confirmPreview != "" {
				b.log.Info("反思", "trigger", reason, "decision", "confirm")
				return confirmPreview, reflectConfirm, notes
			}
			b.log.Info("反思", "trigger", reason, "decision", "keep_original")
			return final, reflectNone, nil
		}
		// 工具已执行：再要一次最终回复，这次即使再要工具也不继续执行。
		req = append(req, chatMessage{Role: "assistant", Content: turn.Content, ToolCalls: turn.ToolCalls})
		req = append(req, toolMsgs...)
		turn, err = b.model.Complete(rctx, req, tools)
		if err != nil {
			b.log.Info("反思", "trigger", reason, "decision", "keep_original", "err", b.cfg.Redact(err.Error()))
			return final, reflectNone, notes
		}
		turn = b.recoverReflectLeaks(turn, len(tools) > 0)
		if len(turn.ToolCalls) > 0 {
			b.log.Info("反思", "trigger", reason, "decision", "keep_original", "why", "still_wants_tools")
			return final, reflectNone, notes
		}
	}

	revised := strings.TrimSpace(turn.Content)
	if leakedToolCallText(revised) {
		revised = strings.TrimSpace(stripToolMarkup(revised))
	}
	if reflectTrigger(revised) != "" {
		b.log.Info("反思", "trigger", reason, "decision", "keep_original", "why", "revised_still_failed")
		return final, reflectNone, notes
	}
	b.log.Info("反思", "trigger", reason, "decision", "improved", "reply_chars", len([]rune(revised)))
	return revised, reflectImproved, notes
}

// recoverReflectLeaks 解析再答里写进正文的工具调用；解析不了就只去掉标记，不再额外重试。
func (b *Bot) recoverReflectLeaks(turn turnResult, withTools bool) turnResult {
	if len(turn.ToolCalls) != 0 || !leakedToolCallText(turn.Content) {
		return turn
	}
	if calls, rest, ok := parseLeakedToolCalls(turn.Content); ok && withTools {
		b.log.Info("反思中模型把工具调用写进了正文，已解析", "calls", len(calls))
		turn.ToolCalls, turn.Content = calls, rest
		return turn
	}
	turn.Content = stripToolMarkup(turn.Content)
	return turn
}
