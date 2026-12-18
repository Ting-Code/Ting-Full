// Package claw 是独立进程：用飞书官方长连接收主人的文字，交给外部模型，再回复到飞书。
// 不执行命令，不读写任意文件，不提供工具调用。ting-server 不会启动它，也不读取这里的环境变量。
package claw

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	lark "github.com/larksuite/oapi-sdk-go/v3"
)

const (
	defaultModelTimeout   = 45 * time.Second
	defaultModelMaxTokens = 1024
	defaultSystemPrompt   = "你是主人的私人助手。只根据这一条消息回答。你不能执行命令、不能读写文件、不能调用工具；不要假装做了这些事。"

	maxInputRunes  = 8000
	maxReplyRunes  = 4000
	maxPromptRunes = 2000
)

// Config 只从环境变量来。主人与附加名单都空时谁都不允许，不会变成全员开放。
type Config struct {
	FeishuAppID     string
	FeishuAppSecret string
	OwnerOpenID     string
	AllowedOpenIDs  []string
	Domain          string

	ModelBaseURL   string
	ModelAPIKey    string
	ModelName      string
	ModelTimeout   time.Duration
	ModelMaxTokens int
	SystemPrompt   string

	LogLevel slog.Level
}

// Load 读取并校验环境变量。主人 open_id 可以留空，留空时所有消息都忽略。
func Load() (Config, error) {
	var errs []string
	fail := func(format string, args ...any) {
		errs = append(errs, fmt.Sprintf(format, args...))
	}

	c := Config{
		FeishuAppID:     strings.TrimSpace(os.Getenv("FEISHU_APP_ID")),
		FeishuAppSecret: strings.TrimSpace(os.Getenv("FEISHU_APP_SECRET")),
		OwnerOpenID:     strings.TrimSpace(os.Getenv("FEISHU_OWNER_OPEN_ID")),
		ModelBaseURL:    strings.TrimSpace(os.Getenv("MODEL_BASE_URL")),
		ModelAPIKey:     strings.TrimSpace(os.Getenv("MODEL_API_KEY")),
		ModelName:       strings.TrimSpace(os.Getenv("MODEL_NAME")),
		SystemPrompt:    strings.TrimSpace(os.Getenv("MODEL_SYSTEM_PROMPT")),
		ModelTimeout:    defaultModelTimeout,
		ModelMaxTokens:  defaultModelMaxTokens,
		LogLevel:        slog.LevelInfo,
	}

	if c.FeishuAppID == "" {
		fail("FEISHU_APP_ID 不能为空")
	} else if !isAppID(c.FeishuAppID) {
		fail("FEISHU_APP_ID 必须是企业自建应用的 App ID（cli_ 开头）")
	}
	if c.FeishuAppSecret == "" {
		fail("FEISHU_APP_SECRET 不能为空")
	} else if len(c.FeishuAppSecret) < 8 {
		fail("FEISHU_APP_SECRET 太短")
	}
	if c.OwnerOpenID != "" && !isOpenID(c.OwnerOpenID) {
		fail("FEISHU_OWNER_OPEN_ID 必须是 open_id（ou_ 开头），不是 user_id 或 union_id")
	}
	allowed, err := parseOpenIDList(os.Getenv("FEISHU_ALLOWED_OPEN_IDS"))
	if err != nil {
		fail("FEISHU_ALLOWED_OPEN_IDS %s", err.Error())
	} else {
		c.AllowedOpenIDs = allowed
	}

	switch strings.ToLower(strings.TrimSpace(os.Getenv("FEISHU_DOMAIN"))) {
	case "", "feishu":
		c.Domain = lark.FeishuBaseUrl
	case "lark":
		c.Domain = lark.LarkBaseUrl
	default:
		fail("FEISHU_DOMAIN 只能是 feishu 或 lark")
	}

	if c.ModelBaseURL == "" {
		fail("MODEL_BASE_URL 不能为空")
	} else if _, err := chatCompletionsURL(c.ModelBaseURL); err != nil {
		fail("MODEL_BASE_URL %s", err.Error())
	}
	if c.ModelAPIKey == "" {
		fail("MODEL_API_KEY 不能为空")
	}
	if c.ModelName == "" {
		fail("MODEL_NAME 不能为空")
	} else if strings.ContainsAny(c.ModelName, " \t\r\n") || len(c.ModelName) > 128 {
		fail("MODEL_NAME 不合法")
	}

	if v := strings.TrimSpace(os.Getenv("MODEL_TIMEOUT")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			fail("MODEL_TIMEOUT %s", err.Error())
		} else if d < 5*time.Second || d > 3*time.Minute {
			fail("MODEL_TIMEOUT 必须在 5s 到 3m 之间")
		} else {
			c.ModelTimeout = d
		}
	}
	if v := strings.TrimSpace(os.Getenv("MODEL_MAX_TOKENS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			fail("MODEL_MAX_TOKENS %s", err.Error())
		} else if n < 1 || n > 4096 {
			fail("MODEL_MAX_TOKENS 必须在 1 到 4096 之间")
		} else {
			c.ModelMaxTokens = n
		}
	}
	if c.SystemPrompt == "" {
		c.SystemPrompt = defaultSystemPrompt
	} else if len([]rune(c.SystemPrompt)) > maxPromptRunes {
		fail("MODEL_SYSTEM_PROMPT 最长 %d 字", maxPromptRunes)
	}
	if v := strings.TrimSpace(os.Getenv("LOG_LEVEL")); v != "" {
		if err := c.LogLevel.UnmarshalText([]byte(v)); err != nil {
			fail("LOG_LEVEL %s", err.Error())
		}
	}

	if len(errs) > 0 {
		return Config{}, fmt.Errorf("配置错误：%s", strings.Join(errs, "；"))
	}
	return c, nil
}

