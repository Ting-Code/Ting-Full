package claw

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHTTPHistoryReturnsWebSessionAndPending(t *testing.T) {
	cfg := Config{OwnerOpenID: "ou_owner", HTTPToken: "test-token-at-least-16"}
	bot := &Bot{memory: newMemoryStore()}
	now := time.Now()
	bot.memory.append(memoryKey("ou_owner", "web:9"), now,
		chatMessage{Role: "user", Content: "发个消息"},
		chatMessage{Role: "assistant", Content: "需要你确认后才会执行"},
	)
	bot.memory.setPending(memoryKey("ou_owner", "web:9"), now, &pendingAction{Args: []string{"im"}, CreatedAt: now})
	bot.memory.append(memoryKey("ou_owner", "web:10"), now, chatMessage{Role: "user", Content: "别人的网页会话"})
	bot.memory.append(memoryKey("ou_owner", "oc_feishu"), now, chatMessage{Role: "user", Content: "飞书会话"})

	get := func(query, auth string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/v1/history"+query, nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		rr := httptest.NewRecorder()
		handleHTTPHistory(rr, req, cfg, bot)
		return rr
	}

	if rr := get("?session_id=web:9", ""); rr.Code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", rr.Code)
	}
	for _, q := range []string{"", "?session_id=oc_feishu", "?session_id=web", "?session_id=web:9x", "?session_id=web:"} {
		if rr := get(q, "Bearer test-token-at-least-16"); rr.Code != http.StatusBadRequest {
			t.Fatalf("query %q: want 400 got %d", q, rr.Code)
		}
	}

	rr := get("?session_id=web:9", "Bearer test-token-at-least-16")
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
	}
	var got httpHistoryResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Messages) != 2 || got.Messages[0].Content != "发个消息" || got.Messages[1].Role != "assistant" || !got.NeedsConfirm {
		t.Fatalf("history %#v", got)
	}

	rr = get("?session_id=web:11", "Bearer test-token-at-least-16")
	var empty httpHistoryResponse
	_ = json.Unmarshal(rr.Body.Bytes(), &empty)
	if rr.Code != http.StatusOK || len(empty.Messages) != 0 || empty.NeedsConfirm {
		t.Fatalf("empty history %d %#v", rr.Code, empty)
	}
}

func TestHTTPHistoryPendingExpires(t *testing.T) {
	cfg := Config{OwnerOpenID: "ou_owner", HTTPToken: "test-token-at-least-16"}
	bot := &Bot{memory: newMemoryStore()}
	old := time.Now().Add(-pendingTTL - time.Minute)
	bot.memory.append(memoryKey("ou_owner", "web:3"), old, chatMessage{Role: "user", Content: "旧消息"})
	bot.memory.setPending(memoryKey("ou_owner", "web:3"), old, &pendingAction{Args: []string{"im"}, CreatedAt: old})
	req := httptest.NewRequest(http.MethodGet, "/v1/history?session_id=web:3", nil)
	req.Header.Set("Authorization", "Bearer test-token-at-least-16")
	rr := httptest.NewRecorder()
	handleHTTPHistory(rr, req, cfg, bot)
	var got httpHistoryResponse
	_ = json.Unmarshal(rr.Body.Bytes(), &got)
	if got.NeedsConfirm {
		t.Fatalf("expired pending should not be reported: %#v", got)
	}
}
