package claw

import (
	"context"
	"encoding/json"
	"fmt"

	lark "github.com/larksuite/oapi-sdk-go/v3"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

type replier interface {
	ReplyText(ctx context.Context, messageID, text string) error
}

type feishuReply struct {
	api *lark.Client
}

func newFeishuReply(cfg Config) *feishuReply {
	return &feishuReply{
		api: lark.NewClient(cfg.FeishuAppID, cfg.FeishuAppSecret, lark.WithOpenBaseUrl(cfg.Domain)),
	}
}

func (f *feishuReply) ReplyText(ctx context.Context, messageID, text string) error {
	content, err := textContent(text)
	if err != nil {
		return err
	}
	resp, err := f.api.Im.Message.Reply(ctx, larkim.NewReplyMessageReqBuilder().
		MessageId(messageID).
		Body(larkim.NewReplyMessageReqBodyBuilder().
			MsgType(larkim.MsgTypeText).
			Content(content).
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

func textContent(text string) (string, error) {
	b, err := json.Marshal(struct {
		Text string `json:"text"`
	}{Text: text})
	if err != nil {
		return "", fmt.Errorf("回复内容无法编码")
	}
	return string(b), nil
}
