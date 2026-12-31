package doc

import "testing"

func TestBodyLimitMatchesPublish(t *testing.T) {
	if MaxBodyBytes != 2_000_000 {
		t.Fatalf("正文上限应为 2MB，实际 %d", MaxBodyBytes)
	}
	// 线上「头部ETF持有规模占板块总市值 2026-12-29 日线」正文 1,015,716 字节，编辑保存不应再被拒绝。
	if 1_015_716 > MaxBodyBytes {
		t.Fatal("1MB 以上、2MB 以内的页面应允许保存")
	}
}
