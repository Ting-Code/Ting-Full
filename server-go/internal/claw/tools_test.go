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

	joined := strings.Join(got, " ")
	if strings.Contains(joined, "user") || !strings.Contains(joined, "--as bot") {
		t.Fatalf("%#v", got)
	}
}

func TestParseToolArgsAllowsArgvMetaKeepsGuards(t *testing.T) {
	_, err := parseToolArgs(toolNameRunLarkCLI, `{"args":["docs","+fetch","--doc","docx_token"]}`)
	if err != nil {
		t.Fatal(err)
	}
	// argv 不经 shell：参数里的 ; & 等不再拦截
	got, err := parseToolArgs(toolNameRunLarkCLI, `{"args":["im","+messages-send","--chat-id","oc_1","--text","a&b;c"]}`)
	if err != nil {
		t.Fatalf("argv meta should be allowed: %v", err)
	}
	if len(got) < 2 || got[len(got)-2] != "--as" || got[len(got)-1] != "bot" {
		t.Fatalf("must force --as bot: %#v", got)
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

func TestBlockedCategoriesOnly(t *testing.T) {
	for _, args := range [][]string{
		{"api", "GET", "/open-apis/im/v1/chats", "--as", "bot"},
		{"auth", "login", "--as", "bot"},
		{"config", "init"},
		{"profile", "use", "x"},
		{"update"},
	} {
		if blockedCategory(args) == "" {
			t.Fatalf("should block %v", args)
		}
	}
	for _, args := range [][]string{
		{"im", "messages", "delete", "--message-id", "om_1"},
		{"docs", "+update"},
		{"auth", "--help"},
		{"help", "auth"},
		{"skills", "read", "lark-shared"},
	} {
		if blockedCategory(args) != "" {
			t.Fatalf("should not block by category %v", args)
		}
	}
}

func TestNormalizeStripsModelYes(t *testing.T) {
	got, err := normalizeCLIArgs([]string{"im", "messages", "delete", "--message-id", "om_1", "--yes"})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range got {
		if a == "--yes" {
			t.Fatalf("model --yes must be stripped: %#v", got)
		}
	}
	if !strings.HasSuffix(strings.Join(got, " "), "--as bot") {
		t.Fatalf("%#v", got)
	}
}

func TestRiskFromHelp(t *testing.T) {
	cases := map[string]toolDecision{
		"List chats\n\nRisk: read\n": toolAllow,
		"Send\n\nRisk: write\n":      toolConfirm,
		"Recall\n\nRisk: high-risk-write (requires explicit user confirmation)\n": toolConfirm,
		"Usage:\n  lark-cli im [command]\n\nAvailable Commands:\n  chats list":    toolAllow,
		"something without risk": toolConfirm,
	}
	for help, want := range cases {
		if got := riskFromHelp(help).Decision; got != want {
			t.Fatalf("%q: got %v want %v", help, got, want)
		}
	}
	if !riskFromHelp("Risk: high-risk-write").NeedYes {
		t.Fatal("high-risk needs yes after confirm")
	}
	if riskFromHelp("Risk: write").NeedYes {
		t.Fatal("write must not add yes")
	}
	if riskFromHelp("Risk levels (read | write) appear\nAvailable Commands:").Risk != "doc" {
		t.Fatal("group help")
	}
}

func TestConfirmedArgsAddsYesOnlyForHighRisk(t *testing.T) {
	p := &pendingAction{Args: []string{"im", "+messages-send", "--as", "bot"}}
	if got := confirmedArgs(p); len(got) != 4 {
		t.Fatalf("%d %q", len(got), got)
	}
	p.NeedYes = true
	got := confirmedArgs(p)
	if got[len(got)-1] != "--yes" {
		t.Fatalf("%#v", got)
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

// fakeCLI 模拟 lark-cli：带 --help 的调用返回 help 里对应命令的帮助文本。
type fakeCLI struct {
	calls   [][]string
	out     string
	err     error
	help    map[string]string
	byPath  map[string]string
	errPath map[string]error
}

func (f *fakeCLI) Run(_ context.Context, args []string) (string, error) {
	cp := append([]string(nil), args...)
	f.calls = append(f.calls, cp)
	if hasHelpFlag(args) && f.help != nil {
		if h, ok := f.help[strings.Join(commandPath(args), " ")]; ok {
			return h, nil
		}
		return "Usage:\n\nAvailable Commands:\n", nil
	}
	key := strings.Join(commandPath(args), " ")
	if f.errPath != nil {
		if e, ok := f.errPath[key]; ok {
			return "", e
		}
	}
	if f.byPath != nil {
		if o, ok := f.byPath[key]; ok {
			return o, nil
		}
	}
	return f.out, f.err
}

func (f *fakeCLI) executed() [][]string {
	var out [][]string
	for _, c := range f.calls {
		if !hasHelpFlag(c) {
			out = append(out, c)
		}
	}
	return out
}

var testHelp = map[string]string{
	"im +messages-send":  "Send a message\n\nRisk: write\n",
	"im messages delete": "Recall message\n\nRisk: high-risk-write (requires explicit user confirmation)\n",
	"im +chat-list":      "List chats\n\nRisk: read\n",
	"docs +fetch":        "Fetch doc\n\nRisk: read\n",
	"drive +search":      "Search drive files\n\nRisk: read\n",
	"wiki +node-list":    "List wiki nodes\n\nRisk: read\n",
	"wiki +space-list":   "List wiki spaces\n\nRisk: read\n",
}

func TestBotConfirmBeforeSend(t *testing.T) {
	cli := &fakeCLI{out: `{"ok":true}`, help: testHelp}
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
	if len(cli.executed()) != 0 {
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
	if len(cli.executed()) != 1 {
		t.Fatalf("expected one cli call, got %#v", cli.calls)
	}
	joined := strings.Join(cli.executed()[0], " ")
	if !strings.Contains(joined, "+messages-send") || !strings.Contains(joined, "--as bot") || strings.Contains(joined, "--yes") {
		t.Fatalf("%#v", cli.calls[0])
	}
	got = reply.snapshot()
	if !containsPrefix(got, "已执行") {
		t.Fatalf("after confirm %#v", got)
	}
}

func TestBotConfirmsHighRiskDeleteAndAddsYesAfterConfirm(t *testing.T) {
	cli := &fakeCLI{out: "deleted", help: testHelp}
	model := &scriptedModel{turns: []turnResult{
		{
			ToolCalls: []toolCall{{
				ID:   "call_del",
				Type: "function",
				Function: toolCallFn{
					Name:      toolNameRunLarkCLI,
					Arguments: `{"args":["im","messages","delete","--message-id","om_x","--yes"]}`,
				},
			}},
		},
	}}
	reply := &recordingReply{}
	bot := NewWithCLI(context.Background(), Config{
		OwnerOpenID:   "ou_owner",
		LarkCLIPath:   "/opt/ting-claw/lark-cli",
		ToolMaxRounds: 6,
		SystemPrompt:  "test",
		ModelTimeout:  5 * time.Second,
	}, discardLog(), model, reply, cli)
	if err := bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_del1", "text", `{"text":"删掉那条消息"}`)); err != nil {
		t.Fatal(err)
	}
	bot.Wait()
	if len(cli.executed()) != 0 {
		t.Fatalf("delete must wait for confirm: %#v", cli.calls)
	}
	got := reply.snapshot()
	if len(got) != 1 || !strings.Contains(got[0], "确认") || !strings.Contains(got[0], "high-risk-write") {
		t.Fatalf("%#v", got)
	}
	if err := bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_del2", "text", `{"text":"确认"}`)); err != nil {
		t.Fatal(err)
	}
	bot.Wait()
	ex := cli.executed()
	if len(ex) != 1 || ex[0][len(ex[0])-1] != "--yes" {
		t.Fatalf("after confirm high-risk should append --yes: %#v", cli.calls)
	}
}

func TestBotRunsReadDirectly(t *testing.T) {
	cli := &fakeCLI{out: `{"ok":true}`, help: testHelp}
	model := &scriptedModel{turns: []turnResult{
		{ToolCalls: []toolCall{{ID: "c1", Type: "function", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: `{"args":["im","+chat-list"]}`}}}},
		{Content: "你在 1 个群里"},
	}}
	reply := &recordingReply{}
	bot := NewWithCLI(context.Background(), Config{OwnerOpenID: "ou_owner", LarkCLIPath: "/x", ToolMaxRounds: 6, SystemPrompt: "test", ModelTimeout: 5 * time.Second}, discardLog(), model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_r1", "text", `{"text":"我在哪些群"}`))
	bot.Wait()
	if len(cli.executed()) != 1 {
		t.Fatalf("read should run directly: %#v", cli.calls)
	}
	if got := reply.snapshot(); len(got) != 1 || got[0] != "你在 1 个群里" {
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
