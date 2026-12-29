// Package agent 把已登录用户的网页对话转发到独立进程 ting-claw 的本机接口。
// 助理核心仍在 claw 进程里；网站只做鉴权与代理，不内嵌模型循环。
package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"ting/server/internal/httpx"
	"ting/server/internal/security"
)

// proxyTimeout 是转发到 claw 的等待上限，与浏览器端对话请求的超时一致。
const proxyTimeout = 180 * time.Second

// chatWriteTimeout 是网页对话接口的写出时限。服务器全局 WriteTimeout 为 60 秒，
// 会在助理还没回复时截断响应；这里只对对话接口放宽到略长于代理等待时间。
const chatWriteTimeout = proxyTimeout + 10*time.Second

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
			Timeout: proxyTimeout,
		},
	}
}

type chatReq struct {
	Text   string     `json:"text"`
	Image  string     `json:"image"`
	Images []string   `json:"images"`
	Files  []chatFile `json:"files"`
}

type chatFile struct {
	Name string `json:"name"`
	Data string `json:"data"`
}

type chatResp struct {
	Reply        string `json:"reply"`
	NeedsConfirm bool   `json:"needsConfirm"`
}

type clawReq struct {
	Text      string     `json:"text"`
	SessionID string     `json:"session_id"`
	Image     string     `json:"image,omitempty"`
	Images    []string   `json:"images,omitempty"`
	Files     []chatFile `json:"files,omitempty"`
}

type clawResp struct {
	Reply        string `json:"reply"`
	NeedsConfirm bool   `json:"needs_confirm"`
}

type historyMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type historyResp struct {
	Messages     []historyMessage `json:"messages"`
	NeedsConfirm bool             `json:"needsConfirm"`
	Digest       string           `json:"digest,omitempty"`
}

type clawHistoryResp struct {
	Messages     []historyMessage `json:"messages"`
	NeedsConfirm bool             `json:"needs_confirm"`
	Digest       string           `json:"digest,omitempty"`
}

// webSession 是当前登录用户在网页渠道的会话标识，与 claw 里的飞书会话分开。
func webSession(r *http.Request) string {
	p := security.MustUser(r)
	return fmt.Sprintf("web:%d", p.UserID)
}

// extendWriteDeadline 只放宽当前请求的写出截止时间，不改服务器全局 WriteTimeout。
func extendWriteDeadline(w http.ResponseWriter, d time.Duration) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(d))
}

// Chat 转发一条用户消息到 claw，返回助理回复。
func (s *Service) Chat(w http.ResponseWriter, r *http.Request) (any, error) {
	if s == nil || s.base == "" {
		return nil, httpx.Biz("个人助理未配置")
	}
	extendWriteDeadline(w, chatWriteTimeout)
	body, err := s.decodeChat(r)
	if err != nil {
		return nil, err
	}
	return s.forwardChat(r, body)
}

// decodeChat 解析并校验网页对话请求，返回发给 claw 的请求体。Chat 与 ChatStream 共用。
func (s *Service) decodeChat(r *http.Request) ([]byte, error) {
	var req chatReq
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	text := strings.TrimSpace(req.Text)
	image := strings.TrimSpace(req.Image)
	images := make([]string, 0, len(req.Images))
	for _, item := range req.Images {
		item = strings.TrimSpace(item)
		if item != "" {
			images = append(images, item)
		}
	}
	var c httpx.Checker
	files := make([]chatFile, 0, len(req.Files))
	for _, f := range req.Files {
		if strings.TrimSpace(f.Data) != "" {
			files = append(files, chatFile{Name: strings.TrimSpace(f.Name), Data: strings.TrimSpace(f.Data)})
		}
	}
	c.Check(text != "" || image != "" || len(images) > 0 || len(files) > 0, "text", "请输入内容或选择图片、文件")
	c.Check(len(files) <= 3, "files", "一次最多发送 3 个文件")
	for _, f := range files {
		c.Check(len(f.Data) <= 12<<20, "files", "文件太大，单个文件最多 8MB")
		c.Check(len([]rune(f.Name)) <= 200, "files", "文件名太长")
	}
	c.Check(utf8.RuneCountInString(text) <= 8000, "text", "内容太长，请缩短后再发")
	c.Check(len(images) <= 6, "images", "一次最多发送 6 张图片")
	c.Check(len(image) <= 12<<20, "image", "图片太大，单张最多 8MB")
	total := len(image)
	for _, item := range images {
		c.Check(len(item) <= 12<<20, "images", "图片太大，单张最多 8MB")
		total += len(item)
	}
	for _, f := range files {
		total += len(f.Data)
	}
	c.Check(total <= 22<<20, "images", "这些图片和文件编码后合计太大（上限约 16MB 原始大小），请少选几个或换小一点的")
	if err := c.Err(); err != nil {
		return nil, err
	}

	return json.Marshal(clawReq{
		Text:      text,
		SessionID: webSession(r),
		Image:     image,
		Images:    images,
		Files:     files,
	})
}

