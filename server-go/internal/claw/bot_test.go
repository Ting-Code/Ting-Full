package claw

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

type fakeModel struct {
	mu      sync.Mutex
	calls   []string
	text    string
	err     error
	entered chan struct{}
	block   <-chan struct{}
}

func (f *fakeModel) Complete(ctx context.Context, messages []chatMessage, _ []toolDef) (turnResult, error) {
	userText := ""
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			userText = messages[i].Content
			break
		}
	}
	f.mu.Lock()
	f.calls = append(f.calls, userText)
	text, err := f.text, f.err
	f.mu.Unlock()
	if f.entered != nil {
		select {
		case f.entered <- struct{}{}:
		default:
		}
	}
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return turnResult{}, ctx.Err()
		}
	}
	if err != nil {
		return turnResult{}, err
	}
	return turnResult{Content: text}, nil
}

type scriptedModel struct {
	mu    sync.Mutex
	turns []turnResult
	err   error
	i     int
}

func (s *scriptedModel) Complete(context.Context, []chatMessage, []toolDef) (turnResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return turnResult{}, s.err
	}
	if s.i >= len(s.turns) {
		return turnResult{Content: "（测试无更多回合）"}, nil
	}
	tr := s.turns[s.i]
	s.i++
	return tr, nil
}

func (f *fakeModel) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

type fakeReply struct {
	mu    sync.Mutex
	texts []string
	outs  []outbound
}

func (f *fakeReply) ReplyText(context.Context, outbound) error {
	return nil
}

func (f *fakeReply) snapshot() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.texts))
	copy(out, f.texts)
	return out
}

type recordingReply struct{ fakeReply }

func (f *recordingReply) ReplyText(_ context.Context, to outbound) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.texts = append(f.texts, to.Text)
	f.outs = append(f.outs, to)
	return nil
}

func (f *fakeReply) deliveries() []outbound {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]outbound, len(f.outs))
	copy(out, f.outs)
	return out
}

func TestOwnerMessageReachesModel(t *testing.T) {
	model := &fakeModel{text: "回复一句"}
	reply := &recordingReply{}
	bot := New(context.Background(), Config{OwnerOpenID: "ou_owner"}, discardLog(), model, reply)
	if err := bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_1", "text", `{"text":"你好"}`)); err != nil {
		t.Fatal(err)
	}
	bot.Wait()
	if model.callCount() != 1 {
		t.Fatalf("calls %d", model.callCount())
	}
	got := reply.snapshot()
	if len(got) != 1 || got[0] != "回复一句" {
		t.Fatalf("%#v", got)
	}
}

func TestNonOwnerIsIgnored(t *testing.T) {
	model := &fakeModel{text: "不该出现"}
	reply := &recordingReply{}
	bot := New(context.Background(), Config{OwnerOpenID: "ou_owner"}, discardLog(), model, reply)
	events := []*larkim.P2MessageReceiveV1{
		msgEvent("ou_other", "user", "om_2", "text", `{"text":"你好"}`),
		msgEvent("", "user", "om_3", "text", `{"text":"你好"}`),
		msgEvent("ou_owner", "bot", "om_4", "text", `{"text":"你好"}`),
	}
	open := New(context.Background(), Config{}, discardLog(), model, reply)
	for _, ev := range events {
		if err := bot.OnMessage(context.Background(), ev); err != nil {
			t.Fatal(err)
		}
		if err := open.OnMessage(context.Background(), ev); err != nil {
			t.Fatal(err)
		}
	}
	bot.Wait()
	open.Wait()
	if model.callCount() != 0 || len(reply.snapshot()) != 0 {
		t.Fatalf("calls %d replies %#v", model.callCount(), reply.snapshot())
	}
}

func TestHandlerReturnsBeforeModel(t *testing.T) {
	block := make(chan struct{})
	model := &fakeModel{text: "晚一点", entered: make(chan struct{}, 1), block: block}
	reply := &recordingReply{}
	bot := New(context.Background(), Config{OwnerOpenID: "ou_owner"}, discardLog(), model, reply)
	start := time.Now()
	if err := bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_5", "text", `{"text":"在吗"}`)); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 200*time.Millisecond {
		t.Fatal("handler blocked on the model")
	}
	select {
	case <-model.entered:
	case <-time.After(time.Second):
		t.Fatal("model was not called")
	}
	if err := bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_6", "text", `{"text":"再来"}`)); err != nil {
		t.Fatal(err)
	}
	// 第二条消息排队等待，不再马上回复「忙」；飞书回调本身仍然立即返回。
	time.Sleep(100 * time.Millisecond)
	if contains(reply.snapshot(), replyBusy) {
		t.Fatalf("second message should queue: %#v", reply.snapshot())
	}
	close(block)
	bot.Wait()
	if model.callCount() != 2 {
		t.Fatalf("calls %d", model.callCount())
	}
	got := reply.snapshot()
	if contains(got, replyBusy) || !contains(got, "晚一点") {
		t.Fatalf("%#v", got)
	}
}

