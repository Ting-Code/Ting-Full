package claw

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestStripCLIHelpAppendix(t *testing.T) {
	in := "执行失败: 飞书 CLI 超时\n\n这条命令的 --help（CLI 原文，可据此修正参数，不必再单独查）：\nFetch doc\n\nRisk: read\n"
	got := stripCLIHelpAppendix(in)
	if got != "执行失败: 飞书 CLI 超时" {
		t.Fatalf("got %q", got)
	}
	if stripCLIHelpAppendix("正常结果") != "正常结果" {
		t.Fatal("unchanged")
	}
}

func TestSanitizeNotesForHistoryDropsHelp(t *testing.T) {
	notes := []string{
		"执行失败: 飞书 CLI 超时\n\n这条命令的 --help（CLI 原文，可据此修正参数，不必再单独查）：\nFetch doc\n",
		"  ",
		`{"items":[{"title":"项目信息"}]}`,
	}
	got := sanitizeNotesForHistory(notes)
	if len(got) != 2 {
		t.Fatalf("len=%d %#v", len(got), got)
	}
	if strings.Contains(got[0], "--help") || strings.Contains(got[0], "Fetch doc") {
		t.Fatalf("help leaked: %q", got[0])
	}
	if got[0] != "执行失败: 飞书 CLI 超时" {
		t.Fatalf("fail note %q", got[0])
	}
	if !strings.Contains(got[1], "项目信息") {
		t.Fatalf("keep json %q", got[1])
	}
}

func TestPartialDocListReplyFromSearch(t *testing.T) {
	msgs := []chatMessage{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "你权限的飞书文档有哪些"},
		{
			Role: "assistant",
			ToolCalls: []toolCall{{
				ID: "c1", Type: "function",
				Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: `{"args":["drive","+search","--query","文档"]}`},
			}},
		},
		{Role: "tool", ToolCallID: "c1", Content: `{"items":[{"title":"项目信息","token":"tok123456789012345678901"},{"title":"Agent规范","token":"tokabcdefghijklmnopqrs"}]}`},
		{
			Role: "assistant",
			ToolCalls: []toolCall{{
				ID: "c2", Type: "function",
				Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: `{"args":["docs","+fetch","--doc","tok123456789012345678901","--format","outline"]}`},
			}},
		},
		{Role: "tool", ToolCallID: "c2", Content: "执行失败: 飞书 CLI 超时\n\n这条命令的 --help（CLI 原文，可据此修正参数，不必再单独查）：\nFetch doc\n"},
	}
	got := partialDocListReply(msgs)
	if got == "" || got == replyToolRoundsExhausted {
		t.Fatalf("expected partial list, got %q", got)
	}
	if !strings.Contains(got, "项目信息") || !strings.Contains(got, "Agent规范") {
		t.Fatalf("missing titles: %q", got)
	}
	if strings.Contains(got, "--help") || strings.Contains(got, "Fetch doc") || strings.Contains(got, "tok") {
		t.Fatalf("leaked help or token: %q", got)
	}
	if !strings.Contains(got, "还没来得及读完") {
		t.Fatalf("missing continue hint: %q", got)
	}
}

func TestPartialDocListReplyEmptyListing(t *testing.T) {
	msgs := []chatMessage{
		{
			Role: "assistant",
			ToolCalls: []toolCall{{
				ID: "c1", Type: "function",
				Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: `{"args":["wiki","+space-list"]}`},
			}},
		},
		{Role: "tool", ToolCallID: "c1", Content: `{"spaces":[]}`},
	}
	got := partialDocListReply(msgs)
	if got != replyPartialDocListEmpty {
		t.Fatalf("got %q", got)
	}
}

func TestPartialDocListReplyIgnoresChatList(t *testing.T) {
	msgs := []chatMessage{
		{
			Role: "assistant",
			ToolCalls: []toolCall{{
				ID: "c1", Type: "function",
				Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: `{"args":["im","+chat-list"]}`},
			}},
		},
		{Role: "tool", ToolCallID: "c1", Content: `{"items":[{"name":"Ting云bot"}]}`},
	}
	if got := partialDocListReply(msgs); got != "" {
		t.Fatalf("chat-list should not become doc list: %q", got)
	}
}

