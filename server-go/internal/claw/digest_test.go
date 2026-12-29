package claw

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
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
		long.WriteString("事实：\n- 用户：这是一段很长的历史内容用来测试摘要上限是否生效。\n")
	}
	capped := mergeDigest("", long.String())
	if utf8.RuneCountInString(capped) > maxDigestRunes {
		t.Fatalf("digest too long: %d", utf8.RuneCountInString(capped))
	}
}

func TestDistillKeepsLongMessageEnding(t *testing.T) {
	long := "开头先说要整理十二月的账。" + strings.Repeat("中间是无关的铺垫文字。", 30) + "最后约定预算是 1280 元，并且还没发给财务。"
	got := distillMessages([]chatMessage{{Role: "assistant", Content: long}})
	if !strings.Contains(got, "1280") {
		t.Fatalf("ending number lost: %q", got)
	}
	if !strings.Contains(got, "还没发给财务") {
		t.Fatalf("ending open item lost: %q", got)
	}
	if strings.Contains(got, "/opt/ting-claw/secret-file") {
		t.Fatalf("path leaked: %q", got)
	}
}

func TestCapDigestKeepsStructuredPoints(t *testing.T) {
	var old strings.Builder
	old.WriteString("目标：\n- 用户：最早目标是准备十二月家庭账本\n")
	for i := 0; i < 40; i++ {
		old.WriteString("- 用户：中间目标填充" + strconv.Itoa(i) + strings.Repeat("内容", 8) + "\n")
	}
	old.WriteString("决定：\n- 助理：决定按共同餐饮记录\n")
	old.WriteString("事实：\n- 助理：合计 356 元\n")
	old.WriteString("约束：\n- 用户：不要把个人花销算进共同购物\n")
	old.WriteString("未完成：\n- 用户：还没核对电费\n")
	capped := capDigest(old.String())
	if utf8.RuneCountInString(capped) > maxDigestRunes {
		t.Fatalf("too long %d", utf8.RuneCountInString(capped))
	}
	for _, want := range []string{"最早目标是准备十二月家庭账本", "决定按共同餐饮记录", "356", "不要把个人花销算进共同购物", "还没核对电费"} {
		if !strings.Contains(capped, want) {
			t.Fatalf("structured point %q lost: %q", want, capped)
		}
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
	for i := 0; i < maxHistoryHighWater+4; i++ {
		batch = append(batch,
			chatMessage{Role: "user", Content: "问题" + strconv.Itoa(i)},
			chatMessage{Role: "assistant", Content: "回答" + strconv.Itoa(i)},
		)
	}
	for i := 0; i < len(batch); i += 2 {
		store.append(key, now.Add(time.Duration(i)*time.Second), batch[i], batch[i+1])
	}
	msgs, _ := store.snapshot(key, now.Add(time.Hour))
	if len(msgs) > maxHistoryHighWater {
		t.Fatalf("messages above high water: %d", len(msgs))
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

func TestHighWaterDoesNotFoldEveryTurn(t *testing.T) {
	store := newMemoryStore()
	key := memoryKey("ou_owner", "web:2")
	now := time.Now()
	folds := 0
	store.onFold = func(string, uint64) { folds++ }
	for i := 0; i < maxHistoryMessages/2; i++ {
		store.append(key, now, chatMessage{Role: "user", Content: "u"}, chatMessage{Role: "assistant", Content: "a"})
	}
	if folds != 0 {
		t.Fatalf("folded before window overflow: %d", folds)
	}
	// 刚超过 24 条时先攒着，不立刻折叠。
	store.append(key, now, chatMessage{Role: "user", Content: "extra"}, chatMessage{Role: "assistant", Content: "extra"})
	msgs, _ := store.snapshot(key, now)
	if len(msgs) <= maxHistoryMessages {
		t.Fatalf("expected messages to grow past window, got %d", len(msgs))
	}
	if folds != 0 || store.sessionDigest(key) != "" {
		t.Fatalf("folded too early folds=%d digest=%q", folds, store.sessionDigest(key))
	}
	for i := 0; i < maxHistoryHighWater && folds == 0; i++ {
		store.append(key, now, chatMessage{Role: "user", Content: "more"}, chatMessage{Role: "assistant", Content: "more"})
		msgs, _ = store.snapshot(key, now)
	}
	if folds != 1 {
		t.Fatalf("expected one batch fold, got %d", folds)
	}
	if len(msgs) > maxHistoryMessages {
		t.Fatalf("after fold len %d", len(msgs))
	}
}

func TestRunTurnIncludesSessionDigest(t *testing.T) {
	model := &recordingModel{turns: []turnResult{{Content: "记得的"}}}
	reply := &recordingReply{}
	bot := New(context.Background(), Config{OwnerOpenID: "ou_owner", ModelTimeout: 5 * time.Second, SystemPrompt: "test"}, discardLog(), model, reply)
	key := memoryKey("ou_owner", "")
	now := time.Now()
	var batch []chatMessage
	for i := 0; i < maxHistoryHighWater+2; i++ {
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
	deadline := time.Now().Add(2 * time.Second)
	var sys chatMessage
	found := false
	for time.Now().Before(deadline) {
		model.mu.Lock()
		reqs := append([][]chatMessage(nil), model.requests...)
		model.mu.Unlock()
		for _, req := range reqs {
			if len(req) == 0 || req[0].Role != "system" {
				continue
			}
			if strings.Contains(req[0].Content, "你在压缩一段对话记忆") {
				continue
			}
			sys = req[0]
			found = true
			break
		}
		if found {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !found {
		t.Fatal("no user model request")
	}
	if sys.Role != "system" || !strings.Contains(sys.Content, "更早对话的摘要") || !strings.Contains(sys.Content, "旧话题") {
		t.Fatalf("system missing digest: %q", sys.Content)
	}
}

type digestModel struct {
	mu       sync.Mutex
	reply    string
	err      error
	block    chan struct{}
	started  chan struct{}
	calls    int
	failNext bool
}

func (m *digestModel) Complete(ctx context.Context, messages []chatMessage, _ []toolDef) (turnResult, error) {
	m.mu.Lock()
	m.calls++
	block := m.block
	started := m.started
	err := m.err
	reply := m.reply
	m.mu.Unlock()
	for _, msg := range messages {
		if strings.Contains(msg.Content, "NEWER") && strings.Contains(reply, "旧摘要不该留下") {
			reply = "事实：\n- 新折叠 NEWER"
			break
		}
	}
	if started != nil {
		select {
		case started <- struct{}{}:
		default:
		}
	}
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return turnResult{}, ctx.Err()
		}
	}
	if err != nil {
		return turnResult{}, err
	}
	return turnResult{Content: reply}, nil
}

func fillUntilFold(store *memoryStore, key string, n int) {
	now := time.Now()
	for i := 0; i < n; i++ {
		store.append(key, now, chatMessage{Role: "user", Content: "问题" + strconv.Itoa(i)}, chatMessage{Role: "assistant", Content: "回答" + strconv.Itoa(i)})
	}
}

func TestBackgroundDigestRewriteAndFailureFallback(t *testing.T) {
	model := &digestModel{reply: "目标：\n- 用户：准备账本\n事实：\n- 助理：合计 88 元"}
	bot := New(context.Background(), Config{OwnerOpenID: "ou_owner", ModelTimeout: 2 * time.Second, SystemPrompt: "test"}, discardLog(), model, &fakeReply{})
	key := memoryKey("ou_owner", "web:3")
	fillUntilFold(bot.memory, key, maxHistoryHighWater/2+2)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(bot.memory.sessionDigest(key), "合计 88 元") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(bot.memory.sessionDigest(key), "合计 88 元") {
		t.Fatalf("model digest not applied: %q", bot.memory.sessionDigest(key))
	}

	fail := &digestModel{err: errors.New("model down")}
	bot2 := New(context.Background(), Config{OwnerOpenID: "ou_owner", ModelTimeout: time.Second, SystemPrompt: "test"}, discardLog(), fail, &fakeReply{})
	key2 := memoryKey("ou_owner", "web:4")
	long := "开头说明要核对账单。" + strings.Repeat("中间铺垫。", 24) + "结尾数字是 642 元。"
	now := time.Now()
	for i := 0; i < maxHistoryHighWater/2+2; i++ {
		bot2.memory.append(key2, now, chatMessage{Role: "user", Content: "问" + strconv.Itoa(i)}, chatMessage{Role: "assistant", Content: long})
	}
	time.Sleep(50 * time.Millisecond)
	dig := bot2.memory.sessionDigest(key2)
	if !strings.Contains(dig, "642") {
		t.Fatalf("fallback lost ending: %q", dig)
	}
}

func TestStaleDigestRewriteDoesNotOverwriteNewerFold(t *testing.T) {
	block := make(chan struct{})
	started := make(chan struct{}, 4)
	model := &digestModel{reply: "目标：\n- 旧摘要不该留下", block: block, started: started}
	bot := New(context.Background(), Config{OwnerOpenID: "ou_owner", ModelTimeout: 3 * time.Second, SystemPrompt: "test"}, discardLog(), model, &fakeReply{})
	key := memoryKey("ou_owner", "web:5")
	fillUntilFold(bot.memory, key, maxHistoryHighWater/2+2)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("background rewrite did not start")
	}
	gen1 := bot.memory.digestGen(key)
	// 再折叠一次，代数前进。
	for i := 0; i < maxHistoryHighWater; i++ {
		bot.memory.append(key, time.Now(), chatMessage{Role: "user", Content: "新问题" + strconv.Itoa(i)}, chatMessage{Role: "assistant", Content: "新回答结尾标记 NEWER"})
	}
	gen2 := bot.memory.digestGen(key)
	if gen2 <= gen1 {
		t.Fatalf("generation did not advance: %d -> %d", gen1, gen2)
	}
	before := bot.memory.sessionDigest(key)
	close(block)
	time.Sleep(80 * time.Millisecond)
	after := bot.memory.sessionDigest(key)
	if strings.Contains(after, "旧摘要不该留下") {
		t.Fatalf("stale rewrite overwrote newer fold: %q", after)
	}
	if !strings.Contains(after, "NEWER") && !strings.Contains(before, "NEWER") {
		t.Fatalf("newer fold missing: before=%q after=%q", before, after)
	}
}

func TestLoadDoesNotRequireModelAndKeepsDigest(t *testing.T) {
	dir := t.TempDir()
	store, err := newPersistentMemoryStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	key := memoryKey("ou_owner", "web:6")
	fillUntilFold(store, key, maxHistoryHighWater/2+3)
	dig := store.sessionDigest(key)
	if dig == "" {
		t.Fatal("digest empty")
	}
	reloaded, err := newPersistentMemoryStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.sessionDigest(key) != dig {
		t.Fatalf("restart lost digest")
	}
}

func TestDigestOmitsFilePaths(t *testing.T) {
	got := distillMessages([]chatMessage{
		{Role: "user", Content: "请看 /opt/ting-claw/claw 和 internal/claw/digest.go，日期 2026/12/25，预算 1280 元"},
		{Role: "assistant", Content: "文件在 D:\\project\\a.txt"},
	})
	for _, bad := range []string{"/opt/ting-claw", "digest.go", "D:\\project"} {
		if strings.Contains(got, bad) {
			t.Fatalf("path %q leaked: %q", bad, got)
		}
	}
	if !strings.Contains(got, "2026/12/25") || !strings.Contains(got, "1280") {
		t.Fatalf("date or number lost: %q", got)
	}
}


func TestCapSourceKeepsSalientMiddle(t *testing.T) {
	var b strings.Builder
	b.WriteString("已有摘要：\n目标：整理十二月账本\n")
	b.WriteString("新折叠的对话：\n")
	b.WriteString("用户：开头先说要核对账本。\n")
	for i := 0; i < 200; i++ {
		b.WriteString("助理：中间铺垫文字没有信息量，只是占篇幅。\n")
	}
	b.WriteString("助理：中间关键事实是合计支出 356 元，并决定按共同餐饮记录。\n")
	for i := 0; i < 200; i++ {
		b.WriteString("助理：继续无关铺垫。\n")
	}
	b.WriteString("用户：最后还没核对电费。\n")
	src := b.String()
	if utf8.RuneCountInString(src) <= maxDigestSourceRunes {
		t.Fatalf("fixture too short: %d", utf8.RuneCountInString(src))
	}
	got := capSource(src)
	if utf8.RuneCountInString(got) > maxDigestSourceRunes {
		t.Fatalf("still too long: %d", utf8.RuneCountInString(got))
	}
	for _, want := range []string{"356", "共同餐饮", "还没核对电费"} {
		if !strings.Contains(got, want) {
			t.Fatalf("salient %q lost: %q", want, got)
		}
	}
}
