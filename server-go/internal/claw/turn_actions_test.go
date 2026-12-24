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