func TestRoundsExhaustedUsesPartialDocList(t *testing.T) {
	searchOut := `{"items":[{"title":"我们的小家"},{"title":"项目信息"}]}`
	cli := &fakeCLI{
		help: testHelp,
		byPath: map[string]string{
			"drive +search": searchOut,
		},
		errPath: map[string]error{
			"docs +fetch": &cliExitError{Code: 1, Msg: "飞书 CLI 超时"},
		},
		out: searchOut,
	}
	turns := []turnResult{
		cliCall("s1", `{"args":["drive","+search","--query","文档"]}`),
		cliCall("f1", `{"args":["docs","+fetch","--doc","x","--format","outline"]}`),
		cliCall("f2", `{"args":["docs","+fetch","--doc","y","--format","markdown"]}`),
		cliCall("f3", `{"args":["docs","+fetch","--doc","z","--format","outline"]}`),
		cliCall("f4", `{"args":["docs","+fetch","--doc","w","--format","outline"]}`),
	}
	model := &recordingModel{turns: turns}
	reply := &recordingReply{}
	bot := NewWithCLI(context.Background(), Config{
		OwnerOpenID: "ou_owner", LarkCLIPath: "/x", ToolMaxRounds: 2,
		SystemPrompt: "test", ModelTimeout: 5 * time.Second,
	}, discardLog(), model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_partial1", "text", `{"text":"你权限的飞书文档有哪些"}`))
	bot.Wait()
	got := reply.snapshot()
	if len(got) != 1 {
		t.Fatalf("replies %#v", got)
	}
	if got[0] == replyToolRoundsExhausted {
		t.Fatalf("should use partial list, got exhausted")
	}
	if !strings.Contains(got[0], "我们的小家") || !strings.Contains(got[0], "项目信息") {
		t.Fatalf("reply missing titles: %q", got[0])
	}
	if strings.Contains(got[0], "--help") || strings.Contains(got[0], "Fetch doc") {
		t.Fatalf("help leaked into reply: %q", got[0])
	}
	key := memoryKey("ou_owner", "ou_owner")
	hist, _ := bot.memory.snapshot(key, time.Now())
	for _, m := range hist {
		if m.Role == "assistant" && (strings.Contains(m.Content, "这条命令的 --help") || strings.Contains(m.Content, "Fetch doc")) {
			t.Fatalf("help leaked into history: %q", m.Content)
		}
	}
}

func TestWebDocListExhaustedUsesPartial(t *testing.T) {
	searchOut := `{"items":[{"title":"Agent规范"},{"title":"记账"}]}`
	model := &recordingModel{turns: []turnResult{
		cliCall("s1", `{"args":["drive","+search","--query","文档"]}`),
		cliCall("f1", `{"args":["docs","+fetch","--doc","a"]}`),
		cliCall("f2", `{"args":["docs","+fetch","--doc","b"]}`),
		cliCall("f3", `{"args":["docs","+fetch","--doc","c"]}`),
		cliCall("f4", `{"args":["docs","+fetch","--doc","d"]}`),
	}}
	f := newWebFixture(model)
	f.bot.cfg.ToolMaxRounds = 2
	f.cli.help = testHelp
	f.cli.byPath = map[string]string{"drive +search": searchOut}
	f.cli.errPath = map[string]error{"docs +fetch": &cliExitError{Code: 1, Msg: "飞书 CLI 超时"}}
	f.cli.out = searchOut

	resp := f.chat(t, "web:42", "可以看到你权限的飞书文档有哪些")
	if resp.Reply == replyToolRoundsExhausted {
		t.Fatalf("web should get partial list")
	}
	if !strings.Contains(resp.Reply, "Agent规范") || !strings.Contains(resp.Reply, "记账") {
		t.Fatalf("web reply %q", resp.Reply)
	}
	if strings.Contains(resp.Reply, "--help") {
		t.Fatalf("help in web reply: %q", resp.Reply)
	}
	h := f.history(t, "web:42")
	for _, m := range h.Messages {
		if strings.Contains(m.Content, "这条命令的 --help") {
			t.Fatalf("help in web history: %#v", h.Messages)
		}
	}
}

func TestWebConfirmNotBrokenByPartialChange(t *testing.T) {
	f := newWebFixture(&recordingModel{turns: []turnResult{sendTurn()}})
	resp := f.chat(t, "web:7", "给某人发你好")
	if !resp.NeedsConfirm || !strings.Contains(resp.Reply, "确认") {
		t.Fatalf("confirm broken: %#v", resp)
	}
	if len(f.cli.executed()) != 0 {
		t.Fatalf("send must wait: %#v", f.cli.calls)
	}
}

func TestExtractRealDriveSearchJSONTitles(t *testing.T) {
	b, err := os.ReadFile("testdata/jizhang.json")
	if err != nil {
		t.Fatal(err)
	}
	got, parsed := extractListTitlesParsed(string(b))
	if !parsed {
		t.Fatal("json listing should parse")
	}
	joined := strings.Join(got, ",")
	for _, want := range []string{"记账", "Agent规范", "Ting-Full"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %s in %#v", want, got)
		}
	}
	for _, bad := range []string{"个人记账本", "云文档助手", "<h>"} {
		if strings.Contains(joined, bad) {
			t.Fatalf("unexpected %s in %#v", bad, got)
		}
	}
}

func TestExtractRealDriveSearchTableTitles(t *testing.T) {
	b, err := os.ReadFile("testdata/home-table.txt")
	if err != nil {
		t.Fatal(err)
	}
	got, parsed := extractListTitlesParsed(string(b))
	if !parsed {
		t.Fatal("table listing should parse")
	}
	if len(got) != 1 || got[0] != "Agent规范" {
		t.Fatalf("got %#v", got)
	}
}
