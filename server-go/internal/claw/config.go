// Package claw 是独立进程：用飞书官方长连接收允许名单里的文字，交给外部模型，
// 模型可通过受控的飞书 CLI 工具查询或（经确认后）发消息。ting-server 不会启动它。
package claw

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	lark "github.com/larksuite/oapi-sdk-go/v3"
)

const (
	defaultModelTimeout   = 120 * time.Second
	defaultModelMaxTokens = 1024
	defaultCLITimeout     = 30 * time.Second
	defaultLarkCLIPath    = "/opt/ting-claw/lark-cli"
	defaultSystemPrompt   = "你是主人的私人飞书助手 Ting云bot。" +
		"需要查飞书或操作飞书时，调用工具 run_lark_cli。飞书 CLI 的用法以它自带的文档为准：" +
		"不熟悉的命令先用 --help、skills list/read 或 schema 查清命令、参数和身份要求，不要凭记忆猜参数。" +
		"读操作可以直接执行；写入、发送、删除等操作会先请用户确认，用户确认前不要说已经完成。" +
		"auth、config、profile、update 和裸 api 不可用。个别命令只支持用户身份，机器人身份做不到时如实说明。" +
		"没有收到工具返回结果前，不要声称执行了命令；工具失败时如实说明失败原因。" +
		"用户告诉你长期有效的信息（称呼、偏好、常用群或文档、固定口径）时，可以用 update_long_term_memory 记住。" +
		"用中文简要回答；不确定时先用工具查，再根据结果回答。"

	defaultDataParent = "/opt/ting-claw/lark-home"

	retryToolMarkupNote = "你刚才把工具调用以文本标记的形式写进了回复，没有真正执行。如果需要调用工具，请使用正式的工具调用；否则直接用中文纯文本回答。不要在回复里输出工具调用标记。"

	// wikiGuidePrompt 告诉模型「我们的小家」知识库在哪里、怎么读写。
	// 机器人不是知识库成员，列空间或顶层目录会为空或被拒绝，但按页面授权可以读写入口页面及其子页面。
	wikiGuidePrompt = "知识库「我们的小家」：space_id 7714955580540013809。机器人不是该知识库的成员，" +
		"所以 wiki +space-list、不带 --parent-node-token 的顶层 wiki +node-list、drive files list 或文档搜索可能为空或被拒绝；" +
		"这不代表没有权限，不要据此说读不到或没有权限。请从下面的入口链接开始：" +
		"用 wiki +node-get 或 docs +fetch 读取页面；" +
		"用 wiki +node-list --parent-node-token <节点token> 列出子页面；" +
		"编辑页面用 docs +update；在某个页面下新建子页面用 wiki +node-create --parent-node-token <节点token>。" +
		"参数不确定时先看对应命令的 --help。写入仍按原有规则先请用户确认。入口链接：\n" +
		"- Agent规范（只读）：https://qcnv5w0203l0.feishu.cn/wiki/QQGSw6cloidyD9kbifDcG2JGnbf\n" +
		"- 记账：https://qcnv5w0203l0.feishu.cn/wiki/YSwhwkZ9Vip8U0kb1eKcPQfGnJb\n" +
		"- 旅游攻略：https://qcnv5w0203l0.feishu.cn/wiki/UY6twdspoirz7CkfgAyckO1xn4c\n" +
		"- 英语：https://qcnv5w0203l0.feishu.cn/wiki/GuDEw1WOxiKL8Sk3wgJcB5Emn1b\n" +
		"- 项目信息：https://qcnv5w0203l0.feishu.cn/wiki/X7D8wH8EhiS2iVkbBgZcVTdinSf"

	maxInputRunes  = 8000
	maxReplyRunes  = 4000
	maxPromptRunes = 4000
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

	LarkCLIPath   string
	CLITimeout    time.Duration
	ToolMaxRounds int

	// DataDir 保存对话记录和长期记忆。为空表示只放内存。
	DataDir string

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
		LarkCLIPath:     defaultLarkCLIPath,
		CLITimeout:      defaultCLITimeout,
		ToolMaxRounds:   defaultMaxRounds,
		DataDir:         defaultDataDir(),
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
	if v := strings.TrimSpace(os.Getenv("LARK_CLI_PATH")); v != "" {
		if !filepath.IsAbs(v) {
			fail("LARK_CLI_PATH 必须是绝对路径")
		} else if strings.Contains(v, "..") {
			fail("LARK_CLI_PATH 不合法")
		} else {
			c.LarkCLIPath = v
		}
	}
	if v := strings.TrimSpace(os.Getenv("LARK_CLI_TIMEOUT")); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			fail("LARK_CLI_TIMEOUT %s", err.Error())
		} else if d < 3*time.Second || d > 2*time.Minute {
			fail("LARK_CLI_TIMEOUT 必须在 3s 到 2m 之间")
		} else {
			c.CLITimeout = d
		}
	}
	if v := strings.TrimSpace(os.Getenv("TOOL_MAX_ROUNDS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			fail("TOOL_MAX_ROUNDS %s", err.Error())
		} else if n < 1 || n > 8 {
			fail("TOOL_MAX_ROUNDS 必须在 1 到 8 之间")
		} else {
			c.ToolMaxRounds = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("CLAW_DATA_DIR")); v != "" {
		if strings.EqualFold(v, "off") {
			c.DataDir = ""
		} else if !filepath.IsAbs(v) || strings.Contains(v, "..") {
			fail("CLAW_DATA_DIR 必须是绝对路径或 off")
		} else {
			c.DataDir = v
		}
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

// defaultDataDir 默认把数据放在 lark-cli 配置目录下的 claw-data。
// 服务器上 systemd 只允许 claw 写 /opt/ting-claw/lark-home，所以默认放在它下面。
// 本机没有这个目录时，退回到用户配置目录；都不可用则只放内存。
func defaultDataDir() string {
	if st, err := os.Stat(defaultDataParent); err == nil && st.IsDir() {
		return filepath.Join(defaultDataParent, "claw-data")
	}
	if base, err := os.UserConfigDir(); err == nil && base != "" {
		return filepath.Join(base, "ting-claw")
	}
	return ""
}

// ToolsEnabled 为真时模型请求会带上飞书 CLI 工具。
func (c Config) ToolsEnabled() bool {
	return strings.TrimSpace(c.LarkCLIPath) != ""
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
		"lark_cli", c.LarkCLIPath != "",
		"tool_rounds", c.ToolMaxRounds,
		"data_dir", c.DataDir,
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
