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
func (l *longMemory) Read(openID string) string {
	if l == nil || openID == "" {
		return ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.TrimSpace(l.readLocked(openID))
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
	l.mu.Lock()
	defer l.mu.Unlock()
	lines := splitNotes(l.readLocked(openID))
	switch action {
	case "", "add":
		for _, ln := range lines {
			if noteText(ln) == text {
				return "这条已经在长期记忆里。", nil
			}
		}
		lines = append(lines, "- "+time.Now().Format("2006-01-02")+" "+text)
		for len(lines) > 1 && utf8.RuneCountInString(strings.Join(lines, "\n")) > maxLongMemoryRunes {
			lines = lines[1:]
		}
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
