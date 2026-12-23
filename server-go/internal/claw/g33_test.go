package claw

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func countCalls(cli *fakeCLI, want string) int {
	n := 0
	for _, c := range cli.calls {
		if strings.Contains(strings.Join(c, " "), want) {
			n++
		}
	}
	return n
}

func TestRepeatedHelpUsesCache(t *testing.T) {
	cli := &fakeCLI{out: "ok", help: testHelp}
	help := cliCall("h1", `{"args":["im","+messages-send","--help"]}`)
	model := &recordingModel{turns: []turnResult{help, help, {Content: "查好了"}}}
	bot := newTestBot(model, &recordingReply{}, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_help1", "text", `{"text":"怎么发消息"}`))
	bot.Wait()
	if n := countCalls(cli, "+messages-send --help"); n != 1 {
		t.Fatalf("same help should hit CLI once, got %d: %#v", n, cli.calls)
	}
	last := model.requests[len(model.requests)-1]
	found := false
	for _, m := range last {
		if m.Role == "tool" && strings.Contains(m.Content, "之前已经查过") {
			found = true
		}
	}
	if !found {
		t.Fatalf("second help should be served from cache: %#v", last)
	}
}

func TestHelpFromRiskCheckIsCachedAndNotedInNextPrompt(t *testing.T) {
	cli := &fakeCLI{out: `{"items":[]}`, help: testHelp}
	model := &recordingModel{turns: []turnResult{
		cliCall("c1", `{"args":["im","+chat-list"]}`),
		{Content: "你在 1 个群里"},
		cliCall("h1", `{"args":["im","+chat-list","--help"]}`),
		{Content: "好"},
	}}
	bot := newTestBot(model, &recordingReply{}, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_help2", "text", `{"text":"我在哪些群"}`))
	bot.Wait()
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_help3", "text", `{"text":"chat-list 怎么用"}`))
	bot.Wait()
	if n := countCalls(cli, "+chat-list --help"); n != 1 {
		t.Fatalf("help read during risk check should be reused, got %d: %#v", n, cli.calls)
	}
	sys := model.requests[2][0].Content
	if !strings.Contains(sys, "最近查过的飞书 CLI 自带说明") || !strings.Contains(sys, "Risk: read") {
		t.Fatalf("system prompt missing cached docs: %q", sys)
	}
	if strings.Contains(model.requests[0][0].Content, "最近查过的飞书 CLI 自带说明") {
		t.Fatal("first prompt should not mention cache")
	}
}

func TestFailedCommandGetsHelpAttached(t *testing.T) {
	cli := &fakeCLI{err: &cliExitError{Code: 2, Msg: "飞书 CLI 失败: unknown flag"}, help: testHelp}
	model := &recordingModel{turns: []turnResult{
		cliCall("c1", `{"args":["docs","+fetch","--doc","x"]}`),
		{Content: "读取失败"},
	}}
	bot := newTestBot(model, &recordingReply{}, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_fail1", "text", `{"text":"读文档"}`))
	bot.Wait()
	last := model.requests[len(model.requests)-1]
	ok := false
	for _, m := range last {
		if m.Role == "tool" && strings.Contains(m.Content, "执行失败") && strings.Contains(m.Content, "这条命令的 --help") && strings.Contains(m.Content, "Fetch doc") {
			ok = true
		}
	}
	if !ok {
		t.Fatalf("failure should carry the command help: %#v", last)
	}
}

func TestMoreLeakedFormatsAreParsedAndExecuted(t *testing.T) {
	cases := map[string]string{
		"unclosed":    "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"run_lark_cli\">\n<｜｜DSML｜｜ parameter name=\"args\" string=\"false\">[\"im\", \"+chat-list\"]</｜｜DSML｜｜ parameter>\n",
		"args_string": "<｜｜DSML｜｜ invoke name=\"run_lark_cli\">\n<｜｜DSML｜｜ parameter name=\"args\" string=\"true\">[\"im\", \"+chat-list\"]</｜｜DSML｜｜ parameter>\n</｜｜DSML｜｜ invoke>",
		"tool_sep":    "<｜tool▁calls▁begin｜><｜tool▁call▁begin｜>run_lark_cli<｜tool▁sep｜>{\"args\":[\"im\",\"+chat-list\"]}<｜tool▁call▁end｜><｜tool▁calls▁end｜>",
		"json_fence":  "```json\n{\"name\": \"run_lark_cli\", \"arguments\": {\"args\": [\"im\", \"+chat-list\"]}}\n```",
		"fn_tag":      "<function_call>{\"name\":\"run_lark_cli\",\"arguments\":{\"args\":[\"im\",\"+chat-list\"]}}</function_call>",
		"array":       "<tool_call>[{\"name\":\"run_lark_cli\",\"arguments\":{\"args\":[\"im\",\"+chat-list\"]}}]</tool_call>",
		"pythonic":    "<｜｜DSML｜｜ invoke name=\"run_lark_cli\">args=[\"im\", \"+chat-list\"]</｜｜DSML｜｜ invoke>",
	}
	i := 0
	for name, leaked := range cases {
		i++
		cli := &fakeCLI{out: `{"items":[]}`, help: testHelp}
		model := &recordingModel{turns: []turnResult{{Content: leaked}, {Content: "你在 1 个群里"}}}
		reply := &recordingReply{}
		bot := newTestBot(model, reply, cli)
		_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_leak"+string(rune('a'+i)), "text", `{"text":"我在哪些群"}`))
		bot.Wait()
		if len(cli.executed()) != 1 || !strings.Contains(strings.Join(cli.executed()[0], " "), "+chat-list") {
			t.Errorf("%s: leaked call not executed: %#v", name, cli.calls)
		}
		got := reply.snapshot()
		if len(got) != 1 || got[0] != "你在 1 个群里" || strings.Contains(got[0], "请再说一次") {
			t.Errorf("%s: reply %#v", name, got)
		}
	}
}

func TestPlainJSONAnswerIsNotTreatedAsCall(t *testing.T) {
	for _, s := range []string{
		`{"name": "张三", "age": 3}`,
		`结果如下：{"name":"run_lark_cli"}`,
		"普通回答",
	} {
		if leakedToolCallText(s) {
			t.Errorf("false positive: %q", s)
		}
	}
}

func TestLeakedNoticeDoesNotAskToRepeat(t *testing.T) {
	if strings.Contains(leakedCallNotice, "请再说一次") {
		t.Fatal("notice should not ask the user to repeat")
	}
}

func TestDecodeLarkArgVariants(t *testing.T) {
	for _, raw := range []string{
		`{"args":["im","+chat-list"]}`,
		`["im","+chat-list"]`,
		`{"args":"[\"im\",\"+chat-list\"]"}`,
	} {
		a, err := parseToolArgs(toolNameRunLarkCLI, raw)
		if err != nil || strings.Join(a, " ") != "im +chat-list --as bot" {
			t.Errorf("%s => %v %v", raw, a, err)
		}
	}
	if _, err := parseToolArgs(toolNameRunLarkCLI, `{"args":"im +chat-list"}`); err == nil {
		t.Error("plain string should be rejected")
	}
}

func TestConfirmTextSaysWhatAndToWhom(t *testing.T) {
	cli := &fakeCLI{out: `{"ok":true}`, help: map[string]string{
		"im +messages-send": "Send a message to a chat or direct message; user/bot\n\nRisk: write\n",
	}}
	model := &recordingModel{turns: []turnResult{cliCall("s1", `{"args":["im","+messages-send","--user-id","ou_example","--text","你好"]}`)}}
	reply := &recordingReply{}
	bot := newTestBot(model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_cf1", "text", `{"text":"给某人发你好"}`))
	bot.Wait()
	got := reply.snapshot()
	if len(got) != 1 {
		t.Fatalf("%#v", got)
	}
	for _, want := range []string{"操作：执行命令 im +messages-send", "对象：用户 ou_example", "内容：「你好」", "命令：lark-cli im +messages-send", "确认", "取消"} {
		if !strings.Contains(got[0], want) {
			t.Errorf("confirm text missing %q: %s", want, got[0])
		}
	}
	if len(cli.executed()) != 0 {
		t.Fatal("must not execute before confirm")
	}
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_cf2", "text", `{"text":"确认"}`))
	bot.Wait()
	got = reply.snapshot()
	if len(got) != 2 || !strings.HasPrefix(got[1], "已执行：") || !strings.Contains(got[1], "用户 ou_example") || strings.Contains(got[1], "结果：") || strings.Contains(got[1], `{"ok":true}`) || strings.Contains(got[1], "lark-cli") {
		t.Fatalf("after confirm %#v", got)
	}
	if len(cli.executed()) != 1 {
		t.Fatalf("confirm should execute once: %#v", cli.calls)
	}
}

func TestConfirmDocUpdateDescribesTargetAndFailureIsReported(t *testing.T) {
	cli := &fakeCLI{err: &cliExitError{Code: 1, Msg: "飞书 CLI 失败: permission denied"}, help: map[string]string{
		"docs +update": "Update a Lark document\n\nRisk: write\n",
	}}
	model := &recordingModel{turns: []turnResult{cliCall("u1", `{"args":["docs","+update","--doc","ExampleDoc","--command","append","--content","新的一段"]}`)}}
	reply := &recordingReply{}
	bot := newTestBot(model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_cf3", "text", `{"text":"在文档末尾加一段"}`))
	bot.Wait()
	got := reply.snapshot()
	if len(got) != 1 || !strings.Contains(got[0], "操作：执行命令 docs +update") || !strings.Contains(got[0], "对象：文档 ExampleDoc") || !strings.Contains(got[0], "内容：「新的一段」") || !strings.Contains(got[0], "--command append") {
		t.Fatalf("confirm %#v", got)
	}
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_cf4", "text", `{"text":"确认"}`))
	bot.Wait()
	got = reply.snapshot()
	if len(got) != 2 || !strings.Contains(got[1], "没有执行成功") || !strings.Contains(got[1], "permission denied") || !strings.Contains(got[1], "ExampleDoc") {
		t.Fatalf("failure after confirm %#v", got)
	}
}

func TestStaleFailureNotesAreIgnored(t *testing.T) {
	dir := t.TempDir()
	l, err := newLongMemory(dir)
	if err != nil {
		t.Fatal(err)
	}
	raw := "- 2026-12-20 叫我谢总\n- 2026-12-21 记账文档读不到\n- 2026-12-21 旅游攻略没有权限读取\n- 2026-12-21 英语页面无法访问\n- 2026-12-22 项目信息读取失败\n- 2026-12-22 不要把没有权限的内容发给别人\n"
	if err := os.MkdirAll(filepath.Join(dir, "memory"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.path("ou_a"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	got := l.Read("ou_a")
	for _, bad := range []string{"读不到", "没有权限读取", "无法访问", "读取失败"} {
		if strings.Contains(got, bad) {
			t.Errorf("stale note %q still visible: %q", bad, got)
		}
	}
	for _, keep := range []string{"叫我谢总", "不要把没有权限的内容发给别人"} {
		if !strings.Contains(got, keep) {
			t.Errorf("note %q should stay: %q", keep, got)
		}
	}
	b, _ := os.ReadFile(l.path("ou_a"))
	if string(b) != raw {
		t.Fatal("read must not rewrite the memory file")
	}
	if _, err := l.Update("ou_a", "add", "英语文档读不到"); err == nil {
		t.Fatal("adding a failure conclusion should be rejected")
	}
	if _, err := l.Update("ou_a", "add", "常用群是家庭群"); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(l.path("ou_a"))
	if strings.Contains(string(b), "读不到") || !strings.Contains(string(b), "常用群是家庭群") {
		t.Fatalf("after add stale lines should be dropped: %q", b)
	}
}

func TestStaleMemoryNotInSystemPrompt(t *testing.T) {
	dir := t.TempDir()
	l, _ := newLongMemory(dir)
	_ = os.WriteFile(l.path("ou_owner"), []byte("- 2026-12-21 记账读不到\n"), 0o600)
	model := &recordingModel{turns: []turnResult{{Content: "好"}}}
	bot := NewWithCLI(context.Background(), Config{OwnerOpenID: "ou_owner", LarkCLIPath: "/x", ToolMaxRounds: 6, SystemPrompt: "test", ModelTimeout: 5 * time.Second, DataDir: dir}, discardLog(), model, &recordingReply{}, &fakeCLI{})
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_mem1", "text", `{"text":"看看记账"}`))
	bot.Wait()
	sys := model.requests[0][0].Content
	if strings.Contains(sys, "记账读不到") || !strings.Contains(sys, "还没有长期记忆") {
		t.Fatalf("system prompt %q", sys)
	}
}
