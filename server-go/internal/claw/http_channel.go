package claw

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// muxReplier 把回复交给飞书，或交给正在等待的本机 HTTP 请求。
type muxReplier struct {
	feishu replier
	mu     sync.Mutex
	wait   map[string]chan string
}

func newMuxReplier(feishu replier) *muxReplier {
	return &muxReplier{feishu: feishu, wait: make(map[string]chan string)}
}

func (m *muxReplier) register(messageID string) <-chan string {
	ch := make(chan string, 1)
	m.mu.Lock()
	m.wait[messageID] = ch
	m.mu.Unlock()
	return ch
}

func (m *muxReplier) unregister(messageID string) {
	m.mu.Lock()
	delete(m.wait, messageID)
	m.mu.Unlock()
}

func (m *muxReplier) ReplyText(ctx context.Context, to outbound) error {
	m.mu.Lock()
	ch := m.wait[to.MessageID]
	m.mu.Unlock()
	if ch != nil {
		select {
		case ch <- to.Text:
		default:
		}
		return nil
	}
	if to.ChatType == webChatType {
		// 网页请求已经结束（超时或断开）后才到的回复，没有接收方；不能当成飞书消息发出去。
		return nil
	}
	if m.feishu == nil {
		return fmt.Errorf("无回复渠道")
	}
	return m.feishu.ReplyText(ctx, to)
}

// webChatType 标记来自网页渠道的消息，用于把回复送回对应的 HTTP 请求。
const webChatType = "web"

type httpChatRequest struct {
	Text      string             `json:"text"`
	SessionID string             `json:"session_id"`
	Image     string             `json:"image"`
	Images    []string           `json:"images"`
	Files     []httpIncomingFile `json:"files"`
}

type httpChatResponse struct {
	Reply        string `json:"reply"`
	NeedsConfirm bool   `json:"needs_confirm"`
}

// serveHTTP 在本机地址提供同步对话接口，供 ting-server 鉴权后转发。
// 只应绑定 127.0.0.1；请求需带 CLAW_HTTP_TOKEN。
func serveHTTP(ctx context.Context, cfg Config, bot *Bot, mux *muxReplier, log *slog.Logger) error {
	if log == nil {
		log = slog.Default()
	}
	sm := http.NewServeMux()
	sm.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	sm.HandleFunc("POST /v1/chat", func(w http.ResponseWriter, r *http.Request) {
		handleHTTPChat(w, r, cfg, bot, mux, log)
	})
	sm.HandleFunc("GET /v1/history", func(w http.ResponseWriter, r *http.Request) {
		handleHTTPHistory(w, r, cfg, bot)
	})
	sm.HandleFunc("GET /v1/schedules", func(w http.ResponseWriter, r *http.Request) {
		handleHTTPSchedules(w, r, cfg, bot)
	})
	sm.HandleFunc("GET /v1/skills", func(w http.ResponseWriter, r *http.Request) {
		handleHTTPSkills(w, r, cfg, bot)
	})
	sm.HandleFunc("GET /v1/files/{id}", func(w http.ResponseWriter, r *http.Request) {
		handleHTTPOutboundFile(w, r, cfg, bot)
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           sm,
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	ln, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("本机对话接口监听失败: %w", err)
	}
	log.Info("本机对话接口已启动", "addr", cfg.HTTPAddr)

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ln)
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		err := <-errCh
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

func wantsHTTPStream(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/event-stream")
}

// sseWriter 按 Server-Sent Events 格式逐条写出并立即刷新。
type sseWriter struct {
	w  http.ResponseWriter
	rc *http.ResponseController
	mu sync.Mutex
}

func startSSE(w http.ResponseWriter) *sseWriter {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	s := &sseWriter{w: w, rc: http.NewResponseController(w)}
	_ = s.rc.Flush()
	return s
}

func (s *sseWriter) event(name string, v any) bool {
	data, err := json.Marshal(v)
	if err != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", name, data); err != nil {
		return false
	}
	return s.rc.Flush() == nil || true
}

