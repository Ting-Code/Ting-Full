package claw

import (
	"strings"
	"unicode"
)

// describeCLIAction 把一条待确认的 CLI 命令写成给用户看的说明：
// 做什么（简短中文说明）、对谁/对哪个对象、内容是什么，最后附上原始命令。
// 只按参数形式归纳，不按命令清单判断；认不出的参数原样列出。
func describeCLIAction(args []string, help string) string {
	cmd := formatCLICmd(args)
	path := commandPath(args)
	var lines []string
	what := chineseHelpSummary(help)
	switch {
	case what != "" && len(path) > 0:
		lines = append(lines, "操作："+what+"（"+strings.Join(path, " ")+"）")
	case what != "":
		lines = append(lines, "操作："+what)
	case len(path) > 0:
		lines = append(lines, "操作：执行命令 "+strings.Join(path, " "))
	default:
		lines = append(lines, "操作：执行一条命令")
	}

	flags, positional := splitFlags(args[len(path):])
	var targets, contents, others []string
	for _, f := range flags {
		if f.name == "--as" {
			continue
		}
		switch {
		case targetFlags[f.name] != "":
			targets = append(targets, targetFlags[f.name]+" "+f.value)
		case contentFlags[f.name]:
			contents = append(contents, f.value)
		default:
			if f.value == "" {
				others = append(others, f.name)
			} else {
				others = append(others, f.name+" "+f.value)
			}
		}
	}
	for _, p := range positional {
		others = append(others, p)
	}
	if len(targets) > 0 {
		lines = append(lines, "对象："+strings.Join(targets, "；"))
	}
	for _, c := range contents {
		lines = append(lines, "内容："+quoteShort(c, 300))
	}
	if len(others) > 0 {
		lines = append(lines, "其他参数："+quoteShort(strings.Join(others, " "), 300))
	}
	lines = append(lines, "命令："+cmd)
	return strings.Join(lines, "\n")
}

// targetFlags 是常见的“对谁/对哪个对象”参数，仅用于把确认文案写清楚。
var targetFlags = map[string]string{
	"--chat-id":     "会话",
	"--user-id":     "用户",
	"--open-id":     "用户",
	"--receive-id":  "接收者",
	"--message-id":  "消息",
	"--doc":         "文档",
	"--document-id": "文档",
	"--doc-token":   "文档",
	"--file-token":  "文件",
	"--token":       "对象",
	"--node-token":  "知识库节点",
	"--wiki-token":  "知识库节点",
	"--space-id":    "知识库空间",
	"--url":         "链接",
	"--calendar-id": "日历",
	"--event-id":    "日程",
	"--task-id":     "任务",
	"--app-token":   "多维表格",
	"--table-id":    "数据表",
}

var contentFlags = map[string]bool{
	"--text":     true,
	"--markdown": true,
	"--content":  true,
	"--title":    true,
	"--name":     true,
}

type cliFlag struct {
	name  string
	value string
}

// splitFlags 把命令路径之后的参数分成选项和位置参数。--flag=value 与 --flag value 都支持。
func splitFlags(args []string) (flags []cliFlag, positional []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			positional = append(positional, a)
			continue
		}
		if eq := strings.IndexByte(a, '='); eq > 0 {
			flags = append(flags, cliFlag{name: a[:eq], value: a[eq+1:]})
			continue
		}
		if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
			flags = append(flags, cliFlag{name: a, value: args[i+1]})
			i++
			continue
		}
		flags = append(flags, cliFlag{name: a})
	}
	return flags, positional
}

// maxChineseHelpRunes 是确认说明里直接采用中文帮助描述的长度上限。
const maxChineseHelpRunes = 40

// chineseHelpSummary 只在 CLI --help 第一行是简短中文时采用它；
// 英文或过长的描述返回空，由调用方改用命令路径，避免把截断的英文句子给用户看。
func chineseHelpSummary(help string) string {
	line := helpFirstLine(help)
	if line == "" || !hasHan(line) || len([]rune(line)) > maxChineseHelpRunes {
		return ""
	}
	return line
}

func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// helpFirstLine 取 CLI --help 输出的第一行描述。
func helpFirstLine(help string) string {
	for _, ln := range strings.Split(help, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		if strings.HasPrefix(ln, "Usage:") || strings.HasPrefix(ln, "Risk:") {
			return ""
		}
		return ln
	}
	return ""
}

// quoteShort 截短确认说明里的内容。确认说明里不用「回复过长」这类回复截断提示，超长只加省略号。
func quoteShort(s string, max int) string {
	s = strings.TrimSpace(s)
	rs := []rune(s)
	if len(rs) > max {
		s = string(rs[:max]) + "…"
	}
	return "「" + s + "」"
}
