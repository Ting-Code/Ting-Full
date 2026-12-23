// Package agent 把已登录用户的网页对话转发到独立进程 ting-claw 的本机接口。
// 助理核心仍在 claw 进程里；网站只做鉴权与代理，不内嵌模型循环。
package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"ting/server/internal/httpx"
	"ting/server/internal/security"
)

type Service struct {
	base   string
	token  string
	client *http.Client
}

func New(baseURL, token string) *Service {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	token = strings.TrimSpace(token)
	if baseURL == "" {
		return nil
	}
	return &Service{
		base:  baseURL,
		token: token,
		client: &http.Client{
			Timeout: 180 * time.Second,
		},
	}
}

type chatReq struct {
	Text string `json:"text"`
}

type chatResp struct {
	Reply        string `json:"reply"`
	NeedsConfirm bool   `json:"needsConfirm"`
}

type clawReq struct {
	Text      string `json:"text"`
	SessionID string `json:"session_id"`
}

type clawResp struct {
	Reply        string `json:"reply"`
	NeedsConfirm bool   `json:"needs_confirm"`
}

// Chat 转发一条用户消息到 claw，返回助理回复。
func (s *Service) Chat(_ http.ResponseWriter, r *http.Request) (any, error) {
	if s == nil || s.base == "" {
		return nil, httpx.Biz("个人助理未配置")
	}
	p := security.MustUser(r)
	var req chatReq
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	text := strings.TrimSpace(req.Text)
	var c httpx.Checker
	c.Required("text", text, "请输入内容")
	c.Check(utf8.RuneCountInString(text) <= 8000, "text", "内容太长，请缩短后再发")
	if err := c.Err(); err != nil {
		return nil, err
	}

	body, err := json.Marshal(clawReq{
		Text:      text,
		SessionID: fmt.Sprintf("web:%d", p.UserID),
	})
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, s.base+"/v1/chat", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if s.token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+s.token)
	}

	resp, err := s.client.Do(httpReq)
	if err != nil {
		return nil, httpx.Biz("个人助理暂时连不上，请稍后再试")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, httpx.Biz("个人助理响应读取失败")
	}
	switch resp.StatusCode {
	case http.StatusOK:
		var out clawResp
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, httpx.Biz("个人助理响应格式异常")
		}
		return chatResp{Reply: out.Reply, NeedsConfirm: out.NeedsConfirm}, nil
	case http.StatusUnauthorized:
		return nil, httpx.Biz("个人助理鉴权失败，请检查服务器配置")
	case http.StatusGatewayTimeout, http.StatusRequestTimeout:
		return nil, httpx.Biz("个人助理处理超时，请稍后再试")
	default:
		return nil, httpx.Biz(fmt.Sprintf("个人助理返回异常（%d）", resp.StatusCode))
	}
}
