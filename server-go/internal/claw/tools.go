package claw

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	toolNameRunLarkCLI = "run_lark_cli"

	maxCLIArgs       = 32
	maxCLIArgRunes   = 2000
	maxCLIOutBytes   = 64 << 10
	defaultMaxRounds = 3
)

// toolDecision 是白名单判定结果。
type toolDecision int

const (
	toolDeny toolDecision = iota
	toolAllow
	toolConfirm
)

type allowedCmd struct {
	prefix   []string
	decision toolDecision
}

// 只开放第一批飞书能力。发送消息要确认；删除、改权限、裸 api 一律拒绝。
var allowedCommands = []allowedCmd{
	{prefix: []string{"whoami"}, decision: toolAllow},

	{prefix: []string{"im", "+chat-list"}, decision: toolAllow},
	{prefix: []string{"im", "+chat-search"}, decision: toolAllow},
	{prefix: []string{"im", "+chat-members-list"}, decision: toolAllow},
	{prefix: []string{"im", "+chat-messages-list"}, decision: toolAllow},
	{prefix: []string{"im", "+messages-mget"}, decision: toolAllow},
	{prefix: []string{"im", "+messages-search"}, decision: toolAllow},
	{prefix: []string{"im", "+threads-messages-list"}, decision: toolAllow},
	{prefix: []string{"im", "+message-read-users"}, decision: toolAllow},

	{prefix: []string{"im", "+messages-send"}, decision: toolConfirm},
	{prefix: []string{"im", "+messages-reply"}, decision: toolConfirm},

	{prefix: []string{"docs", "+fetch"}, decision: toolAllow},
	{prefix: []string{"docs", "+search"}, decision: toolAllow},

	{prefix: []string{"wiki", "+space-list"}, decision: toolAllow},
	{prefix: []string{"wiki", "+node-list"}, decision: toolAllow},
	{prefix: []string{"wiki", "+node-get"}, decision: toolAllow},
	{prefix: []string{"wiki", "+member-list"}, decision: toolAllow},
	{prefix: []string{"wiki", "spaces", "list"}, decision: toolAllow},
	{prefix: []string{"wiki", "spaces", "get"}, decision: toolAllow},
	{prefix: []string{"wiki", "spaces", "get_node"}, decision: toolAllow},
	{prefix: []string{"wiki", "nodes", "list"}, decision: toolAllow},
	{prefix: []string{"wiki", "members", "list"}, decision: toolAllow},

	{prefix: []string{"calendar", "+agenda"}, decision: toolAllow},
	{prefix: []string{"calendar", "+get"}, decision: toolAllow},
	{prefix: []string{"calendar", "+search-event"}, decision: toolAllow},
	{prefix: []string{"calendar", "+list-attendees"}, decision: toolAllow},
	{prefix: []string{"calendar", "+freebusy"}, decision: toolAllow},
	{prefix: []string{"calendar", "calendars", "list"}, decision: toolAllow},
	{prefix: []string{"calendar", "calendars", "get"}, decision: toolAllow},
	{prefix: []string{"calendar", "calendars", "primary"}, decision: toolAllow},
	{prefix: []string{"calendar", "calendars", "search"}, decision: toolAllow},
	{prefix: []string{"calendar", "events", "get"}, decision: toolAllow},
	{prefix: []string{"calendar", "events", "search_event"}, decision: toolAllow},
	{prefix: []string{"calendar", "events", "instance_view"}, decision: toolAllow},
	{prefix: []string{"calendar", "event.attendees", "list"}, decision: toolAllow},
	{prefix: []string{"calendar", "freebusys", "list"}, decision: toolAllow},
}

var shellMetaRunes = []rune{';', '|', '&', '$', '`', '(', ')', '<', '>', '\\', '\n', '\r'}

func toolDefinitions() []toolDef {
	desc := strings.Join([]string{
		"通过飞书 CLI（lark-cli）以机器人身份查询或操作飞书。",
		"args 是二进制之后的参数列表，不要写 --as（程序会强制 --as bot）。",
		"只能使用白名单命令；白名单外的命令会被拒绝。",
		"读操作可直接执行：查消息、列群与成员、读文档/知识库、看日历。",
		"发消息（im +messages-send / +messages-reply）不会立刻执行，会先征求用户确认。",
		"删除、改权限、裸 api、auth、config 不可用。",
		"常用示例：",
		"列群 [\"im\",\"+chat-list\"]；",
		"搜群 [\"im\",\"+chat-search\",\"--query\",\"关键词\"]；",
		"群成员 [\"im\",\"+chat-members-list\",\"--chat-id\",\"oc_xxx\"]；",
		"读群消息 [\"im\",\"+chat-messages-list\",\"--chat-id\",\"oc_xxx\"]；",
		"搜消息 [\"im\",\"+messages-search\",\"--query\",\"关键词\"]；",
		"读文档 [\"docs\",\"+fetch\",\"--doc\",\"文档链接或token\"]；",
		"搜文档 [\"docs\",\"+search\",\"--query\",\"关键词\"]；",
		"知识库空间 [\"wiki\",\"+space-list\"]；",
		"知识库节点 [\"wiki\",\"+node-list\",\"--space-id\",\"...\"]；",
		"今日日程 [\"calendar\",\"+agenda\"]；",
		"发消息需确认 [\"im\",\"+messages-send\",\"--chat-id\",\"oc_xxx\",\"--text\",\"内容\"]。",
		"没有真正收到工具返回结果前，不要声称已经执行了命令。",
	}, "")
	params := `{
  "type": "object",
  "properties": {
    "args": {
      "type": "array",
      "items": {"type": "string"},
      "description": "lark-cli 参数，例如 [\"im\",\"+chat-list\"] 或 [\"docs\",\"+fetch\",\"--doc\",\"<token或链接>\"]"
    }
  },
  "required": ["args"],
  "additionalProperties": false
}`
	return []toolDef{{
		Type: "function",
		Function: toolDefFunction{
			Name:        toolNameRunLarkCLI,
			Description: desc,
			Parameters:  json.RawMessage(params),
		},
	}}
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
		case a == "--yes" || a == "-y":
			return nil, fmt.Errorf("不允许自动确认高风险写操作")
		}
		out = append(out, a)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("去掉禁止参数后 args 为空")
	}
	out = append(out, "--as", "bot")
	return out, nil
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

func classifyCLIArgs(args []string) toolDecision {
	cmd := commandPrefix(args)
	bestLen := -1
	decision := toolDeny
	for _, rule := range allowedCommands {
		if !prefixMatch(cmd, rule.prefix) {
			continue
		}
		if len(rule.prefix) > bestLen {
			bestLen = len(rule.prefix)
			decision = rule.decision
		}
	}
	return decision
}

func commandPrefix(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--as" {
			i++
			continue
		}
		if strings.HasPrefix(a, "--") {
			continue
		}
		out = append(out, a)
	}
	return out
}

func prefixMatch(args, prefix []string) bool {
	if len(args) < len(prefix) {
		return false
	}
	for i := range prefix {
		if args[i] != prefix[i] {
			return false
		}
	}
	return true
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
