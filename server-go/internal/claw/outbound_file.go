package claw

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	toolNameDeliverFile = "deliver_file"

	// 与接收侧对齐：一次最多 3 个，单个最多 8MB。
	maxDeliverFiles     = 3
	maxDeliverFileBytes = 8 << 20

	maxOutboundFilesPerSession = 30

	// 写入网页历史 / 回复里的下载标记：标准 Markdown 链接，前端识别 claw-file: 协议。
	clawFileScheme = "claw-file:"
)

// deliveredFile 是本回合已交给当前用户的一个文件（网页靠它生成下载标记）。
type deliveredFile struct {
	ID   string
	Name string
	Size int64
}

func (s *turnScope) addDelivered(f deliveredFile) {
	if s == nil || f.ID == "" {
		return
	}
	s.mu.Lock()
	s.delivered = append(s.delivered, f)
	s.mu.Unlock()
}

func (s *turnScope) deliveredList() []deliveredFile {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]deliveredFile(nil), s.delivered...)
}

// appendDeliveredMarkers 在网页回复末尾附上可下载标记；历史只记文件名，不含文件内容。
func appendDeliveredMarkers(text string, files []deliveredFile) string {
	if len(files) == 0 {
		return text
	}
	var b strings.Builder
	b.WriteString(strings.TrimRight(text, "\n"))
	if strings.TrimSpace(text) != "" {
		b.WriteString("\n\n")
	}
	b.WriteString("已交回文件：")
	for i, f := range files {
		if i > 0 {
			b.WriteString("、")
		}
		name := f.Name
		if name == "" {
			name = "file"
		}
		fmt.Fprintf(&b, "[%s](%s%s)", name, clawFileScheme, f.ID)
	}
	return b.String()
}

type outboundMeta struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	Session   string    `json:"session"`
	CreatedAt time.Time `json:"created_at"`
}

func (b *Bot) outboundRoot() string {
	if b == nil {
		return ""
	}
	if d := strings.TrimSpace(b.cfg.DataDir); d != "" {
		return filepath.Join(d, "outbound")
	}
	return filepath.Join(ensureCommandWorkDir(b.cfg), "outbound")
}

func sessionOutboundDir(root, memKey string) string {
	sum := sha256.Sum256([]byte(memKey))
	return filepath.Join(root, hex.EncodeToString(sum[:8]))
}

func (b *Bot) resolveDeliverPath(scope *turnScope, raw string) (abs string, name string, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", fmt.Errorf("path 不能为空")
	}
	if touchesSecretPath(raw) {
		return "", "", fmt.Errorf("不允许交回密钥、环境文件或 SSH 私钥路径下的文件")
	}
	workDir := ensureCommandWorkDir(b.cfg)
	var inboxDir string
	if scope != nil {
		key := memoryKey(scope.msg.UserID, scope.msg.SessionID)
		sum := sha256.Sum256([]byte(key))
		inboxDir = filepath.Join(b.inboxRoot(), hex.EncodeToString(sum[:8]))
	}
	candidate := raw
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(workDir, candidate)
	}
	candidate = filepath.Clean(candidate)
	if touchesSecretPath(candidate) {
		return "", "", fmt.Errorf("不允许交回密钥、环境文件或 SSH 私钥路径下的文件")
	}
	info, err := os.Lstat(candidate)
	if err != nil {
		return "", "", fmt.Errorf("找不到文件：%s", filepath.Base(candidate))
	}
	if info.Mode()&os.ModeSymlink != 0 {
		real, err := filepath.EvalSymlinks(candidate)
		if err != nil {
			return "", "", fmt.Errorf("无法解析符号链接")
		}
		candidate = real
		info, err = os.Stat(candidate)
		if err != nil {
			return "", "", fmt.Errorf("找不到文件")
		}
	}
	if !info.Mode().IsRegular() {
		return "", "", fmt.Errorf("只能交回普通文件，不能交回目录或特殊文件")
	}
	if info.Size() > maxDeliverFileBytes {
		return "", "", fmt.Errorf("文件太大，单个最多 8MB（当前约 %s）", formatByteSize(info.Size()))
	}
	if info.Size() <= 0 {
		return "", "", fmt.Errorf("文件是空的")
	}
	if !pathUnderRoot(candidate, workDir) && (inboxDir == "" || !pathUnderRoot(candidate, inboxDir)) {
		return "", "", fmt.Errorf("只能交回工作目录或当前会话收件箱里的文件")
	}
	if touchesSecretPath(candidate) {
		return "", "", fmt.Errorf("不允许交回密钥、环境文件或 SSH 私钥路径下的文件")
	}
	return candidate, safeFileName(filepath.Base(candidate)), nil
}

