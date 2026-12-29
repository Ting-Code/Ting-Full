package claw

import (
	"strings"
	"testing"
)

func TestSummarizeTurnActionsNoJSONOrHelp(t *testing.T) {
	helpTail := "\n\n这条命令的 --help（CLI 原文，可据此修正参数，不必再单独查）：\nUsage:\n  drive +search --query"
	msgs := []chatMessage{
		{
			Role: "assistant",
			ToolCalls: []toolCall{{
				ID:   "c1",
				Type: "function",
				Function: toolCallFn{
					Name:      toolNameRunLarkCLI,
					Arguments: "{\"args\":[\"drive\",\"+search\",\"--query\",\"记账\"]}",
				},
			}},
		},
		{
			Role:       "tool",
			ToolCallID: "c1",
			Content:    "{\"items\":[{\"title\":\"十二月记账\",\"token\":\"tok123\"}]}" + helpTail,
		},
	}
	notes := summarizeTurnActions(msgs)
	if len(notes) != 1 {
		t.Fatalf("notes=%#v", notes)
	}
	if !strings.Contains(notes[0], "drive +search") {
		t.Fatalf("missing command: %q", notes[0])
	}
	if strings.Contains(notes[0], "Usage:") || strings.Contains(notes[0], "--help") || strings.Contains(notes[0], "{") {
		t.Fatalf("leaked help/json: %q", notes[0])
	}
	if !strings.Contains(notes[0], "十二月记账") && !strings.Contains(notes[0], "已执行") {
		t.Fatalf("expected factual status: %q", notes[0])
	}
}

func TestHistoryAssistantContentAttachesActions(t *testing.T) {
	msgs := []chatMessage{
		{
			Role: "assistant",
			ToolCalls: []toolCall{{
				ID:       "c1",
				Type:     "function",
				Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: "{\"args\":[\"docs\",\"+fetch\",\"--doc\",\"x\"]}"},
			}},
		},
		{Role: "tool", ToolCallID: "c1", Content: "项目信息正文要点"},
	}
	got := historyAssistantContent("这是回复", msgs, nil)
	if !strings.Contains(got, "这是回复") || !strings.Contains(got, "本轮实际做了") {
		t.Fatalf("got %q", got)
	}
	if strings.Contains(got, "{") {
		t.Fatalf("raw json in history: %q", got)
	}
}

func TestSummarizeConfirmIsPending(t *testing.T) {
	msgs := []chatMessage{
		{
			Role: "assistant",
			ToolCalls: []toolCall{{
				ID: "c1", Type: "function",
				Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: "{\"args\":[\"im\",\"+messages-send\",\"--chat-id\",\"oc_1\",\"--text\",\"hi\"]}"},
			}},
		},
		{Role: "tool", ToolCallID: "c1", Content: "需要用户确认后才会执行。已向用户发出确认请求，本轮不要假装已经执行。命令: im +messages-send"},
	}
	notes := summarizeTurnActions(msgs)
	if len(notes) != 1 || !strings.Contains(notes[0], "待确认") {
		t.Fatalf("notes=%#v", notes)
	}
}

func longReplyForTest() string {
	var b strings.Builder
	b.WriteString("先说一下这次检查的背景。\n")
	for i := 0; i < 40; i++ {
		b.WriteString("这一段是中间的展开说明，讲了一些过程细节和背景铺垫，只是补充一些过程。\n")
	}
	b.WriteString("结论：本月合计 1280 元，约定下周一之前把表格发给你。")
	return b.String()
}

func TestHistoryLongReplyKeepsEnding(t *testing.T) {
	final := longReplyForTest()
	if len([]rune(final)) <= 1000 {
		t.Fatalf("fixture too short: %d", len([]rune(final)))
	}
	// 写入历史保留原文，方便网页刷新后仍能看到完整回复。
	got := historyAssistantContent(final, nil, nil)
	if got != final {
		t.Fatalf("stored reply should keep original, got %d runes want %d", len([]rune(got)), len([]rune(final)))
	}
	if strings.Contains(got, "回复过长，已截断") {
		t.Fatalf("still prefix-truncated: %q", got)
	}
	// 给模型的上下文才蒸馏。
	model := historyContentForModel(got)
	if !strings.Contains(model, "结论：本月合计 1280 元") || !strings.Contains(model, "约定下周一之前把表格发给你") {
		t.Fatalf("model ending lost: %q", model)
	}
	if !strings.Contains(model, "先说一下这次检查的背景") {
		t.Fatalf("model opening lost: %q", model)
	}
	if len([]rune(model)) >= len([]rune(final)) {
		t.Fatalf("model context not distilled: %d vs %d", len([]rune(model)), len([]rune(final)))
	}
	for _, h := range []string{"目标：", "决定：", "事实：", "约束：", "未完成："} {
		if strings.Contains(model, h) {
			t.Fatalf("internal digest format %q in %q", h, model)
		}
	}
}

func TestHistoryLongReplyWithActionsKeepsEnding(t *testing.T) {
	msgs := []chatMessage{
		{
			Role: "assistant",
			ToolCalls: []toolCall{{
				ID: "c1", Type: "function",
				Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: "{\"args\":[\"docs\",\"+fetch\",\"--doc\",\"x\"]}"},
			}},
		},
		{Role: "tool", ToolCallID: "c1", Content: "项目信息正文要点"},
	}
	final := longReplyForTest()
	got := historyAssistantContent(final, msgs, nil)
	if !strings.Contains(got, "约定下周一之前把表格发给你") {
		t.Fatalf("ending lost: %q", got)
	}
	if !strings.Contains(got, "本轮实际做了") {
		t.Fatalf("action note lost: %q", got)
	}
	shown := stripHistoryActionNote(got)
	if strings.Contains(shown, "本轮实际做了") || !strings.Contains(shown, "约定下周一之前把表格发给你") {
		t.Fatalf("display = %q", shown)
	}
	// 之后折叠进会话摘要时，能用到结尾的关键信息。
	d := distillMessages([]chatMessage{{Role: "assistant", Content: got}})
	if !strings.Contains(d, "1280") {
		t.Fatalf("digest lost ending number: %q", d)
	}
}

func TestHistoryShortReplyUnchanged(t *testing.T) {
	final := "好的，已经记下来了。\n\n- 第一项\n- 第二项"
	if got := historyAssistantContent(final, nil, nil); got != final {
		t.Fatalf("short reply changed: %q", got)
	}
	mid := strings.Repeat("中", 1000)
	if got := historyAssistantContent(mid, nil, nil); got != mid {
		t.Fatalf("1000-rune reply changed")
	}
}

func TestHistoryVeryLongReplyBoundedKeepsEnds(t *testing.T) {
	var b strings.Builder
	b.WriteString("开头说明。")
	for i := 0; i < 400; i++ {
		b.WriteString("第 1 项数据说明。")
	}
	b.WriteString("最终结论是 42。")
	got := historyReplyForStore(b.String())
	if len([]rune(got)) > maxHistoryReplyRunes {
		t.Fatalf("too long: %d", len([]rune(got)))
	}
	if !strings.Contains(got, "开头说明") || !strings.Contains(got, "最终结论是 42") {
		t.Fatalf("ends lost: %q", got)
	}
}
