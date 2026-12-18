package claw

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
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
	text, err := m.Complete(context.Background(), "hello")
	if err != nil {
		t.Fatal(err)
	}
	if text != "你好" {
		t.Fatalf("text %q", text)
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
	_, err = m.Complete(context.Background(), "hello")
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
	text, err := m.Complete(context.Background(), "q")
	if err != nil || text != "甲" {
		t.Fatalf("%q %v", text, err)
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
