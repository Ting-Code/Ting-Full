package claw

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

func toolMsgs(args, result string) []chatMessage {
	return []chatMessage{
		{Role: "assistant", ToolCalls: []toolCall{{ID: "c1", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: args}}}},
		{Role: "tool", ToolCallID: "c1", Content: result},
	}
}

func TestFluentOffTargetReplyGetsReview(t *testing.T) {
	// 用户要查记账，模型却查了项目信息，并流畅地介绍了项目信息。
	msgs := toolMsgs(`{"args":["docs","+fetch","--doc","项目信息"]}`, "项目信息页面：后端使用 Go，前端使用 React，部署在云服务器。")
	reply := "项目信息页面介绍了后端使用 Go、前端使用 React，并且部署在云服务器上。"
	if got := reflectTriggerWithMsgs(reply, msgs, "帮我查一下记账表里十二月的支出"); got != "off_target" {
		t.Fatalf("fluent off-target reply should trigger review, got %q", got)
	}
	// 回复换了说法，但结果和用户请求对得上：不触发。
	msgs2 := toolMsgs(`{"args":["drive","+search","--query","记账"]}`, `{"items":[{"title":"十二月记账","amount":"320"}]}`)
	if got := reflectTriggerWithMsgs("一共 320 元，记录在「十二月记账」里。", msgs2, "记账表里十二月花了多少钱"); got != "" {
		t.Fatalf("paraphrased on-target reply should not trigger, got %q", got)
	}
	// 寒暄不触发。
	if got := reflectTriggerWithMsgs(reply, msgs, "你好"); got != "" {
		t.Fatalf("greeting should not trigger, got %q", got)
	}
	// 没有成功的工具结果时不走这条判断。
	if got := reflectTriggerWithMsgs(reply, nil, "帮我查一下记账表里十二月的支出"); got != "" {
		t.Fatalf("no tool result should not trigger, got %q", got)
	}
	// 确认文案不触发。
	if got := reflectTriggerWithMsgs("需要你确认后才会执行：x", msgs, "帮我查一下记账表里十二月的支出"); got != "" {
		t.Fatalf("confirm ask should not trigger, got %q", got)
	}
	// 请求里实义词太少（例如只说「继续」）不触发。
	if got := reflectTriggerWithMsgs(reply, msgs, "继续"); got != "" {
		t.Fatalf("short follow-up should not trigger, got %q", got)
	}
}

func TestFluentOffTargetReviewedOnceInTurn(t *testing.T) {
	cli := &fakeCLI{out: "项目信息页面：后端使用 Go，前端使用 React。", help: testHelp}
	model := &recordingModel{turns: []turnResult{
		{ToolCalls: []toolCall{{ID: "c1", Type: "function", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: `{"args":["docs","+fetch","--doc","项目信息"]}`}}}},
		{ToolCalls: []toolCall{{ID: "c1", Type: "function", Function: toolCallFn{Name: toolNameRunLarkCLI, Arguments: `{"args":["docs","+fetch","--doc","项目信息"]}`}}}},
		{Content: "项目信息页面介绍了后端使用 Go、前端使用 React。"},
		{Content: "我刚才查到的是项目信息，没有找到记账表里十二月的支出。"},
	}}
	reply := &recordingReply{}
	bot := NewWithCLI(context.Background(), Config{OwnerOpenID: "ou_owner", LarkCLIPath: "/x", ToolMaxRounds: 6, SystemPrompt: "test", ModelTimeout: 30 * time.Second}, discardLog(), model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_fluent_off", "text", `{"text":"帮我查一下记账表里十二月的支出"}`))
	bot.Wait()
	if len(model.requests) != 4 {
		t.Fatalf("expected intent check + gather + final + one review, got %d", len(model.requests))
	}
	if last := model.requests[3]; last[len(last)-1].Content != resultCheckPrompt {
		t.Fatalf("expected result check prompt, got %#v", last[len(last)-1].Content)
	}
	got := reply.snapshot()
	if len(got) != 1 || !strings.Contains(got[0], "没有找到记账表") {
		t.Fatalf("reply %#v", got)
	}
}

func TestSecondMessageWaitsThenProcessed(t *testing.T) {
	block := make(chan struct{})
	model := &fakeModel{text: "晚一点", entered: make(chan struct{}, 1), block: block}
	reply := &recordingReply{}
	bot := New(context.Background(), Config{OwnerOpenID: "ou_owner"}, discardLog(), model, reply)
	start := time.Now()
	if err := bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_q1", "text", `{"text":"在吗"}`)); err != nil {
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
	start = time.Now()
	if err := bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_q2", "text", `{"text":"再来"}`)); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 200*time.Millisecond {
		t.Fatal("second handler blocked")
	}
	time.Sleep(100 * time.Millisecond)
	if contains(reply.snapshot(), replyBusy) {
		t.Fatalf("second message should wait, not be rejected: %#v", reply.snapshot())
	}
	if model.callCount() != 1 {
		t.Fatalf("second message ran in parallel: calls %d", model.callCount())
	}
	close(block)
	bot.Wait()
	if model.callCount() != 2 {
		t.Fatalf("queued message should be processed, calls %d", model.callCount())
	}
	got := reply.snapshot()
	if len(got) != 2 || contains(got, replyBusy) {
		t.Fatalf("replies %#v", got)
	}
}

