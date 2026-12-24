package claw

import (
	"strings"
	"testing"
)

func TestInvalidBaseTokenHint(t *testing.T) {
	hint := invalidBaseTokenHint(`飞书 CLI 失败: {"ok":false,"error":{"message":"param baseToken is invalid"}}`)
	if !strings.Contains(hint, "wiki +node-get") || !strings.Contains(hint, "obj_token") {
		t.Fatalf("hint = %q", hint)
	}
	if invalidBaseTokenHint("飞书 CLI 失败: permission denied") != "" {
		t.Fatal("unexpected hint")
	}
}
