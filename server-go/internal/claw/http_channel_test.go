package claw

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHTTPChatRequiresToken(t *testing.T) {
	model := &fakeModel{text: "网页你好"}
	mux := newMuxReplier(&recordingReply{})
	bot := NewWithCLI(context.Background(), Config{
		OwnerOpenID:  "ou_owner",
		LarkCLIPath:  "/x",
		SystemPrompt: "test",
		ModelTimeout: 5 * time.Second,
		HTTPToken:    "test-token-at-least-16",
	}, discardLog(), model, mux, &fakeCLI{})

	req := httptest.NewRequest(http.MethodPost, "/v1/chat", strings.NewReader(`{"text":"hi","session_id":"web:1"}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	handleHTTPChat(rr, req, Config{OwnerOpenID: "ou_owner", HTTPToken: "test-token-at-least-16", ModelTimeout: 5 * time.Second}, bot, mux, discardLog())
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("want 401 got %d body %s", rr.Code, rr.Body.String())
	}
}

func TestHTTPChatSyncReplyAndConfirmFlag(t *testing.T) {
	model := &fakeModel{text: "网页侧已接通"}
	mux := newMuxReplier(&recordingReply{})
	cfg := Config{
		OwnerOpenID:  "ou_owner",
		LarkCLIPath:  "/x",
		SystemPrompt: "test",
		ModelTimeout: 5 * time.Second,
		HTTPToken:    "test-token-at-least-16",
	}
	bot := NewWithCLI(context.Background(), cfg, discardLog(), model, mux, &fakeCLI{})

	body, _ := json.Marshal(map[string]string{"text": "浏览器对话", "session_id": "web:9"})
	req := httptest.NewRequest(http.MethodPost, "/v1/chat", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-token-at-least-16")
	rr := httptest.NewRecorder()
	handleHTTPChat(rr, req, cfg, bot, mux, discardLog())
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
	}
	raw, _ := io.ReadAll(rr.Body)
	var resp httpChatResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Reply != "网页侧已接通" {
		t.Fatalf("reply %#v", resp)
	}
	if resp.NeedsConfirm {
		t.Fatalf("should not need confirm: %#v", resp)
	}
	if model.callCount() != 1 {
		t.Fatalf("model calls %d", model.callCount())
	}
}

func TestHTTPAddrLocal(t *testing.T) {
	if !httpAddrLocal("127.0.0.1:18181") || !httpAddrLocal("localhost:9") {
		t.Fatal("local should pass")
	}
	if httpAddrLocal(":18181") || httpAddrLocal("0.0.0.0:18181") || httpAddrLocal("8.8.8.8:80") {
		t.Fatal("non-local should fail")
	}
}
