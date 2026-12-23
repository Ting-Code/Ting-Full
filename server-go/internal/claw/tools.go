package claw

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	toolNameRunLarkCLI = "run_lark_cli"
	toolNameMemory     = "update_long_term_memory"

	maxCLIArgs       = 32
	maxCLIArgRunes   = 2000
	maxCLIOutBytes   = 64 << 10
	defaultMaxRounds = 6
)

// toolDecision 是按飞书 CLI 自己标明的风险得出的判定结果，不依赖命令清单。
type toolDecision int

const (
	toolDeny toolDecision = iota
	toolAllow
	toolConfirm
)

// blockedCategories 按类别拦截：这些命令会改登录/配置凭据、切换或更新 CLI，
// 或绕开 CLI 自己的命令与风险标注（裸 api）。只拦类别，不列举业务命令。
var blockedCategories = map[string]string{
	"auth":    "登录与凭据管理",
	"config":  "CLI 配置与凭据管理",
	"profile": "配置 profile 管理",
	"update":  "CLI 自身更新",
	"api":     "裸 api 调用（绕开 CLI 命令自带的风险标注）",
}

var shellMetaRunes = []rune{';', '|', '&', '$', '`', '(', ')', '<', '>', '\\', '\n', '\r'}

func toolDefinitions() []toolDef {
	// 默认工具面：飞书 CLI（当前执行插件）+ 长期记忆（核心）。
	// 运行时以 Bot.toolDefinitions 为准；本函数供模型单测使用。
	return []toolDef{larkCLIToolDef(), memoryToolDef()}
}

func memoryToolDef() toolDef {
	return newMemoryPlugin(&Bot{}).Definition()
}

type toolDef struct {
	Type     string          `json:"type"`
	Function toolDefFunction `json:"function"`
}

type toolDefFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type runLarkArgs struct {
	Args []string `json:"args"`
}

type memoryArgs struct {
	Action string `json:"action"`
	Text   string `json:"text"`
}

func parseToolArgs(name, raw string) ([]string, error) {
	if name != toolNameRunLarkCLI {
		return nil, fmt.Errorf("未知工具 %s", name)
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("工具参数为空")
	}
	args, err := decodeLarkArgs(raw)
	if err != nil {
		return nil, err
	}
	return normalizeCLIArgs(args)
}

// decodeLarkArgs 接受几种等价写法：{"args":[...]}、直接的数组 [...]、
// 以及 args 被写成字符串的情况（字符串内容是 JSON 数组）。
// 模型把工具调用写进正文时经常出现后两种，不应因此让调用失败。
func decodeLarkArgs(raw string) ([]string, error) {
	if strings.HasPrefix(raw, "[") {
		var arr []string
		if err := json.Unmarshal([]byte(raw), &arr); err != nil {
			return nil, fmt.Errorf("工具参数不是合法 JSON")
		}
		return arr, nil
	}
	var obj struct {
		Args json.RawMessage `json:"args"`
	}
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return nil, fmt.Errorf("工具参数不是合法 JSON")
	}
	a := strings.TrimSpace(string(obj.Args))
	if a == "" || a == "null" {
		return nil, nil
	}
	if strings.HasPrefix(a, `"`) {
		var inner string
		if err := json.Unmarshal(obj.Args, &inner); err != nil {
			return nil, fmt.Errorf("工具参数不是合法 JSON")
		}
		inner = strings.TrimSpace(inner)
		if !strings.HasPrefix(inner, "[") {
			return nil, fmt.Errorf("args 必须是参数数组")
		}
		a = inner
	}
	var arr []string
	if err := json.Unmarshal([]byte(a), &arr); err != nil {
		return nil, fmt.Errorf("args 必须是字符串数组")
	}
	return arr, nil
}

// normalizeCLIArgs 校验参数并强制机器人身份。模型自己给的 --yes/-y 会被去掉，
// 确认参数只在用户确认后由程序追加。
func normalizeCLIArgs(args []string) ([]string, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("args 不能为空")
	}
	if len(args) > maxCLIArgs {
		return nil, fmt.Errorf("args 最多 %d 项", maxCLIArgs)
	}
	out := make([]string, 0, len(args)+2)
	skipNext := false
	for i, a := range args {
		if skipNext {
			skipNext = false
			continue
		}
		if err := validateCLIArg(a); err != nil {
			return nil, fmt.Errorf("args[%d]: %w", i, err)
		}
		switch {
		case a == "--as":
			skipNext = true
			continue
		case strings.HasPrefix(a, "--as="):
			continue
		case a == "--profile" || strings.HasPrefix(a, "--profile="):
			return nil, fmt.Errorf("不允许切换 profile")
		case isYesFlag(a):
			continue
		}
		out = append(out, a)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("去掉禁止参数后 args 为空")
	}
	out = append(out, "--as", "bot")
	return out, nil
}

func isYesFlag(a string) bool {
	return a == "--yes" || a == "-y" || strings.HasPrefix(a, "--yes=")
}

func validateCLIArg(a string) error {
	if a == "" {
		return fmt.Errorf("不能为空")
	}
	if utf8.RuneCountInString(a) > maxCLIArgRunes {
		return fmt.Errorf("过长")
	}
	if strings.IndexByte(a, 0) >= 0 {
		return fmt.Errorf("含非法字符")
	}
	for _, r := range shellMetaRunes {
		if strings.ContainsRune(a, r) {
			return fmt.Errorf("含 shell 元字符")
		}
	}
	return nil
}

// commandPath 取参数开头连续的非选项词，作为命令路径，例如 [im +messages-send]。
func commandPath(args []string) []string {
	var path []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			break
		}
		path = append(path, a)
	}
	return path
}

func hasHelpFlag(args []string) bool {
	for _, a := range args {
		if a == "--help" || a == "-h" || a == "--help=true" {
			return true
		}
	}
	return false
}

func hasDryRunFlag(args []string) bool {
	for _, a := range args {
		if a == "--dry-run" || a == "--dry-run=true" {
			return true
		}
	}
	return false
}

// blockedCategory 返回被按类别拦截的原因；查看这些类别的帮助仍然允许。
func blockedCategory(args []string) string {
	path := commandPath(args)
	if len(path) == 0 || hasHelpFlag(args) {
		return ""
	}
	if path[0] == "help" {
		return ""
	}
	return blockedCategories[path[0]]
}

var riskLine = regexp.MustCompile(`(?m)^\s*Risk:\s*(read|write|high-risk-write)\b`)

// parseRisk 从 CLI 的 --help 输出里读取 Risk 标注。
func parseRisk(help string) string {
	m := riskLine.FindStringSubmatch(help)
	if m == nil {
		return ""
	}
	return m[1]
}

func formatCLICmd(args []string) string {
	return "lark-cli " + strings.Join(args, " ")
}

func isConfirmText(text string) bool {
	s := strings.TrimSpace(strings.ToLower(text))
	switch s {
	case "确认", "确认执行", "同意", "是", "是的", "好的", "yes", "y", "ok":
		return true
	default:
		return false
	}
}

func isCancelText(text string) bool {
	s := strings.TrimSpace(strings.ToLower(text))
	switch s {
	case "取消", "不要", "否", "算了", "no", "n":
		return true
	default:
		return false
	}
}
