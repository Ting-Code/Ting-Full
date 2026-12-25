package claw

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestDistillAndCapDigest(t *testing.T) {
	got := distillMessages([]chatMessage{
		{Role: "tool", Content: "should skip"},
		{Role: "user", Content: "帮我查天气"},
		{Role: "assistant", Content: "今天晴。"},
		{Role: "user", Content: "password=supersecret token=abc"},
	})
	if !strings.Contains(got, "用户：帮我查天气") || !strings.Contains(got, "助理：今天晴。") {
		t.Fatalf("digest missing turns: %q", got)
	}
	if strings.Contains(got, "supersecret") || strings.Contains(got, "token=abc") {
		t.Fatalf("secret leaked into digest: %q", got)
	}
	if !strings.Contains(got, "已省略") {
		t.Fatalf("expected secret redaction: %q", got)
	}

	var long strings.Builder
	for i := 0; i < 80; i++ {
		long.WriteString("用户：这是一段很长的历史内容用来测试摘要上限是否生效。\n")
	}
	capped := mergeDigest("", long.String())
	if utf8.RuneCountInString(capped) > maxDigestRunes {
		t.Fatalf("digest too long: %d", utf8.RuneCountInString(capped))
	}
}

func TestAppendFoldsOlderMessagesIntoDigest(t *testing.T) {
	dir := t.TempDir()
	store, err := newPersistentMemoryStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	key := memoryKey("ou_owner", "web:1")
	now := time.Now()
	var batch []chatMessage
	for i := 0; i < maxHistoryMessages+4; i++ {
		batch = append(batch,
			chatMessage{Role: "user", Content: "问题" + strconv.Itoa(i)},
			chatMessage{Role: "assistant", Content: "回答" + strconv.Itoa(i)},
		)
	}
	for i := 0; i < len(batch); i += 2 {
		store.append(key, now.Add(time.Duration(i)*time.Second), batch[i], batch[i+1])
	}
	msgs, _ := store.snapshot(key, now.Add(time.Hour))
	if len(msgs) > maxHistoryMessages {
		t.Fatalf("messages not trimmed: %d", len(msgs))
	}
	dig := store.sessionDigest(key)
	if strings.TrimSpace(dig) == "" {
		t.Fatal("expected digest after folding")
	}
	if !strings.Contains(dig, "用户：") || !strings.Contains(dig, "助理：") {
		t.Fatalf("digest shape: %q", dig)
	}

	store2, err := newPersistentMemoryStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	dig2 := store2.sessionDigest(key)
	if dig2 != dig {
		t.Fatalf("digest not persisted: %q vs %q", dig2, dig)
	}
	msgs2, _ := store2.snapshot(key, now.Add(2*time.Hour))
	if len(msgs2) != len(msgs) {
		t.Fatalf("history len after reload %d want %d", len(msgs2), len(msgs))
	}
}

func TestRunTurnIncludesSessionDigest(t *testing.T) {
	model := &recordingModel{turns: []turnResult{{Content: "记得的"}}}
	reply := &recordingReply{}
	bot := New(context.Background(), Config{OwnerOpenID: "ou_owner", ModelTimeout: 5 * time.Second, SystemPrompt: "test"}, discardLog(), model, reply)
	key := memoryKey("ou_owner", "")
	now := time.Now()
	var batch []chatMessage
	for i := 0; i < maxHistoryMessages+2; i++ {
		batch = append(batch,
			chatMessage{Role: "user", Content: "旧话题" + strconv.Itoa(i)},
			chatMessage{Role: "assistant", Content: "旧回答" + strconv.Itoa(i)},
		)
	}
	for i := 0; i < len(batch); i += 2 {
		bot.memory.append(key, now.Add(time.Duration(i)*time.Second), batch[i], batch[i+1])
	}
	if bot.memory.sessionDigest(key) == "" {
		t.Fatal("setup digest empty")
	}
	payload := "{\"text\":\"还记得吗\"}"
	if err := bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_digest", "text", payload)); err != nil {
		t.Fatal(err)
	}
	bot.Wait()
	if len(model.requests) == 0 {
		t.Fatal("no model request")
	}
	sys := model.requests[0][0]
	if sys.Role != "system" || !strings.Contains(sys.Content, "更早对话的摘要") || !strings.Contains(sys.Content, "旧话题") {
		t.Fatalf("system missing digest: %q", sys.Content)
	}
}
