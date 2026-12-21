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
	desc := strings.Join([]string{
		"通过飞书 CLI（lark-cli）以机器人身份查询或操作飞书。",
		"args 是 lark-cli 之后的参数列表，按 argv 逐项给出，不要写 --as（程序会强制 --as bot），不要写 --yes（确认参数只能在用户确认后由程序追加）。",
		"用法以 CLI 自带文档为准，不要凭记忆猜命令或参数：",
		"- [\"--help\"] 或 [\"<领域>\",\"--help\"] 浏览命令；[\"<领域>\",\"<命令>\",\"--help\"] 查看某条命令的参数、身份要求和 Risk；",
		"- [\"skills\",\"list\"] 列出内置说明，[\"skills\",\"read\",\"<名称>\"] 或 [\"skills\",\"read\",\"<名称>/<文件路径>\"] 阅读说明；",
		"- [\"schema\",\"<service.resource.method>\"] 查看接口参数、权限和示例。",
		"调用不熟悉的命令前，先用上面的方式确认用法。每条命令的 --help 会标明 Risk: read | write | high-risk-write。",
		"程序按 CLI 标明的风险执行：read 直接执行；write 和 high-risk-write 不会立刻执行，会先请用户在飞书里确认，用户回复「确认」后才执行；风险无法判断时也按需要确认处理。",
		"auth、config、profile、update 和裸 api 不可用。",
		"注意身份：个别命令只支持用户身份（--help 里 --as 只列出 user，例如 docs +search），机器人身份用不了，不要说可以。",
		"没有真正收到工具返回结果前，不要声称已经执行了命令。",
	}, "")
	params := `{
  "type": "object",
  "properties": {
    "args": {
      "type": "array",
      "items": {"type": "string"},
      "description": "lark-cli 参数，例如 [\"im\",\"+messages-send\",\"--help\"] 先查用法，再按帮助里的参数调用"
    }
  },
  "required": ["args"],
  "additionalProperties": false
}`
	memParams := `{
  "type": "object",
  "properties": {
    "action": {"type": "string", "enum": ["add", "remove"], "description": "add 追加一条长期记忆，remove 删除包含 text 的记忆"},
    "text": {"type": "string", "description": "一条简短、长期有效的事实，例如称呼、常用群、固定口径"}
  },
  "required": ["action", "text"],
  "additionalProperties": false
}`
	return []toolDef{
		{
			Type: "function",
			Function: toolDefFunction{
				Name:        toolNameRunLarkCLI,
				Description: desc,
				Parameters:  json.RawMessage(params),
			},
		},
		{
			Type: "function",
			Function: toolDefFunction{
				Name: toolNameMemory,
				Description: "维护当前用户的长期记忆（重启后仍保留）。只记录长期有效的信息，例如称呼、偏好、常用群或文档、固定口径；" +
					"不要记录一次性内容、临时状态或任何密钥。已有的长期记忆会附在系统提示里，不需要再读取。",
				Parameters: json.RawMessage(memParams),
			},
		},
	}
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
	var parsed runLarkArgs
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, fmt.Errorf("工具参数不是合法 JSON")
	}
	return normalizeCLIArgs(parsed.Args)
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
