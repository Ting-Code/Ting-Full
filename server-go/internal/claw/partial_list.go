package claw

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	replyPartialDocListEmpty = "已经用搜索或列表查过，目前在权限范围内没有列出可展示的文档名称。若你有具体名字或链接，发给我再查。"
	maxPartialDocTitles      = 20
)

// stripCLIHelpAppendix 去掉工具失败结果里附带的 CLI --help 原文。
// 帮助文本只给模型修正参数用；写进用户可见回复或历史时要去掉。
func stripCLIHelpAppendix(s string) string {
	const marker = "\n\n这条命令的 --help"
	if i := strings.Index(s, marker); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

// sanitizeToolNoteForHistory 整理写入短期历史的工具摘录：去掉 help 原文并截断。
func sanitizeToolNoteForHistory(s string) string {
	s = stripCLIHelpAppendix(s)
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return truncateRunes(s, maxReflectToolRunes)
}

func sanitizeNotesForHistory(notes []string) []string {
	if len(notes) == 0 {
		return nil
	}
	out := make([]string, 0, len(notes))
	for _, n := range notes {
		if clean := sanitizeToolNoteForHistory(n); clean != "" {
			out = append(out, clean)
		}
	}
	return out
}

func toolResultFailed(content string) bool {
	s := strings.TrimSpace(content)
	if s == "" {
		return true
	}
	prefixes := []string{"执行失败", "参数错误", "拒绝", "未知工具", "长期记忆工具不可用"}
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return strings.Contains(s, "bad_args")
}

// isDocListingArgs 判断是否为文档/知识库的搜索或列表命令（不含 --help）。
func isDocListingArgs(args []string) bool {
	if hasHelpFlag(args) || isDocQuery(args) {
		return false
	}
	path := commandPath(args)
	if len(path) < 2 {
		return false
	}
	domain, cmd := path[0], strings.TrimPrefix(path[1], "+")
	switch domain {
	case "drive", "docs", "wiki", "docx":
		if strings.Contains(cmd, "search") || strings.Contains(cmd, "list") {
			return true
		}
		if cmd == "spaces" || cmd == "space-list" {
			return true
		}
	}
	return false
}

func usableListTitle(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	n := utf8.RuneCountInString(s)
	if n > 80 || n < 1 {
		return false
	}
	if strings.HasPrefix(s, "ou_") || strings.HasPrefix(s, "oc_") || strings.HasPrefix(s, "om_") ||
		strings.HasPrefix(s, "wiki_") || strings.HasPrefix(s, "doc_") {
		return false
	}
	// 纯长数字或长 token 多半是 ID，不当作标题。
	onlyID := true
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			continue
		}
		onlyID = false
		break
	}
	if onlyID && n >= 16 {
		return false
	}
	if onlyID && n >= 10 {
		allDigit := true
		for _, r := range s {
			if r < '0' || r > '9' {
				allDigit = false
				break
			}
		}
		if allDigit {
			return false
		}
	}
	return true
}

func cleanHighlightTitle(s string) string {
	s = strings.ReplaceAll(s, "<h>", "")
	s = strings.ReplaceAll(s, "</h>", "")
	s = html.UnescapeString(s)
	return strings.TrimSpace(s)
}

func extractListTitles(content string) []string {
	titles, _ := extractListTitlesParsed(content)
	return titles
}

// extractListTitlesParsed 返回标题，以及这份输出是否被识别成搜索/列表结果。
// 识别失败时不要把「没解析出标题」说成权限内没有文档。
func extractListTitlesParsed(content string) ([]string, bool) {
	content = stripCLIHelpAppendix(content)
	content = strings.TrimSpace(content)
	if content == "" || toolResultFailed(content) {
		return nil, false
	}
	var v any
	if err := json.Unmarshal([]byte(content), &v); err == nil {
		var out []string
		walkListTitles(v, &out)
		return out, true
	}
	if titles, ok := extractTableTitles(content); ok {
		return titles, true
	}
	return nil, false
}

func walkListTitles(v any, out *[]string) {
	switch t := v.(type) {
	case map[string]any:
		if crossTenantResult(t) {
			return
		}
		for _, key := range []string{"title", "name", "file_name", "doc_name", "node_name", "space_name", "title_highlighted"} {
			if s, ok := t[key].(string); ok {
				s = cleanHighlightTitle(s)
				if usableListTitle(s) {
					*out = append(*out, s)
				}
			}
		}
		for _, child := range t {
			walkListTitles(child, out)
		}
	case []any:
		for _, child := range t {
			walkListTitles(child, out)
		}
	}
}

func crossTenantResult(t map[string]any) bool {
	meta, _ := t["result_meta"].(map[string]any)
	if meta == nil {
		return false
	}
	cross, _ := meta["is_cross_tenant"].(bool)
	return cross
}

type tableCol struct {
	start int
	end   int
}

func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		w += runeDisplayWidth(r)
	}
	return w
}

