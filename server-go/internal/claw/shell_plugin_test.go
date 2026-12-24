package claw

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestShellClassifyReadWriteSecret(t *testing.T) {
	reads := []string{
		"df -h",
		"free -m",
		"uptime",
		"ps aux",
		"systemctl is-active ting-claw",
		"systemctl status ting-claw --no-pager",
		"journalctl -u ting-claw -n 20 --no-pager",
		"ls -la /opt/ting-claw",
		"cat /etc/os-release",
		"ps aux | grep claw",
		"ls -ld /tmp/x 2>&1",
		"systemctl status ting-claw --no-pager 2>&1 | head -5",
		"du -sh /opt/ting-claw/lark-home",
	}
	for _, c := range reads {
		ri := classifyShellCommand(c)
		if ri.Decision != toolAllow {
			t.Fatalf("expected allow for %q, got %#v", c, ri)
		}
	}
	writes := []string{
		"rm -rf /tmp/x",
		"echo hi > /tmp/x",
		"mkdir /tmp/x",
		"systemctl restart ting-claw",
		"chmod 777 /tmp",
		"find /tmp -delete",
		"sed -i s/a/b/ file",
		"cp a b",
	}
	for _, c := range writes {
		ri := classifyShellCommand(c)
		if ri.Decision != toolConfirm {
			t.Fatalf("expected confirm for %q, got %#v", c, ri)
		}
	}
	secrets := []string{
		"cat /etc/ting-claw/claw.env",
		"cat /etc/ting/claw.env",
		"less claw.env",
		"cat ~/.ssh/id_rsa",
		"cat /root/.ssh/id_ed25519",
		"cat /proc/self/environ",
	}
	for _, c := range secrets {
		ri := classifyShellCommand(c)
		if ri.Decision != toolDeny {
			t.Fatalf("expected deny for %q, got %#v", c, ri)
		}
	}
}

func cmdJSON(command string) string {
	b, _ := json.Marshal(map[string]string{"command": command})
	return string(b)
}

func TestShellReadOnlyRuns(t *testing.T) {
	dir := t.TempDir()
	p := newShellPlugin(dir, 5*time.Second, nil)
	res := p.Handle(context.Background(), cmdJSON("pwd"))
	if res.Decision != toolAllow {
		t.Fatalf("decision=%v content=%s", res.Decision, res.Content)
	}
	if !strings.Contains(res.Content, dir) {
		t.Fatalf("pwd output should contain workdir, got %q", res.Content)
	}
	if !strings.HasPrefix(res.Content, "【以下是本机命令的输出") {
		t.Fatalf("should mark output untrusted: %q", res.Content)
	}
}

func TestShellWriteNeedsConfirm(t *testing.T) {
	dir := t.TempDir()
	p := newShellPlugin(dir, 5*time.Second, nil)
	marker := filepath.Join(dir, "should-not-exist-yet")
	res := p.Handle(context.Background(), cmdJSON("touch should-not-exist-yet"))
	if res.Decision != toolConfirm || res.Pending == nil {
		t.Fatalf("expected confirm, got decision=%v pending=%v content=%s", res.Decision, res.Pending, res.Content)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("write must not run before confirm")
	}
	out, err := p.Resume(context.Background(), res.Pending)
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("after confirm file should exist: %v (out=%q)", err, out)
	}
}

func TestShellSecretDeniedNoLeak(t *testing.T) {
	dir := t.TempDir()
	secret := "SUPER_SECRET_VALUE_XYZ"
	if err := os.WriteFile(filepath.Join(dir, "claw.env"), []byte("MODEL_API_KEY="+secret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := newShellPlugin(dir, 5*time.Second, func(s string) string {
		return strings.ReplaceAll(s, secret, "[redacted]")
	})
	res := p.Handle(context.Background(), cmdJSON("cat /etc/ting-claw/claw.env"))
	if res.Decision != toolDeny {
		t.Fatalf("expected deny, got %v %s", res.Decision, res.Content)
	}
	if strings.Contains(res.Content, secret) {
		t.Fatal("secret leaked in deny response")
	}
	res2 := p.Handle(context.Background(), cmdJSON("cat claw.env"))
	if res2.Decision != toolDeny {
		t.Fatalf("expected deny for claw.env, got %v %s", res2.Decision, res2.Content)
	}
}

func TestShellWriteOutsideNeedsConfirmNotAutoRun(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.txt")
	p := newShellPlugin(dir, 5*time.Second, nil)
	res := p.Handle(context.Background(), cmdJSON("echo hi > inside.txt"))
	if res.Decision != toolConfirm {
		t.Fatalf("expected confirm: %v", res.Decision)
	}
	if _, err := p.Resume(context.Background(), res.Pending); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "inside.txt")); err != nil {
		t.Fatalf("inside write failed: %v", err)
	}
	res2 := p.Handle(context.Background(), cmdJSON("echo no > "+outside))
	if res2.Decision != toolConfirm {
		t.Fatalf("absolute write should confirm, got %v", res2.Decision)
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Fatal("outside file must not exist without confirm")
	}
}

func TestShellTimeoutAndOutputTruncate(t *testing.T) {
	dir := t.TempDir()
	p := newShellPlugin(dir, 200*time.Millisecond, nil)
	out, err := p.runCommand(context.Background(), dir, "sleep 2", commandEnv(dir), 200*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "超时") {
		t.Fatalf("expected timeout error, out=%q err=%v", out, err)
	}

	big := newShellPlugin(dir, 5*time.Second, nil)
	out2, err2 := big.runCommand(context.Background(), dir, "dd if=/dev/zero bs=1024 count=200 2>/dev/null | tr '\\0' 'a'", commandEnv(dir), 5*time.Second)
	if err2 != nil {
		t.Fatalf("big output command failed: %v", err2)
	}
	if !strings.Contains(out2, "输出过长，已截断") {
		snip := out2
		if len(snip) > 200 {
			snip = snip[:200]
		}
		t.Fatalf("expected truncation marker, len=%d out=%q", len(out2), snip)
	}
	if len(out2) > maxCommandOutBytes+200 {
		t.Fatalf("output too large: %d", len(out2))
	}
}

func TestShellRegisteredAndEnvSanitized(t *testing.T) {
	bot := NewWithCLI(context.Background(), Config{OwnerOpenID: "ou_owner", SystemPrompt: "test", CommandWorkDir: t.TempDir()}, discardLog(), &scriptedModel{}, &recordingReply{}, nil)
	p := bot.lookupTool(toolNameRunCommand)
	if p == nil {
		t.Fatal("run_command not registered")
	}
	if !knownToolName(toolNameRunCommand) {
		t.Fatal("run_command should be known")
	}
	if !strings.Contains(defaultSystemPrompt, "run_command") {
		t.Fatal("system prompt should mention run_command")
	}
	sp := p.(*shellPlugin)
	res := sp.Handle(context.Background(), cmdJSON("env"))
	if res.Decision != toolAllow {
		t.Fatalf("env should allow: %v %s", res.Decision, res.Content)
	}
	for _, leak := range []string{"MODEL_API_KEY", "FEISHU_APP_SECRET", "CLAW_HTTP_TOKEN"} {
		if strings.Contains(res.Content, leak+"=") {
			t.Fatalf("child env leaked %s", leak)
		}
	}
}
