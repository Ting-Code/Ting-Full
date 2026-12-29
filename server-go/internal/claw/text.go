package claw

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// Mention 是飞书文本里 @_user_n 占位对应的显示名。
type Mention struct {
	Key  string
	Name string
}

// TextKind 是从飞书消息里取出的结果。
type TextKind int

const (
	KindUnsupported TextKind = iota
	KindEmpty
	KindTooLong
	KindOK
)

// Extract 只取出用户写下的文字。图片、文件和其它类型不会交给模型。
func Extract(messageType, content string, mentions []Mention) (TextKind, string) {
	var text string
	switch strings.TrimSpace(messageType) {
	case "text":
		var body struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(content), &body); err != nil {
			return KindUnsupported, ""
		}
		text = applyMentions(body.Text, mentions)
	case "post":
		plain, ok := postText(content)
		if !ok {
			return KindUnsupported, ""
		}
		text = strings.TrimSpace(plain)
	default:
		return KindUnsupported, ""
	}
	if text == "" {
		return KindEmpty, ""
	}
	if len([]rune(text)) > maxInputRunes {
		return KindTooLong, ""
	}
	return KindOK, text
}

func applyMentions(text string, mentions []Mention) string {
	for _, m := range mentions {
		if !strings.HasPrefix(m.Key, "@_user_") {
			continue
		}
		repl := ""
		if m.Name != "" {
			repl = "@" + m.Name
		}
		text = strings.ReplaceAll(text, m.Key, repl)
	}
	return strings.TrimSpace(text)
}

type postBody struct {
	Title   string     `json:"title"`
	Content [][]postEl `json:"content"`
	ZhCN    *postBody  `json:"zh_cn"`
	EnUS    *postBody  `json:"en_us"`
}

type postEl struct {
	Tag      string `json:"tag"`
	Text     string `json:"text"`
	Href     string `json:"href"`
	UserName string `json:"user_name"`
	ImageKey string `json:"image_key"`
}

func postText(content string) (string, bool) {
	var body postBody
	if err := json.Unmarshal([]byte(content), &body); err != nil {
		return "", false
	}
	if text, n := renderPost(&body); n > 0 {
		return text, true
	}
	if text, n := renderPost(body.ZhCN); n > 0 {
		return text, true
	}
	if text, n := renderPost(body.EnUS); n > 0 {
		return text, true
	}
	return "", false
}

func renderPost(p *postBody) (string, int) {
	if p == nil {
		return "", 0
	}
	var lines []string
	n := 0
	if title := strings.TrimSpace(p.Title); title != "" {
		lines = append(lines, title)
		n++
	}
	for _, para := range p.Content {
		var b strings.Builder
		hit := false
		for _, el := range para {
			switch el.Tag {
			case "text", "code", "md":
				b.WriteString(el.Text)
				hit = true
				n++
			case "a":
				switch {
				case el.Text != "":
					b.WriteString(el.Text)
				case el.Href != "":
					b.WriteString(el.Href)
				default:
					continue
				}
				hit = true
				n++
			case "at":
				if el.UserName != "" {
					b.WriteString("@" + el.UserName)
					hit = true
					n++
				}
			}
		}
		if hit {
			lines = append(lines, b.String())
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n")), n
}

// outboundReply 发出前限制回复长度：保留开头与结尾，并尽量保住文末的交回文件标记。
func outboundReply(s string) string {
	if utf8.RuneCountInString(s) <= maxReplyRunes {
		return s
	}
	body := s
	tail := ""
	const marker = "已交回文件："
	if i := strings.LastIndex(body, marker); i >= 0 {
		// 文件标记通常在文末，整段保住，避免下载链接被截掉。
		tail = body[i:]
		body = strings.TrimRight(body[:i], "\n")
	}
	budget := maxReplyRunes - utf8.RuneCountInString(tail)
	if budget < 200 {
		budget = 200
	}
	if utf8.RuneCountInString(body) <= budget {
		if tail == "" {
			return body
		}
		return strings.TrimRight(body, "\n") + "\n\n" + tail
	}
	out := keepEnds(body, budget)
	if tail == "" {
		return out
	}
	return strings.TrimRight(out, "\n") + "\n\n" + tail
}

func truncateRunes(s string, max int) string {
	rs := []rune(s)
	if len(rs) <= max {
		return s
	}
	const suffix = "\n（回复过长，已截断）"
	keep := max - len([]rune(suffix))
	if keep < 1 {
		keep = 1
	}
	if keep > len(rs) {
		keep = len(rs)
	}
	return string(rs[:keep]) + suffix
}
