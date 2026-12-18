package claw

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

type cliRunner interface {
	Run(ctx context.Context, args []string) (string, error)
}

type larkCLI struct {
	bin     string
	timeout time.Duration
}

func newLarkCLI(cfg Config) *larkCLI {
	timeout := cfg.CLITimeout
	if timeout <= 0 {
		timeout = defaultCLITimeout
	}
	return &larkCLI{bin: cfg.LarkCLIPath, timeout: timeout}
}

func (c *larkCLI) Run(ctx context.Context, args []string) (string, error) {
	if c == nil || strings.TrimSpace(c.bin) == "" {
		return "", errors.New("未配置 LARK_CLI_PATH")
	}
	if len(args) == 0 {
		return "", errors.New("命令参数为空")
	}
	timeout := c.timeout
	if timeout <= 0 {
		timeout = defaultCLITimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, c.bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.Env = filterCLIEnv(os.Environ())
	cmd.Dir = "/"

	err := cmd.Run()
	out := trimCLIOutput(stdout.Bytes())
	errText := trimCLIOutput(stderr.Bytes())
	if runCtx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("飞书 CLI 超时")
	}
	if err != nil {
		msg := errText
		if msg == "" {
			msg = out
		}
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("飞书 CLI 失败: %s", truncateBytes(msg, 2000))
	}
	if out == "" && errText != "" {
		return errText, nil
	}
	return out, nil
}

// filterCLIEnv 只保留基础环境与显式的应用凭据变量，避免带上用户 shell 里的个人 token。
func filterCLIEnv(env []string) []string {
	base := []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=/var/empty", "LANG=C.UTF-8"}
	allow := map[string]struct{}{
		"LARK_CLI_CONFIG":   {},
		"LARK_APP_ID":       {},
		"LARK_APP_SECRET":   {},
		"FEISHU_APP_ID":     {},
		"FEISHU_APP_SECRET": {},
	}
	for _, kv := range env {
		eq := strings.IndexByte(kv, '=')
		if eq <= 0 {
			continue
		}
		key := kv[:eq]
		if _, ok := allow[key]; ok {
			base = append(base, kv)
		}
	}
	return base
}

func trimCLIOutput(b []byte) string {
	s := string(bytes.TrimSpace(b))
	return truncateBytes(s, maxCLIOutBytes)
}

func truncateBytes(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	const suffix = "\n（输出过长，已截断）"
	keep := max - len(suffix)
	if keep < 1 {
		keep = 1
	}
	// 避免截在 UTF-8 中间
	for keep > 0 && !isUTF8Start(s[keep]) {
		keep--
	}
	return s[:keep] + suffix
}

func isUTF8Start(b byte) bool {
	return b&0xC0 != 0x80
}
