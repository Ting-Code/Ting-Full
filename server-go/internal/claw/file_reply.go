package claw

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

// ReplyFile 把本地文件上传到飞书，并作为文件或图片消息发回当前会话。
// 只用于当前对话，不发给其他人。
func (f *feishuReply) ReplyFile(ctx context.Context, to outboundFile) error {
	if f == nil || f.api == nil {
		return fmt.Errorf("飞书回复未配置")
	}
	name := safeFileName(to.Name)
	if name == "" {
		name = "file"
	}
	if len(to.Data) == 0 {
		return fmt.Errorf("文件是空的")
	}
	if len(to.Data) > maxDeliverFileBytes {
		return fmt.Errorf("文件太大")
	}

	var msg feishuMessage
	var err error
	if to.IsImage {
		msg, err = f.buildImageMessage(ctx, to.Data)
	} else {
		msg, err = f.buildFileMessage(ctx, name, to.Data)
	}
	if err != nil {
		return err
	}
	uuid := to.MessageID
	if uuid == "" {
		uuid = "file-" + randomHex(8)
	} else {
		uuid = uuid + "-f-" + randomHex(4)
	}
	if postToChat(to.ChatType, to.ChatID) || (to.MessageID == "" && to.ChatID != "") {
		if to.ChatID == "" {
			return fmt.Errorf("缺少会话")
		}
		return f.sendChat(ctx, to.ChatID, uuid, msg)
	}
	if to.MessageID == "" {
		return fmt.Errorf("缺少要回复的消息")
	}
	return f.replyMessage(ctx, to.MessageID, uuid, msg)
}

func (f *feishuReply) buildImageMessage(ctx context.Context, data []byte) (feishuMessage, error) {
	resp, err := f.api.Im.Image.Create(ctx, larkim.NewCreateImageReqBuilder().
		Body(larkim.NewCreateImageReqBodyBuilder().
			ImageType("message").
			Image(bytes.NewReader(data)).
			Build()).
		Build())
	if err != nil {
		return feishuMessage{}, fmt.Errorf("上传图片失败")
	}
	if resp == nil || !resp.Success() || resp.Data == nil || resp.Data.ImageKey == nil || strings.TrimSpace(*resp.Data.ImageKey) == "" {
		return feishuMessage{}, fmt.Errorf("上传图片失败")
	}
	content, err := json.Marshal(map[string]string{"image_key": *resp.Data.ImageKey})
	if err != nil {
		return feishuMessage{}, fmt.Errorf("编码图片消息失败")
	}
	return feishuMessage{MsgType: larkim.MsgTypeImage, Content: string(content)}, nil
}

func (f *feishuReply) buildFileMessage(ctx context.Context, name string, data []byte) (feishuMessage, error) {
	fileType := feishuUploadFileType(name)
	resp, err := f.api.Im.File.Create(ctx, larkim.NewCreateFileReqBuilder().
		Body(larkim.NewCreateFileReqBodyBuilder().
			FileType(fileType).
			FileName(name).
			File(bytes.NewReader(data)).
			Build()).
		Build())
	if err != nil {
		return feishuMessage{}, fmt.Errorf("上传文件失败")
	}
	if resp == nil || !resp.Success() || resp.Data == nil || resp.Data.FileKey == nil || strings.TrimSpace(*resp.Data.FileKey) == "" {
		code, msg := 0, ""
		if resp != nil {
			code, msg = resp.Code, resp.Msg
		}
		return feishuMessage{}, fmt.Errorf("上传文件失败 code=%d msg=%s", code, msg)
	}
	content, err := json.Marshal(map[string]string{"file_key": *resp.Data.FileKey})
	if err != nil {
		return feishuMessage{}, fmt.Errorf("编码文件消息失败")
	}
	return feishuMessage{MsgType: larkim.MsgTypeFile, Content: string(content)}, nil
}

// ReplyFile：网页等待中的请求不经飞书发文件；飞书会话转给飞书实现。
func (m *muxReplier) ReplyFile(ctx context.Context, to outboundFile) error {
	if to.ChatType == webChatType {
		return nil
	}
	if m.feishu == nil {
		return fmt.Errorf("无回复渠道")
	}
	sender, ok := m.feishu.(fileSender)
	if !ok || sender == nil {
		return fmt.Errorf("当前渠道不能发文件")
	}
	return sender.ReplyFile(ctx, to)
}