func pathUnderRoot(abs, root string) bool {
	abs = filepath.Clean(abs)
	root = filepath.Clean(root)
	if root == "" || abs == "" {
		return false
	}
	sep := string(os.PathSeparator)
	if abs == root {
		return false
	}
	return strings.HasPrefix(abs, root+sep)
}

func formatByteSize(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1fMB", float64(n)/(1<<20))
	}
	if n >= 1<<10 {
		return fmt.Sprintf("%dKB", (n+512)/1024)
	}
	return fmt.Sprintf("%dB", n)
}

func (b *Bot) storeOutboundFile(scope *turnScope, abs, name string) (deliveredFile, error) {
	if b == nil || scope == nil {
		return deliveredFile{}, fmt.Errorf("无法确定当前对话")
	}
	key := memoryKey(scope.msg.UserID, scope.msg.SessionID)
	dir := sessionOutboundDir(b.outboundRoot(), key)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return deliveredFile{}, fmt.Errorf("无法保存待交回文件")
	}
	id, err := randomOutboundID()
	if err != nil {
		return deliveredFile{}, err
	}
	src, err := os.Open(abs)
	if err != nil {
		return deliveredFile{}, fmt.Errorf("打不开文件")
	}
	defer src.Close()

	destPath := filepath.Join(dir, id+".bin")
	dst, err := os.OpenFile(destPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return deliveredFile{}, fmt.Errorf("无法保存待交回文件")
	}
	written, copyErr := io.Copy(dst, io.LimitReader(src, maxDeliverFileBytes+1))
	closeErr := dst.Close()
	if copyErr != nil {
		_ = os.Remove(destPath)
		return deliveredFile{}, fmt.Errorf("读取文件失败")
	}
	if closeErr != nil {
		_ = os.Remove(destPath)
		return deliveredFile{}, fmt.Errorf("保存文件失败")
	}
	if written > maxDeliverFileBytes {
		_ = os.Remove(destPath)
		return deliveredFile{}, fmt.Errorf("文件太大，单个最多 8MB")
	}
	meta := outboundMeta{
		ID:        id,
		Name:      name,
		Size:      written,
		Session:   scope.msg.SessionID,
		CreatedAt: time.Now().UTC(),
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		_ = os.Remove(destPath)
		return deliveredFile{}, fmt.Errorf("保存文件元数据失败")
	}
	if err := os.WriteFile(filepath.Join(dir, id+".json"), metaBytes, 0o600); err != nil {
		_ = os.Remove(destPath)
		return deliveredFile{}, fmt.Errorf("保存文件元数据失败")
	}
	pruneOutboundDir(dir, maxOutboundFilesPerSession)
	return deliveredFile{ID: id, Name: name, Size: written}, nil
}

func randomOutboundID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("生成文件标识失败")
	}
	return hex.EncodeToString(b[:]), nil
}

