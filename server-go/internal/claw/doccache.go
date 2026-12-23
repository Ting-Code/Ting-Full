package claw

import (
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// docCache 记住飞书 CLI 自己输出的说明（--help、skills、schema、分组命令列表），
// 只是 CLI 文档的进程内缓存，不是命令清单，也不决定某条命令能不能执行。
// 目的：模型在同一轮或后续消息里不必反复查同一份说明，省下工具轮数。
type docCache struct {
	mu      sync.Mutex
	entries map[string]*docEntry
	order   []string // 按最近使用排序，末尾最新
}

type docEntry struct {
	label string
	text  string
	at    time.Time
}

const (
	maxDocEntries    = 24
	maxDocEntryRunes = 6000
	docCacheTTL      = 6 * time.Hour
	// 附在系统提示里的说明总量上限，避免撑大上下文。
	maxDocNotesRunes = 3500
	maxDocNotesItems = 4
)

func newDocCache() *docCache {
	return &docCache{entries: make(map[string]*docEntry)}
}

// docKey 归一化参数：去掉程序追加的 --as bot，其余保持原样。
func docKey(args []string) string {
	var kept []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--as" && i+1 < len(args) {
			i++
			continue
		}
		if strings.HasPrefix(args[i], "--as=") {
			continue
		}
		kept = append(kept, args[i])
	}
	return strings.Join(kept, "\x00")
}

func docLabel(args []string) string {
	return "lark-cli " + strings.ReplaceAll(docKey(args), "\x00", " ")
}

// isDocQuery 判断这次调用是否只是读取 CLI 自带说明。
func isDocQuery(args []string) bool {
	if hasHelpFlag(args) {
		return true
	}
	path := commandPath(args)
	if len(path) == 0 {
		return true
	}
	switch path[0] {
	case "help", "skills", "schema":
		return true
	}
	return false
}

// looksLikeDocOutput 判断分组命令或顶层调用的输出是否只是帮助文本。
func looksLikeDocOutput(out string) bool {
	return strings.Contains(out, "Available Commands:") || strings.Contains(out, "AGENT QUICKSTART") || strings.Contains(out, "\nUsage:\n")
}

func (c *docCache) get(args []string) (string, bool) {
	if c == nil {
		return "", false
	}
	key := docKey(args)
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok {
		return "", false
	}
	if time.Since(e.at) > docCacheTTL {
		delete(c.entries, key)
		c.removeOrderLocked(key)
		return "", false
	}
	c.touchLocked(key)
	return e.text, true
}

func (c *docCache) put(args []string, text string) {
	if c == nil || strings.TrimSpace(text) == "" {
		return
	}
	if utf8.RuneCountInString(text) > maxDocEntryRunes {
		// 太长的说明不缓存，避免截断后误导模型。
		return
	}
	key := docKey(args)
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.entries[key]; !ok {
		c.order = append(c.order, key)
	}
	c.entries[key] = &docEntry{label: docLabel(args), text: text, at: time.Now()}
	c.touchLocked(key)
	for len(c.order) > maxDocEntries {
		old := c.order[0]
		c.order = c.order[1:]
		delete(c.entries, old)
	}
}

func (c *docCache) touchLocked(key string) {
	c.removeOrderLocked(key)
	c.order = append(c.order, key)
}

func (c *docCache) removeOrderLocked(key string) {
	for i, k := range c.order {
		if k == key {
			c.order = append(c.order[:i], c.order[i+1:]...)
			return
		}
	}
}

// notes 返回最近用过的若干份说明，附在系统提示后，供后续消息直接参考。
func (c *docCache) notes() string {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var parts []string
	total := 0
	for i := len(c.order) - 1; i >= 0 && len(parts) < maxDocNotesItems; i-- {
		e, ok := c.entries[c.order[i]]
		if !ok || time.Since(e.at) > docCacheTTL {
			continue
		}
		n := utf8.RuneCountInString(e.text)
		if total+n > maxDocNotesRunes {
			continue
		}
		total += n
		parts = append(parts, "$ "+e.label+"\n"+strings.TrimSpace(e.text))
	}
	if len(parts) == 0 {
		return ""
	}
	return "最近查过的飞书 CLI 自带说明（程序缓存的 CLI 原文，可直接参考，不必再为同一条命令重复查 --help、skills 或 schema；" +
		"CLI 升级或说明与实际不符时仍以 CLI 当前输出为准）：\n" + strings.Join(parts, "\n\n")
}
