package claw

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	maxHistoryChats    = 64
	maxHistoryMessages = 24
	maxHistoryAge      = 30 * 24 * time.Hour
	pendingTTL         = 10 * time.Minute
)

type pendingAction struct {
	ToolName  string    `json:"tool_name,omitempty"`
	Args      []string  `json:"args"`
	Preview   string    `json:"preview"`
	Summary   string    `json:"summary,omitempty"` // 给用户看的操作说明（做什么、对谁、内容）
	NeedYes   bool      `json:"need_yes,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type chatState struct {
	Messages  []chatMessage  `json:"messages"`
	Pending   *pendingAction `json:"pending,omitempty"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// memoryStore 保存每个用户+会话的最近对话。dir 非空时写入磁盘，重启后仍可接上。
type memoryStore struct {
	mu    sync.Mutex
	chats map[string]*chatState
	dir   string
}

func newMemoryStore() *memoryStore {
	return &memoryStore{chats: make(map[string]*chatState)}
}

// newPersistentMemoryStore 从 dir/history 读取已保存的对话。
func newPersistentMemoryStore(dir string) (*memoryStore, error) {
	m := newMemoryStore()
	if dir == "" {
		return m, nil
	}
	hdir := filepath.Join(dir, "history")
	if err := os.MkdirAll(hdir, 0o700); err != nil {
		return m, err
	}
	m.dir = hdir
	entries, err := os.ReadDir(hdir)
	if err != nil {
		return m, err
	}
	now := time.Now()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(hdir, e.Name()))
		if err != nil {
			continue
		}
		var rec diskChat
		if json.Unmarshal(b, &rec) != nil || rec.Key == "" || rec.State == nil {
			continue
		}
		if now.Sub(rec.State.UpdatedAt) > maxHistoryAge {
			_ = os.Remove(filepath.Join(hdir, e.Name()))
			continue
		}
		if len(rec.State.Messages) > maxHistoryMessages {
			rec.State.Messages = rec.State.Messages[len(rec.State.Messages)-maxHistoryMessages:]
		}
		m.chats[rec.Key] = rec.State
	}
	m.purgeLocked(now)
	return m, nil
}

type diskChat struct {
	Key   string     `json:"key"`
	State *chatState `json:"state"`
}

func chatFile(dir, key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(dir, hex.EncodeToString(sum[:16])+".json")
}

// saveLocked 把一个会话写到磁盘（先写临时文件再改名）。
func (m *memoryStore) saveLocked(key string) {
	if m.dir == "" {
		return
	}
	st := m.chats[key]
	path := chatFile(m.dir, key)
	if st == nil {
		_ = os.Remove(path)
		return
	}
	b, err := json.Marshal(diskChat{Key: key, State: st})
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

func (m *memoryStore) removeLocked(key string) {
	if m.dir != "" {
		_ = os.Remove(chatFile(m.dir, key))
	}
}

func memoryKey(openID, chatID string) string {
	if chatID == "" {
		chatID = "p2p:" + openID
	}
	return openID + "\x1f" + chatID
}

func (m *memoryStore) snapshot(key string, now time.Time) (msgs []chatMessage, pending *pendingAction) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.purgeLocked(now)
	st := m.chats[key]
	if st == nil {
		return nil, nil
	}
	if len(st.Messages) > 0 {
		msgs = append([]chatMessage(nil), st.Messages...)
	}
	if st.Pending != nil {
		if now.Sub(st.Pending.CreatedAt) > pendingTTL {
			st.Pending = nil
		} else {
			cp := *st.Pending
			pending = &cp
		}
	}
	return msgs, pending
}

func (m *memoryStore) append(key string, now time.Time, msgs ...chatMessage) {
	if len(msgs) == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.purgeLocked(now)
	st := m.chats[key]
	if st == nil {
		st = &chatState{}
		m.chats[key] = st
	}
	st.Messages = append(st.Messages, msgs...)
	if len(st.Messages) > maxHistoryMessages {
		st.Messages = append([]chatMessage(nil), st.Messages[len(st.Messages)-maxHistoryMessages:]...)
	}
	st.UpdatedAt = now
	m.saveLocked(key)
}

func (m *memoryStore) setPending(key string, now time.Time, pending *pendingAction) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.purgeLocked(now)
	st := m.chats[key]
	if st == nil {
		st = &chatState{}
		m.chats[key] = st
	}
	if pending == nil {
		st.Pending = nil
	} else {
		cp := *pending
		st.Pending = &cp
	}
	st.UpdatedAt = now
	m.saveLocked(key)
}

func (m *memoryStore) clearPending(key string, now time.Time) {
	m.setPending(key, now, nil)
}

func (m *memoryStore) purgeLocked(now time.Time) {
	for k, st := range m.chats {
		if now.Sub(st.UpdatedAt) > maxHistoryAge {
			delete(m.chats, k)
			m.removeLocked(k)
		}
	}
	for len(m.chats) > maxHistoryChats {
		var oldest string
		var oldestTime time.Time
		first := true
		for k, st := range m.chats {
			if first || st.UpdatedAt.Before(oldestTime) {
				oldest, oldestTime, first = k, st.UpdatedAt, false
			}
		}
		if oldest != "" {
			delete(m.chats, oldest)
			m.removeLocked(oldest)
		} else {
			break
		}
	}
}
