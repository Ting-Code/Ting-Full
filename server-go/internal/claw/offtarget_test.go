package claw

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestOffTargetSuccessGetsOneReview(t *testing.T) {
	cli := &fakeCLI{out: "{\"items\":[{\"title\":\"十二月记账\"}]}", help: testHelp}
	model := &recordingModel{turns: []turnResult{
		{ToolCalls: []toolCall{{ID: "c1", Type: "function", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: "{\"args\":[\"drive\",\"+search\",\"--query\",\"记账\"]}"}}}},
		{ToolCalls: []toolCall{{ID: "c1", Type: "function", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: "{\"args\":[\"drive\",\"+search\",\"--query\",\"记账\"]}"}}}},
		{Content: "完成了"},
		{Content: "搜索到「十二月记账」页面，需要的话我可以继续打开正文。"},
	}}
	reply := &recordingReply{}
	bot := NewWithCLI(context.Background(), Config{OwnerOpenID: "ou_owner", LarkCLIPath: "/x", ToolMaxRounds: 6, SystemPrompt: "test", ModelTimeout: 30 * time.Second}, discardLog(), model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_off1", "text", "{\"text\":\"帮我查一下记账表\"}"))
	bot.Wait()
	if len(model.requests) != 4 {
		t.Fatalf("expected intent check + gather + final + one off-target review, got %d", len(model.requests))
	}
	last := model.requests[3]
	if last[len(last)-1].Content != resultCheckPrompt {
		t.Fatalf("expected result check prompt, got %#v", last[len(last)-1].Content)
	}
	got := reply.snapshot()
	if len(got) != 1 || !strings.Contains(got[0], "十二月记账") {
		t.Fatalf("reply %#v", got)
	}
}

func TestOffTargetReviewStillConfirmsWrites(t *testing.T) {
	cli := &fakeCLI{out: "项目信息正文", help: testHelp}
	model := &recordingModel{turns: []turnResult{
		{ToolCalls: []toolCall{{ID: "c1", Type: "function", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: "{\"args\":[\"docs\",\"+fetch\",\"--doc\",\"项目信息\"]}"}}}},
		{ToolCalls: []toolCall{{ID: "c1", Type: "function", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: "{\"args\":[\"docs\",\"+fetch\",\"--doc\",\"项目信息\"]}"}}}},
		{Content: "已经发给他了"},
		{ToolCalls: []toolCall{{ID: "c2", Type: "function", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: "{\"args\":[\"im\",\"+messages-send\",\"--chat-id\",\"oc_demo\",\"--text\",\"三点\"]}"}}}},
	}}
	reply := &recordingReply{}
	bot := NewWithCLI(context.Background(), Config{OwnerOpenID: "ou_owner", LarkCLIPath: "/x", ToolMaxRounds: 6, SystemPrompt: "test", ModelTimeout: 30 * time.Second}, discardLog(), model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_off2", "text", "{\"text\":\"读项目信息并总结发给群\"}"))
	bot.Wait()
	for _, c := range cli.executed() {
		if strings.Contains(strings.Join(c, " "), "+messages-send") {
			t.Fatalf("write executed before confirm: %#v", cli.calls)
		}
	}
	got := reply.snapshot()
	if len(got) != 1 || !strings.HasPrefix(got[0], "需要你确认后才会执行：") {
		t.Fatalf("expected confirm ask, got %#v", got)
	}
}

func TestOffTargetTriggerHelpers(t *testing.T) {
	msgs := []chatMessage{
		{Role: "assistant", ToolCalls: []toolCall{{ID: "c1", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: "{\"args\":[\"drive\",\"+search\"]}"}}}},
		{Role: "tool", ToolCallID: "c1", Content: "{\"items\":[{\"title\":\"项目信息\"}]}"},
	}
	if got := reflectTriggerWithMsgs("完成了", msgs, ""); got != "off_target" {
		t.Fatalf("vague done => off_target, got %q", got)
	}
	if got := reflectTriggerWithMsgs("根据结果，项目信息页面里写了三项目标。", msgs, ""); got != "" {
		t.Fatalf("engaging reply should not trigger, got %q", got)
	}
	if got := reflectTriggerWithMsgs("需要你确认后才会执行：x", msgs, ""); got != "" {
		t.Fatalf("confirm ask should not trigger, got %q", got)
	}
}
