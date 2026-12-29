package claw

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
)

// 网页流式回复：网页请求声明 Accept: text/event-stream 时，claw 把模型正在生成的最终回答
// 逐段推给这次 HTTP 请求。飞书渠道不登记接收方，因此仍按原来的非流式方式调用模型。

type streamAnswerKey struct{}

// withStreamAnswer 标记这次模型调用的正文可能直接成为给用户的回答，允许向外推送增量。
// 反思、意图检查、整理角色等内部调用不带这个标记，它们的输出不会显示给用户。
func withStreamAnswer(ctx context.Context) context.Context {
	return context.WithValue(ctx, streamAnswerKey{}, true)
}

type streamPiece struct {
	reset bool
	text  string
}

type replyStream struct {
	mu     sync.Mutex
	ch     chan streamPiece
	closed bool
}

func newReplyStream() *replyStream {
	return &replyStream{ch: make(chan streamPiece, 8192)}
}

func (s *replyStream) push(p streamPiece) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	select {
	case s.ch <- p:
	default:
		// 接收端已经不再读取（请求结束）时丢弃增量，不能阻塞模型循环。
	}
}

func (s *replyStream) Delta(text string) {
	if text != "" {
		s.push(streamPiece{text: text})
	}
}

func (s *replyStream) Reset() { s.push(streamPiece{reset: true}) }

func (s *replyStream) close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
}

var webStreams sync.Map // messageID -> *replyStream

func registerWebStream(messageID string) *replyStream {
	s := newReplyStream()
	webStreams.Store(messageID, s)
	return s
}

func unregisterWebStream(messageID string, s *replyStream) {
	webStreams.Delete(messageID)
	s.close()
}

func streamSinkFrom(ctx context.Context) *replyStream {
	if on, _ := ctx.Value(streamAnswerKey{}).(bool); !on {
		return nil
	}
	scope := scopeFrom(ctx)
	if scope == nil || scope.msg.MessageID == "" || scope.msg.ChatType != webChatType {
		return nil
	}
	v, ok := webStreams.Load(scope.msg.MessageID)
	if !ok {
		return nil
	}
	s, _ := v.(*replyStream)
	return s
}

// roundStream 跟踪一轮模型输出中已经推给网页的部分。
// 出现工具调用或写进正文的工具标记后，撤回已经显示的内容，并且这一轮不再推送。
type roundStream struct {
	sink    *replyStream
	acc     strings.Builder
	shown   string
	blocked bool
}

func (rs *roundStream) onToolCall() {
	if rs == nil || rs.blocked {
		return
	}
	rs.blocked = true
	rs.withdraw()
}

func (rs *roundStream) withdraw() {
	if rs.shown != "" {
		rs.sink.Reset()
		rs.shown = ""
	}
}

func (rs *roundStream) onContent(delta string) {
	if rs == nil || rs.blocked || delta == "" {
		return
	}
	rs.acc.WriteString(delta)
	rs.show(streamSafeText(rs.acc.String(), false))
}

// finish 在这一轮结束时调用。有工具调用时撤回；否则把之前为防止半截标记而暂扣的结尾补上。
func (rs *roundStream) finish(hasTools bool) {
	if rs == nil {
		return
	}
	if hasTools || rs.blocked {
		rs.blocked = true
		rs.withdraw()
		return
	}
	rs.show(streamSafeText(rs.acc.String(), true))
}

func (rs *roundStream) show(safe string) {
	if safe == rs.shown {
		return
	}
	if strings.HasPrefix(safe, rs.shown) {
		rs.sink.Delta(safe[len(rs.shown):])
	} else {
		rs.sink.Reset()
		rs.sink.Delta(safe)
	}
	rs.shown = safe
}

// streamSafeText 返回目前可以显示给用户的部分：去掉工具标记，未结束时暂扣可能是标记开头的尾巴。
func streamSafeText(s string, final bool) string {
	trimmed := strings.TrimLeft(s, " \t\r\n")
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		// 可能是写进正文的 JSON 工具调用，等这一轮结束再判断。
		if !final || len(bareJSONToolCalls(s)) > 0 {
			return ""
		}
	}
	if leakedToolCallText(s) {
		s = stripToolMarkup(s)
		return s
	}
	if final {
		return s
	}
	if i := strings.LastIndex(s, "<"); i >= 0 && !strings.Contains(s[i:], ">") {
		return s[:i]
	}
	return s
}

type streamChunk struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Delta        struct {
			Content   json.RawMessage `json:"content"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
}

// readModelStream 读取 OpenAI 兼容的 SSE 流，拼出与非流式相同的结果，并把可见正文推给 sink。
func readModelStream(body io.Reader, sink *replyStream) (turnResult, error) {
	rs := &roundStream{sink: sink}
	var content strings.Builder
	calls := map[int]*toolCall{}
	var order []int
	finish := ""
	total := 0
	sawDone := false

	sc := bufio.NewScanner(body)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, ":") || !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			sawDone = true
			break
		}
		total += len(data)
		if total > 1<<20 {
			return turnResult{}, errors.New("模型响应过大")
		}
		var chunk streamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return turnResult{}, errors.New("模型接口返回的不是文本结果")
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		ch := chunk.Choices[0]
		if ch.FinishReason != "" {
			finish = ch.FinishReason
		}
		for _, tc := range ch.Delta.ToolCalls {
			rs.onToolCall()
			cur, ok := calls[tc.Index]
			if !ok {
				cur = &toolCall{Type: tc.Type}
				calls[tc.Index] = cur
				order = append(order, tc.Index)
			}
			if tc.ID != "" {
				cur.ID = tc.ID
			}
			if tc.Type != "" {
				cur.Type = tc.Type
			}
			cur.Function.Name += tc.Function.Name
			cur.Function.Arguments += tc.Function.Arguments
		}
		if len(ch.Delta.Content) > 0 {
			text, err := decodeContent(ch.Delta.Content)
			if err != nil {
				return turnResult{}, err
			}
			if text != "" {
				content.WriteString(text)
				if len(ch.Delta.ToolCalls) == 0 {
					rs.onContent(text)
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return turnResult{}, errors.New("模型响应读取失败")
	}
	var out []toolCall
	for _, idx := range order {
		out = append(out, *calls[idx])
	}
	out = sanitizeToolCalls(out)
	if !sawDone && finish == "" && content.Len() == 0 && len(out) == 0 {
		return turnResult{}, errors.New("模型响应读取失败")
	}
	rs.finish(len(out) > 0)
	return turnResult{Content: content.String(), ToolCalls: out, FinishReason: finish}, nil
}
