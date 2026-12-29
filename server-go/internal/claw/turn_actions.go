package claw

import (
	"strings"
	"unicode/utf8"
)

const maxTurnActionNotes = 6
const maxTurnActionRunes = 80

// historyReplyKeepRunes 以内的助手回复原样写入短期历史，方便最近几轮追问。
// 以前超过这个长度且没有本轮说明时，只保留开头。
const historyReplyKeepRunes = 1000

// maxHistoryReplyRunes 是写入历史的长回复关键信息上限，与发出回复的上限一致。
// 超出时从中间省略，保留开头、结尾和关键句，不再只留开头。
const maxHistoryReplyRunes = maxReplyRunes

// summarizeTurnActions 为本轮实际执行的工具写短事实摘要，写入短期历史供下一轮追问。
// 不含 CLI --help 原文，也不贴原始 JSON。
func summarizeTurnActions(msgs []chatMessage) []string {
	var out []string
	for i, m := range msgs {
		if m.Role != "assistant" || len(m.ToolCalls) == 0 {
			continue
		}
		results := map[string]string{}
		for j := i + 1; j < len(msgs) && msgs[j].Role == "tool"; j++ {
			results[msgs[j].ToolCallID] = msgs[j].Content
		}
		for _, call := range m.ToolCalls {
			if note := summarizeOneTurnAction(call, results[call.ID]); note != "" {
				out = append(out, note)
			}
		}
	}
	if len(out) > maxTurnActionNotes {
		out = out[len(out)-maxTurnActionNotes:]
	}
	return out
}

func summarizeOneTurnAction(call toolCall, result string) string {
	label := call.Function.Name
	switch call.Function.Name {
	case toolNameRunLarkCLI:
		if args, err := parseToolArgs(toolNameRunLarkCLI, call.Function.Arguments); err == nil {
			if path := commandPath(args); len(path) > 0 {
				label = strings.Join(path, " ")
			} else {
				label = "飞书CLI"
			}
		} else {
			label = "飞书CLI"
		}
	case toolNameMemory:
		label = "长期记忆"
	case toolNameRunCommand:
		label = "本机命令"
	case toolNameSkills:
		label = "技能"
	case toolNameSchedule:
		label = "定时任务"
	}
	status := "已执行"
	switch {
	case isAwaitingConfirmToolResult(result):
		status = "待确认"
	case toolResultFailed(result):
		status = "失败"
	case strings.TrimSpace(result) == "" || strings.Contains(result, "没有输出"):
		status = "已执行无输出"
	default:
		snip := stripCLIHelpAppendix(result)
		if looksLikeCLIHelpOnly(snip) {
			status = "已查帮助"
		} else {
			if toks := extractContentTokens(snip, 3); len(toks) > 0 {
				status = "已执行（" + strings.Join(toks, "、") + "）"
			}
		}
	}
	return truncateRunes(label+" → "+status, maxTurnActionRunes)
}

// historyAssistantContent 组装写入短期历史的助手内容：最终回复 + 可选的本轮事实摘要。
// 不长的回复保留原文；原本会被截成开头的长回复，改为保留关键信息（含结尾）。
// 不额外调用模型。
func historyAssistantContent(final string, msgs []chatMessage, reflectNotes []string) string {
	stored := historyReplyForStore(final)
	// 确认文案本身已说明操作；网页历史要和回复一致，不再附摘要。
	if strings.HasPrefix(strings.TrimSpace(final), "需要你确认后才会执行：") {
		return stored
	}
	parts := summarizeTurnActions(msgs)
	if clean := sanitizeNotesForHistory(reflectNotes); len(clean) > 0 {
		for _, c := range clean {
			parts = append(parts, truncateRunes(c, maxTurnActionRunes))
		}
	}
	if len(parts) == 0 {
		return stored
	}
	if len(parts) > maxTurnActionNotes {
		parts = parts[len(parts)-maxTurnActionNotes:]
	}
	// 备注接在回复后面。不再把回复和备注合计从开头截断，否则长回复的结尾和备注都会丢掉。
	return stored + historyActionMarker + strings.Join(parts, "；") + "）"
}

// historyReplyForStore 决定助手回复写入短期历史的内容。
// 网页刷新读的是这份记录，所以保留用户看到的原文；超长时才压到上限。
// 给模型用的缩短版见 historyContentForModel。
func historyReplyForStore(final string) string {
	if utf8.RuneCountInString(final) <= maxHistoryReplyRunes {
		return final
	}
	return distillHistoryReply(final)
}