// Allows 接受主人，或 FEISHU_ALLOWED_OPEN_IDS 里的 open_id。两边都空时匹配不上任何人。
func (c Config) Allows(openID string) bool {
	if openID == "" {
		return false
	}
	if c.OwnerOpenID != "" && openID == c.OwnerOpenID {
		return true
	}
	for _, id := range c.AllowedOpenIDs {
		if id == openID {
			return true
		}
	}
	return false
}

// AllowedCount 是去重后的允许人数。
func (c Config) AllowedCount() int {
	seen := make(map[string]struct{}, 1+len(c.AllowedOpenIDs))
	if c.OwnerOpenID != "" {
		seen[c.OwnerOpenID] = struct{}{}
	}
	for _, id := range c.AllowedOpenIDs {
		if id != "" {
			seen[id] = struct{}{}
		}
	}
	return len(seen)
}

func parseOpenIDList(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == '\n'
	})
	seen := make(map[string]struct{}, len(parts))
	ids := make([]string, 0, len(parts))
	for _, part := range parts {
		id := strings.TrimSpace(part)
		if id == "" {
			continue
		}
		if !isOpenID(id) {
			return nil, fmt.Errorf("每一项都必须是 open_id（ou_ 开头）")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids, nil
}

// Redact 去掉日志里的凭据。
func (c Config) Redact(s string) string {
	if c.FeishuAppSecret != "" {
		s = strings.ReplaceAll(s, c.FeishuAppSecret, "[redacted]")
	}
	if c.ModelAPIKey != "" {
		s = strings.ReplaceAll(s, c.ModelAPIKey, "[redacted]")
	}
	return s
}

// LogArgs 是启动日志里可以公开的字段，不含密钥。
func (c Config) LogArgs() []any {
	host := c.ModelBaseURL
	if u, err := url.Parse(c.ModelBaseURL); err == nil && u.Hostname() != "" {
		host = u.Hostname()
	}
	return []any{
		"domain", c.Domain,
		"app_id", c.FeishuAppID,
		"owner_set", c.OwnerOpenID != "",
		"allowed", c.AllowedCount(),
		"model_host", host,
		"model", c.ModelName,
	}
}

func isAppID(s string) bool {
	if !strings.HasPrefix(s, "cli_") || len(s) < 12 || len(s) > 64 {
		return false
	}
	for _, r := range s[4:] {
		if !isTokenRune(r) {
			return false
		}
	}
	return true
}

func isOpenID(s string) bool {
	if !strings.HasPrefix(s, "ou_") || len(s) < 8 || len(s) > 128 {
		return false
	}
	for _, r := range s[3:] {
		if !isTokenRune(r) {
			return false
		}
	}
	return true
}

func isTokenRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-'
}
