package claw

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	lark "github.com/larksuite/oapi-sdk-go/v3"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

// outbound 是一条要发回飞书的文字。单聊走回复接口；群聊发到会话本身。
// Text 是助理核心给出的渠道无关回复（可能含 Markdown）；用哪种飞书消息类型由本文件决定。
type outbound struct {
	MessageID string
	ChatID    string
	ChatType  string
	Text      string
}

type replier interface {
	ReplyText(ctx context.Context, to outbound) error
}

type feishuReply struct {
	api *lark.Client
}

func newFeishuReply(cfg Config) *feishuReply {
	return &feishuReply{
		api: lark.NewClient(cfg.FeishuAppID, cfg.FeishuAppSecret, lark.WithOpenBaseUrl(cfg.Domain)),
	}
}

// feishuMessage 是一种飞书消息：类型加上已编码的 content。
type feishuMessage struct {
	MsgType string
	Content string
}

// ReplyText 按内容选择飞书消息格式：
//   - 普通短文字用 text；
//   - 含 Markdown 结构（标题、加粗、列表、表格、代码、引用等）用富文本 post 的 md 标签渲染。
//
// post 发送失败时退回可读的纯文本，避免整条回复丢失。
func (f *feishuReply) ReplyText(ctx context.Context, to outbound) error {
	to.Text = f.prepareFeishuImages(ctx, to.Text)
	primary, err := chooseFeishuMessage(to.Text)
	if err != nil {
		return err
	}
	err = f.deliver(ctx, to, primary, to.MessageID)
	if err == nil || primary.MsgType == larkim.MsgTypeText {
		return err
	}
	fallback, ferr := textMessage(readableText(to.Text))
	if ferr != nil {
		return err
	}
	if ferr := f.deliver(ctx, to, fallback, to.MessageID+"-t"); ferr != nil {
		return fmt.Errorf("%v；改发文本也失败：%v", err, ferr)
	}
	return nil
}

func (f *feishuReply) deliver(ctx context.Context, to outbound, m feishuMessage, uuid string) error {
	if postToChat(to.ChatType, to.ChatID) {
		return f.sendChat(ctx, to.ChatID, uuid, m)
	}
	return f.replyMessage(ctx, to.MessageID, uuid, m)
}

// postToChat 为真时往群会话发普通消息。单聊保持回复接口，避免改掉已经在用的私聊回复。
// 当前回复接口没有打开 reply_in_thread；私聊里的「1 条回复」是飞书给回复关系的展示。
// 群里改发普通消息，两位成员都能在会话里直接看到。
func postToChat(chatType, chatID string) bool {
	return chatType == "group" && chatID != ""
}

func (f *feishuReply) replyMessage(ctx context.Context, messageID, uuid string, m feishuMessage) error {
	resp, err := f.api.Im.Message.Reply(ctx, larkim.NewReplyMessageReqBuilder().
		MessageId(messageID).
		Body(larkim.NewReplyMessageReqBodyBuilder().
			MsgType(m.MsgType).
			Content(m.Content).
			ReplyInThread(false).
			Uuid(uuid).
			Build()).
		Build())
	if err != nil {
		return fmt.Errorf("飞书回复请求失败")
	}
	if resp == nil || !resp.Success() {
		code, msg := 0, ""
		if resp != nil {
			code, msg = resp.Code, resp.Msg
		}
		return fmt.Errorf("飞书回复失败 code=%d msg=%s", code, msg)
	}
	return nil
}

func (f *feishuReply) sendChat(ctx context.Context, chatID, uuid string, m feishuMessage) error {
	resp, err := f.api.Im.Message.Create(ctx, larkim.NewCreateMessageReqBuilder().
		ReceiveIdType("chat_id").
		Body(larkim.NewCreateMessageReqBodyBuilder().
			ReceiveId(chatID).
			MsgType(m.MsgType).
			Content(m.Content).
			Uuid(uuid).
			Build()).
		Build())
	if err != nil {
		return fmt.Errorf("飞书发消息请求失败")
	}
	if resp == nil || !resp.Success() {
		code, msg := 0, ""
		if resp != nil {
			code, msg = resp.Code, resp.Msg
		}
		return fmt.Errorf("飞书发消息失败 code=%d msg=%s", code, msg)
	}
	return nil
}

func textContent(text string) (string, error) {
	b, err := json.Marshal(struct {
		Text string `json:"text"`
	}{Text: text})
	if err != nil {
		return "", fmt.Errorf("回复内容无法编码")
	}
	return string(b), nil
}

func textMessage(text string) (feishuMessage, error) {
	c, err := textContent(text)
	if err != nil {
		return feishuMessage{}, err
	}
	return feishuMessage{MsgType: larkim.MsgTypeText, Content: c}, nil
}

// postMarkdownContent 生成富文本 post 内容：一个独立段落，只放一个 md 标签。
func postMarkdownContent(md string) (string, error) {
	type el struct {
		Tag  string `json:"tag"`
		Text string `json:"text"`
	}
	body := map[string]any{
		"zh_cn": map[string]any{
			"content": [][]el{{{Tag: "md", Text: md}}},
		},
	}
	out, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("回复内容无法编码")
	}
	return string(out), nil
}

