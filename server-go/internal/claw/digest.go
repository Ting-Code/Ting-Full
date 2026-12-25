package claw

import (
	"strings"
	"unicode/utf8"
)

const (
	// maxDigestRunes 限制会话摘要总长度，避免超长历史把提示词撑大。
	maxDigestRunes = 1200
	// maxDigestLineRunes 每条被折叠消息在摘要里最多保留的字数。
	maxDigestLineRunes = 100
)

// distillMessages 把即将丢掉的对话压成短摘要。不做额外模型调用：
// 只保留用户/助理正文的截断要点，去掉工具标记、文件路径和疑似密钥。
func distillMessages(msgs []chatMessage) string {
	var lines []string
	for _, m := range msgs {
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		content := strings.TrimSpace(m.Content)
		if content == "" {
			continue
		}
		switch m.Role {
		case "user":
			content = stripHistoryFilePaths(content)
		case "assistant":
			content = stripToolMarkup(content)
			content = stripHistoryActionNote(content)
		}
		content = strings.Join(strings.Fields(strings.TrimSpace(content)), " ")
		if content == "" {
			continue
		}
		if looksSecret(content) || looksLikePromptInjection(content) {
			content = "（已省略敏感或指令类内容）"
		}
		content = truncateDigestLine(content, maxDigestLineRunes)
		label := "用户"
		if m.Role == "assistant" {
			label = "助理"
		}
		lines = append(lines, label+"："+content)
	}
	return strings.Join(lines, "\n")
}

// mergeDigest 把旧摘要与新折叠内容合并，并截到 maxDigestRunes。
// 超长时丢弃更早的行，保留较新的摘要。
func mergeDigest(old, newly string) string {
	old = strings.TrimSpace(old)
	newly = strings.TrimSpace(newly)
	if newly == "" {
		return capDigest(old)
	}
	if old == "" {
		return capDigest(newly)
	}
	return capDigest(old + "\n" + newly)
}

func capDigest(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxDigestRunes {
		return s
	}
	lines := strings.Split(s, "\n")
	for len(lines) > 1 && utf8.RuneCountInString(strings.Join(lines, "\n")) > maxDigestRunes {
		lines = lines[1:]
	}
	out := strings.Join(lines, "\n")
	if utf8.RuneCountInString(out) <= maxDigestRunes {
		return out
	}
	rs := []rune(out)
	return string(rs[len(rs)-maxDigestRunes:])
}

func truncateDigestLine(s string, max int) string {
	rs := []rune(s)
	if len(rs) <= max {
		return s
	}
	if max < 2 {
		return string(rs[:max])
	}
	return string(rs[:max-1]) + "…"
}
