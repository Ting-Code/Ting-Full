package claw

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// 取自服务器上 10:15 实际发给用户的那条回复。
const leakedDrive = "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"run_lark_cli\">\n<｜｜DSML｜｜ parameter name=\"args\" string=\"false\">[\"drive\", \"files\", \"list\", \"--help\"]</｜｜DSML｜｜ parameter>\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"

const leakedWiki = "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"run_lark_cli\">\n<｜｜DSML｜｜ parameter name=\"args\" string=\"false\">[\"wiki\", \"+node-list\", \"--space-id\", \"1234567890000000000\"]</｜｜DSML｜｜ parameter>\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"

func TestParseLeakedDSMLCalls(t *testing.T) {
	for _, s := range []string{leakedDrive, leakedWiki} {
		calls, rest, ok := parseLeakedToolCalls(s)
		if !ok || len(calls) != 1 {
			t.Fatalf("parse %q: ok=%v calls=%#v", s, ok, calls)
		}
		if calls[0].Function.Name != toolNameRunLarkCLI {
			t.Fatalf("name %q", calls[0].Function.Name)
		}
		args, err := parseToolArgs(calls[0].Function.Name, calls[0].Function.Arguments)
		if err != nil {
			t.Fatalf("args %q: %v", calls[0].Function.Arguments, err)
		}
		if args[len(args)-2] != "--as" || args[len(args)-1] != "bot" {
			t.Fatalf("args %#v", args)
		}
		if rest != "" {
			t.Fatalf("rest %q", rest)
		}
	}
	calls, _, _ := parseLeakedToolCalls(leakedDrive)
	if !strings.Contains(calls[0].Function.Arguments, "\"files\"") {
		t.Fatalf("arguments %s", calls[0].Function.Arguments)
	}
}

func TestParseLeakedVariants(t *testing.T) {
	single := "<｜DSML｜invoke name=\"update_long_term_memory\">\n<｜DSML｜parameter name=\"action\" string=\"true\">add</｜DSML｜parameter>\n<｜DSML｜parameter name=\"text\" string=\"true\">叫我谢总</｜DSML｜parameter>\n</｜DSML｜invoke>"
	calls, _, ok := parseLeakedToolCalls("好的\n" + single)
	if !ok || len(calls) != 1 || calls[0].Function.Name != toolNameMemory {
		t.Fatalf("single bar: %#v", calls)
	}
	if !strings.Contains(calls[0].Function.Arguments, "\"action\":\"add\"") || !strings.Contains(calls[0].Function.Arguments, "谢总") {
		t.Fatalf("memory args %s", calls[0].Function.Arguments)
	}

	ascii := "<|DSML| calls><|DSML| invoke name=\"run_lark_cli\"><|DSML| parameter name=\"args\" string=\"false\">[\"docs\", \"+fetch\", \"--doc\", \"ExampleDocToken000000000001\"]</|DSML| parameter></|DSML| invoke></|DSML| calls>"
	calls, _, ok = parseLeakedToolCalls(ascii)
	if !ok || len(calls) != 1 || !strings.Contains(calls[0].Function.Arguments, "ExampleDoc") {
		t.Fatalf("ascii: %#v", calls)
	}

	xml := "<tool_call>\n{\"name\": \"run_lark_cli\", \"arguments\": {\"args\": [\"wiki\", \"+node-get\"]}}\n</tool_call>"
	calls, rest, ok := parseLeakedToolCalls(xml)
	if !ok || len(calls) != 1 || !strings.Contains(calls[0].Function.Arguments, "+node-get") || rest != "" {
		t.Fatalf("xml: %#v %q", calls, rest)
	}

	if hasToolMarkup("普通回答，没有标记") {
		t.Fatal("false positive")
	}
}

func TestStripUnparsableMarkup(t *testing.T) {
	s := "我来查一下\n<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\n（截断"
	if got := stripToolMarkup(s); got != "我来查一下" {
		t.Fatalf("strip %q", got)
	}
	if got := stripToolMarkup(leakedWiki); got != "" {
		t.Fatalf("strip full %q", got)
	}
}

// recordingModel 记录每次请求的消息，并按顺序返回预设结果。
type recordingModel struct {
	mu       sync.Mutex
	turns    []turnResult
	requests [][]chatMessage
	flags    []bool
}

func (m *recordingModel) Complete(_ context.Context, messages []chatMessage, tools []toolDef) (turnResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests = append(m.requests, append([]chatMessage(nil), messages...))
	m.flags = append(m.flags, len(tools) > 0)
	if len(m.turns) == 0 {
		return turnResult{Content: "（测试无更多回合）"}, nil
	}
	tr := m.turns[0]
	m.turns = m.turns[1:]
	return tr, nil
}