func chooseFeishuMessage(text string) (feishuMessage, error) {
	if !hasMarkdownStructure(text) {
		return textMessage(text)
	}
	c, err := postMarkdownContent(normalizeMarkdownForFeishu(text))
	if err != nil {
		return feishuMessage{}, err
	}
	return feishuMessage{MsgType: larkim.MsgTypePost, Content: c}, nil
}

var (
	mdHeadingRe = regexp.MustCompile(`(?m)^\s{0,3}#{1,6}\s+\S`)
	mdListRe    = regexp.MustCompile(`(?m)^\s*(?:[-*+]|\d{1,9}[.)])\s+\S`)
	mdQuoteRe   = regexp.MustCompile(`(?m)^\s{0,3}>\s?\S`)
	mdHRRe      = regexp.MustCompile(`(?m)^\s{0,3}(?:(?:-\s*){3,}|(?:\*\s*){3,}|(?:_\s*){3,})$`)
	mdTableSep  = regexp.MustCompile(`(?m)^\s*\|?\s*:?-{3,}:?\s*(?:\|\s*:?-{3,}:?\s*)+\|?\s*$`)
	mdBoldRe    = regexp.MustCompile(`\*\*[^*\n]+\*\*|__[^_\n]+__`)
	mdStrikeRe  = regexp.MustCompile(`~~[^~\n]+~~`)
	mdLinkRe    = regexp.MustCompile(`!??\[[^\]\n]*\]\([^)\s]+\)`)
	mdCodeRe    = regexp.MustCompile("```|`[^`\n]+`")
)

// hasMarkdownStructure 判断回复里是否有需要渲染的 Markdown 写法。
// 普通句子、确认提示这类纯文字返回 false，继续用 text 发送。
func hasMarkdownStructure(text string) bool {
	for _, re := range []*regexp.Regexp{mdHeadingRe, mdListRe, mdQuoteRe, mdHRRe, mdTableSep, mdBoldRe, mdStrikeRe, mdLinkRe, mdCodeRe} {
		if re.MatchString(text) {
			return true
		}
	}
	return false
}

func isTableLine(line string) bool {
	return strings.Contains(line, "|") && strings.TrimSpace(line) != ""
}

// normalizeMarkdownForFeishu 在表格前后补空行。飞书 md 标签要求表格前后有空行，
// 否则后面的内容可能被并进表格。代码块里的内容不动。
func normalizeMarkdownForFeishu(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var out []string
	inFence := false
	inTable := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			out = append(out, line)
			continue
		}
		if inFence {
			out = append(out, line)
			continue
		}
		if !inTable && i+1 < len(lines) && isTableLine(line) && mdTableSep.MatchString(lines[i+1]) {
			if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
				out = append(out, "")
			}
			inTable = true
		} else if inTable {
			if !isTableLine(line) {
				inTable = false
				if strings.TrimSpace(line) != "" {
					out = append(out, "")
				}
			}
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

var (
	plainFenceRe   = regexp.MustCompile("(?m)^\\s{0,3}```[^\n]*\n?")
	plainHeadingRe = regexp.MustCompile(`(?m)^(\s{0,3})#{1,6}\s+`)
	plainBoldRe    = regexp.MustCompile(`\*\*([^*\n]+)\*\*|__([^_\n]+)__`)
	plainStrikeRe  = regexp.MustCompile(`~~([^~\n]+)~~`)
	plainImageRe   = regexp.MustCompile(`!\[([^\]\n]*)\]\([^)\s]+\)`)
	plainLinkRe    = regexp.MustCompile(`\[([^\]\n]+)\]\(([^)\s]+)\)`)
	plainCodeRe    = regexp.MustCompile("`([^`\n]+)`")
	plainTaskRe    = regexp.MustCompile(`(?m)^(\s*[-*+]\s+)\[([ xX])\]\s+`)
)

// readableText 在富文本发送失败、退回纯文本时，去掉 Markdown 标记，让内容仍然可读。
func readableText(text string) string {
	s := plainFenceRe.ReplaceAllString(text, "")
	s = plainHeadingRe.ReplaceAllString(s, "$1")
	s = plainImageRe.ReplaceAllString(s, "$1")
	s = plainLinkRe.ReplaceAllString(s, "$1（$2）")
	s = plainBoldRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := plainBoldRe.FindStringSubmatch(m)
		if sub[1] != "" {
			return sub[1]
		}
		return sub[2]
	})
	s = plainStrikeRe.ReplaceAllString(s, "$1")
	s = plainCodeRe.ReplaceAllString(s, "$1")
	s = plainTaskRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := plainTaskRe.FindStringSubmatch(m)
		if strings.EqualFold(sub[2], "x") {
			return sub[1] + "☑ "
		}
		return sub[1] + "☐ "
	})
	lines := strings.Split(s, "\n")
	kept := lines[:0]
	for _, line := range lines {
		if mdTableSep.MatchString(line) {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}
