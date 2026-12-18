package claw

import (
	"strings"
	"testing"
)

func TestFilterCLIEnvUsesStoredConfigOnly(t *testing.T) {
	got := filterCLIEnv([]string{
		"PATH=/somewhere",
		"HOME=/root",
		"FEISHU_APP_ID=cli_x",
		"FEISHU_APP_SECRET=secret",
		"LARKSUITE_CLI_APP_ID=cli_x",
		"LARKSUITE_CLI_APP_SECRET=secret",
		"MODEL_API_KEY=secret",
	})
	want := map[string]string{
		"PATH":                     "/usr/local/bin:/usr/bin:/bin",
		"HOME":                     "/opt/ting-claw/lark-home",
		"LANG":                     "C.UTF-8",
		"LARKSUITE_CLI_CONFIG_DIR": "/opt/ting-claw/lark-home",
	}
	if len(got) != len(want) {
		t.Fatalf("env keys = %v, want %d entries", keysOnly(got), len(want))
	}
	for _, kv := range got {
		k, v, _ := strings.Cut(kv, "=")
		if w, ok := want[k]; !ok || w != v {
			t.Fatalf("unexpected env entry %s", k)
		}
	}
}

func TestFilterCLIEnvHonorsConfiguredDirs(t *testing.T) {
	got := filterCLIEnv([]string{"LARK_CLI_HOME=/srv/h", "LARKSUITE_CLI_CONFIG_DIR=/srv/c"})
	joined := strings.Join(got, "\n")
	if !strings.Contains(joined, "HOME=/srv/h") || !strings.Contains(joined, "LARKSUITE_CLI_CONFIG_DIR=/srv/c") {
		t.Fatalf("env = %v", got)
	}
}

func keysOnly(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		out = append(out, k)
	}
	return out
}
