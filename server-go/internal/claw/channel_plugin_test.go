package claw

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// fakeExtraCLI 模拟以后挂接的第二个执行工具（例如抖音 CLI），验证核心只按名称分发。
type fakeExtraCLI struct {
	ran []string
}

func (f *fakeExtraCLI) Name() string { return "run_demo_cli" }

func (f *fakeExtraCLI) Definition() toolDef {
	params, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"args": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		},
		"required": []string{"args"},
	})
	return toolDef{Type: "function", Function: toolDefFunction{Name: "run_demo_cli", Description: "demo", Parameters: params}}
}

func (f *fakeExtraCLI) Handle(_ context.Context, rawArgs string) pluginResult {
	f.ran = append(f.ran, rawArgs)
	return pluginResult{Decision: toolAllow, Content: "demo-ok:" + rawArgs, LogPreview: "demo"}
}

func (f *fakeExtraCLI) Resume(context.Context, *pendingAction) (string, error) {
	return "demo-resumed", nil
}

func TestAcceptWithoutFeishuEvent(t *testing.T) {
	model := &fakeModel{text: "核心已收到"}
	reply := &recordingReply{}
	bot := NewWithCLI(context.Background(), Config{OwnerOpenID: "ou_owner", LarkCLIPath: "/x", SystemPrompt: "test", ModelTimeout: 5 * time.Second}, discardLog(), model, reply, &fakeCLI{})
	bot.Accept(Message{
		UserID:    "ou_owner",
		SessionID: "oc_web_1",
		MessageID: "web_1",
		ChatType:  "web",
		Text:      "浏览器页面对话",
		Kind:      KindOK,
	})
	if model.callCount() != 1 {
		t.Fatalf("model calls %d", model.callCount())
	}
	got := reply.snapshot()
	if len(got) != 1 || got[0] != "核心已收到" {
		t.Fatalf("reply %#v", got)
	}
	outs := reply.deliveries()
	if len(outs) != 1 || outs[0].ChatID != "oc_web_1" || outs[0].ChatType != "web" {
		t.Fatalf("outbound %#v", outs)
	}
}

func TestRegisterExtraCLITool(t *testing.T) {
	extra := &fakeExtraCLI{}
	args, _ := json.Marshal(map[string]any{"args": []string{"ping"}})
	model := &scriptedModel{turns: []turnResult{
		{ToolCalls: []toolCall{{ID: "c1", Type: "function", Function: toolCallFn{Name: "run_demo_cli", Arguments: string(args)}}}},
		{Content: "办完了"},
	}}
	reply := &recordingReply{}
	bot := NewWithCLI(context.Background(), Config{OwnerOpenID: "ou_owner", LarkCLIPath: "/x", ToolMaxRounds: 4, SystemPrompt: "test", ModelTimeout: 5 * time.Second}, discardLog(), model, reply, &fakeCLI{})
	bot.RegisterTool(extra)
	names := make([]string, 0, len(bot.tools))
	for _, p := range bot.tools {
		names = append(names, p.Name())
	}
	joined := strings.Join(names, ",")
	if !strings.Contains(joined, "run_demo_cli") || !strings.Contains(joined, toolNameRunLarkCLI) || !strings.Contains(joined, toolNameMemory) {
		t.Fatalf("tools %s", joined)
	}
	bot.Accept(Message{UserID: "ou_owner", SessionID: "oc_1", MessageID: "om_demo", ChatType: "p2p", Text: "跑一下", Kind: KindOK})
	if len(extra.ran) != 1 || !strings.Contains(extra.ran[0], "ping") {
		t.Fatalf("extra ran %#v", extra.ran)
	}
	got := reply.snapshot()
	if len(got) != 1 || got[0] != "办完了" {
		t.Fatalf("reply %#v", got)
	}
}

func TestSystemPromptIsCloudAssistant(t *testing.T) {
	if strings.Contains(defaultSystemPrompt, "私人飞书助手") {
		t.Fatal("system prompt still says private Feishu assistant")
	}
	if !strings.Contains(defaultSystemPrompt, "个人云助理") {
		t.Fatal("missing cloud assistant wording")
	}
	if !strings.Contains(defaultSystemPrompt, "run_lark_cli") {
		t.Fatal("must still tell the model how to use Feishu CLI")
	}
	if !strings.Contains(defaultSystemPrompt, "飞书消息") {
		t.Fatal("should mention Feishu as a channel")
	}
	if !strings.Contains(defaultSystemPrompt, "Agent对话") {
		t.Fatal("should mention the web Agent chat page as a channel")
	}
}
