package claw

import (
	"context"
	"encoding/json"
	"fmt"

	lark "github.com/larksuite/oapi-sdk-go/v3"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

// outbound 是一条要发回飞书的文字。单聊走回复接口；群聊发到会话本身。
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

func (f *feishuReply) ReplyText(ctx context.Context, to outbound) error {
	content, err := textContent(to.Text)
	if err != nil {
		return err
	}
	if postToChat(to.ChatType, to.ChatID) {
		return f.sendChat(ctx, to.ChatID, to.MessageID, content)
	}
	return f.replyMessage(ctx, to.MessageID, content)
}

// postToChat 为真时往群会话发普通消息。单聊保持回复接口，避免改掉已经在用的私聊回复。
// 当前回复接口没有打开 reply_in_thread；私聊里的「1 条回复」是飞书给回复关系的展示。
// 群里改发普通消息，两位成员都能在会话里直接看到。
func postToChat(chatType, chatID string) bool {
	return chatType == "group" && chatID != ""
}

func (f *feishuReply) replyMessage(ctx context.Context, messageID, content string) error {
	resp, err := f.api.Im.Message.Reply(ctx, larkim.NewReplyMessageReqBuilder().
		MessageId(messageID).
		Body(larkim.NewReplyMessageReqBodyBuilder().
			MsgType(larkim.MsgTypeText).
			Content(content).
			ReplyInThread(false).
			Uuid(messageID).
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

func (f *feishuReply) sendChat(ctx context.Context, chatID, messageID, content string) error {
	resp, err := f.api.Im.Message.Create(ctx, larkim.NewCreateMessageReqBuilder().
		ReceiveIdType("chat_id").
		Body(larkim.NewCreateMessageReqBodyBuilder().
			ReceiveId(chatID).
			MsgType(larkim.MsgTypeText).
			Content(content).
			Uuid(messageID).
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
