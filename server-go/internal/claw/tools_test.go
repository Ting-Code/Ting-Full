package claw

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestNormalizeCLIArgsForcesBotIdentity(t *testing.T) {
	got, err := normalizeCLIArgs([]string{"im", "+chat-list", "--as", "user", "--page-size", "5"})
	if err != nil {
		t.Fatal(err)
	}
	if classifyCLIArgs(got) != toolAllow {
		t.Fatalf("decision %v args %#v", classifyCLIArgs(got), got)
	}
	joined := strings.Join(got, " ")
	if strings.Contains(joined, "user") || !strings.Contains(joined, "--as bot") {
		t.Fatalf("%#v", got)
	}
}

func TestParseToolArgsAndRejectShellMeta(t *testing.T) {
	args, err := parseToolArgs(toolNameRunLarkCLI, `{"args":["docs","+fetch","--doc","docx_token"]}`)
	if err != nil {
		t.Fatal(err)
	}
	if classifyCLIArgs(args) != toolAllow {
		t.Fatalf("%#v", args)
	}
	_, err = parseToolArgs(toolNameRunLarkCLI, `{"args":["im","+chat-list;rm","-rf"]}`)
	if err == nil {
		t.Fatal("expected shell meta rejection")
	}
	_, err = parseToolArgs("other_tool", `{"args":["im","+chat-list"]}`)
	if err == nil {
		t.Fatal("unknown tool should fail")
	}
	_, err = parseToolArgs(toolNameRunLarkCLI, `{"args":["im","+chat-list","--profile","mine"]}`)
	if err == nil {
		t.Fatal("profile should be rejected")
	}
}

func TestAllowlistDenyDeleteAndAPI(t *testing.T) {
	cases := []struct {
		args []string
		want toolDecision
	}{
		{[]string{"im", "+chat-list", "--as", "bot"}, toolAllow},
		{[]string{"im", "+messages-send", "--chat-id", "oc_1", "--text", "hi", "--as", "bot"}, toolConfirm},
		{[]string{"im", "+messages-reply", "--message-id", "om_1", "--text", "hi", "--as", "bot"}, toolConfirm},
		{[]string{"im", "messages", "delete", "--message-id", "om_1", "--as", "bot"}, toolDeny},
		{[]string{"api", "GET", "/open-apis/im/v1/chats", "--as", "bot"}, toolDeny},
		{[]string{"docs", "+update", "--doc", "x", "--as", "bot"}, toolDeny},
		{[]string{"wiki", "+member-remove", "--as", "bot"}, toolDeny},
		{[]string{"drive", "permission", "update", "--as", "bot"}, toolDeny},
		{[]string{"calendar", "+delete", "--as", "bot"}, toolDeny},
		{[]string{"auth", "login", "--as", "bot"}, toolDeny},
	}
	for _, tc := range cases {
		if got := classifyCLIArgs(tc.args); got != tc.want {
			t.Fatalf("%v: got %v want %v", tc.args, got, tc.want)
		}
	}
}

func TestConfirmAndCancelText(t *testing.T) {
	if !isConfirmText("确认") || !isConfirmText("YES") || isConfirmText("随便") {
		t.Fatal("confirm text")
	}
	if !isCancelText("取消") || !isCancelText("no") || isCancelText("继续") {
		t.Fatal("cancel text")
	}
}

type fakeCLI struct {
	calls [][]string
	out   string
	err   error
}

func (f *fakeCLI) Run(_ context.Context, args []string) (string, error) {
	cp := append([]string(nil), args...)
	f.calls = append(f.calls, cp)
	return f.out, f.err
}

func TestBotConfirmBeforeSend(t *testing.T) {
	cli := &fakeCLI{out: `{"ok":true}`}
	model := &scriptedModel{turns: []turnResult{
		{
			Content: "准备发消息",
			ToolCalls: []toolCall{{
				ID:   "call_1",
				Type: "function",
				Function: toolCallFn{
					Name:      toolNameRunLarkCLI,
					Arguments: `{"args":["im","+messages-send","--chat-id","oc_demo","--text","你好"]}`,
				},
			}},
		},
	}}
	reply := &recordingReply{}
	bot := NewWithCLI(context.Background(), Config{
		OwnerOpenID:   "ou_owner",
		LarkCLIPath:   "/opt/ting-claw/lark-cli",
		ToolMaxRounds: 3,
		SystemPrompt:  "test",
		ModelTimeout:  5 * time.Second,
	}, discardLog(), model, reply, cli)

	if err := bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_send1", "text", `{"text":"帮我给群里发你好"}`)); err != nil {
		t.Fatal(err)
	}
	bot.Wait()
	if len(cli.calls) != 0 {
		t.Fatalf("send must wait for confirm, calls %#v", cli.calls)
	}
	got := reply.snapshot()
	if len(got) != 1 || !strings.Contains(got[0], "确认") || !strings.Contains(got[0], "+messages-send") {
		t.Fatalf("confirm prompt %#v", got)
	}

	if err := bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_send2", "text", `{"text":"确认"}`)); err != nil {
		t.Fatal(err)
	}
	bot.Wait()
	if len(cli.calls) != 1 {
		t.Fatalf("expected one cli call, got %#v", cli.calls)
	}
	joined := strings.Join(cli.calls[0], " ")
	if !strings.Contains(joined, "+messages-send") || !strings.Contains(joined, "--as bot") {
		t.Fatalf("%#v", cli.calls[0])
	}
	got = reply.snapshot()
	if !containsPrefix(got, "已执行。") {
		t.Fatalf("after confirm %#v", got)
	}
}

func TestBotDeniesDeleteWithoutRunning(t *testing.T) {
	cli := &fakeCLI{out: "should-not-run"}
	model := &scriptedModel{turns: []turnResult{
		{
			ToolCalls: []toolCall{{
				ID:   "call_del",
				Type: "function",
				Function: toolCallFn{
					Name:      toolNameRunLarkCLI,
					Arguments: `{"args":["im","messages","delete","--message-id","om_x"]}`,
				},
			}},
		},
		{Content: "我无法删除消息"},
	}}
	reply := &recordingReply{}
	bot := NewWithCLI(context.Background(), Config{
		OwnerOpenID:   "ou_owner",
		LarkCLIPath:   "/opt/ting-claw/lark-cli",
		ToolMaxRounds: 3,
		SystemPrompt:  "test",
		ModelTimeout:  5 * time.Second,
	}, discardLog(), model, reply, cli)
	if err := bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_del1", "text", `{"text":"删掉那条消息"}`)); err != nil {
		t.Fatal(err)
	}
	bot.Wait()
	if len(cli.calls) != 0 {
		t.Fatalf("delete must not run: %#v", cli.calls)
	}
	got := reply.snapshot()
	if len(got) != 1 || got[0] != "我无法删除消息" {
		t.Fatalf("%#v", got)
	}
}

func containsPrefix(list []string, prefix string) bool {
	for _, s := range list {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}
