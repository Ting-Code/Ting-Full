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
	// HOME 用 /tmp：服务器上没有 /var/empty，且 CLI 可能要写临时文件。
	// PrivateTmp 下 /tmp 是服务自己的可写目录。
	base := []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=/tmp", "LANG=C.UTF-8", "LARKSUITE_CLI_CONFIG_DIR=/tmp/lark-cli"}
	var appID, appSecret string
	for _, kv := range env {
		eq := strings.IndexByte(kv, '=')
		if eq <= 0 {
			continue
		}
		key, val := kv[:eq], kv[eq+1:]
		switch key {
		case "FEISHU_APP_ID", "LARK_APP_ID", "LARKSUITE_CLI_APP_ID":
			if appID == "" && val != "" {
				appID = val
			}
		case "FEISHU_APP_SECRET", "LARK_APP_SECRET", "LARKSUITE_CLI_APP_SECRET":
			if appSecret == "" && val != "" {
				appSecret = val
			}
		}
	}
	// lark-cli 只认 LARKSUITE_CLI_APP_ID / LARKSUITE_CLI_APP_SECRET 作为机器人凭据。
	if appID != "" {
		base = append(base, "LARKSUITE_CLI_APP_ID="+appID)
	}
	if appSecret != "" {
		base = append(base, "LARKSUITE_CLI_APP_SECRET="+appSecret)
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