// historyContentForModel 把短期历史里的助手回复压成给模型的短上下文。
// 保留末尾「本轮实际做了」备注，只蒸馏正文。
func historyContentForModel(content string) string {
	body := content
	note := ""
	if i := strings.LastIndex(content, historyActionMarker); i >= 0 {
		body = content[:i]
		note = content[i:]
	}
	body = strings.TrimRight(body, "\n")
	if utf8.RuneCountInString(body) <= historyReplyKeepRunes {
		return content
	}
	return distillHistoryReply(body) + note
}

// distillHistoryReply 把长回复压成仍像回复的关键信息。
// 按原文顺序保留开头、结尾（含结论）以及带数字、决定、约束、未完成事项的句子，省略处用「……」。
// 不使用会话摘要的栏目格式；这份结果只给模型上下文，网页展示用原文。
func distillHistoryReply(content string) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	type piece struct {
		text    string
		line    int
		salient bool
		edge    bool
	}
	var pieces []piece
	for li, line := range lines {
		for _, s := range splitDigestSentences(line) {
			pieces = append(pieces, piece{text: s, line: li, salient: digestSentenceSalient(s) || historySentenceConcludes(s)})
		}
	}
	if len(pieces) == 0 {
		return keepEnds(strings.TrimSpace(content), maxHistoryReplyRunes)
	}
	keep := make([]bool, len(pieces))
	keep[0] = true
	// 结尾常是结论或约定，多留最后几句。
	for i := len(pieces) - 3; i < len(pieces); i++ {
		if i >= 0 {
			keep[i] = true
		}
	}
	for i := range pieces {
		if pieces[i].salient {
			keep[i] = true
		}
		if i == 0 || i >= len(pieces)-3 {
			pieces[i].edge = true
		}
	}

	render := func() string {
		var b strings.Builder
		prevLine := -1
		gap := false
		for i, p := range pieces {
			if !keep[i] {
				gap = true
				continue
			}
			if b.Len() > 0 {
				switch {
				case gap:
					b.WriteString("\n……\n")
				case p.line != prevLine:
					b.WriteByte('\n')
				}
			}
			b.WriteString(p.text)
			prevLine = p.line
			gap = false
		}
		return strings.TrimSpace(b.String())
	}

	out := render()
	if utf8.RuneCountInString(out) <= maxHistoryReplyRunes {
		return out
	}
	// 超长时先丢掉既不是关键句、也不是首尾的句子。
	for i := range pieces {
		if keep[i] && !pieces[i].salient && !pieces[i].edge {
			keep[i] = false
		}
	}
	out = render()
	if utf8.RuneCountInString(out) <= maxHistoryReplyRunes {
		return out
	}
	// 仍超长时，从中间向两端去掉关键句，首尾句子留下。
	left, right := 1, len(pieces)-2
	for utf8.RuneCountInString(out) > maxHistoryReplyRunes && left <= right {
		mid := (left + right) / 2
		dropped := false
		for d := 0; d < len(pieces) && !dropped; d++ {
			for _, idx := range []int{mid + d, mid - d} {
				if idx < 1 || idx > len(pieces)-2 || idx >= len(pieces)-3 || !keep[idx] {
					continue
				}
				keep[idx] = false
				dropped = true
				break
			}
		}
		if !dropped {
			break
		}
		out = render()
		left++
	}
	if utf8.RuneCountInString(out) <= maxHistoryReplyRunes {
		return out
	}
	// 剩下的首尾句本身就很长：同时保留开头和结尾。
	return keepEnds(out, maxHistoryReplyRunes)
}

func historySentenceConcludes(s string) bool {
	return containsAny(s, "结论", "综上", "总之", "因此", "所以", "最终", "合计", "总计", "一共", "约定", "建议")
}

// historyActionMarker 是写入短期历史的内部备注开头。
const historyActionMarker = "\n（本轮实际做了："

// stripHistoryActionNote 去掉助手历史末尾的内部备注，只用于展示给用户。
// 备注被截断、没有结尾括号时也去掉。
func stripHistoryActionNote(content string) string {
	i := strings.LastIndex(content, historyActionMarker)
	if i < 0 {
		return content
	}
	return strings.TrimRight(content[:i], "\n")
}
