package claw

import (
	"strings"
)

const maxTurnActionNotes = 6
const maxTurnActionRunes = 80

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
func historyAssistantContent(final string, msgs []chatMessage, reflectNotes []string) string {
	stored := truncateRunes(final, 1000)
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
	return truncateRunes(final+"\n（本轮实际做了："+strings.Join(parts, "；")+"）", 1600)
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
