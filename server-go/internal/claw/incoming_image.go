package claw

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	lark "github.com/larksuite/oapi-sdk-go/v3"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

const maxIncomingImageBytes = 4 << 20

func imageDataURL(data []byte) (string, bool) {
	if len(data) == 0 || len(data) > maxIncomingImageBytes {
		return "", false
	}
	kind := http.DetectContentType(data)
	switch kind {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
	default:
		return "", false
	}
	return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data), true
}

func feishuImageKeys(messageType, content string) []string {
	switch strings.TrimSpace(messageType) {
	case "image":
		var body struct {
			ImageKey string `json:"image_key"`
		}
		if json.Unmarshal([]byte(content), &body) == nil && body.ImageKey != "" {
			return []string{body.ImageKey}
		}
	case "post":
		return postImageKeys(content)
	}
	return nil
}

func postImageKeys(content string) []string {
	var body postBody
	if json.Unmarshal([]byte(content), &body) != nil {
		return nil
	}
	var keys []string
	collect := func(p *postBody) {
		if p == nil {
			return
		}
		for _, para := range p.Content {
			for _, el := range para {
				if el.Tag == "img" && el.ImageKey != "" {
					keys = append(keys, el.ImageKey)
				}
			}
		}
	}
	collect(&body)
	collect(body.ZhCN)
	collect(body.EnUS)
	if len(keys) > 3 {
		keys = keys[:3]
	}
	return keys
}

func (b *Bot) downloadFeishuImage(ctx context.Context, messageID, imageKey string) ([]byte, error) {
	api := lark.NewClient(b.cfg.FeishuAppID, b.cfg.FeishuAppSecret, lark.WithOpenBaseUrl(b.cfg.Domain))
	resp, err := api.Im.MessageResource.Get(ctx, larkim.NewGetMessageResourceReqBuilder().
		MessageId(messageID).
		FileKey(imageKey).
		Type("image").
		Build())
	if err != nil {
		return nil, err
	}
	if resp == nil || !resp.Success() || resp.File == nil {
		return nil, errString("下载图片失败")
	}
	return io.ReadAll(io.LimitReader(resp.File, maxIncomingImageBytes+1))
}

func imageList(image string) []string {
	if image == "" {
		return nil
	}
	return []string{image}
}

// normalizeIncomingImage 接受 data URL 或纯 base64，校验是模型支持的图片格式。
func normalizeIncomingImage(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	payload := raw
	if i := strings.Index(raw, ","); strings.HasPrefix(raw, "data:") && i >= 0 {
		payload = raw[i+1:]
	}
	if len(payload) > base64.StdEncoding.EncodedLen(maxIncomingImageBytes)+4 {
		return "", false
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(payload)
		if err != nil {
			return "", false
		}
	}
	return imageDataURL(data)
}
