package claw

import (
	"context"
	"strings"
	"time"

	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

// feishuIncoming 是飞书 im.message.receive_v1 事件里抽出的字段。
// 只在本文件使用；进入助理核心前会转成 Message。
type feishuIncoming struct {
	openID      string
	senderType  string
	messageID   string
	chatID      string
	chatType    string
	messageType string
	content     string
	mentions    []Mention
}

// OnMessage 是飞书渠道适配：鉴权、去重后转成 Message，交给 Bot.Accept。
// 不在允许名单里的人直接忽略，不调用模型。
func (b *Bot) OnMessage(_ context.Context, event *larkim.P2MessageReceiveV1) error {
	in, ok := parseFeishuEvent(event)
	if !ok {
		return nil
	}
	if in.senderType != "user" {
		b.log.Debug("忽略非用户消息", "sender_type", in.senderType, "message_id", in.messageID)
		return nil
	}
	if !b.cfg.Allows(in.openID) {
		b.log.Info("忽略未授权消息", "open_id", in.openID, "message_id", in.messageID, "chat_type", in.chatType, "allowed", b.cfg.AllowedCount())
		return nil
	}
	if in.messageID == "" {
		b.log.Warn("消息缺少 message_id")
		return nil
	}
	if !b.dedup.First(in.messageID, time.Now()) {
		b.log.Info("忽略重复消息", "message_id", in.messageID)
		return nil
	}
	if b.base.Err() != nil {
		return nil
	}
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		defer func() {
			if r := recover(); r != nil {
				b.log.Error("处理消息异常", "message_id", in.messageID, "err", r)
			}
		}()
		// Extract 放在 goroutine 内，与拆分前调度一致，避免连发时更容易撞上单飞信号量。
		kind, text := Extract(in.messageType, in.content, in.mentions)
		var images []string
		if keys := feishuImageKeys(in.messageType, in.content); len(keys) > 0 {
			for _, key := range keys {
				data, err := b.downloadFeishuImage(context.Background(), in.messageID, key)
				if err != nil {
					b.log.Info("下载用户图片失败", "message_id", in.messageID, "err", b.cfg.Redact(err.Error()))
					continue
				}
				if url, ok := imageDataURL(data); ok {
					images = append(images, url)
				}
			}
			if len(images) > 0 {
				kind = KindOK
				if strings.TrimSpace(text) == "" {
					text = "请看这张图片。"
				}
			}
		}
		var files []IncomingFile
		if key, name, ok := feishuFileRef(in.messageType, in.content); ok {
			data, err := b.downloadFeishuFile(context.Background(), in.messageID, key)
			if err != nil {
				b.log.Info("下载用户文件失败", "message_id", in.messageID, "err", b.cfg.Redact(err.Error()))
				kind = KindOK
				text = "（用户发来了文件「" + safeFileName(name) + "」，但下载失败了。请直接告诉用户文件没有收到，请稍后再发一次。）"
			} else if len(data) > maxIncomingFileBytes {
				kind = KindOK
				text = "（用户发来了文件「" + safeFileName(name) + "」，但文件超过 8MB，没有读取。请直接告诉用户文件太大。）"
			} else {
				files = append(files, IncomingFile{Name: name, Data: data})
				kind = KindOK
				if strings.TrimSpace(text) == "" {
					text = "请看我发的文件。"
				}
			}
		}
		b.Accept(Message{
			UserID:    in.openID,
			SessionID: in.chatID,
			MessageID: in.messageID,
			ChatType:  in.chatType,
			Text:      text,
			Kind:      kind,
			Images:    images,
			Files:     files,
		})
	}()
	return nil
}

func parseFeishuEvent(event *larkim.P2MessageReceiveV1) (feishuIncoming, bool) {
	if event == nil || event.Event == nil || event.Event.Message == nil {
		return feishuIncoming{}, false
	}
	msg := event.Event.Message
	in := feishuIncoming{
		messageID:   deref(msg.MessageId),
		chatID:      deref(msg.ChatId),
		chatType:    deref(msg.ChatType),
		messageType: deref(msg.MessageType),
		content:     deref(msg.Content),
	}
	if event.Event.Sender != nil {
		in.senderType = deref(event.Event.Sender.SenderType)
		if event.Event.Sender.SenderId != nil {
			in.openID = deref(event.Event.Sender.SenderId.OpenId)
		}
	}
	for _, m := range msg.Mentions {
		if m == nil {
			continue
		}
		in.mentions = append(in.mentions, Mention{Key: deref(m.Key), Name: deref(m.Name)})
	}
	return in, true
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
