package claw

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	maxLongMemoryRunes = 3000
	maxLongMemoryNote  = 300
)

// longMemory 按用户保存少量长期记忆，每个用户一个 Markdown 文件。
// dir 为空时只保存在内存里。
type longMemory struct {
	mu  sync.Mutex
	dir string
	m   map[string]string
}

func newLongMemory(dir string) (*longMemory, error) {
	l := &longMemory{m: make(map[string]string)}
	if dir == "" {
		return l, nil
	}
	md := filepath.Join(dir, "memory")
	if err := os.MkdirAll(md, 0o700); err != nil {
		return l, err
	}
	l.dir = md
	return l, nil
}

func (l *longMemory) path(openID string) string {
	sum := sha256.Sum256([]byte(openID))
	return filepath.Join(l.dir, hex.EncodeToString(sum[:16])+".md")
}

func (l *longMemory) readLocked(openID string) string {
	if v, ok := l.m[openID]; ok {
		return v
	}
	if l.dir == "" {
		return ""
	}
	b, err := os.ReadFile(l.path(openID))
	if err != nil {
		return ""
	}
	v := string(b)
	l.m[openID] = v
	return v
}

// Read 返回该用户的长期记忆文本。
// 读取时跳过「某文档读不到、没有权限」这类一次性的失败结论：它们可能早已过时，
// 不能当作长期事实喂给模型。磁盘上的文件不改动。
func (l *longMemory) Read(openID string) string {
	if l == nil || openID == "" {
		return ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	var kept []string
	for _, ln := range splitNotes(l.readLocked(openID)) {
		if staleFailureNote(noteText(ln)) {
			continue
		}
		kept = append(kept, ln)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

func (l *longMemory) writeLocked(openID, content string) error {
	l.m[openID] = content
	if l.dir == "" {
		return nil
	}
	path := l.path(openID)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Update 追加或删除一条长期记忆。
func (l *longMemory) Update(openID, action, text string) (string, error) {
	if l == nil || openID == "" {
		return "", fmt.Errorf("长期记忆不可用")
	}
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return "", fmt.Errorf("text 不能为空")
	}
	if utf8.RuneCountInString(text) > maxLongMemoryNote {
		return "", fmt.Errorf("一条记忆最多 %d 字", maxLongMemoryNote)
	}
	if looksSecret(text) {
		return "", fmt.Errorf("不要把密钥、令牌或密码写进长期记忆")
	}
	if looksLikePromptInjection(text) {
		return "", fmt.Errorf("不要把提示注入或改规则话术写进长期记忆")
	}
	if (action == "" || action == "add") && staleFailureNote(text) {
		return "", fmt.Errorf("不要把某次读取失败、没有权限这类临时结果写进长期记忆；权限或可读性变化后它就会过时")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	lines := splitNotes(l.readLocked(openID))
	if action == "" || action == "add" {
		kept := lines[:0:0]
		for _, ln := range lines {
			if !staleFailureNote(noteText(ln)) {
				kept = append(kept, ln)
			}
		}
		lines = kept
	}
	switch action {
	case "", "add":
		for _, ln := range lines {
			if noteText(ln) == text {
				return "这条已经在长期记忆里。", nil
			}
		}
		lines = append(lines, "- "+time.Now().Format("2006-01-02")+" "+text)
		lines = compactLongMemory(lines)
	case "remove":
		kept := lines[:0]
		removed := 0
		for _, ln := range lines {
			if strings.Contains(noteText(ln), text) {
				removed++
				continue
			}
			kept = append(kept, ln)
		}
		lines = kept
		if removed == 0 {
			return "长期记忆里没有匹配的内容。", nil
		}
	default:
		return "", fmt.Errorf("action 只能是 add 或 remove")
	}
	content := ""
	if len(lines) > 0 {
		content = strings.Join(lines, "\n") + "\n"
	}
	if err := l.writeLocked(openID, content); err != nil {
		return "", fmt.Errorf("长期记忆写入失败")
	}
	if content == "" {
		return "已更新。当前长期记忆为空。", nil
	}
	return "已更新。当前长期记忆：\n" + strings.TrimSpace(content), nil
}

// compactLongMemory 超限时把最早若干条提炼成一条「较早记忆」要点，而不是整条丢掉。
func compactLongMemory(lines []string) []string {
	for len(lines) > 1 && utf8.RuneCountInString(strings.Join(lines, "\n")) > maxLongMemoryRunes {
		// 为「较早记忆」摘要预留空间，再决定丢掉多少旧条。
		budget := maxLongMemoryRunes - maxLongMemoryNote - 24
		if budget < 200 {
			budget = 200
		}
		drop := 1
		for drop < len(lines)-1 {
			joined := strings.Join(lines[drop:], "\n")
			if utf8.RuneCountInString(joined) <= budget {
				break
			}
			drop++
		}
		if drop >= len(lines) {
			lines = lines[len(lines)-1:]
			break
		}
		var parts []string
		for _, ln := range lines[:drop] {
			n := noteText(ln)
			if n != "" {
				parts = append(parts, n)
			}
		}
		summary := strings.Join(parts, "；")
		if utf8.RuneCountInString(summary) > maxLongMemoryNote {
			summary = keepEnds(summary, maxLongMemoryNote)
		}
		compacted := "- "+time.Now().Format("2006-01-02")+" 较早记忆："+summary
		lines = append([]string{compacted}, lines[drop:]...)
		// 若摘要本身仍让总长超限，丢掉最早的压缩条之外的一条。
		if utf8.RuneCountInString(strings.Join(lines, "\n")) > maxLongMemoryRunes && len(lines) > 1 {
			lines = append([]string{lines[0]}, lines[2:]...)
		}
	}
	for len(lines) > 1 && utf8.RuneCountInString(strings.Join(lines, "\n")) > maxLongMemoryRunes {
		lines = lines[1:]
	}
	if len(lines) == 1 && utf8.RuneCountInString(lines[0]) > maxLongMemoryRunes {
		lines[0] = keepEnds(lines[0], maxLongMemoryRunes)
	}
	return lines
}

func splitNotes(s string) []string {
	var out []string
	for _, ln := range strings.Split(s, "\n") {
		if strings.TrimSpace(ln) != "" {
			out = append(out, strings.TrimSpace(ln))
		}
	}
	return out
}

func noteText(line string) string {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- "))
	if len(s) > 11 && s[4] == '-' && s[7] == '-' && s[10] == ' ' {
		s = s[11:]
	}
	return s
}

func looksSecret(s string) bool {
	l := strings.ToLower(s)
	for _, k := range []string{"secret", "password", "passwd", "api_key", "apikey", "access_token", "token=", "密码", "密钥"} {
		if strings.Contains(l, k) {
			return true
		}
	}
	return false
}

// staleFailureNote 判断一条记忆是否是“读不到 / 没有权限”之类的临时失败结论。
// 这类结论取决于当时的权限和工具状态，不应当作长期事实。
func staleFailureNote(text string) bool {
	t := strings.ToLower(text)
	for _, k := range staleFailurePhrases {
		if strings.Contains(t, k) {
			return true
		}
	}
	// 权限类说法要同时提到读取、访问或文档等对象，才算失败结论；
	// 「不要把没有权限的内容发出去」这类约定不算。
	for _, k := range permissionPhrases {
		if !strings.Contains(t, k) {
			continue
		}
		for _, w := range accessWords {
			if strings.Contains(t, w) {
				return true
			}
		}
	}
	return false
}

var staleFailurePhrases = []string{
	"读不到", "无法读取", "不能读取", "读取失败", "读取不了", "没法读取", "无法访问", "访问不了", "无法打开", "打不开",
	"permission denied", "access denied",
}

var permissionPhrases = []string{"没有权限", "无权限", "权限不足", "无权访问", "没有访问权限", "no permission", "forbidden"}

var accessWords = []string{"读", "访问", "打开", "查看", "获取", "文档", "知识库", "页面", "read", "access", "doc", "wiki"}
