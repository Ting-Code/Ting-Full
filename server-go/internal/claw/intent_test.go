package claw

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func intentBot(model completer, reply replier, cli cliRunner) *Bot {
	return NewWithCLI(context.Background(), Config{
		OwnerOpenID: "ou_owner", LarkCLIPath: "/x", ToolMaxRounds: 6,
		SystemPrompt: "test", ModelTimeout: 30 * time.Second,
	}, discardLog(), model, reply, cli)
}

func intentSend(bot *Bot, id, text string) {
	b, _ := json.Marshal(map[string]string{"text": text})
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", id, "text", string(b)))
	bot.Wait()
}

func TestNeedsIntentDigest(t *testing.T) {
	for _, q := range []string{"帮我查一下记账表", "读项目信息", "先搜索文档然后总结", "把结果发给群里"} {
		if !needsIntentDigest(q) {
			t.Errorf("expected digest for %q", q)
		}
	}
	for _, q := range []string{"你好", "您好", "谢谢", "hi", "hello", "在吗", "好的", "嗯", "哈哈"} {
		if needsIntentDigest(q) {
			t.Errorf("greeting should skip digest: %q", q)
		}
	}
}

// 真实请求的系统说明里必须带上意图消化提示。
func TestIntentDigestPromptOnRealRequest(t *testing.T) {
	model := &recordingModel{turns: []turnResult{{Content: "记账表里本月有三笔。"}}}
	reply := &recordingReply{}
	intentSend(intentBot(model, reply, &fakeCLI{}), "om_intent_real", "帮我查一下记账表")
	if len(model.requests) == 0 {
		t.Fatal("no model call")
	}
	sys := model.requests[0][0].Content
	if !strings.Contains(sys, intentDigestPrompt) {
		t.Fatalf("intent digest missing from system prompt: %q", sys)
	}
}

// 寒暄不追加意图消化提示，避免无谓变慢。
func TestIntentDigestSkippedOnGreeting(t *testing.T) {
	model := &recordingModel{turns: []turnResult{{Content: "你好，我在。"}}}
	reply := &recordingReply{}
	intentSend(intentBot(model, reply, &fakeCLI{}), "om_intent_hi", "你好")
	if len(model.requests) != 1 {
		t.Fatalf("calls=%d", len(model.requests))
	}
	sys := model.requests[0][0].Content
	if strings.Contains(sys, intentDigestPrompt) {
		t.Fatal("greeting must not force intent digest prompt")
	}
	if got := reply.snapshot(); len(got) != 1 || got[0] != "你好，我在。" {
		t.Fatalf("reply %#v", got)
	}
}
