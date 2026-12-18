package claw

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Model 调用 OpenAI 兼容的 /chat/completions。请求里没有 tools。
type Model struct {
	cfg    Config
	url    string
	client *http.Client
}

func NewModel(cfg Config) (*Model, error) {
	endpoint, err := chatCompletionsURL(cfg.ModelBaseURL)
	if err != nil {
		return nil, err
	}
	timeout := cfg.ModelTimeout
	if timeout <= 0 {
		timeout = defaultModelTimeout
	}
	return &Model{
		cfg: cfg,
		url: endpoint,
		client: &http.Client{
			Timeout: timeout + 2*time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func chatCompletionsURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Scheme == "" {
		return "", errors.New("必须是完整的 http(s) 地址")
	}
	if u.User != nil {
		return "", errors.New("不要把密钥写进地址")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("不要带查询参数")
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !loopback(u.Hostname()) {
			return "", errors.New("非本机地址必须使用 https")
		}
	default:
		return "", errors.New("仅支持 http 或 https")
	}
	path := strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(path, "/chat/completions") {
		if path == "" {
			path = "/chat/completions"
		} else {
			path += "/chat/completions"
		}
	}
	u.Path = path
	return u.String(), nil
}

func loopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

type chatRequest struct {
	Model     string        `json:"model"`
	Messages  []chatMessage `json:"messages"`
	MaxTokens int           `json:"max_tokens,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Complete 把这一条用户文字发给模型，只取返回的文本。
func (m *Model) Complete(ctx context.Context, userText string) (string, error) {
	payload, err := json.Marshal(chatRequest{
		Model: m.cfg.ModelName,
		Messages: []chatMessage{
			{Role: "system", Content: m.cfg.SystemPrompt},
			{Role: "user", Content: userText},
		},
		MaxTokens: m.cfg.ModelMaxTokens,
	})
	if err != nil {
		return "", errors.New("模型请求无法编码")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.url, bytes.NewReader(payload))
	if err != nil {
		return "", errors.New("模型请求无法创建")
	}
	req.Header.Set("Authorization", "Bearer "+m.cfg.ModelAPIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := m.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errors.New("模型请求失败")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20+1))
	if err != nil {
		return "", errors.New("模型响应读取失败")
	}
	if len(body) > 1<<20 {
		return "", errors.New("模型响应过大")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("模型接口返回 %d", resp.StatusCode)
	}
	var parsed chatResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", errors.New("模型接口返回的不是文本结果")
	}
	if len(parsed.Choices) == 0 {
		return "", nil
	}
	text, err := decodeContent(parsed.Choices[0].Message.Content)
	if err != nil {
		return "", err
	}
	return text, nil
}

func decodeContent(raw json.RawMessage) (string, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return "", nil
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", errors.New("模型接口返回的不是文本结果")
		}
		return s, nil
	}
	if raw[0] == '[' {
		var parts []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if err := json.Unmarshal(raw, &parts); err != nil {
			return "", errors.New("模型接口返回的不是文本结果")
		}
		var b strings.Builder
		for _, p := range parts {
			if p.Type != "" && p.Type != "text" {
				continue
			}
			b.WriteString(p.Text)
		}
		return b.String(), nil
	}
	return "", errors.New("模型接口返回的不是文本结果")
}
