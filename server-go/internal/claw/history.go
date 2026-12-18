package claw

import (
	"sync"
	"time"
)

const (
	maxHistoryChats    = 64
	maxHistoryMessages = 8
	maxHistoryAge      = 30 * time.Minute
	pendingTTL         = 10 * time.Minute
)

type pendingAction struct {
	Args      []string
	Preview   string
	CreatedAt time.Time
}

type chatState struct {
	Messages  []chatMessage
	Pending   *pendingAction
	UpdatedAt time.Time
}

type memoryStore struct {
	mu    sync.Mutex
	chats map[string]*chatState
}

func newMemoryStore() *memoryStore {
	return &memoryStore{chats: make(map[string]*chatState)}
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
}

func (m *memoryStore) clearPending(key string, now time.Time) {
	m.setPending(key, now, nil)
}

func (m *memoryStore) purgeLocked(now time.Time) {
	for k, st := range m.chats {
		if now.Sub(st.UpdatedAt) > maxHistoryAge {
			delete(m.chats, k)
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
		} else {
			break
		}
	}
}