func TestQueuedMessageBusyAfterWaitExpires(t *testing.T) {
	block := make(chan struct{})
	model := &fakeModel{text: "晚一点", entered: make(chan struct{}, 1), block: block}
	reply := &recordingReply{}
	bot := New(context.Background(), Config{OwnerOpenID: "ou_owner"}, discardLog(), model, reply)
	bot.queueWaitFor = 150 * time.Millisecond
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_q3", "text", `{"text":"在吗"}`))
	select {
	case <-model.entered:
	case <-time.After(time.Second):
		t.Fatal("model was not called")
	}
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_q4", "text", `{"text":"再来"}`))
	waitFor(t, func() bool { return contains(reply.snapshot(), replyBusy) })
	close(block)
	bot.Wait()
	if model.callCount() != 1 {
		t.Fatalf("expired waiter must not run later: calls %d", model.callCount())
	}
}

type blockingToolModel struct {
	entered chan struct{}
	block   <-chan struct{}
	calls   int
	mu      sync.Mutex
}

func (m *blockingToolModel) Complete(ctx context.Context, _ []chatMessage, _ []toolDef) (turnResult, error) {
	m.mu.Lock()
	m.calls++
	n := m.calls
	m.mu.Unlock()
	if n == 1 {
		select {
		case m.entered <- struct{}{}:
		default:
		}
		select {
		case <-m.block:
		case <-ctx.Done():
			return turnResult{}, ctx.Err()
		}
		return turnResult{ToolCalls: cliCall("c1", `{"args":["im","+messages-send","--user-id","ou_example","--text","你好"]}`).ToolCalls}, nil
	}
	// 理解检查等后续调用同样提交这个写操作，直到它被登记为待确认。
	return cliCall("c1", `{"args":["im","+messages-send","--user-id","ou_example","--text","你好"]}`), nil
}

func TestQueuedConfirmRunsAfterPendingRegistered(t *testing.T) {
	cli := &fakeCLI{out: "{\"ok\":true}", help: testHelp}
	block := make(chan struct{})
	model := &blockingToolModel{entered: make(chan struct{}, 1), block: block}
	reply := &recordingReply{}
	bot := NewWithCLI(context.Background(), Config{OwnerOpenID: "ou_owner", LarkCLIPath: "/x", ToolMaxRounds: 6, SystemPrompt: "test", ModelTimeout: 30 * time.Second}, discardLog(), model, reply, cli)
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_qc1", "text", "{\"text\":\"给示例用户发你好\"}"))
	select {
	case <-model.entered:
	case <-time.After(time.Second):
		t.Fatal("model was not called")
	}
	// 上一条还在处理时就发「确认」：应排队，等写操作登记为待确认后再处理。
	_ = bot.OnMessage(context.Background(), msgEvent("ou_owner", "user", "om_qc2", "text", "{\"text\":\"确认\"}"))
	time.Sleep(100 * time.Millisecond)
	if len(cli.executed()) != 0 {
		t.Fatalf("executed before confirm turn: %#v", cli.calls)
	}
	close(block)
	bot.Wait()
	got := reply.snapshot()
	if len(got) != 2 || !strings.HasPrefix(got[0], "需要你确认后才会执行：") {
		t.Fatalf("expected confirm ask then result, got %#v", got)
	}
	if got[1] == replyNoPending || got[1] == replyBusy || !strings.HasPrefix(got[1], "已执行") {
		t.Fatalf("queued confirm should execute pending, got %#v", got)
	}
	if len(cli.executed()) != 1 {
		t.Fatalf("expected one execution, got %#v", cli.calls)
	}
}

func TestDifferentSessionsCanRunInParallel(t *testing.T) {
	entered := make(chan string, 2)
	release := make(chan struct{})
	model := &sessionBlockModel{entered: entered, release: release}
	reply := &recordingReply{}
	bot := New(context.Background(), Config{OwnerOpenID: "ou_owner", ModelTimeout: 5 * time.Second}, discardLog(), model, reply)
	bot.queueWaitFor = time.Second

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		bot.Accept(Message{UserID: "ou_owner", SessionID: "oc_one", MessageID: "om_p1", ChatType: "group", Text: "会话一", Kind: KindOK})
	}()
	go func() {
		defer wg.Done()
		bot.Accept(Message{UserID: "ou_owner", SessionID: "oc_two", MessageID: "om_p2", ChatType: "group", Text: "会话二", Kind: KindOK})
	}()

	got := map[string]bool{}
	deadline := time.After(2 * time.Second)
	for len(got) < 2 {
		select {
		case id := <-entered:
			got[id] = true
		case <-deadline:
			t.Fatalf("expected two sessions in model concurrently, got %#v", got)
		}
	}
	close(release)
	wg.Wait()
}

type sessionBlockModel struct {
	entered chan string
	release <-chan struct{}
	mu      sync.Mutex
	n       int
}

func (m *sessionBlockModel) Complete(ctx context.Context, msgs []chatMessage, _ []toolDef) (turnResult, error) {
	m.mu.Lock()
	m.n++
	m.mu.Unlock()
	label := "unknown"
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" && strings.TrimSpace(msgs[i].Content) != "" {
			label = strings.TrimSpace(msgs[i].Content)
			break
		}
	}
	select {
	case m.entered <- label:
	default:
	}
	select {
	case <-m.release:
	case <-ctx.Done():
		return turnResult{}, ctx.Err()
	}
	return turnResult{Content: "ok-" + label}, nil
}
