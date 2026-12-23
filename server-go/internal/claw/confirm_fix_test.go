package claw

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestNormalizeAcceptsURLAmpersandAndMarkdown(t *testing.T) {
	url := "https://img.example.com/x.png?image_size=100x100&format=jpeg"
	md := "# 标题\n**加粗** 与 `code`\n- 列表"
	got, err := normalizeCLIArgs([]string{
		"im", "+messages-send", "--chat-id", "oc_1",
		"--image-key", url,
		"--markdown", md,
	})
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	joined := strings.Join(got, " ")
	if !strings.Contains(joined, "&format=jpeg") || !strings.Contains(joined, "--as bot") {
		t.Fatalf("%#v", got)
	}
}

func TestBlockedCategoriesStillDenied(t *testing.T) {
	for _, args := range [][]string{
		{"auth", "login"},
		{"config", "set"},
		{"profile", "list"},
		{"update"},
		{"api", "get"},
	} {
		if reason := blockedCategory(args); reason == "" {
			t.Errorf("%v should stay blocked", args)
		}
	}
}

func TestAsksProseConfirm(t *testing.T) {
	if !asksProseConfirm("回复确认后我就会发送") || !asksProseConfirm("请回复「确认」") {
		t.Fatal("should detect")
	}
	if asksProseConfirm("已经发给你了") || asksProseConfirm("") {
		t.Fatal("should not detect")
	}
}

func TestProseOnlyConfirmRetriedIntoPending(t *testing.T) {
	cli := &fakeCLI{out: "{\"ok\":true}", help: testHelp}
	model := &recordingModel{turns: []turnResult{
		{Content: "我会发图片和富文本。回复确认后我就会发送。"},
		{ToolCalls: []toolCall{{
			ID: "c1", Type: "function",
			Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: "{\"args\":[\"im\",\"+messages-send\",\"--chat-id\",\"oc_1\",\"--text\",\"hi\"]}"},
		}}},
	}}
	reply := &recordingReply{}
	bot := newTestBot(model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_prose1", "text", "{\"text\":\"请发一张图和一段富文本\"}"))
	bot.Wait()
	got := reply.snapshot()
	if len(got) != 1 || !strings.Contains(got[0], "确认") || got[0] == replyProseConfirmDeadEnd {
		t.Fatalf("expected real confirm prompt after retry, got %#v", got)
	}
	if len(cli.executed()) != 0 {
		t.Fatalf("must not execute before user confirm: %#v", cli.calls)
	}
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_prose2", "text", "{\"text\":\"确认\"}"))
	bot.Wait()
	got = reply.snapshot()
	if len(got) < 2 || got[1] == replyNoPending || !strings.HasPrefix(got[1], "已执行") {
		t.Fatalf("confirm should run pending, got %#v", got)
	}
	if len(cli.executed()) != 1 {
		t.Fatalf("expected one execution, got %#v", cli.calls)
	}
	_ = time.Now()
}

func TestProseOnlyConfirmDeadEndWhenStillNoTool(t *testing.T) {
	cli := &fakeCLI{out: "{\"ok\":true}", help: testHelp}
	model := &recordingModel{turns: []turnResult{
		{Content: "命令如下。回复确认后我就会发送。"},
		{Content: "请回复确认，我会发送。"},
	}}
	reply := &recordingReply{}
	bot := newTestBot(model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_dead1", "text", "{\"text\":\"发消息\"}"))
	bot.Wait()
	got := reply.snapshot()
	if len(got) != 1 || got[0] != replyProseConfirmDeadEnd {
		t.Fatalf("want dead-end notice, got %#v", got)
	}
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_dead2", "text", "{\"text\":\"确认\"}"))
	bot.Wait()
	got = reply.snapshot()
	if len(got) != 2 || got[1] != replyNoPending {
		t.Fatalf("still no pending, got %#v", got)
	}
	if len(cli.executed()) != 0 {
		t.Fatalf("must not invent/execute sends: %#v", cli.calls)
	}
}

func TestMultiWriteConfirmOnce(t *testing.T) {
	cli := &fakeCLI{out: "{\"ok\":true}", help: map[string]string{
		"im +messages-send": "Send a message\n\nRisk: write\n",
	}}
	argImg := "{\"args\":[\"im\",\"+messages-send\",\"--chat-id\",\"oc_1\",\"--image\",\"https://x.com/a.png?x=1&y=2\"]}"
	argMd := "{\"args\":[\"im\",\"+messages-send\",\"--chat-id\",\"oc_1\",\"--markdown\",\"hello world\"]}"
	model := &recordingModel{turns: []turnResult{{
		ToolCalls: []toolCall{
			{ID: "a", Type: "function", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: argImg}},
			{ID: "b", Type: "function", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: argMd}},
		},
	}}}
	reply := &recordingReply{}
	bot := newTestBot(model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_multi1", "text", "{\"text\":\"发图和富文本\"}"))
	bot.Wait()
	got := reply.snapshot()
	if len(got) != 1 || !strings.Contains(got[0], "1.") || !strings.Contains(got[0], "2.") || !strings.Contains(got[0], "确认") {
		t.Fatalf("batch confirm %#v", got)
	}
	if len(cli.executed()) != 0 {
		t.Fatal("must wait for confirm")
	}
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_multi2", "text", "{\"text\":\"确认\"}"))
	bot.Wait()
	got = reply.snapshot()
	if len(got) != 2 || strings.Count(got[1], "已执行") < 2 || strings.Contains(got[1], "{\"ok\"") {
		t.Fatalf("both should run with short replies: %#v", got)
	}
	if len(cli.executed()) != 2 {
		t.Fatalf("want 2 executions, got %#v", cli.calls)
	}
}

