package claw

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func sseServer(t *testing.T, chunks []string, streamed *bool) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		if on, _ := req["stream"].(bool); !on {
			if streamed != nil {
				*streamed = false
			}
			_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"整段"}}]}`))
			return
		}
		if streamed != nil {
			*streamed = true
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		for _, c := range chunks {
			_, _ = fmt.Fprintf(w, "data: %s\n\n", c)
			fl.Flush()
		}
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		fl.Flush()
	}))
}

func streamTestModel(t *testing.T, url string) *Model {
	m, err := NewModel(Config{ModelBaseURL: url + "/v1", ModelAPIKey: "k", ModelName: "demo", ModelTimeout: 5 * time.Second, ModelMaxTokens: 128})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func collectPieces(s *replyStream) []streamPiece {
	var out []streamPiece
	for {
		select {
		case p := <-s.ch:
			out = append(out, p)
		default:
			return out
		}
	}
}

func joined(ps []streamPiece) string {
	var b strings.Builder
	for _, p := range ps {
		if p.reset {
			b.Reset()
			continue
		}
		b.WriteString(p.text)
	}
	return b.String()
}

func streamCtx(id string) context.Context {
	return withStreamAnswer(context.WithValue(context.Background(), turnScopeKey{}, &turnScope{msg: Message{MessageID: id, ChatType: webChatType}}))
}

func TestModelStreamsFinalAnswerDeltas(t *testing.T) {
	var streamed bool
	srv := sseServer(t, []string{
		`{"choices":[{"delta":{"content":"你好，"}}]}`,
		`{"choices":[{"delta":{"content":"这是"}}]}`,
		`{"choices":[{"delta":{"content":"流式回复。"},"finish_reason":"stop"}]}`,
	}, &streamed)
	defer srv.Close()
	m := streamTestModel(t, srv.URL)

	sink := registerWebStream("web_stream_1")
	defer unregisterWebStream("web_stream_1", sink)
	ctx := streamCtx("web_stream_1")

	turn, err := m.Complete(context.WithValue(context.Background(), turnScopeKey{}, &turnScope{msg: Message{MessageID: "web_stream_1", ChatType: webChatType}}), []chatMessage{{Role: "user", Content: "hi"}}, nil)
	if err != nil || turn.Content != "整段" || streamed {
		t.Fatalf("internal call should not stream: %+v %v streamed=%v", turn, err, streamed)
	}

	turn, err = m.Complete(ctx, []chatMessage{{Role: "user", Content: "hi"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !streamed || turn.Content != "你好，这是流式回复。" || turn.FinishReason != "stop" {
		t.Fatalf("turn %+v streamed=%v", turn, streamed)
	}
	ps := collectPieces(sink)
	if len(ps) < 2 {
		t.Fatalf("expected progressive deltas, got %+v", ps)
	}
	if got := joined(ps); got != "你好，这是流式回复。" {
		t.Fatalf("shown %q", got)
	}
}

func TestModelStreamHidesToolRoundsAndMarkup(t *testing.T) {
	srv := sseServer(t, []string{
		`{"choices":[{"delta":{"content":"我先查一下"}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"run_lark_cli","arguments":"{}"}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":""}}]},"finish_reason":"tool_calls"}]}`,
	}, nil)
	defer srv.Close()
	m := streamTestModel(t, srv.URL)
	sink := registerWebStream("web_stream_2")
	defer unregisterWebStream("web_stream_2", sink)
	ctx := streamCtx("web_stream_2")
	turn, err := m.Complete(ctx, []chatMessage{{Role: "user", Content: "hi"}}, []toolDef{{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(turn.ToolCalls) != 1 || turn.ToolCalls[0].Function.Name != "run_lark_cli" || turn.ToolCalls[0].Function.Arguments != `{}` {
		t.Fatalf("tool calls %+v content %q", turn.ToolCalls, turn.Content)
	}
	if got := joined(collectPieces(sink)); got != "" {
		t.Fatalf("tool round text leaked to page: %q", got)
	}

	srv2 := sseServer(t, []string{
		`{"choices":[{"delta":{"content":"结果如下。<"}}]}`,
		`{"choices":[{"delta":{"content":"｜｜DSML｜｜invoke name=x>"}}]}`,
		`{"choices":[{"delta":{"content":"abc"},"finish_reason":"stop"}]}`,
	}, nil)
	defer srv2.Close()
	m2 := streamTestModel(t, srv2.URL)
	if _, err = m2.Complete(ctx, []chatMessage{{Role: "user", Content: "hi"}}, nil); err != nil {
		t.Fatal(err)
	}
	for _, p := range collectPieces(sink) {
		if strings.Contains(p.text, "DSML") || strings.Contains(p.text, "<") {
			t.Fatalf("markup leaked: %+v", p)
		}
	}
}

func TestHTTPChatStreamsPartialsBeforeDone(t *testing.T) {
	release := make(chan struct{})
	model := &streamingFake{release: release}
	mux := newMuxReplier(&recordingReply{})
	cfg := Config{OwnerOpenID: "ou_owner", LarkCLIPath: "/x", SystemPrompt: "test", ModelTimeout: 5 * time.Second, HTTPToken: "test-token-at-least-16"}
	bot := NewWithCLI(context.Background(), cfg, discardLog(), model, mux, &fakeCLI{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handleHTTPChat(w, r, cfg, bot, mux, discardLog())
	}))
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/chat", strings.NewReader(`{"text":"浏览器对话","session_id":"web:9"}`))
	req.Header.Set("Authorization", "Bearer test-token-at-least-16")
	req.Header.Set("Accept", "text/event-stream")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("content-type %q", ct)
	}
	sc := bufio.NewScanner(resp.Body)
	var events []string
	sawDelta := false
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "event: ") {
			events = append(events, strings.TrimPrefix(line, "event: "))
			if line == "event: delta" && !sawDelta {
				sawDelta = true
				close(release)
			}
		}
		if line == "event: done" {
			break
		}
	}
	if !sawDelta || len(events) == 0 || events[len(events)-1] != "done" {
		t.Fatalf("events %v", events)
	}
}

type streamingFake struct {
	release chan struct{}
}

func (f *streamingFake) Complete(ctx context.Context, _ []chatMessage, _ []toolDef) (turnResult, error) {
	if sink := streamSinkFrom(ctx); sink != nil {
		sink.Delta("第一段")
		select {
		case <-f.release:
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
		sink.Delta("第二段")
	}
	return turnResult{Content: "第一段第二段"}, nil
}
