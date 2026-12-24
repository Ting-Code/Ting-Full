package claw

import (
	"context"
	"strings"
	"time"
	"unicode"
)

// G3.2 反思：结果失败，或工具成功但回复明显不对题时，最多再做一轮「批评→再答」。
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

	// resultCheckPrompt 专门覆盖「命令跑通了，但并没有满足用户请求」的情况。
	resultCheckPrompt = "请对照用户的原话和上面的工具返回结果，检查最终回复是否真的满足了用户的请求。" +
		"注意：工具命令执行成功，并不等于用户的请求已经完成。" +
		"如果结果不对题或还不够，请换办法继续调用工具，或如实说明已经做到哪一步、还缺什么。" +
		"如果已经满足，给出改进后的、直接回答用户的最终回复。" +
		"只给出给用户看的最终回复，不要输出检查过程，不要在正文里输出工具调用标记。写入、发送等操作仍要等用户确认。"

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

// reflectTriggerWithMsgs 在固定失败文案之外，若本轮工具全失败且最终回复过于含糊，也触发一次反思；
// 若有成功的工具结果但回复明显像「跑通命令就算完成」，也触发一次核对。
func reflectTriggerWithMsgs(final string, msgs []chatMessage, userText string) string {
	if reason := reflectTrigger(final); reason != "" {
		return reason
	}
	if allToolResultsFailed(msgs) {
		if weakToolFailureReply(final) {
			return "tool_fail_vague"
		}
		return ""
	}
	if offTargetSuccessReply(final, msgs) {
		return "off_target"
	}
	// 回复流畅、也用到了工具结果，但整轮都没碰到用户原话里的要点：做的可能是别的事。
	if replyMissesUserRequest(userText, final, msgs) {
		return "off_target"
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

func hasSuccessfulToolResult(msgs []chatMessage) bool {
	for _, m := range msgs {
		if m.Role != "tool" {
			continue
		}
		if toolResultFailed(m.Content) {
			continue
		}
		// 待确认不算「已经办成」。
		if isAwaitingConfirmToolResult(m.Content) {
			continue
		}
		return true
	}
	return false
}

func isAwaitingConfirmToolResult(content string) bool {
	s := strings.TrimSpace(content)
	return strings.HasPrefix(s, "需要用户确认") || strings.HasPrefix(s, "飞书 CLI 要求确认")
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

// offTargetSuccessReply 识别「工具其实成功返回了内容，但回复像把跑通命令当成完成」的情况。
// 确认文案、已含工具要点的实质回答不触发。
func offTargetSuccessReply(final string, msgs []chatMessage) bool {
	t := strings.TrimSpace(final)
	if t == "" {
		return true
	}
	if strings.HasPrefix(t, "需要你确认后才会执行：") {
		return false
	}
	if !hasSuccessfulToolResult(msgs) {
		return false
	}
	if isVagueDoneReply(t) {
		return true
	}
	// 工具只查到了帮助/用法，回复却声称办完了。
	if onlyHelpLikeToolSuccess(msgs) && claimsTaskDone(t) {
		return true
	}
	// 有成功结果，但回复与结果几乎无交集，又声称办完了。
	if claimsTaskDone(t) && !replyEngagesToolResults(t, msgs) {
		return true
	}
	return false
}

func isVagueDoneReply(t string) bool {
	t = strings.TrimSpace(t)
	n := len([]rune(t))
	if n == 0 {
		return true
	}
	if n > 60 {
		return false
	}
	markers := []string{
		"完成了", "已经完成", "已完成", "搞定", "处理好了", "已处理", "处理完毕",
		"已经处理好", "命令已执行", "已执行", "执行成功", "操作成功", "已经帮你处理好",
		"我已经执行", "已经执行了", "跑通了",
	}
	for _, m := range markers {
		if strings.Contains(t, m) {
			return true
		}
	}
	if n <= 10 {
		for _, m := range []string{"好的", "好了", "OK", "ok", "嗯", "收到", "嗯嗯"} {
			if t == m || strings.HasPrefix(t, m+"。") || strings.HasPrefix(t, m+"！") {
				return true
			}
		}
	}
	return false
}

func claimsTaskDone(t string) bool {
	for _, m := range []string{
		"完成", "搞定", "已处理", "处理好", "已执行", "执行成功", "操作成功",
		"已经发", "已经写", "已经改", "已经删", "已经记", "已经查好", "查好了", "发给了",
	} {
		if strings.Contains(t, m) {
			return true
		}
	}
	return false
}

func onlyHelpLikeToolSuccess(msgs []chatMessage) bool {
	sawOK := false
	for _, m := range msgs {
		if m.Role != "tool" {
			continue
		}
		if toolResultFailed(m.Content) || isAwaitingConfirmToolResult(m.Content) {
			continue
		}
		sawOK = true
		c := stripCLIHelpAppendix(m.Content)
		if !looksLikeCLIHelpOnly(c) {
			return false
		}
	}
	return sawOK
}

func looksLikeCLIHelpOnly(content string) bool {
	s := strings.TrimSpace(content)
	if s == "" {
		return false
	}
	if strings.Contains(s, "Usage:") || strings.Contains(s, "用法：") || strings.Contains(s, "Risk:") {
		return true
	}
	// 常见 CLI 帮助开头：命令名 + 短英文描述，且含 --help 风格选项列表。
	if strings.Count(s, "--") >= 3 && (strings.Contains(s, "Flags:") || strings.Contains(s, "Options:") || strings.Contains(s, "选项")) {
		return true
	}
	return false
}

// replyEngagesToolResults 粗判回复是否用到了工具结果里的可见要点（去掉 JSON 符号后的短词）。
func replyEngagesToolResults(reply string, msgs []chatMessage) bool {
	var blobs []string
	for _, m := range msgs {
		if m.Role != "tool" {
			continue
		}
		if toolResultFailed(m.Content) || isAwaitingConfirmToolResult(m.Content) {
			continue
		}
		c := stripCLIHelpAppendix(m.Content)
		if looksLikeCLIHelpOnly(c) {
			continue
		}
		blobs = append(blobs, c)
	}
	if len(blobs) == 0 {
		// 没有可对照的要点时，不因「无交集」触发。
		return true
	}
	tokens := extractContentTokens(strings.Join(blobs, "\n"), 12)
	if len(tokens) == 0 {
		return true
	}
	for _, tok := range tokens {
		if strings.Contains(reply, tok) {
			return true
		}
	}
	return false
}

func extractContentTokens(s string, limit int) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	// 去掉常见 JSON 外壳字符，按非字母数字汉字切开。
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r), unicode.IsLetter(r), unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	skip := map[string]bool{
		"items": true, "item": true, "data": true, "code": true, "msg": true, "message": true,
		"token": true, "tokens": true, "title": true, "name": true, "type": true, "null": true,
		"true": true, "false": true, "ok": true, "success": true, "result": true, "results": true,
		"list": true, "page": true, "total": true, "count": true, "id": true, "url": true,
		"spaces": true, "space": true, "records": true, "record": true, "fields": true, "field": true,
		"命令执行成功": true, "没有输出": true,
	}
	seen := map[string]bool{}
	var out []string
	for _, part := range strings.Fields(b.String()) {
		if len([]rune(part)) < 2 {
			continue
		}
		key := strings.ToLower(part)
		if skip[key] || skip[part] {
			continue
		}
		if seen[part] {
			continue
		}
		seen[part] = true
		out = append(out, part)
		if len(out) >= limit {
			break
		}
	}
	return out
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

func reflectUserPrompt(reason string) string {
	if reason == "off_target" {
		return resultCheckPrompt
	}
	return reflectCritiquePrompt
}

// reflect 在结果失败或成功却不对题时做最多一轮批评再答。
// 返回：新的回复、结果类型、再答过程中执行工具产生的记录（用于写历史）。
func (b *Bot) reflect(ctx context.Context, key string, now time.Time, msgs []chatMessage, final string, tools []toolDef, userText string) (string, reflectOutcome, []string) {
	reason := reflectTriggerWithMsgs(final, msgs, userText)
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
		chatMessage{Role: "user", Content: reflectUserPrompt(reason)},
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
	// 核对后仍明显不对题：保留原回复，避免用同样空的「完成了」替换。
	if reason == "off_target" && (offTargetSuccessReply(revised, msgs) || replyMissesUserRequest(userText, revised, msgs)) {
		b.log.Info("反思", "trigger", reason, "decision", "keep_original", "why", "revised_still_off_target")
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

// replyMissesUserRequest 判断「工具成功、回复流畅，但做的不是用户要的事」。
// 只在用户原话里有足够的实义词（至少两个二字片段），且这些词在最终回复、工具参数和成功的工具结果里都没有出现时触发。
// 回复用到了工具结果、而结果或参数里有用户要点时，视为在回答请求（可能只是换了说法），不触发。
// 寒暄、确认文案、没有成功工具结果时不触发。
func replyMissesUserRequest(userText, final string, msgs []chatMessage) bool {
	userText = strings.TrimSpace(userText)
	if userText == "" || isGreetingOrChitchat(userText) {
		return false
	}
	t := strings.TrimSpace(final)
	if t == "" || strings.HasPrefix(t, "需要你确认后才会执行：") {
		return false
	}
	if !hasSuccessfulToolResult(msgs) {
		return false
	}
	grams := requestGrams(userText)
	if len(grams) < 2 {
		return false
	}
	if gramOverlap(t, grams) >= 1 {
		return false
	}
	evidence := successfulToolEvidence(msgs)
	if gramOverlap(evidence, grams) >= 1 && replyEngagesToolResults(t, msgs) {
		return false
	}
	return true
}

// successfulToolEvidence 汇总本轮工具参数与成功的工具结果，用来判断这一轮是否围绕用户的请求。
func successfulToolEvidence(msgs []chatMessage) string {
	var b strings.Builder
	for _, m := range msgs {
		for _, c := range m.ToolCalls {
			b.WriteString(c.Function.Arguments)
			b.WriteByte('\n')
		}
		if m.Role != "tool" || toolResultFailed(m.Content) || isAwaitingConfirmToolResult(m.Content) {
			continue
		}
		b.WriteString(stripCLIHelpAppendix(m.Content))
		b.WriteByte('\n')
	}
	return b.String()
}

func gramOverlap(text string, grams []string) int {
	n := 0
	for _, g := range grams {
		if strings.Contains(text, g) {
			n++
		}
	}
	return n
}

// requestStopWords 是请求里常见、但不代表具体对象的词，提取要点前先去掉。
var requestStopWords = []string{
	"帮我", "帮忙", "请你", "请问", "麻烦", "我想", "我要", "给我", "看看", "看一下", "查一下", "一下",
	"告诉我", "能不能", "可不可以", "可以", "什么", "怎么", "怎样", "如何", "哪些", "哪个", "多少",
	"列出", "列表", "搜索", "查找", "查询", "查查", "打开", "总结", "内容", "最近", "所有", "全部",
	"现在", "这个", "那个", "这些", "那些", "谢谢", "然后", "并且", "以及", "还有", "继续", "接着",
	"知道", "了解", "显示", "我们", "你们", "它们", "的话", "一个", "是否", "有没有",
}

// requestGrams 提取用户请求里的实义片段：去掉常见虚词后，汉字取相邻两字，英文和数字取长度至少 3 的词。
func requestGrams(user string) []string {
	s := user
	for _, w := range requestStopWords {
		s = strings.ReplaceAll(s, w, " ")
	}
	seen := map[string]bool{}
	var out []string
	add := func(g string) {
		if !seen[g] {
			seen[g] = true
			out = append(out, g)
		}
	}
	var han []rune
	var word []rune
	flushHan := func() {
		for i := 0; i+1 < len(han); i++ {
			add(string(han[i : i+2]))
		}
		han = han[:0]
	}
	flushWord := func() {
		if len(word) >= 3 {
			add(strings.ToLower(string(word)))
		}
		word = word[:0]
	}
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r):
			flushWord()
			han = append(han, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			flushHan()
			word = append(word, r)
		default:
			flushHan()
			flushWord()
		}
	}
	flushHan()
	flushWord()
	return out
}
