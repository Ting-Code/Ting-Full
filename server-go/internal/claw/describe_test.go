package claw

import (
	"strings"
	"testing"
)

func TestDescribeCLIActionUsesChineseWording(t *testing.T) {
	long := "Send a message to a chat or direct message; user/bot; sends to chat-id or user-id with text/markdown/post/media"
	got := describeCLIAction([]string{"im", "+messages-send", "--user-id", "ou_example", "--text", "你好"}, long+"\n\nRisk: write\n")
	if strings.Contains(got, "Send a message") || strings.Contains(got, "回复过长") {
		t.Fatalf("english/truncated help leaked: %s", got)
	}
	for _, want := range []string{"操作：执行命令 im +messages-send", "对象：用户 ou_example", "内容：「你好」", "命令：lark-cli im +messages-send"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q: %s", want, got)
		}
	}

	// 简短中文帮助描述可以保留。
	got = describeCLIAction([]string{"docs", "+update", "--doc", "D1"}, "更新一篇文档\n")
	if !strings.Contains(got, "操作：更新一篇文档（docs +update）") {
		t.Fatalf("chinese help: %s", got)
	}
	// 过长的中文描述不用。
	got = describeCLIAction([]string{"docs", "+update"}, strings.Repeat("很长的中文说明", 10)+"\n")
	if !strings.Contains(got, "操作：执行命令 docs +update") {
		t.Fatalf("long chinese help: %s", got)
	}

	// 内容过长只加省略号，不出现回复截断提示。
	got = describeCLIAction([]string{"im", "+messages-send", "--chat-id", "oc_x", "--text", strings.Repeat("字", 400)}, "")
	if strings.Contains(got, "回复过长") || !strings.Contains(got, "…」") {
		t.Fatalf("long content: %s", got)
	}
}
