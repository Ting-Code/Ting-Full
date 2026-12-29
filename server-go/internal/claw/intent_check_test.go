package claw

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func searchCall(id string) toolCall {
	return toolCall{ID: id, Type: "function", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: "{\"args\":[\"drive\",\"+search\",\"--query\",\"记账\"]}"}}
}

// 第一步直接调用工具且没有说明理解：先做一次理解检查，检查前不执行工具。
func TestIntentCheckRunsWhenFirstStepJumpsToTools(t *testing.T) {
	cli := &fakeCLI{out: "{\"items\":[{\"title\":\"十二月记账\"}]}", help: testHelp}
	model := &recordingModel{turns: []turnResult{
		{ToolCalls: []toolCall{searchCall("c1")}},
		{Content: "用户想看记账相关内容，搜索可以找到对应页面。", ToolCalls: []toolCall{searchCall("c1")}},
		{Content: "找到了「十二月记账」页面。"},
	}}
	reply := &recordingReply{}
	intentSend(intentBot(model, reply, cli), "om_ic1", "帮我查一下记账表")
	if len(model.requests) != 3 {
		t.Fatalf("expected first step + intent check + final, got %d", len(model.requests))
	}
	chk := model.requests[1]
	last := chk[len(chk)-1]
	if last.Role != "user" || !strings.HasPrefix(last.Content, intentCheckPrompt) {
		t.Fatalf("second call should be intent check, got %#v", last)
	}
	if !strings.Contains(last.Content, "drive +search") || strings.Contains(last.Content, "{") {
		t.Fatalf("check prompt should name the command without raw JSON: %q", last.Content)
	}
	for _, m := range chk {
		if len(m.ToolCalls) > 0 {
			t.Fatal("unchecked tool calls must not be placed in the check request without results")
		}
	}
	if len(cli.executed()) != 1 {
		t.Fatalf("tool should run once after the check: %#v", cli.calls)
	}
	if got := reply.snapshot(); len(got) != 1 || !strings.Contains(got[0], "十二月记账") {
		t.Fatalf("reply %#v", got)
	}
}

// 第一步正文已经说明了用户想要什么：不再额外检查。
func TestIntentCheckSkippedWhenStepShowsUnderstanding(t *testing.T) {
	cli := &fakeCLI{out: "{\"items\":[{\"title\":\"十二月记账\"}]}", help: testHelp}
	model := &recordingModel{turns: []turnResult{
		{Content: "你想看记账表，我先搜索相关页面。", ToolCalls: []toolCall{searchCall("c1")}},
		{Content: "找到了「十二月记账」页面。"},
	}}
	reply := &recordingReply{}
	intentSend(intentBot(model, reply, cli), "om_ic2", "帮我查一下记账表")
	if len(model.requests) != 2 {
		t.Fatalf("understood step should not add a check, got %d", len(model.requests))
	}
}

// 寒暄即使触发工具调用，也不做理解检查。
func TestIntentCheckSkippedOnGreeting(t *testing.T) {
	cli := &fakeCLI{out: "内容", help: testHelp}
	model := &recordingModel{turns: []turnResult{
		{ToolCalls: []toolCall{searchCall("c1")}},
		{Content: "你好，我在。"},
	}}
	reply := &recordingReply{}
	intentSend(intentBot(model, reply, cli), "om_ic3", "你好")
	for _, req := range model.requests {
		if strings.HasPrefix(req[len(req)-1].Content, intentCheckPrompt) {
			t.Fatal("greeting must skip intent check")
		}
	}
}

// 理解检查后模型只写内部说明：按原调用继续，说明不发给用户。
func TestIntentCheckNoteOnlyRunsOriginalCalls(t *testing.T) {
	cli := &fakeCLI{out: "{\"items\":[{\"title\":\"十二月记账\"}]}", help: testHelp}
	model := &recordingModel{turns: []turnResult{
		{ToolCalls: []toolCall{searchCall("c1")}},
		{Content: "用户想要记账表的内容，搜索符合这个需求。"},
		{Content: "找到了「十二月记账」页面。"},
	}}
	reply := &recordingReply{}
	intentSend(intentBot(model, reply, cli), "om_ic4", "帮我查一下记账表")
	if len(cli.executed()) != 1 {
		t.Fatalf("original call should still run: %#v", cli.calls)
	}
	if got := reply.snapshot(); len(got) != 1 || strings.Contains(got[0], "用户想要") {
		t.Fatalf("internal note leaked or wrong reply: %#v", got)
	}
}

