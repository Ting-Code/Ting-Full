package claw

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"strings"
	"testing"
	"time"
)

func TestCompleteSendsChatWithoutTools(t *testing.T) {
	var gotBody []byte
	var gotAuth, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"你好"}}]}`)
	}))
	defer srv.Close()

	m, err := NewModel(Config{
		ModelBaseURL:   srv.URL + "/v1",
		ModelAPIKey:    "test-model-key",
		ModelName:      "demo",
		ModelTimeout:   5 * time.Second,
		ModelMaxTokens: 128,
		SystemPrompt:   "只回答",
	})
	if err != nil {
		t.Fatal(err)
	}
	turn, err := m.Complete(context.Background(), []chatMessage{{Role: "system", Content: "只回答"}, {Role: "user", Content: "hello"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if turn.Content != "你好" {
		t.Fatalf("text %q", turn.Content)
	}
	if gotAuth != "Bearer test-model-key" {
		t.Fatalf("auth %q", gotAuth)
	}
	if gotPath != "/v1/chat/completions" {
		t.Fatalf("path %q", gotPath)
	}
	var raw map[string]any
	if err := json.Unmarshal(gotBody, &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["tools"]; ok {
		t.Fatalf("tools field present: %s", gotBody)
	}
	if _, ok := raw["functions"]; ok {
		t.Fatalf("functions field present: %s", gotBody)
	}
	if raw["model"] != "demo" {
		t.Fatalf("model %#v", raw["model"])
	}
}

func TestCompleteHidesUpstreamBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"leaked-model-key"}}`, http.StatusBadGateway)
	}))
	defer srv.Close()

	m, err := NewModel(Config{
		ModelBaseURL: srv.URL + "/v1",
		ModelAPIKey:  "leaked-model-key",
		ModelName:    "demo",
		ModelTimeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.Complete(context.Background(), []chatMessage{{Role: "user", Content: "hello"}}, nil)
	if err == nil || strings.Contains(err.Error(), "leaked-model-key") {
		t.Fatalf("err %v", err)
	}
}

func TestCompleteReadsTextParts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":[{"type":"text","text":"甲"},{"type":"tool_use","text":"不要执行"}]}}]}`)
	}))
	defer srv.Close()
	m, err := NewModel(Config{
		ModelBaseURL: srv.URL + "/v1",
		ModelAPIKey:  "k",
		ModelName:    "demo",
		ModelTimeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	turn, err := m.Complete(context.Background(), []chatMessage{{Role: "user", Content: "q"}}, nil)
	if err != nil || turn.Content != "甲" {
		t.Fatalf("%q %v", turn.Content, err)
	}
}

func TestChatURLRejectsSecretsInURL(t *testing.T) {
	if _, err := chatCompletionsURL("https://user:pass@api.example.com/v1"); err == nil {
		t.Fatal("userinfo should be rejected")
	}
	got, err := chatCompletionsURL("https://api.example.com/v1/chat/completions")
	if err != nil || got != "https://api.example.com/v1/chat/completions" {
		t.Fatalf("%s %v", got, err)
	}
}

func TestCompleteSendsToolsWhenRequested(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"call_1","type":"function","function":{"name":"run_lark_cli","arguments":"{\"args\":[\"im\",\"+chat-list\"]}"}}]}}]}`)
	}))
	defer srv.Close()

	m, err := NewModel(Config{
		ModelBaseURL:   srv.URL + "/v1",
		ModelAPIKey:    "k",
		ModelName:      "demo",
		ModelTimeout:   5 * time.Second,
		ModelMaxTokens: 128,
		SystemPrompt:   "sys",
	})
	if err != nil {
		t.Fatal(err)
	}
	turn, err := m.Complete(context.Background(), []chatMessage{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "列出我的群"},
	}, toolDefinitions())
	if err != nil {
		t.Fatal(err)
	}
	if len(turn.ToolCalls) != 1 || turn.ToolCalls[0].Function.Name != toolNameRunLarkCLI {
		t.Fatalf("%#v", turn)
	}
	var raw map[string]any
	if err := json.Unmarshal(gotBody, &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["tools"]; !ok {
		t.Fatalf("tools missing: %s", gotBody)
	}
	if raw["tool_choice"] != "auto" {
		t.Fatalf("tool_choice %#v", raw["tool_choice"])
	}
}

func TestCompleteRetriesTransientStatus(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&hits, 1)
		if n == 1 {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":"bad gateway"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"重试成功"}}]}`))
	}))
	defer srv.Close()
	m, err := NewModel(Config{
		ModelBaseURL:   srv.URL + "/v1",
		ModelAPIKey:    "k",
		ModelName:      "demo",
		ModelTimeout:   5 * time.Second,
		ModelMaxTokens: 64,
	})
	if err != nil {
		t.Fatal(err)
	}
	turn, err := m.Complete(context.Background(), []chatMessage{{Role: "user", Content: "hi"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if turn.Content != "重试成功" {
		t.Fatalf("got %#v", turn)
	}
	if atomic.LoadInt32(&hits) != 2 {
		t.Fatalf("want 2 attempts, got %d", hits)
	}
}

func TestCompleteDoesNotRetryClientError(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad request"}`))
	}))
	defer srv.Close()
	m, err := NewModel(Config{
		ModelBaseURL:   srv.URL + "/v1",
		ModelAPIKey:    "k",
		ModelName:      "demo",
		ModelTimeout:   5 * time.Second,
		ModelMaxTokens: 64,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.Complete(context.Background(), []chatMessage{{Role: "user", Content: "hi"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("want 400 error, got %v", err)
	}
	if atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("must not retry 400, hits=%d", hits)
	}
}
