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

// filterCLIEnv 只给飞书 CLI 传基础环境与配置目录，避免带上服务进程里的其他密钥。
// 不要传 LARKSUITE_CLI_APP_ID / LARKSUITE_CLI_APP_SECRET：一旦设置这两个环境变量，
// lark-cli 会改用环境凭据而忽略配置目录里 config init 保存的密钥，真实接口调用会返回
// authentication / token_missing（"no access token available for bot"）。
// 机器人密钥必须先用 config init 存进 /opt/ting-claw/lark-home（该目录在重启后仍保留）。
func filterCLIEnv(env []string) []string {
	home := "/opt/ting-claw/lark-home"
	configDir := "/opt/ting-claw/lark-home"
	for _, kv := range env {
		eq := strings.IndexByte(kv, '=')
		if eq <= 0 {
			continue
		}
		key, val := kv[:eq], kv[eq+1:]
		switch key {
		case "LARK_CLI_HOME":
			if val != "" {
				home = val
			}
		case "LARKSUITE_CLI_CONFIG_DIR":
			if val != "" {
				configDir = val
			}
		}
	}
	return []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=" + home, "LANG=C.UTF-8", "LARKSUITE_CLI_CONFIG_DIR=" + configDir}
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
