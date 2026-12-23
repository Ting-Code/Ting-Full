package claw

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func runReflectCase(t *testing.T, id string, model completer, cli cliRunner, timeout time.Duration) []string {
	t.Helper()
	reply := &recordingReply{}
	bot := NewWithCLI(context.Background(), Config{OwnerOpenID: "ou_owner", LarkCLIPath: "/x", ToolMaxRounds: 6, SystemPrompt: "test", ModelTimeout: timeout}, discardLog(), model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", id, "text", "{\"text\":\"帮我看看\"}"))
	bot.Wait()
	return reply.snapshot()
}

func TestNormalAnswerIsNotReflected(t *testing.T) {
	model := &recordingModel{turns: []turnResult{{Content: "今天没有安排。"}}}
	got := runReflectCase(t, "om_rf1", model, &fakeCLI{help: testHelp}, 5*time.Second)
	if len(model.requests) != 1 {
		t.Fatalf("normal answer should not trigger reflection, got %d requests", len(model.requests))
	}
	if len(got) != 1 || got[0] != "今天没有安排。" {
		t.Fatalf("reply %#v", got)
	}
}

func TestEmptyAnswerReflectedOnce(t *testing.T) {
	model := &recordingModel{turns: []turnResult{{Content: ""}, {Content: "补充后的回答"}}}
	got := runReflectCase(t, "om_rf2", model, &fakeCLI{help: testHelp}, 5*time.Second)
	if len(model.requests) != 2 {
		t.Fatalf("expected one reflection, got %d requests", len(model.requests))
	}
	last := model.requests[1]
	if last[len(last)-1].Content != reflectCritiquePrompt {
		t.Fatalf("critique prompt missing: %#v", last[len(last)-1])
	}
	if len(got) != 1 || got[0] != "补充后的回答" {
		t.Fatalf("reply %#v", got)
	}
}

func TestReflectionStillEmptyKeepsOriginal(t *testing.T) {
	model := &recordingModel{turns: []turnResult{{Content: ""}, {Content: ""}, {Content: "不该到这里"}}}
	got := runReflectCase(t, "om_rf3", model, &fakeCLI{help: testHelp}, 5*time.Second)
	if len(model.requests) != 2 {
		t.Fatalf("reflection must run at most once, got %d requests", len(model.requests))
	}
	if len(got) != 1 || got[0] != replyModelEmpty {
		t.Fatalf("reply %#v", got)
	}
}

func TestReflectionErrorKeepsOriginal(t *testing.T) {
	model := &errOnReflectModel{}
	got := runReflectCase(t, "om_rf4", model, &fakeCLI{help: testHelp}, 5*time.Second)
	if model.calls != 2 {
		t.Fatalf("calls %d", model.calls)
	}
	if len(got) != 1 || got[0] != replyModelEmpty {
		t.Fatalf("reply %#v", got)
	}
}

type errOnReflectModel struct{ calls int }

func (m *errOnReflectModel) Complete(context.Context, []chatMessage, []toolDef) (turnResult, error) {
	m.calls++
	if m.calls == 1 {
		return turnResult{Content: ""}, nil
	}
	return turnResult{}, errors.New("reflect upstream failed")
}

func TestLeakedNoticeReflectionCanReachConfirm(t *testing.T) {
	cli := &fakeCLI{out: "sent", help: testHelp}
	broken := "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name="
	model := &recordingModel{turns: []turnResult{
		{Content: broken},
		{Content: broken},
		cliCall("send", `{"args":["im","+messages-send","--user-id","ou_example","--text","你好"]}`),
	}}
	got := runReflectCase(t, "om_rf5", model, cli, 5*time.Second)
	if len(model.requests) != 3 {
		t.Fatalf("requests %d", len(model.requests))
	}
	for _, c := range cli.executed() {
		if strings.Contains(strings.Join(c, " "), "+messages-send") {
			t.Fatalf("send from reflection must wait for confirm: %#v", cli.calls)
		}
	}
	if len(got) != 1 || !strings.Contains(got[0], "确认") || got[0] == leakedCallNotice || hasToolMarkup(got[0]) {
		t.Fatalf("reply %#v", got)
	}
}

func TestReflectionReadToolThenAnswer(t *testing.T) {
	cli := &fakeCLI{out: "{\"items\":[\"项目信息\"]}", help: testHelp}
	model := &recordingModel{turns: []turnResult{
		{Content: ""},
		cliCall("r1", `{"args":["drive","+search","--query","项目信息"]}`),
		{Content: "找到了项目信息页面。"},
	}}
	got := runReflectCase(t, "om_rf6", model, cli, 5*time.Second)
	if len(cli.executed()) != 1 {
		t.Fatalf("reflection read tool should run: %#v", cli.calls)
	}
	if len(got) != 1 || got[0] != "找到了项目信息页面。" {
		t.Fatalf("reply %#v", got)
	}
}

func TestReflectionSkippedWhenTimeShort(t *testing.T) {
	model := &recordingModel{turns: []turnResult{{Content: ""}, {Content: "不该反思"}}}
	got := runReflectCase(t, "om_rf7", model, &fakeCLI{help: testHelp}, 1500*time.Millisecond)
	if len(model.requests) != 1 {
		t.Fatalf("reflection should be skipped when little time remains, got %d requests", len(model.requests))
	}
	if len(got) != 1 || got[0] != replyModelEmpty {
		t.Fatalf("reply %#v", got)
	}
}

func TestReflectTrigger(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "empty",
		"  ":                     "empty",
		replyModelEmpty:          "empty",
		leakedCallNotice:         "leaked_tool_call",
		replyToolRoundsExhausted: "rounds_exhausted",
		"正常回答":                   "",
		"需要你确认后才会执行：\nx":         "",
	} {
		if got := reflectTrigger(in); got != want {
			t.Fatalf("trigger %q = %q, want %q", in, got, want)
		}
	}
}