func pruneOutboundDir(dir string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type item struct {
		id  string
		mod time.Time
	}
	var items []item
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(name, ".json")
		info, err := e.Info()
		if err != nil {
			continue
		}
		items = append(items, item{id: id, mod: info.ModTime()})
	}
	if len(items) <= keep {
		return
	}
	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			if items[j].mod.Before(items[i].mod) {
				items[i], items[j] = items[j], items[i]
			}
		}
	}
	drop := len(items) - keep
	for i := 0; i < drop; i++ {
		id := items[i].id
		_ = os.Remove(filepath.Join(dir, id+".bin"))
		_ = os.Remove(filepath.Join(dir, id+".json"))
	}
}

func (b *Bot) openOutboundFile(sessionID, id string) (meta outboundMeta, f *os.File, err error) {
	id = strings.TrimSpace(id)
	sessionID = strings.TrimSpace(sessionID)
	if b == nil || sessionID == "" || id == "" || len(id) > 64 || strings.ContainsAny(id, "/\\.") {
		return outboundMeta{}, nil, fmt.Errorf("文件不存在")
	}
	for _, r := range id {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return outboundMeta{}, nil, fmt.Errorf("文件不存在")
		}
	}
	userID := b.cfg.OwnerOpenID
	if userID == "" {
		userID = "web:local"
	}
	key := memoryKey(userID, sessionID)
	dir := sessionOutboundDir(b.outboundRoot(), key)
	raw, err := os.ReadFile(filepath.Join(dir, id+".json"))
	if err != nil {
		return outboundMeta{}, nil, fmt.Errorf("文件不存在或已过期")
	}
	if err := json.Unmarshal(raw, &meta); err != nil || meta.ID != id {
		return outboundMeta{}, nil, fmt.Errorf("文件元数据损坏")
	}
	if meta.Session != "" && meta.Session != sessionID {
		return outboundMeta{}, nil, fmt.Errorf("文件不属于当前会话")
	}
	bin, err := os.Open(filepath.Join(dir, id+".bin"))
	if err != nil {
		return outboundMeta{}, nil, fmt.Errorf("文件不存在或已过期")
	}
	return meta, bin, nil
}

func isImageFileName(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
		return true
	default:
		return false
	}
}

func feishuUploadFileType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".opus":
		return "opus"
	case ".mp4":
		return "mp4"
	case ".pdf":
		return "pdf"
	case ".doc", ".docx":
		return "doc"
	case ".xls", ".xlsx":
		return "xls"
	case ".ppt", ".pptx":
		return "ppt"
	default:
		return "stream"
	}
}

// outboundFile 是一条要作为文件/图片发回当前对话的内容。
type outboundFile struct {
	MessageID string
	ChatID    string
	ChatType  string
	Name      string
	Data      []byte
	IsImage   bool
}

// fileSender 可选：渠道能把文件发回当前对话（飞书）。网页渠道不实现，改走下载标记。
type fileSender interface {
	ReplyFile(ctx context.Context, to outboundFile) error
}

func detectContentTypeForFile(name string, head []byte) string {
	if ct := http.DetectContentType(head); ct != "" && ct != "application/octet-stream" {
		return ct
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".pdf":
		return "application/pdf"
	case ".txt", ".log", ".csv", ".md", ".json":
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}

func contentDispositionAttachment(name string) string {
	name = safeFileName(name)
	if name == "" {
		name = "file"
	}
	ascii := name
	if !isASCIIFilename(ascii) {
		ascii = "file" + filepath.Ext(name)
		if ascii == "file" {
			ascii = "file.bin"
		}
	}
	return fmt.Sprintf("attachment; filename=\"%s\"; filename*=UTF-8''%s", ascii, percentEncodeFilename(name))
}

func isASCIIFilename(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c >= 0x7f || c == '"' || c == '\\' {
			return false
		}
	}
	return true
}

func percentEncodeFilename(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '-' || r == '_' || r == '.' || r == '~' {
			b.WriteRune(r)
			continue
		}
		var buf [4]byte
		n := utf8.EncodeRune(buf[:], r)
		for i := 0; i < n; i++ {
			fmt.Fprintf(&b, "%%%02X", buf[i])
		}
	}
	return b.String()
}
