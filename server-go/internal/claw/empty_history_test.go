package claw

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestEmptyAssistantHistoryDoesNotReachModelEmpty(t *testing.T) {
	model := &recordingModel{turns: []turnResult{{Content: "表里已经有鸡肉肠。"}}}
	reply := &recordingReply{}
	bot := New(context.Background(), Config{OwnerOpenID: "ou_owner", ModelTimeout: 5 * time.Second}, discardLog(), model, reply)
	key := memoryKey("ou_owner", "")
	bot.memory.append(key, time.Now(),
		chatMessage{Role: "user", Content: "再试试"},
		chatMessage{Role: "assistant", Content: ""},
	)
	if err := bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_empty_hist", "text", `{"text":"刚才那条呢"}`)); err != nil {
		t.Fatal(err)
	}
	bot.Wait()
	if len(model.requests) != 1 {
		t.Fatalf("requests %d", len(model.requests))
	}
	for _, m := range model.requests[0] {
		if m.Role == "assistant" && strings.TrimSpace(m.Content) == "" && len(m.ToolCalls) == 0 {
			t.Fatalf("empty assistant message was sent to the model: %#v", model.requests[0])
		}
	}
	got := reply.snapshot()
	if len(got) != 1 || got[0] != "表里已经有鸡肉肠。" {
		t.Fatalf("reply %#v", got)
	}
}

func TestEmptyFinalReplyIsStoredAsNotice(t *testing.T) {
	model := &recordingModel{turns: []turnResult{{Content: ""}, {Content: ""}}}
	reply := &recordingReply{}
	bot := New(context.Background(), Config{OwnerOpenID: "ou_owner", ModelTimeout: 5 * time.Second}, discardLog(), model, reply)
	if err := bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_empty_store", "text", `{"text":"再试试"}`)); err != nil {
		t.Fatal(err)
	}
	bot.Wait()
	got := reply.snapshot()
	if len(got) != 1 || got[0] != replyModelEmpty {
		t.Fatalf("reply %#v", got)
	}
	hist, _ := bot.memory.snapshot(memoryKey("ou_owner", ""), time.Now())
	if len(hist) == 0 {
		t.Fatal("history empty")
	}
	last := hist[len(hist)-1]
	if last.Role != "assistant" || strings.TrimSpace(last.Content) == "" {
		t.Fatalf("empty assistant stored: %#v", hist)
	}
}