func handleHTTPChat(w http.ResponseWriter, r *http.Request, cfg Config, bot *Bot, mux *muxReplier, log *slog.Logger) {
	if !httpTokenOK(r.Header.Get("Authorization"), cfg.HTTPToken) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	stream := wantsHTTPStream(r)
	replyEarly := func(text string) {
		if stream {
			startSSE(w).event("done", httpChatResponse{Reply: text})
			return
		}
		writeHTTPJSON(w, http.StatusOK, httpChatResponse{Reply: text})
	}
	r.Body = http.MaxBytesReader(w, r.Body, 24<<20)
	var req httpChatRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	text := strings.TrimSpace(req.Text)
	rawImages := append([]string{}, req.Images...)
	if strings.TrimSpace(req.Image) != "" {
		rawImages = append([]string{req.Image}, rawImages...)
	}
	if len(rawImages) > 6 {
		replyEarly("一次最多发送 6 张图片。")
		return
	}
	var images []string
	for _, raw := range rawImages {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		image, ok := normalizeIncomingImage(raw)
		if !ok {
			replyEarly("有图片无法识别。请换 JPEG、PNG、GIF 或 WebP。")
			return
		}
		images = append(images, image)
	}
	files, fileErr := decodeHTTPFiles(req.Files)
	if fileErr != "" {
		replyEarly(fileErr)
		return
	}
	if text == "" && len(images) == 0 && len(files) == 0 {
		http.Error(w, "empty text", http.StatusBadRequest)
		return
	}
	if text == "" && len(images) == 0 {
		text = "请看我发的文件。"
	}
	if text == "" {
		if len(images) > 1 {
			text = "请看这些图片。"
		} else {
			text = "请看这张图片。"
		}
	}
	if utf8.RuneCountInString(text) > maxInputRunes {
		replyEarly(replyTooLong)
		return
	}

	sessionID := strings.TrimSpace(req.SessionID)
	if sessionID == "" {
		sessionID = "web"
	}
	if len(sessionID) > 128 || strings.ContainsAny(sessionID, "\x00\n\r") {
		http.Error(w, "bad session", http.StatusBadRequest)
		return
	}

	userID := cfg.OwnerOpenID
	if userID == "" {
		userID = "web:local"
	}
	messageID := "web_" + randomHex(16)

	wait := mux.register(messageID)
	defer mux.unregister(messageID)

	var pieces *replyStream
	if stream {
		pieces = registerWebStream(messageID)
		defer unregisterWebStream(messageID, pieces)
	}

	msg := Message{
		UserID:    userID,
		SessionID: sessionID,
		MessageID: messageID,
		ChatType:  webChatType,
		Text:      text,
		Kind:      KindOK,
		Images:    images,
		Files:     files,
	}
	// Accept 放到后台跑，这样客户端断开时能立刻取消回合，而不是卡到模型结束。
	done := make(chan struct{})
	go func() {
		defer close(done)
		bot.Accept(msg)
	}()

	timeout := cfg.ModelTimeout + 30*time.Second
	if timeout < 60*time.Second {
		timeout = 60 * time.Second
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	var reply string
	var sse *sseWriter
	if stream {
		sse = startSSE(w)
	}
	var pieceCh <-chan streamPiece
	if pieces != nil {
		pieceCh = pieces.ch
	}
	got := false
	for !got {
		select {
		case reply = <-wait:
			<-done
			got = true
		case p := <-pieceCh:
			if p.reset {
				sse.event("reset", struct{}{})
			} else {
				sse.event("delta", map[string]string{"text": p.text})
			}
		case <-timer.C:
			bot.CancelTurn(messageID)
			log.Warn("本机对话接口等待回复超时", "message_id", messageID)
			if stream {
				sse.event("error", map[string]string{"error": "timeout"})
				return
			}
			http.Error(w, "timeout", http.StatusGatewayTimeout)
			return
		case <-r.Context().Done():
			bot.CancelTurn(messageID)
			if stream {
				return
			}
			http.Error(w, "canceled", http.StatusRequestTimeout)
			return
		}
	}

	key := memoryKey(userID, sessionID)
	_, pending := bot.memory.snapshot(key, time.Now())
	if stream {
		// 最终回复以这里为准：它经过了去标记、反思和长度处理，可能与已推送的增量不同。
		for {
			drained := false
			select {
			case p := <-pieceCh:
				drained = true
				if p.reset {
					sse.event("reset", struct{}{})
				} else {
					sse.event("delta", map[string]string{"text": p.text})
				}
			default:
			}
			if !drained {
				break
			}
		}
		sse.event("done", httpChatResponse{Reply: reply, NeedsConfirm: pending != nil})
		return
	}
	writeHTTPJSON(w, http.StatusOK, httpChatResponse{
		Reply:        reply,
		NeedsConfirm: pending != nil,
	})
}

type httpHistoryMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type httpHistoryResponse struct {
	Messages     []httpHistoryMessage `json:"messages"`
	NeedsConfirm bool                 `json:"needs_confirm"`
	Digest       string               `json:"digest,omitempty"` // 更早对话的摘要，供刷新后回顾
}

// webSessionID 判断是否为网页渠道的会话。只允许 web:<用户ID>，不接受飞书会话或其他标识。
func webSessionID(id string) bool {
	rest, ok := strings.CutPrefix(id, "web:")
	if !ok || rest == "" || len(rest) > 20 {
		return false
	}
	for _, c := range rest {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// handleHTTPHistory 只读返回某个网页会话的最近对话，以及是否还有等待确认的操作。
// 不触发模型，也不改动会话状态。
func handleHTTPHistory(w http.ResponseWriter, r *http.Request, cfg Config, bot *Bot) {
	if !httpTokenOK(r.Header.Get("Authorization"), cfg.HTTPToken) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	sessionID := strings.TrimSpace(r.URL.Query().Get("session_id"))
	if !webSessionID(sessionID) {
		http.Error(w, "bad session", http.StatusBadRequest)
		return
	}
	userID := cfg.OwnerOpenID
	if userID == "" {
		userID = "web:local"
	}
	key := memoryKey(userID, sessionID)
	msgs, pending := bot.memory.snapshot(key, time.Now())
	out := httpHistoryResponse{Messages: []httpHistoryMessage{}, NeedsConfirm: pending != nil, Digest: bot.memory.sessionDigest(key)}
	for _, m := range msgs {
		if (m.Role != "user" && m.Role != "assistant") || strings.TrimSpace(m.Content) == "" {
			continue
		}
		content := m.Content
		if m.Role == "user" {
			// 文件保存位置只留给模型追问时参考，不展示给网页用户。
			content = stripHistoryFilePaths(content)
		}
		if m.Role == "assistant" {
			// 内部备注「本轮实际做了」留给模型追问时参考，不展示给网页用户。
			content = stripHistoryActionNote(content)
			if strings.TrimSpace(content) == "" {
				continue
			}
		}
		out.Messages = append(out.Messages, httpHistoryMessage{Role: m.Role, Content: content})
	}
	writeHTTPJSON(w, http.StatusOK, out)
}

func httpTokenOK(authHeader, want string) bool {
	if want == "" {
		return false
	}
	const prefix = "Bearer "
	if !strings.HasPrefix(authHeader, prefix) {
		return false
	}
	got := strings.TrimSpace(authHeader[len(prefix):])
	if got == "" {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1 {
		return true
	}
	return false
}

func writeHTTPJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

type httpScheduleItem struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Instruction string `json:"instruction"`
	Kind        string `json:"kind"`
	When        string `json:"when"`
	NextRun     string `json:"next_run"`
}

type httpSchedulesResponse struct {
	Schedules []httpScheduleItem `json:"schedules"`
	Timezone  string             `json:"timezone"`
}

// handleHTTPSchedules 只读返回某个网页会话创建的定时任务（来自 schedules.json 的内存副本）。
// 只接受 web:<用户ID> 会话，并且只返回在该会话里创建的任务。不触发模型，也不改动任务。
func handleHTTPSchedules(w http.ResponseWriter, r *http.Request, cfg Config, bot *Bot) {
	if !httpTokenOK(r.Header.Get("Authorization"), cfg.HTTPToken) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	sessionID := strings.TrimSpace(r.URL.Query().Get("session_id"))
	if !webSessionID(sessionID) {
		http.Error(w, "bad session", http.StatusBadRequest)
		return
	}
	userID := cfg.OwnerOpenID
	if userID == "" {
		userID = "web:local"
	}
	out := httpSchedulesResponse{Schedules: []httpScheduleItem{}, Timezone: "Asia/Singapore"}
	if bot.sched != nil {
		for _, j := range bot.sched.listFor(userID) {
			if j.SessionID != sessionID || j.ChatType != webChatType {
				continue
			}
			title := strings.TrimSpace(j.Title)
			if title == "" {
				title = truncateRunes(strings.TrimSpace(j.Instruction), 40)
			}
			out.Schedules = append(out.Schedules, httpScheduleItem{
				ID:          j.ID,
				Title:       title,
				Instruction: j.Instruction,
				Kind:        j.Kind,
				When:        j.whenText(),
				NextRun:     j.NextRun.In(scheduleLoc).Format("2006-01-02 15:04"),
			})
		}
	}
	writeHTTPJSON(w, http.StatusOK, out)
}

// handleHTTPSkills 只读返回当前网页用户保存的技能名称、用途与步骤（只读展示）。
// 只接受 web:<用户ID> 会话；不触发模型，也不改动技能。
func handleHTTPSkills(w http.ResponseWriter, r *http.Request, cfg Config, bot *Bot) {
	if !httpTokenOK(r.Header.Get("Authorization"), cfg.HTTPToken) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	sessionID := strings.TrimSpace(r.URL.Query().Get("session_id"))
	if !webSessionID(sessionID) {
		http.Error(w, "bad session", http.StatusBadRequest)
		return
	}
	userID := cfg.OwnerOpenID
	if userID == "" {
		userID = "web:local"
	}
	out := httpSkillsResponse{Skills: []httpSkillItem{}}
	if bot != nil && bot.skills != nil {
		for _, sk := range bot.skills.List(userID) {
			out.Skills = append(out.Skills, httpSkillItem{Name: sk.Name, Summary: sk.Summary, Steps: sk.Steps})
		}
	}
	writeHTTPJSON(w, http.StatusOK, out)
}

type httpSkillItem struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Steps   string `json:"steps,omitempty"`
}

type httpSkillsResponse struct {
	Skills []httpSkillItem `json:"skills"`
}

// handleHTTPOutboundFile 提供网页对话交回文件的下载。需 CLAW_HTTP_TOKEN；按 session_id 校验归属。
func handleHTTPOutboundFile(w http.ResponseWriter, r *http.Request, cfg Config, bot *Bot) {
	if !httpTokenOK(r.Header.Get("Authorization"), cfg.HTTPToken) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	sessionID := strings.TrimSpace(r.URL.Query().Get("session_id"))
	if sessionID == "" || !webSessionID(sessionID) {
		http.Error(w, "bad session", http.StatusBadRequest)
		return
	}
	meta, f, err := bot.openOutboundFile(sessionID, id)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := f.Read(head)
	head = head[:n]
	if _, err := f.Seek(0, 0); err != nil {
		http.Error(w, "read failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", detectContentTypeForFile(meta.Name, head))
	w.Header().Set("Content-Disposition", contentDispositionAttachment(meta.Name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if meta.Size > 0 {
		w.Header().Set("Content-Length", fmt.Sprintf("%d", meta.Size))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, io.LimitReader(f, maxDeliverFileBytes))
}