func TestDuplicateAndFailures(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	model := &fakeModel{err: errors.New("upstream test-model-key failed")}
	reply := &recordingReply{}
	cfg := Config{OwnerOpenID: "ou_owner", ModelAPIKey: "test-model-key", FeishuAppSecret: "test-app-secret"}
	bot := New(context.Background(), cfg, log, model, reply)
	ev := msgEvent("ou_owner", "user", "om_7", "text", `{"text":"你好"}`)
	if err := bot.OnMessage(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	if err := bot.OnMessage(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	if err := bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_8", "image", `{"image_key":"img"}`)); err != nil {
		t.Fatal(err)
	}
	bot.Wait()
	if model.callCount() != 1 {
		t.Fatalf("calls %d replies %#v", model.callCount(), reply.snapshot())
	}
	got := reply.snapshot()
	if !contains(got, replyModelFail) || !contains(got, replyUnsupported) {
		t.Fatalf("%#v", got)
	}
	for _, text := range got {
		if strings.Contains(text, "test-model-key") || strings.Contains(text, "test-app-secret") {
			t.Fatalf("reply leaked secret: %s", text)
		}
	}
	logged := buf.String()
	if strings.Contains(logged, "test-model-key") || strings.Contains(logged, "test-app-secret") {
		t.Fatalf("log leaked secret: %s", logged)
	}
}

func TestGroupMentionFromAllowedPerson(t *testing.T) {
	model := &fakeModel{text: "群里回复"}
	reply := &recordingReply{}
	cfg := Config{OwnerOpenID: "ou_owner", AllowedOpenIDs: []string{"ou_partner"}}
	bot := New(context.Background(), cfg, discardLog(), model, reply)

	group := withChat(msgEvent("ou_partner", "user", "om_g1", "text", `{"text":"@_user_1 在吗"}`), "group", "oc_group1")
	stranger := withChat(msgEvent("ou_stranger", "user", "om_g2", "text", `{"text":"@_user_1 我也问"}`), "group", "oc_group1")
	owner := msgEvent("ou_owner", "user", "om_p1", "text", `{"text":"私聊"}`)
	for _, ev := range []*larkim.P2MessageReceiveV1{group, stranger, owner} {
		if err := bot.OnMessage(context.Background(), ev); err != nil {
			t.Fatal(err)
		}
		bot.Wait()
	}
	if model.callCount() != 2 {
		t.Fatalf("calls %d", model.callCount())
	}
	var sawGroup, sawP2P bool
	for _, to := range reply.deliveries() {
		switch to.ChatType {
		case "group":
			sawGroup = to.ChatID == "oc_group1" && to.Text == "群里回复" && postToChat(to.ChatType, to.ChatID)
		case "p2p":
			sawP2P = to.Text == "群里回复" && !postToChat(to.ChatType, to.ChatID)
		}
	}
	if !sawGroup || !sawP2P {
		t.Fatalf("deliveries %#v", reply.deliveries())
	}
}

func TestPostToChatOnlyForGroup(t *testing.T) {
	if !postToChat("group", "oc_1") {
		t.Fatal("group with chat id should post into the chat")
	}
	if postToChat("p2p", "oc_1") || postToChat("group", "") || postToChat("", "oc_1") {
		t.Fatal("private chat and missing chat id stay on the reply API")
	}
}

func TestTextContentIsJSON(t *testing.T) {
	raw, err := textContent("a\"b\n")
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatal(err)
	}
	if body.Text != "a\"b\n" {
		t.Fatalf("%q", body.Text)
	}
}

func msgEvent(openID, senderType, messageID, messageType, content string) *larkim.P2MessageReceiveV1 {
	return &larkim.P2MessageReceiveV1{
		Event: &larkim.P2MessageReceiveV1Data{
			Sender: &larkim.EventSender{
				SenderId:   &larkim.UserId{OpenId: &openID},
				SenderType: &senderType,
			},
			Message: &larkim.EventMessage{
				MessageId:   &messageID,
				MessageType: &messageType,
				Content:     &content,
				ChatType:    strPtr("p2p"),
			},
		},
	}
}

func strPtr(s string) *string { return &s }

func withChat(ev *larkim.P2MessageReceiveV1, chatType, chatID string) *larkim.P2MessageReceiveV1 {
	ev.Event.Message.ChatType = &chatType
	ev.Event.Message.ChatId = &chatID
	return ev
}

func discardLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(ioDiscard{}, &slog.HandlerOptions{Level: slog.LevelError + 1}))
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) { return len(p), nil }

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not met")
}
