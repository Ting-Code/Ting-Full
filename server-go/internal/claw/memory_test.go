package claw

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHistoryPersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	m, err := newPersistentMemoryStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	key := memoryKey("ou_a", "oc_1")
	now := time.Now()
	m.append(key, now, chatMessage{Role: "user", Content: "第一句"}, chatMessage{Role: "assistant", Content: "回答"})
	m.setPending(key, now, &pendingAction{Args: []string{"im", "messages", "delete"}, NeedYes: true, CreatedAt: now})

	m2, err := newPersistentMemoryStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	msgs, pending := m2.snapshot(key, now.Add(2*time.Minute))
	if len(msgs) != 2 || msgs[0].Content != "第一句" {
		t.Fatalf("history lost: %#v", msgs)
	}
	if pending == nil || !pending.NeedYes {
		t.Fatalf("pending lost: %#v", pending)
	}
	if _, p := m2.snapshot(memoryKey("ou_b", "oc_1"), now); p != nil {
		t.Fatal("other user should not see it")
	}
}

func TestHistoryBounded(t *testing.T) {
	m, _ := newPersistentMemoryStore(t.TempDir())
	key := memoryKey("ou_a", "")
	for i := 0; i < 40; i++ {
		m.append(key, time.Now(), chatMessage{Role: "user", Content: "x"})
	}
	msgs, _ := m.snapshot(key, time.Now())
	if len(msgs) > maxHistoryHighWater || len(msgs) < maxHistoryMessages {
		t.Fatalf("len %d", len(msgs))
	}
}

func TestLongMemoryPersists(t *testing.T) {
	dir := t.TempDir()
	l, err := newLongMemory(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Update("ou_a", "add", "叫我谢总"); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Update("ou_a", "add", "密码是 abc"); err == nil {
		t.Fatal("secret should be rejected")
	}
	l2, _ := newLongMemory(dir)
	if got := l2.Read("ou_a"); !strings.Contains(got, "叫我谢总") {
		t.Fatalf("lost: %q", got)
	}
	if l2.Read("ou_b") != "" {
		t.Fatal("per-user memory mixed")
	}
	if _, err := l2.Update("ou_a", "remove", "谢总"); err != nil {
		t.Fatal(err)
	}
	if got := l2.Read("ou_a"); got != "" {
		t.Fatalf("not removed: %q", got)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "memory"))
	if len(entries) != 1 {
		t.Fatalf("files %d", len(entries))
	}
}

// TestRealCLIRisk 用本机真实 lark-cli 验证风险读取，不调用任何飞书接口。
func TestRealCLIRisk(t *testing.T) {
	bin, err := exec.LookPath("lark-cli")
	if err != nil {
		t.Skip("no lark-cli")
	}
	p := newLarkCLIPlugin(newLarkCLI(Config{LarkCLIPath: bin, CLITimeout: 10 * time.Second}), newRiskCache())
	cases := []struct {
		args []string
		want toolDecision
		yes  bool
	}{
		{[]string{"im", "+chat-list", "--as", "bot"}, toolAllow, false},
		{[]string{"docs", "+fetch", "--doc", "x", "--as", "bot"}, toolAllow, false},
		{[]string{"im", "+messages-send", "--help"}, toolAllow, false},
		{[]string{"skills", "list"}, toolAllow, false},
		{[]string{"schema", "im.messages.delete"}, toolAllow, false},
		{[]string{"im", "--help"}, toolAllow, false},
		{[]string{"im"}, toolAllow, false},
		{[]string{"im", "+messages-send", "--chat-id", "oc_1", "--text", "hi", "--as", "bot"}, toolConfirm, false},
		{[]string{"im", "messages", "delete", "--message-id", "om_x", "--as", "bot"}, toolConfirm, true},
		{[]string{"api", "GET", "/open-apis/x"}, toolDeny, false},
		{[]string{"config", "show"}, toolDeny, false},
	}
	for _, tc := range cases {
		ri := p.classify(context.Background(), tc.args)
		if ri.Decision != tc.want || ri.NeedYes != tc.yes {
			t.Errorf("%v: got %+v want decision %v yes %v", tc.args, ri, tc.want, tc.yes)
		}
	}
}