// 理解检查不能绕过写操作确认。
func TestIntentCheckKeepsWriteConfirm(t *testing.T) {
	cli := &fakeCLI{out: "sent", help: testHelp}
	send := toolCall{ID: "w1", Type: "function", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: "{\"args\":[\"im\",\"+messages-send\",\"--chat-id\",\"oc_demo\",\"--text\",\"你好\"]}"}}
	model := &recordingModel{turns: []turnResult{
		{ToolCalls: []toolCall{send}},
		{ToolCalls: []toolCall{send}},
	}}
	reply := &recordingReply{}
	intentSend(intentBot(model, reply, cli), "om_ic5", "给群里发你好")
	for _, c := range cli.executed() {
		if strings.Contains(strings.Join(c, " "), "+messages-send") {
			t.Fatalf("write executed before confirm: %#v", cli.calls)
		}
	}
	if got := reply.snapshot(); len(got) != 1 || !strings.HasPrefix(got[0], "需要你确认后才会执行：") {
		t.Fatalf("expected confirm ask, got %#v", got)
	}
}

func TestShowsIntentDigest(t *testing.T) {
	user := "帮我查一下记账表里十二月的支出"
	for _, s := range []string{"", "好的", "我先搜索一下相关页面"} {
		if showsIntentDigest(s, user) {
			t.Errorf("%q should not count as digested", s)
		}
	}
	if !showsIntentDigest("你想看记账表，我先搜索。", user) {
		t.Error("intent statement should count")
	}
	// 没有套话，但复述了请求要点，也应算已理解。
	if !showsIntentDigest("先找十二月记账表，再看支出明细。", user) {
		t.Error("restatement with request grams should count")
	}
	if showsIntentDigest("先看看天气和新闻摘要。", user) {
		t.Error("unrelated restatement should not count")
	}
}

// 网页历史不展示「本轮实际做了」内部备注，但存储里仍保留给模型。
func TestHTTPHistoryHidesTurnActionNote(t *testing.T) {
	cfg := Config{OwnerOpenID: "ou_owner", HTTPToken: "test-token-at-least-16"}
	bot := &Bot{memory: newMemoryStore()}
	now := time.Now()
	stored := "找到了「十二月记账」页面。\n（本轮实际做了：drive +search → 已执行（十二月记账））"
	bot.memory.append(memoryKey("ou_owner", "web:21"), now,
		chatMessage{Role: "user", Content: "帮我查一下记账表"},
		chatMessage{Role: "assistant", Content: stored},
		chatMessage{Role: "assistant", Content: "截断的回复\n（本轮实际做了：docs +fetch → 已执"},
	)
	req := httptest.NewRequest(http.MethodGet, "/v1/history?session_id=web:21", nil)
	req.Header.Set("Authorization", "Bearer test-token-at-least-16")
	rr := httptest.NewRecorder()
	handleHTTPHistory(rr, req, cfg, bot)
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d", rr.Code)
	}
	if strings.Contains(rr.Body.String(), "本轮实际做了") {
		t.Fatalf("history exposed internal note: %s", rr.Body.String())
	}
	var got httpHistoryResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Messages) != 3 || got.Messages[1].Content != "找到了「十二月记账」页面。" || got.Messages[2].Content != "截断的回复" {
		t.Fatalf("history %#v", got.Messages)
	}
	msgs, _ := bot.memory.snapshot(memoryKey("ou_owner", "web:21"), now)
	if !strings.Contains(msgs[1].Content, "本轮实际做了") {
		t.Fatal("stored note for the model must be kept")
	}
}

// 下一轮模型仍能看到上一轮的内部备注。
func TestModelStillSeesTurnActionNote(t *testing.T) {
	cli := &fakeCLI{out: "{\"items\":[{\"title\":\"十二月记账\"}]}", help: testHelp}
	reply := &recordingReply{}
	model := &recordingModel{turns: []turnResult{
		{Content: "你想看记账表。", ToolCalls: []toolCall{searchCall("c1")}},
		{Content: "找到了「十二月记账」页面。"},
		{Content: "上一轮搜索过了。"},
	}}
	bot := intentBot(model, reply, cli)
	intentSend(bot, "om_note1", "帮我查一下记账表")
	intentSend(bot, "om_note2", "刚才查到了什么")
	last := model.requests[len(model.requests)-1]
	seen := false
	for _, m := range last {
		if m.Role == "assistant" && strings.Contains(m.Content, "本轮实际做了") {
			seen = true
		}
	}
	if !seen {
		t.Fatalf("model should still see the stored note: %#v", last)
	}
}
