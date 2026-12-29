package claw

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestHistoryContentForModelDistillsStoredOriginal(t *testing.T) {
	final := longReplyForTest()
	stored := historyReplyForStore(final)
	if stored != final {
		t.Fatalf("store should keep original")
	}
	model := historyContentForModel(stored)
	if len([]rune(model)) >= len([]rune(final)) {
		t.Fatalf("model context not distilled")
	}
	if !strings.Contains(model, "1280") {
		t.Fatalf("model lost key number: %q", model)
	}
}

func TestRedactSecretMentionsKeepsSurroundings(t *testing.T) {
	in := "登录后改密码是 secret123，然后继续同步表格。"
	out := redactSecretMentions(in)
	if out == in {
		t.Fatalf("expected redaction")
	}
	if !strings.Contains(out, "继续同步表格") {
		t.Fatalf("surroundings lost: %q", out)
	}
	if strings.Contains(out, "secret123") {
		t.Fatalf("secret value kept: %q", out)
	}
}

func TestDigestInlineHeader(t *testing.T) {
	name, rest, ok := digestInlineHeader("决定：采用方案 B")
	if !ok || name != "决定" || rest != "采用方案 B" {
		t.Fatalf("got %q %q %v", name, rest, ok)
	}
	buckets := emptyDigestBuckets()
	absorbDigest(buckets, "决定：采用方案 B\n事实：金额 12")
	if len(buckets["决定"]) == 0 || !strings.Contains(buckets["决定"][0], "方案 B") {
		t.Fatalf("inline header not absorbed: %#v", buckets)
	}
}

func TestOutboundReplyKeepsDeliveredMarker(t *testing.T) {
	body := strings.Repeat("内容。", 3000)
	marked := appendDeliveredMarkers(body, []deliveredFile{{ID: "abc", Name: "报告.xlsx"}})
	out := outboundReply(marked)
	if !strings.Contains(out, "已交回文件：") || !strings.Contains(out, "报告.xlsx") {
		t.Fatalf("marker lost: %q", out[len(out)-120:])
	}
	if utf8.RuneCountInString(out) > maxReplyRunes+80 {
		t.Fatalf("too long: %d", utf8.RuneCountInString(out))
	}
}

func TestCompactLongMemoryKeepsSummary(t *testing.T) {
	var lines []string
	for i := 0; i < 40; i++ {
		lines = append(lines, "- 2026-01-01 "+strings.Repeat("记一条很长的偏好说明文字", 8)+string(rune('A'+i%26)))
	}
	out := compactLongMemory(lines)
	joined := strings.Join(out, "\n")
	if utf8.RuneCountInString(joined) > maxLongMemoryRunes {
		t.Fatalf("still over budget: %d", utf8.RuneCountInString(joined))
	}
	if !strings.Contains(joined, "较早记忆") {
		t.Fatalf("expected compacted note: %q", joined)
	}
}

func TestFitDigestSectionPrefersNewer(t *testing.T) {
	items := []string{
		"较早目标：整理账单",
		strings.Repeat("中间说明很长。", 40),
		"最新结论：合计 88 元",
	}
	got := fitDigestSection(items, 60)
	joined := strings.Join(got, "|")
	if !strings.Contains(joined, "最新结论") {
		t.Fatalf("newer dropped: %#v", got)
	}
}