func (s *Service) forwardChat(r *http.Request, body []byte) (any, error) {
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
	default:
		return nil, clawStatusErr(resp.StatusCode)
	}
}

// ChatStream 以 Server-Sent Events 转发网页对话：claw 推送的回答增量边到边写给浏览器，
// 最后一条 done 事件带完整回复和是否需要确认。直接写响应体，不包 JSON；调用方须用原生 Handler。
// 浏览器断开时 r.Context() 取消，转发到 claw 的请求随之取消，claw 会停止这一轮。
func (s *Service) ChatStream(w http.ResponseWriter, r *http.Request) error {
	if s == nil || s.base == "" {
		return httpx.Biz("个人助理未配置")
	}
	extendWriteDeadline(w, chatWriteTimeout)
	body, err := s.decodeChat(r)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, s.base+"/v1/chat", bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if s.token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+s.token)
	}
	resp, err := s.client.Do(httpReq)
	if err != nil {
		if r.Context().Err() != nil {
			return nil
		}
		return httpx.Biz("个人助理暂时连不上，请稍后再试")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return clawStatusErr(resp.StatusCode)
	}
	if !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		// claw 仍是旧版、不支持流式时，把整段 JSON 回复转成一条 done 事件。
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			return httpx.Biz("个人助理响应读取失败")
		}
		var out clawResp
		if err := json.Unmarshal(raw, &out); err != nil {
			return httpx.Biz("个人助理响应格式异常")
		}
		rc := startEventStream(w)
		writeSSEDone(w, rc, out)
		return nil
	}
	rc := startEventStream(w)
	buf := make([]byte, 4096)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return nil
			}
			_ = rc.Flush()
		}
		if rerr != nil {
			if rerr != io.EOF && r.Context().Err() == nil {
				data, _ := json.Marshal(map[string]string{"error": "个人助理响应中断，请稍后再试"})
				_, _ = fmt.Fprintf(w, "event: error\ndata: %s\n\n", data)
				_ = rc.Flush()
			}
			return nil
		}
	}
}

func startEventStream(w http.ResponseWriter) *http.ResponseController {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	_ = rc.Flush()
	return rc
}

func writeSSEDone(w http.ResponseWriter, rc *http.ResponseController, out clawResp) {
	data, _ := json.Marshal(out)
	_, _ = fmt.Fprintf(w, "event: done\ndata: %s\n\n", data)
	_ = rc.Flush()
}

// History 读取当前登录用户网页会话的最近对话，以及是否还有等待确认的操作。
// 会话固定为 web:<当前用户ID>，忽略请求里可能带的任何会话参数。
func (s *Service) History(_ http.ResponseWriter, r *http.Request) (any, error) {
	if s == nil || s.base == "" {
		return nil, httpx.Biz("个人助理未配置")
	}
	q := url.Values{}
	q.Set("session_id", webSession(r))
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, s.base+"/v1/history?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	if s.token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+s.token)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, httpx.Biz("个人助理暂时连不上，请稍后再试")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, httpx.Biz("个人助理响应读取失败")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, clawStatusErr(resp.StatusCode)
	}
	var out clawHistoryResp
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, httpx.Biz("个人助理响应格式异常")
	}
	msgs := make([]historyMessage, 0, len(out.Messages))
	for _, m := range out.Messages {
		if m.Role == "user" || m.Role == "assistant" {
			msgs = append(msgs, m)
		}
	}
	return historyResp{Messages: msgs, NeedsConfirm: out.NeedsConfirm, Digest: out.Digest}, nil
}

func clawStatusErr(code int) error {
	switch code {
	case http.StatusUnauthorized:
		return httpx.Biz("个人助理鉴权失败，请检查服务器配置")
	case http.StatusGatewayTimeout, http.StatusRequestTimeout:
		return httpx.Biz("个人助理处理超时，请稍后再试")
	default:
		return httpx.Biz(fmt.Sprintf("个人助理返回异常（%d）", code))
	}
}

type scheduleItem struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Instruction string `json:"instruction"`
	Kind        string `json:"kind"`
	When        string `json:"when"`
	NextRun     string `json:"nextRun"`
}