func newTestBot(model completer, reply replier, cli cliRunner) *Bot {
	return NewWithCLI(context.Background(), Config{OwnerOpenID: "ou_owner", LarkCLIPath: "/x", ToolMaxRounds: 6, SystemPrompt: "test", ModelTimeout: 5 * time.Second}, discardLog(), model, reply, cli)
}

func TestLeakedDSMLCallIsExecutedNotSent(t *testing.T) {
	cli := &fakeCLI{out: "{\"data\":{\"node\":{\"title\":\"项目信息\"}}}", help: testHelp}
	model := &recordingModel{turns: []turnResult{
		{Content: leakedWiki},
		{Content: "项目信息页面可以读取"},
	}}
	reply := &recordingReply{}
	bot := newTestBot(model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_dsml1", "text", "{\"text\":\"在知识库\"}"))
	bot.Wait()
	if len(cli.executed()) != 1 || !strings.Contains(strings.Join(cli.executed()[0], " "), "+node-list") {
		t.Fatalf("leaked call should be executed: %#v", cli.calls)
	}
	got := reply.snapshot()
	if len(got) != 1 || got[0] != "项目信息页面可以读取" {
		t.Fatalf("reply %#v", got)
	}
}

func TestLeakedDSMLWriteStillNeedsConfirm(t *testing.T) {
	cli := &fakeCLI{out: "sent", help: testHelp}
	leaked := "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"run_lark_cli\">\n<｜｜DSML｜｜ parameter name=\"args\" string=\"false\">[\"im\", \"+messages-send\", \"--chat-id\", \"oc_demo\", \"--text\", \"你好\"]</｜｜DSML｜｜ parameter>\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"
	model := &recordingModel{turns: []turnResult{{Content: leaked}}}
	reply := &recordingReply{}
	bot := newTestBot(model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_dsml2", "text", "{\"text\":\"给群里发你好\"}"))
	bot.Wait()
	if len(cli.executed()) != 0 {
		t.Fatalf("write from leaked markup must wait for confirm: %#v", cli.calls)
	}
	got := reply.snapshot()
	if len(got) != 1 || !strings.Contains(got[0], "确认") || hasToolMarkup(got[0]) {
		t.Fatalf("reply %#v", got)
	}
}

func TestUnparsableMarkupRetriesOnce(t *testing.T) {
	cli := &fakeCLI{out: "ok", help: testHelp}
	model := &recordingModel{turns: []turnResult{
		{Content: "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name="},
		{Content: "我再说明一下：目前需要你提供文档链接。"},
	}}
	reply := &recordingReply{}
	bot := newTestBot(model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_dsml3", "text", "{\"text\":\"看看\"}"))
	bot.Wait()
	if len(model.requests) != 2 {
		t.Fatalf("expected one retry, got %d requests", len(model.requests))
	}
	last := model.requests[1]
	if last[len(last)-1].Content != retryToolMarkupNote {
		t.Fatalf("retry note missing: %#v", last[len(last)-1])
	}
	got := reply.snapshot()
	if len(got) != 1 || got[0] != "我再说明一下：目前需要你提供文档链接。" {
		t.Fatalf("reply %#v", got)
	}
}

func TestMarkupNeverReachesUser(t *testing.T) {
	cli := &fakeCLI{out: "ok", help: testHelp}
	broken := "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name="
	// 第三次是失败后的一轮反思；反思仍失败时保留原来的提示。
	model := &recordingModel{turns: []turnResult{{Content: broken}, {Content: broken}, {Content: broken}}}
	reply := &recordingReply{}
	bot := newTestBot(model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_dsml4", "text", "{\"text\":\"看看\"}"))
	bot.Wait()
	if len(model.requests) != 3 {
		t.Fatalf("retry once plus one reflection, got %d requests", len(model.requests))
	}
	got := reply.snapshot()
	if len(got) != 1 || hasToolMarkup(got[0]) || strings.Contains(got[0], "DSML") || got[0] != leakedCallNotice {
		t.Fatalf("reply %#v", got)
	}

	// 兜底：即使别处传来带标记的文字，send 也会去掉。
	reply2 := &recordingReply{}
	bot2 := newTestBot(model, reply2, cli)
	bot2.send(Message{MessageID: "om_x"}, "结果如下\n"+leakedDrive)
	if got := reply2.snapshot(); len(got) != 1 || got[0] != "结果如下" {
		t.Fatalf("send guard %#v", got)
	}
}