func runeDisplayWidth(r rune) int {
	if r == '\t' {
		return 4
	}
	// 表格按终端显示宽度对齐。汉字之外，「」。“” 这类全角标点也占两列。
	switch {
	case r >= 0x1100 && r <= 0x115F,
		r >= 0x2E80 && r <= 0xA4CF,
		r >= 0xAC00 && r <= 0xD7A3,
		r >= 0xF900 && r <= 0xFAFF,
		r >= 0xFE10 && r <= 0xFE19,
		r >= 0xFE30 && r <= 0xFE6F,
		r >= 0xFF00 && r <= 0xFF60,
		r >= 0xFFE0 && r <= 0xFFE6,
		r >= 0x20000 && r <= 0x3FFFD:
		return 2
	}
	return 1
}

func tableColumns(sep string) []tableCol {
	var cols []tableCol
	col := 0
	start := -1
	for _, r := range sep {
		w := runeDisplayWidth(r)
		if r == '─' {
			if start < 0 {
				start = col
			}
		} else if start >= 0 {
			cols = append(cols, tableCol{start: start, end: col})
			start = -1
		}
		col += w
	}
	if start >= 0 {
		cols = append(cols, tableCol{start: start, end: col})
	}
	return cols
}

func sliceDisplay(s string, col tableCol) string {
	var b strings.Builder
	pos := 0
	for _, r := range s {
		w := runeDisplayWidth(r)
		next := pos + w
		if next > col.start && pos < col.end {
			b.WriteRune(r)
		}
		pos = next
		if pos >= col.end && col.end > 0 {
			// keep scanning; later columns are irrelevant for this slice
		}
	}
	return strings.TrimSpace(b.String())
}

func headerName(header string, col tableCol) string {
	return sliceDisplay(header, col)
}

func extractTableTitles(content string) ([]string, bool) {
	lines := strings.Split(content, "\n")
	if len(lines) < 2 {
		return nil, false
	}
	header := lines[0]
	sep := lines[1]
	if !strings.Contains(sep, "─") {
		return nil, false
	}
	cols := tableColumns(sep)
	if len(cols) == 0 {
		return nil, false
	}
	titleIdx, crossIdx := -1, -1
	for i, col := range cols {
		name := headerName(header, col)
		if strings.Contains(name, "title_highlighted") || name == "title" || strings.HasSuffix(name, ".title") {
			titleIdx = i
		}
		if strings.Contains(name, "is_cross_tenant") {
			crossIdx = i
		}
	}
	if titleIdx < 0 {
		return nil, false
	}
	var out []string
	for _, row := range lines[2:] {
		if strings.TrimSpace(row) == "" {
			continue
		}
		if crossIdx >= 0 && strings.EqualFold(sliceDisplay(row, cols[crossIdx]), "true") {
			continue
		}
		title := cleanHighlightTitle(sliceDisplay(row, cols[titleIdx]))
		if usableListTitle(title) {
			out = append(out, title)
		}
	}
	return out, true
}

// partialDocListReply 在工具轮数或时间不够时，用本轮已成功的文档搜索/列表结果拼可读清单。
// 没有可用列表结果时返回空串，由调用方继续用「步骤太多」提示。
func partialDocListReply(msgs []chatMessage) string {
	var titles []string
	seen := map[string]bool{}
	foundListing := false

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
			if err != nil || !isDocListingArgs(args) {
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
			titlesHere, parsed := extractListTitlesParsed(content)
			if !parsed {
				continue
			}
			foundListing = true
			for _, title := range titlesHere {
				if seen[title] {
					continue
				}
				seen[title] = true
				titles = append(titles, title)
			}
		}
	}

	if !foundListing {
		return ""
	}
	if len(titles) == 0 {
		return replyPartialDocListEmpty
	}
	show := titles
	extra := 0
	if len(show) > maxPartialDocTitles {
		extra = len(show) - maxPartialDocTitles
		show = show[:maxPartialDocTitles]
	}
	var b strings.Builder
	b.WriteString("根据已经查到的结果，目前能看到这些文档或页面：\n")
	for i, title := range show {
		fmt.Fprintf(&b, "%d. %s\n", i+1, title)
	}
	if extra > 0 {
		fmt.Fprintf(&b, "……还有 %d 项未列出。\n", extra)
	}
	b.WriteString("\n完整内容还没来得及读完；要看某一篇，直接告诉我名字即可。")
	return strings.TrimSpace(b.String())
}

// replyWhenToolsExhausted 轮数用尽（或模型超时）时的用户回复：有列表结果就先列，否则用通用提示。
func replyWhenToolsExhausted(msgs []chatMessage) string {
	if partial := partialResultReply(msgs); partial != "" {
		return partial
	}
	return replyToolRoundsExhausted
}

// partialResultReply 返回本轮已经查到的文档列表或表格记录；都没有时返回空串。
func partialResultReply(msgs []chatMessage) string {
	if partial := partialDocListReply(msgs); partial != "" {
		return partial
	}
	return partialRecordListReply(msgs)
}
