package claw

import (
	"strings"
	"testing"
)

func TestPartialRecordListReplyUsesSuccessfulRead(t *testing.T) {
	result := `{"ok":true,"data":{"fields":["备注","小类","金额","日期","创建人","分类"],"data":[["鸡肉肠",["共同餐饮"],67.76,"2026-12-14T00:00:00.000+08:00",[{"id":"ou_x","name":"谢总"}],["餐饮"]]],"has_more":false}}`
	msgs := []chatMessage{
		{Role: "assistant", ToolCalls: []toolCall{{ID: "c1", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: `{"args":["base","+record-list","--limit","200","--format","json"]}`}}}},
		{Role: "tool", ToolCallID: "c1", Content: result},
	}
	got := replyWhenToolsExhausted(msgs)
	if !strings.Contains(got, "鸡肉肠") || !strings.Contains(got, "67.76") || !strings.Contains(got, "2026-12-14") || !strings.Contains(got, "谢总") {
		t.Fatalf("expected table rows, got %q", got)
	}
	if strings.Contains(got, "ou_x") {
		t.Fatalf("should not show internal id: %q", got)
	}
	if strings.Contains(got, replyToolRoundsExhausted) {
		t.Fatalf("should not fall back to generic notice: %q", got)
	}
}

func TestPartialRecordListReplyIgnoresHelpAndFailures(t *testing.T) {
	msgs := []chatMessage{
		{Role: "assistant", ToolCalls: []toolCall{{ID: "h1", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: `{"args":["base","+record-list","--help"]}`}}}},
		{Role: "tool", ToolCallID: "h1", Content: "Usage:\n  lark-cli base +record-list"},
		{Role: "assistant", ToolCalls: []toolCall{{ID: "f1", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: `{"args":["base","+record-list"]}`}}}},
		{Role: "tool", ToolCallID: "f1", Content: "执行失败：没有权限"},
	}
	if got := replyWhenToolsExhausted(msgs); got != replyToolRoundsExhausted {
		t.Fatalf("got %q", got)
	}
}