func TestDocLookupGuideGenericAndNoIDs(t *testing.T) {
	for i, prompt := range []string{"test", defaultSystemPrompt} {
		model := &recordingModel{turns: []turnResult{{Content: "好"}}}
		bot := NewWithCLI(context.Background(), Config{OwnerOpenID: "ou_owner", LarkCLIPath: "/x", ToolMaxRounds: 6, SystemPrompt: prompt, ModelTimeout: 5 * time.Second}, discardLog(), model, &recordingReply{}, &fakeCLI{})
		_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_lookup"+string(rune('a'+i)), "text", "{\"text\":\"查一下记账\"}"))
		bot.Wait()
		if len(model.requests) == 0 || model.requests[0][0].Role != "system" {
			t.Fatalf("no system message")
		}
		sys := model.requests[0][0].Content
		for _, want := range []string{"drive +search", "不要自己编造"} {
			if !strings.Contains(sys, want) {
				t.Fatalf("system prompt missing %q", want)
			}
		}
		if strings.Contains(sys, "feishu.cn/wiki") || strings.Contains(sys, "space_id") {
			t.Fatalf("system prompt contains a hardcoded wiki link or space id")
		}
		// 提示里不应出现长数字 ID 或长 token。
		if m := regexp.MustCompile(`[0-9]{15,}|[A-Za-z0-9]{24,}`).FindString(sys); m != "" {
			t.Fatalf("system prompt contains id-like string %q", m)
		}
	}
}

// 取自 2026-12-21 11:15 回放「你给冉丽发你好」时模型的真实输出：
// 6 轮工具调用用完后，旧代码关掉 tools 再要一次总结，模型就把下一步调用以 DSML 写进了正文。
// 群 ID 已换成示例值。
const leakedAfterRounds = "\n\n<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"run_lark_cli\">\n<｜｜DSML｜｜ parameter name=\"args\" string=\"false\">[\"im\", \"+chat-members-list\", \"--chat-id\", \"oc_example0000000000000000000000\", \"--page-all\"]</｜｜DSML｜｜ parameter>\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"

func cliCall(id, args string) turnResult {
	return turnResult{ToolCalls: []toolCall{{ID: id, Type: "function", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: args}}}}
}

func TestLeakedCallAfterRoundLimitIsExecuted(t *testing.T) {
	cli := &fakeCLI{out: "{\"items\":[]}", help: testHelp}
	turns := []turnResult{}
	for i := 0; i < 6; i++ {
		turns = append(turns, cliCall("c"+string(rune('0'+i)), `{"args":["im","+chat-list"]}`))
	}
	turns = append(turns,
		turnResult{Content: leakedAfterRounds},
		cliCall("send", `{"args":["im","+messages-send","--user-id","ou_example","--text","你好"]}`),
	)
	model := &recordingModel{turns: turns}
	reply := &recordingReply{}
	bot := newTestBot(model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_rounds1", "text", "{\"text\":\"你给冉丽发你好\"}"))
	bot.Wait()
	ran := false
	for _, c := range cli.executed() {
		if strings.Contains(strings.Join(c, " "), "+chat-members-list") {
			ran = true
		}
		if strings.Contains(strings.Join(c, " "), "+messages-send") {
			t.Fatalf("send must wait for confirm: %#v", cli.calls)
		}
	}
	if !ran {
		t.Fatalf("leaked call after round limit should be executed: %#v", cli.calls)
	}
	for i, f := range model.flags {
		if !f {
			t.Fatalf("request %d was made without tools", i)
		}
	}
	got := reply.snapshot()
	if len(got) != 1 || !strings.Contains(got[0], "确认") || got[0] == leakedCallNotice || hasToolMarkup(got[0]) {
		t.Fatalf("reply %#v", got)
	}
}

func TestLeakedSendAfterRoundLimitStillNeedsConfirm(t *testing.T) {
	cli := &fakeCLI{out: "sent", help: testHelp}
	turns := []turnResult{}
	for i := 0; i < 6; i++ {
		turns = append(turns, cliCall("c"+string(rune('0'+i)), `{"args":["im","+chat-list"]}`))
	}
	leakedSend := "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"run_lark_cli\">\n<｜｜DSML｜｜ parameter name=\"args\" string=\"false\">[\"im\", \"+messages-send\", \"--user-id\", \"ou_example\", \"--text\", \"你好\"]</｜｜DSML｜｜ parameter>\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"
	turns = append(turns, turnResult{Content: leakedSend})
	model := &recordingModel{turns: turns}
	reply := &recordingReply{}
	bot := newTestBot(model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_rounds2", "text", "{\"text\":\"你给冉丽发你好\"}"))
	bot.Wait()
	for _, c := range cli.executed() {
		if strings.Contains(strings.Join(c, " "), "+messages-send") {
			t.Fatalf("send must wait for confirm: %#v", cli.calls)
		}
	}
	got := reply.snapshot()
	if len(got) != 1 || !strings.Contains(got[0], "确认") || hasToolMarkup(got[0]) {
		t.Fatalf("reply %#v", got)
	}
}
