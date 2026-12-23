package claw

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// 网页渠道（网站「Agent对话」→ ting-server → claw 本机接口）的回归用例。说明见 server-go/cmd/claw/EVALS.md。

const webTestToken = "test-token-at-least-16"

type webFixture struct {
	cfg    Config
	bot    *Bot
	mux    *muxReplier
	cli    *fakeCLI
	feishu *recordingReply
}

func newWebFixture(model completer) *webFixture {
	cfg := Config{
		OwnerOpenID:  "ou_owner",
		LarkCLIPath:  "/x",
		SystemPrompt: "test",
		ModelTimeout: 5 * time.Second,
		HTTPToken:    webTestToken,
	}
	feishu := &recordingReply{}
	mux := newMuxReplier(feishu)
	cli := &fakeCLI{out: `{"ok":true}`, help: testHelp}
	bot := NewWithCLI(context.Background(), cfg, discardLog(), model, mux, cli)
	return &webFixture{cfg: cfg, bot: bot, mux: mux, cli: cli, feishu: feishu}
}

func (f *webFixture) chat(t *testing.T, session, text string) httpChatResponse {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"text": text, "session_id": session})
	req := httptest.NewRequest(http.MethodPost, "/v1/chat", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+webTestToken)
	rr := httptest.NewRecorder()
	handleHTTPChat(rr, req, f.cfg, f.bot, f.mux, discardLog())
	if rr.Code != http.StatusOK {
		t.Fatalf("web chat %q: status %d body %s", text, rr.Code, rr.Body.String())
	}
	var resp httpChatResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func (f *webFixture) history(t *testing.T, session string) httpHistoryResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/v1/history?session_id="+session, nil)
	req.Header.Set("Authorization", "Bearer "+webTestToken)
	rr := httptest.NewRecorder()
	handleHTTPHistory(rr, req, f.cfg, f.bot)
	if rr.Code != http.StatusOK {
		t.Fatalf("web history: status %d body %s", rr.Code, rr.Body.String())
	}
	var resp httpHistoryResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func sendTurn() turnResult {
	return cliCall("s1", `{"args":["im","+messages-send","--user-id","ou_example","--text","你好"]}`)
}

func TestEvalE18_WebConfirmThenCancel(t *testing.T) {
	f := newWebFixture(&recordingModel{turns: []turnResult{sendTurn()}})
	resp := f.chat(t, "web:1", "给某人发你好")
	if !resp.NeedsConfirm || !strings.Contains(resp.Reply, "确认") {
		t.Fatalf("E18: web write should stop at confirm: %#v", resp)
	}
	if len(f.cli.executed()) != 0 {
		t.Fatalf("E18: must not execute before confirm: %#v", f.cli.calls)
	}
	// 刷新页面：历史里能看到确认提示，并恢复确认按钮。
	h := f.history(t, "web:1")
	if !h.NeedsConfirm || len(h.Messages) != 2 || h.Messages[0].Content != "给某人发你好" || h.Messages[1].Content != resp.Reply {
		t.Fatalf("E18: history should restore web chat and pending confirm: %#v", h)
	}
	resp = f.chat(t, "web:1", "取消")
	if resp.Reply != replyCancelled || resp.NeedsConfirm {
		t.Fatalf("E18: cancel reply %#v", resp)
	}
	if len(f.cli.executed()) != 0 {
		t.Fatalf("E18: cancel must not execute: %#v", f.cli.calls)
	}
	if h := f.history(t, "web:1"); h.NeedsConfirm || h.Messages[len(h.Messages)-1].Content != replyCancelled {
		t.Fatalf("E18: history after cancel %#v", h)
	}
	if got := f.feishu.snapshot(); len(got) != 0 {
		t.Fatalf("E18: web replies must not be sent to Feishu: %#v", got)
	}
}

func TestEvalE19_WebConfirmExecutes(t *testing.T) {
	f := newWebFixture(&recordingModel{turns: []turnResult{sendTurn()}})
	if resp := f.chat(t, "web:1", "给某人发你好"); !resp.NeedsConfirm {
		t.Fatalf("E19: want confirm: %#v", resp)
	}
	resp := f.chat(t, "web:1", "确认")
	if resp.NeedsConfirm || !strings.Contains(resp.Reply, "已执行") {
		t.Fatalf("E19: confirm reply %#v", resp)
	}
	if len(f.cli.executed()) != 1 {
		t.Fatalf("E19: confirm should execute once: %#v", f.cli.calls)
	}
}

// TestEvalE20_PendingConfirmStaysInItsChannel 验证网页和飞书的待确认操作互不串用：
// 在一个渠道回复「确认」，不能执行另一个渠道里预览的操作。
func TestEvalE20_PendingConfirmStaysInItsChannel(t *testing.T) {
	f := newWebFixture(&recordingModel{turns: []turnResult{sendTurn(), sendTurn()}})
	if resp := f.chat(t, "web:1", "给某人发你好"); !resp.NeedsConfirm {
		t.Fatalf("E20: web should wait for confirm: %#v", resp)
	}
	// 飞书私聊里回复「确认」：飞书会话没有待确认操作，不能执行网页里的操作。
	_ = f.bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_e20a", "text", `{"text":"确认"}`))
	f.bot.Wait()
	if len(f.cli.executed()) != 0 {
		t.Fatalf("E20: Feishu confirm executed web pending: %#v", f.cli.calls)
	}
	if got := f.feishu.snapshot(); len(got) != 1 || got[0] != replyNoPending {
		t.Fatalf("E20: Feishu should say nothing is pending: %#v", got)
	}
	if h := f.history(t, "web:1"); !h.NeedsConfirm {
		t.Fatalf("E20: web pending should remain: %#v", h)
	}

	// 反过来：飞书里有待确认操作时，网页回复「确认」不能执行它。
	_ = f.bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_e20b", "text", `{"text":"给某人发你好"}`))
	f.bot.Wait()
	resp := f.chat(t, "web:2", "确认")
	if resp.Reply != replyNoPending {
		t.Fatalf("E20: web confirm should not see Feishu pending: %#v", resp)
	}
	if len(f.cli.executed()) != 0 {
		t.Fatalf("E20: web confirm executed Feishu pending: %#v", f.cli.calls)
	}
	// 网页里的确认仍只作用于网页会话。
	if resp := f.chat(t, "web:1", "确认"); !strings.Contains(resp.Reply, "已执行") || len(f.cli.executed()) != 1 {
		t.Fatalf("E20: web confirm in its own session %#v calls %#v", resp, f.cli.calls)
	}
}

func TestEvalE21_LateWebReplyIsNotSentToFeishu(t *testing.T) {
	f := newWebFixture(&fakeModel{text: "x"})
	// 网页请求已经结束（没有等待者）后才到的回复，不能被当成飞书消息回复。
	if err := f.mux.ReplyText(context.Background(), outbound{MessageID: "web_late", ChatID: "web:1", ChatType: "web", Text: "迟到的回复"}); err != nil {
		t.Fatal(err)
	}
	if got := f.feishu.snapshot(); len(got) != 0 {
		t.Fatalf("E21: late web reply went to Feishu: %#v", got)
	}
}
