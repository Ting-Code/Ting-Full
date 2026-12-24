package claw

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

const maxReplyImageBytes = 10 << 20

var mdImageRe = regexp.MustCompile(`!\[([^\]\n]*)\]\((https?://[^)\s]+)\)`)

// prepareFeishuImages 把回复里的 http(s) 图片上传到飞书，换成飞书能显示的图片标识。
// 网页仍使用原来的图片地址。上传失败时保留说明文字和原链接，不让整条回复丢失。
func (f *feishuReply) prepareFeishuImages(ctx context.Context, text string) string {
	if f == nil || !mdImageRe.MatchString(text) {
		return text
	}
	return mdImageRe.ReplaceAllStringFunc(text, func(match string) string {
		parts := mdImageRe.FindStringSubmatch(match)
		if len(parts) != 3 {
			return match
		}
		alt, rawURL := parts[1], parts[2]
		key, err := f.uploadRemoteImage(ctx, rawURL)
		if err != nil || key == "" {
			if strings.TrimSpace(alt) == "" {
				return rawURL
			}
			return alt + "（" + rawURL + "）"
		}
		return "![" + alt + "](" + key + ")"
	})
}

func (f *feishuReply) uploadRemoteImage(ctx context.Context, rawURL string) (string, error) {
	data, err := fetchPublicImage(ctx, rawURL)
	if err != nil {
		return "", err
	}
	resp, err := f.api.Im.Image.Create(ctx, larkim.NewCreateImageReqBuilder().
		Body(larkim.NewCreateImageReqBodyBuilder().
			ImageType("message").
			Image(bytes.NewReader(data)).
			Build()).
		Build())
	if err != nil {
		return "", err
	}
	if resp == nil || !resp.Success() || resp.Data == nil || resp.Data.ImageKey == nil {
		return "", fmt.Errorf("上传图片失败")
	}
	return *resp.Data.ImageKey, nil
}

func fetchPublicImage(ctx context.Context, rawURL string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, fmt.Errorf("图片地址不可用")
	}
	if err := rejectPrivateHost(u.Hostname()); err != nil {
		return nil, err
	}
	client := &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("图片跳转过多")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("图片地址不可用")
			}
			return rejectPrivateHost(req.URL.Hostname())
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("图片下载失败")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReplyImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > maxReplyImageBytes {
		return nil, fmt.Errorf("图片大小不合适")
	}
	kind := http.DetectContentType(data)
	if !strings.HasPrefix(kind, "image/") {
		return nil, fmt.Errorf("不是图片")
	}
	return data, nil
}

func rejectPrivateHost(host string) error {
	if strings.EqualFold(host, "localhost") {
		return fmt.Errorf("不下载内网图片")
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return err
	}
	for _, ip := range ips {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return fmt.Errorf("不下载内网图片")
		}
	}
	return nil
}
