package claw

import (
	"encoding/json"
	"fmt"
	"strings"
)

const maxPartialRecordRows = 40

// partialRecordListReply 在工具轮数用尽时，用本轮已经成功读到的多维表格记录拼成可读回复。
// 没有可用的记录读取结果时返回空串。
func partialRecordListReply(msgs []chatMessage) string {
	var last string
	for i := 0; i < len(msgs); i++ {
		m := msgs[i]
		if m.Role != "assistant" || len(m.ToolCalls) == 0 {
			continue
		}
		results := map[string]string{}
		for j := i + 1; j < len(msgs) && msgs[j].Role == "tool"; j++ {
			results[msgs[j].ToolCallID] = msgs[j].Content
		}
		for _, call := range m.ToolCalls {
			if call.Function.Name != toolNameRunLarkCLI {
				continue
			}
			args, err := decodeLarkArgs(call.Function.Arguments)
			if err != nil || !isRecordListArgs(args) {
				continue
			}
			content, ok := results[call.ID]
			if !ok {
				continue
			}
			content = stripCLIHelpAppendix(content)
			if toolResultFailed(content) {
				continue
			}
			if text := formatRecordList(content); text != "" {
				last = text
			}
		}
	}
	return last
}

func isRecordListArgs(args []string) bool {
	if hasHelpFlag(args) {
		return false
	}
	for _, a := range args {
		if a == "+record-list" {
			return true
		}
	}
	return false
}

type recordListPayload struct {
	OK   *bool `json:"ok"`
	Data struct {
		Data    [][]any  `json:"data"`
		Fields  []string `json:"fields"`
		HasMore bool     `json:"has_more"`
	} `json:"data"`
}

func formatRecordList(content string) string {
	start := strings.Index(content, "{")
	if start < 0 {
		return ""
	}
	var payload recordListPayload
	dec := json.NewDecoder(strings.NewReader(content[start:]))
	if err := dec.Decode(&payload); err != nil {
		return ""
	}
	if payload.OK != nil && !*payload.OK {
		return ""
	}
	fields := payload.Data.Fields
	rows := payload.Data.Data
	if len(fields) == 0 {
		return ""
	}
	if len(rows) == 0 {
		return "已经读到这张表，但当前没有记录。"
	}
	show := rows
	extra := 0
	if len(show) > maxPartialRecordRows {
		extra = len(show) - maxPartialRecordRows
		show = show[:maxPartialRecordRows]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "已经读到这张表，共 %d 条记录：\n", len(rows))
	for i, row := range show {
		parts := make([]string, 0, len(fields))
		for c, name := range fields {
			if c >= len(row) {
				continue
			}
			val := formatRecordCell(row[c])
			if val == "" {
				continue
			}
			parts = append(parts, name+" "+val)
		}
		if len(parts) == 0 {
			continue
		}
		fmt.Fprintf(&b, "%d. %s\n", i+1, strings.Join(parts, "，"))
	}
	if extra > 0 {
		fmt.Fprintf(&b, "……还有 %d 条未列出。\n", extra)
	}
	if payload.Data.HasMore {
		b.WriteString("这张表还有未读完的记录。\n")
	}
	return strings.TrimSpace(b.String())
}

func formatRecordCell(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		s := strings.TrimSpace(x)
		if len(s) >= 10 && strings.Contains(s, "T") && s[4] == '-' && s[7] == '-' {
			return s[:10]
		}
		return s
	case float64:
		if x == float64(int64(x)) {
			return fmt.Sprintf("%d", int64(x))
		}
		return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", x), "0"), ".")
	case bool:
		if x {
			return "是"
		}
		return "否"
	case []any:
		var parts []string
		for _, item := range x {
			if s := formatRecordCell(item); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "、")
	case map[string]any:
		if name, ok := x["name"].(string); ok && strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name)
		}
		if text, ok := x["text"].(string); ok {
			return strings.TrimSpace(text)
		}
		return ""
	default:
		return ""
	}
}
