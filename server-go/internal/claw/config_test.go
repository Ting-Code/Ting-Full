package claw

import (
	"fmt"
	"strings"
	"testing"
)

func validEnv(t *testing.T) {
	t.Helper()
	t.Setenv("FEISHU_APP_ID", "cli_a1b2c3d4e5")
	t.Setenv("FEISHU_APP_SECRET", "test_app_secret_value")
	t.Setenv("FEISHU_OWNER_OPEN_ID", "ou_abc123")
	t.Setenv("FEISHU_ALLOWED_OPEN_IDS", "")
	t.Setenv("FEISHU_DOMAIN", "feishu")
	t.Setenv("MODEL_BASE_URL", "https://api.example.com/v1")
	t.Setenv("MODEL_API_KEY", "test_model_key")
	t.Setenv("MODEL_NAME", "demo-model")
	t.Setenv("MODEL_TIMEOUT", "")
	t.Setenv("MODEL_MAX_TOKENS", "")
	t.Setenv("MODEL_SYSTEM_PROMPT", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("LARK_CLI_PATH", "")
	t.Setenv("LARK_CLI_TIMEOUT", "")
	t.Setenv("TOOL_MAX_ROUNDS", "")
}

func TestLoadRequiresModelAndKeepsOwnerClosed(t *testing.T) {
	validEnv(t)
	t.Setenv("FEISHU_OWNER_OPEN_ID", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Allows("ou_abc123") || cfg.Allows("") {
		t.Fatal("empty owner must allow nobody")
	}
	if cfg.Domain != "https://open.feishu.cn" {
		t.Fatalf("domain %s", cfg.Domain)
	}
	if cfg.SystemPrompt != defaultSystemPrompt {
		t.Fatal("default system prompt not applied")
	}

	joined := fmt.Sprint(cfg.LogArgs())
	if strings.Contains(joined, cfg.FeishuAppSecret) || strings.Contains(joined, cfg.ModelAPIKey) {
		t.Fatalf("log args leaked a secret: %s", joined)
	}
}

func TestLoadRejectsBadOwnerAndPlainHTTP(t *testing.T) {
	validEnv(t)
	t.Setenv("FEISHU_OWNER_OPEN_ID", "on_union")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "open_id") {
		t.Fatalf("owner: %v", err)
	}

	validEnv(t)
	t.Setenv("MODEL_BASE_URL", "http://example.com/v1")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("http: %v", err)
	}

	validEnv(t)
	t.Setenv("MODEL_BASE_URL", "http://127.0.0.1:11434/v1")
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}

	validEnv(t)
	t.Setenv("MODEL_API_KEY", "")
	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "MODEL_API_KEY") || strings.Contains(err.Error(), "test_app_secret_value") {
		t.Fatalf("missing key: %v", err)
	}
}

func TestAllowedOpenIDsExtendOwner(t *testing.T) {
	validEnv(t)
	t.Setenv("FEISHU_ALLOWED_OPEN_IDS", "ou_partner01, ou_partner02，ou_abc123")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Allows("ou_abc123") || !cfg.Allows("ou_partner01") || !cfg.Allows("ou_partner02") {
		t.Fatalf("allowlist %+v", cfg.AllowedOpenIDs)
	}
	if cfg.Allows("ou_stranger") || cfg.AllowedCount() != 3 {
		t.Fatalf("count %d", cfg.AllowedCount())
	}

	validEnv(t)
	t.Setenv("FEISHU_OWNER_OPEN_ID", "")
	t.Setenv("FEISHU_ALLOWED_OPEN_IDS", "ou_onlyone1")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Allows("ou_onlyone1") || cfg.Allows("ou_abc123") || cfg.AllowedCount() != 1 {
		t.Fatal("list without owner should allow only the listed id")
	}

	validEnv(t)
	t.Setenv("FEISHU_OWNER_OPEN_ID", "")
	t.Setenv("FEISHU_ALLOWED_OPEN_IDS", " , ， ")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Allows("ou_onlyone1") || cfg.AllowedCount() != 0 {
		t.Fatal("blank list must allow nobody")
	}

	validEnv(t)
	t.Setenv("FEISHU_ALLOWED_OPEN_IDS", "on_unionid")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "FEISHU_ALLOWED_OPEN_IDS") {
		t.Fatalf("bad list: %v", err)
	}
}

func TestAllowsExactOwnerOnly(t *testing.T) {
	cfg := Config{OwnerOpenID: "ou_abc123"}
	if !cfg.Allows("ou_abc123") {
		t.Fatal("owner should pass")
	}
	if cfg.Allows("ou_other") || cfg.Allows("ou_abc123 ") || cfg.Allows("") {
		t.Fatal("non-owner should fail")
	}
}

func TestRedactRemovesSecrets(t *testing.T) {
	cfg := Config{FeishuAppSecret: "app-secret-value", ModelAPIKey: "model-key-value"}
	got := cfg.Redact("see app-secret-value and model-key-value")
	if strings.Contains(got, "app-secret-value") || strings.Contains(got, "model-key-value") {
		t.Fatal(got)
	}
}