type schedulesResp struct {
	Schedules []scheduleItem `json:"schedules"`
	Timezone  string         `json:"timezone"`
}

type clawScheduleItem struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Instruction string `json:"instruction"`
	Kind        string `json:"kind"`
	When        string `json:"when"`
	NextRun     string `json:"next_run"`
}

type clawSchedulesResp struct {
	Schedules []clawScheduleItem `json:"schedules"`
	Timezone  string             `json:"timezone"`
}

// Schedules 只读返回当前登录用户在网页对话里创建的定时任务。
// 会话固定为 web:<当前用户ID>，忽略请求里可能带的任何会话参数；claw 的令牌只在服务器之间使用。
func (s *Service) Schedules(_ http.ResponseWriter, r *http.Request) (any, error) {
	if s == nil || s.base == "" {
		return nil, httpx.Biz("个人助理未配置")
	}
	q := url.Values{}
	q.Set("session_id", webSession(r))
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, s.base+"/v1/schedules?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	if s.token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+s.token)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, httpx.Biz("个人助理暂时连不上，请稍后再试")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, httpx.Biz("个人助理响应读取失败")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, clawStatusErr(resp.StatusCode)
	}
	var out clawSchedulesResp
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, httpx.Biz("个人助理响应格式异常")
	}
	items := make([]scheduleItem, 0, len(out.Schedules))
	for _, it := range out.Schedules {
		items = append(items, scheduleItem(it))
	}
	tz := out.Timezone
	if tz == "" {
		tz = "Asia/Singapore"
	}
	return schedulesResp{Schedules: items, Timezone: tz}, nil
}

type skillItem struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Steps   string `json:"steps,omitempty"`
}

type skillsResp struct {
	Skills []skillItem `json:"skills"`
}

type clawSkillItem struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Steps   string `json:"steps,omitempty"`
}

type clawSkillsResp struct {
	Skills []clawSkillItem `json:"skills"`
}

// Skills 只读返回当前登录用户保存的技能名称、用途与步骤。
// 会话固定为 web:<当前用户ID>；claw 的令牌只在服务器之间使用。
func (s *Service) Skills(_ http.ResponseWriter, r *http.Request) (any, error) {
	if s == nil || s.base == "" {
		return nil, httpx.Biz("个人助理未配置")
	}
	q := url.Values{}
	q.Set("session_id", webSession(r))
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, s.base+"/v1/skills?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	if s.token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+s.token)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, httpx.Biz("个人助理暂时连不上，请稍后再试")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, httpx.Biz("个人助理响应读取失败")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, clawStatusErr(resp.StatusCode)
	}
	var out clawSkillsResp
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, httpx.Biz("个人助理响应格式异常")
	}
	items := make([]skillItem, 0, len(out.Skills))
	for _, it := range out.Skills {
		items = append(items, skillItem{Name: it.Name, Summary: it.Summary, Steps: it.Steps})
	}
	return skillsResp{Skills: items}, nil
}

// DownloadFile 把 claw 交回的文件流式转发给已登录且有 agent:chat:use 的用户。
// 直接写响应体，不包 JSON；调用方须用原生 Handler，不要走 httpx.Handle。
func (s *Service) DownloadFile(w http.ResponseWriter, r *http.Request) error {
	if s == nil || s.base == "" {
		return httpx.Biz("个人助理未配置")
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" || len(id) > 64 || strings.ContainsAny(id, "/\\.") {
		return httpx.NotFound("文件不存在")
	}
	for _, c := range id {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return httpx.NotFound("文件不存在")
		}
	}
	q := url.Values{}
	q.Set("session_id", webSession(r))
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, s.base+"/v1/files/"+id+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	if s.token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+s.token)
	}
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		return httpx.Biz("个人助理暂时连不上，请稍后再试")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		// 透传类型与下载头
		if ct := resp.Header.Get("Content-Type"); ct != "" {
			w.Header().Set("Content-Type", ct)
		} else {
			w.Header().Set("Content-Type", "application/octet-stream")
		}
		if cd := resp.Header.Get("Content-Disposition"); cd != "" {
			w.Header().Set("Content-Disposition", cd)
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if cl := resp.Header.Get("Content-Length"); cl != "" {
			w.Header().Set("Content-Length", cl)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, io.LimitReader(resp.Body, 8<<20+1024))
		return nil
	case http.StatusNotFound:
		return httpx.NotFound("文件不存在或已过期")
	case http.StatusUnauthorized:
		return httpx.Biz("个人助理鉴权失败")
	default:
		return clawStatusErr(resp.StatusCode)
	}
}
