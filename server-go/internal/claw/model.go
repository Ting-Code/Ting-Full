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

// Model 调用 OpenAI 兼容的 /chat/completions，可带 tools。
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
	Stream     bool          `json:"stream,omitempty"`
	Model      string        `json:"model"`
	Messages   []chatMessage `json:"messages"`
	MaxTokens  int           `json:"max_tokens,omitempty"`
	Tools      []toolDef     `json:"tools,omitempty"`
	ToolChoice string        `json:"tool_choice,omitempty"`
}

type chatMessage struct {
	Role       string     `json:"role"`
	Content    string     `json:"content,omitempty"`
	Images     []string   `json:"-"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

// MarshalJSON 在这条用户消息带图片时，把 content 写成模型要求的图文数组。
// 没有图片时仍按原来的字符串发送。
func (m chatMessage) MarshalJSON() ([]byte, error) {
	type plain struct {
		Role       string     `json:"role"`
		Content    string     `json:"content,omitempty"`
		ToolCalls  []toolCall `json:"tool_calls,omitempty"`
		ToolCallID string     `json:"tool_call_id,omitempty"`
	}
	if len(m.Images) == 0 {
		return json.Marshal(plain{Role: m.Role, Content: m.Content, ToolCalls: m.ToolCalls, ToolCallID: m.ToolCallID})
	}
	type imageURL struct {
		URL string `json:"url"`
	}
	type part struct {
		Type     string    `json:"type"`
		Text     string    `json:"text,omitempty"`
		ImageURL *imageURL `json:"image_url,omitempty"`
	}
	parts := make([]part, 0, 1+len(m.Images))
	if strings.TrimSpace(m.Content) != "" {
		parts = append(parts, part{Type: "text", Text: m.Content})
	}
	for _, img := range m.Images {
		parts = append(parts, part{Type: "image_url", ImageURL: &imageURL{URL: img}})
	}
	return json.Marshal(struct {
		Role    string `json:"role"`
		Content []part `json:"content"`
	}{Role: m.Role, Content: parts})
}

type toolCall struct {
	ID       string     `json:"id"`
	Type     string     `json:"type"`
	Function toolCallFn `json:"function"`
}

type toolCallFn struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type chatResponse struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content   json.RawMessage `json:"content"`
			ToolCalls []toolCall      `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
}

type turnResult struct {
	Content      string
	ToolCalls    []toolCall
	FinishReason string
}

// Complete 发送整段消息列表；tools 非空时附带工具定义。
// 网络抖动或 429/502/503/504 时最多再试一次；总时限到了或业务错误不重试。
func (m *Model) Complete(ctx context.Context, messages []chatMessage, tools []toolDef) (turnResult, error) {
	var last error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			if ctx.Err() != nil {
				return turnResult{}, ctx.Err()
			}
			select {
			case <-ctx.Done():
				return turnResult{}, ctx.Err()
			case <-time.After(400 * time.Millisecond):
			}
		}
		if attempt > 0 {
			if sink := streamSinkFrom(ctx); sink != nil {
				// 上一次已经推出去的半截内容作废，避免重试后重复显示。
				sink.Reset()
			}
		}
		out, err := m.completeOnce(ctx, messages, tools)
		if err == nil {
			// 输出因长度截断且没有工具调用时，再续写一次，避免用户只看到半截。
			if out.FinishReason == "length" && len(out.ToolCalls) == 0 && strings.TrimSpace(out.Content) != "" {
				if cont, cerr := m.continueTruncated(ctx, messages, out.Content); cerr == nil && strings.TrimSpace(cont.Content) != "" {
					out.Content = strings.TrimSpace(out.Content) + cont.Content
					out.FinishReason = cont.FinishReason
					if out.FinishReason == "length" {
						out.Content = strings.TrimSpace(out.Content) + "\n\n（回复较长，可能仍未写完；需要的话可以让我继续。）"
					}
				} else if out.FinishReason == "length" {
					out.Content = strings.TrimSpace(out.Content) + "\n\n（回复较长，可能未写完；需要的话可以让我继续。）"
				}
			}
			return out, nil
		}
		last = err
		if !transientModelErr(err) {
			return turnResult{}, err
		}
	}
	return turnResult{}, last
}

func (m *Model) continueTruncated(ctx context.Context, messages []chatMessage, partial string) (turnResult, error) {
	if ctx.Err() != nil {
		return turnResult{}, ctx.Err()
	}
	cont := append(append([]chatMessage(nil), messages...),
		chatMessage{Role: "assistant", Content: partial},
		chatMessage{Role: "user", Content: "请从刚才被截断的地方继续写完，不要重复已经说过的开头。"},
	)
	return m.completeOnce(ctx, cont, nil)
}

func (m *Model) completeOnce(ctx context.Context, messages []chatMessage, tools []toolDef) (turnResult, error) {
	if len(messages) == 0 {
		return turnResult{}, errors.New("消息为空")
	}
	sink := streamSinkFrom(ctx)
	reqBody := chatRequest{
		Model:     m.cfg.ModelName,
		Messages:  messages,
		MaxTokens: m.cfg.ModelMaxTokens,
		Stream:    sink != nil,
	}
	if len(tools) > 0 {
		reqBody.Tools = tools
		reqBody.ToolChoice = "auto"
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return turnResult{}, errors.New("模型请求无法编码")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.url, bytes.NewReader(payload))
	if err != nil {
		return turnResult{}, errors.New("模型请求无法创建")
	}
	req.Header.Set("Authorization", "Bearer "+m.cfg.ModelAPIKey)
	req.Header.Set("Content-Type", "application/json")
	if sink != nil {
		req.Header.Set("Accept", "text/event-stream")
	} else {
		req.Header.Set("Accept", "application/json")
	}

	resp, err := m.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return turnResult{}, ctx.Err()
		}
		return turnResult{}, errors.New("模型请求失败")
	}
	defer resp.Body.Close()
	if sink != nil && resp.StatusCode >= 200 && resp.StatusCode < 300 &&
		strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		return readModelStream(resp.Body, sink)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20+1))
	if err != nil {
		return turnResult{}, errors.New("模型响应读取失败")
	}
	if len(body) > 1<<20 {
		return turnResult{}, errors.New("模型响应过大")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return turnResult{}, fmt.Errorf("模型接口返回 %d", resp.StatusCode)
	}
	var parsed chatResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return turnResult{}, errors.New("模型接口返回的不是文本结果")
	}
	if len(parsed.Choices) == 0 {
		return turnResult{}, nil
	}
	choice := parsed.Choices[0]
	msg := choice.Message
	text, err := decodeContent(msg.Content)
	if err != nil {
		return turnResult{}, err
	}
	calls := sanitizeToolCalls(msg.ToolCalls)
	return turnResult{Content: text, ToolCalls: calls, FinishReason: choice.FinishReason}, nil
}

// transientModelErr 判断是否值得立刻再试一次。
func transientModelErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	msg := err.Error()
	if msg == "模型请求失败" || msg == "模型响应读取失败" {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	for _, code := range []string{" 429", " 502", " 503", " 504"} {
		if strings.Contains(msg, "模型接口返回"+code) {
			return true
		}
	}
	return false
}

func sanitizeToolCalls(calls []toolCall) []toolCall {
	if len(calls) == 0 {
		return nil
	}
	out := make([]toolCall, 0, len(calls))
	for _, c := range calls {
		if c.Type == "" {
			c.Type = "function"
		}
		if c.Type != "function" || c.Function.Name == "" {
			continue
		}
		if c.ID == "" {
			c.ID = "call_missing"
		}
		out = append(out, c)
	}
	return out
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
