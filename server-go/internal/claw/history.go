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
	ToolName  string          `json:"tool_name,omitempty"`
	Args      []string        `json:"args"`
	Preview   string          `json:"preview"`
	Summary   string          `json:"summary,omitempty"` // 给用户看的操作说明（做什么、对谁、内容）
	NeedYes   bool            `json:"need_yes,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
	Batch     []pendingAction `json:"batch,omitempty"` // 同一次确认里的后续写操作；只挂在队头
}

type chatState struct {
	Messages     []chatMessage  `json:"messages"`
	Digest       string         `json:"digest,omitempty"`        // 被折叠的更早对话摘要，有长度上限
	DigestGen    uint64         `json:"digest_gen,omitempty"`    // 每次折叠加一，后台改写只能写回同一代
	DigestSource string         `json:"digest_source,omitempty"` // 后台滚动摘要用的已脱敏材料
	Pending      *pendingAction `json:"pending,omitempty"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

// memoryStore 保存每个用户+会话的最近对话。dir 非空时写入磁盘，重启后仍可接上。
type memoryStore struct {
	mu     sync.Mutex
	chats  map[string]*chatState
	dir    string
	onFold func(key string, gen uint64)
	log    interface {
		Warn(msg string, args ...any)
		Info(msg string, args ...any)
	}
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
		// 启动只做抽取折叠，不调用模型。
		if len(rec.State.Messages) > maxHistoryHighWater {
			drop := len(rec.State.Messages) - maxHistoryMessages
			folded := rec.State.Messages[:drop]
			rec.State.DigestSource = foldSourceText(rec.State.Digest, folded)
			rec.State.Digest = mergeDigest(rec.State.Digest, distillMessages(folded))
			rec.State.DigestGen++
			rec.State.Messages = rec.State.Messages[drop:]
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
		if m.log != nil {
			m.log.Warn("对话历史编码失败", "err", err.Error())
		}
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		if m.log != nil {
			m.log.Warn("对话历史写入失败", "err", err.Error())
		}
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		if m.log != nil {
			m.log.Warn("对话历史落盘失败", "err", err.Error())
		}
	}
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
			pending = clonePending(st.Pending)
		}
	}
	return msgs, pending
}

func (m *memoryStore) append(key string, now time.Time, msgs ...chatMessage) {
	if len(msgs) == 0 {
		return
	}
	m.mu.Lock()
	m.purgeLocked(now)
	st := m.chats[key]
	if st == nil {
		st = &chatState{}
		m.chats[key] = st
	}
	st.Messages = append(st.Messages, msgs...)
	folded := false
	var gen uint64
	if len(st.Messages) > maxHistoryHighWater {
		drop := len(st.Messages) - maxHistoryMessages
		dropped := st.Messages[:drop]
		st.DigestSource = foldSourceText(st.Digest, dropped)
		st.Digest = mergeDigest(st.Digest, distillMessages(dropped))
		st.DigestGen++
		st.Messages = append([]chatMessage(nil), st.Messages[drop:]...)
		folded = true
		gen = st.DigestGen
	}
	st.UpdatedAt = now
	m.saveLocked(key)
	hook := m.onFold
	m.mu.Unlock()
	if folded && hook != nil {
		hook(key, gen)
	}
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
		st.Pending = clonePending(pending)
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

// clonePending 深拷贝待确认操作（含同批后续项）。
func clonePending(p *pendingAction) *pendingAction {
	if p == nil {
		return nil
	}
	cp := *p
	if len(p.Args) > 0 {
		cp.Args = append([]string(nil), p.Args...)
	}
	if len(p.Batch) > 0 {
		cp.Batch = make([]pendingAction, len(p.Batch))
		for i := range p.Batch {
			item := p.Batch[i]
			item.Batch = nil
			if len(p.Batch[i].Args) > 0 {
				item.Args = append([]string(nil), p.Batch[i].Args...)
			}
			cp.Batch[i] = item
		}
	}
	return &cp
}

// pendingActions 展开队头及其同批后续项，顺序与登记时一致。
func pendingActions(p *pendingAction) []pendingAction {
	if p == nil {
		return nil
	}
	out := make([]pendingAction, 0, 1+len(p.Batch))
	head := *p
	head.Batch = nil
	out = append(out, head)
	for _, item := range p.Batch {
		cp := item
		cp.Batch = nil
		out = append(out, cp)
	}
	return out
}

// mergePendingBatch 把同一次确认里的多条写操作收成队头+Batch。
func mergePendingBatch(items []*pendingAction) *pendingAction {
	if len(items) == 0 {
		return nil
	}
	head := clonePending(items[0])
	head.Batch = nil
	for _, it := range items[1:] {
		if it == nil {
			continue
		}
		cp := *it
		cp.Batch = nil
		if len(it.Args) > 0 {
			cp.Args = append([]string(nil), it.Args...)
		}
		head.Batch = append(head.Batch, cp)
	}
	return head
}

// digestRewriteJob 返回某一代摘要的后台改写材料。代数已变化时 ok 为 false。
type digestJob struct {
	key string
	gen uint64
}

// pendingDigestJobs 返回仍有待改写材料的会话，供启动后续跑。
func (m *memoryStore) pendingDigestJobs() []digestJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []digestJob
	for key, st := range m.chats {
		if st == nil || strings.TrimSpace(st.DigestSource) == "" {
			continue
		}
		out = append(out, digestJob{key: key, gen: st.DigestGen})
	}
	return out
}

func (m *memoryStore) digestRewriteJob(key string, gen uint64) (source string, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.chats[key]
	if st == nil || st.DigestGen != gen || strings.TrimSpace(st.DigestSource) == "" {
		return "", false
	}
	return st.DigestSource, true
}

// applyDigestRewrite 仅在代数仍是 gen 时写入模型摘要，避免旧结果盖掉更新的折叠。
func (m *memoryStore) applyDigestRewrite(key string, gen uint64, digest string) bool {
	digest = strings.TrimSpace(digest)
	if digest == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.chats[key]
	if st == nil || st.DigestGen != gen {
		return false
	}
	st.Digest = capDigest(digest)
	st.DigestSource = ""
	m.saveLocked(key)
	return true
}

// sessionDigest 返回该会话被折叠的更早对话摘要（可能为空）。
func (m *memoryStore) sessionDigest(key string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.chats[key]
	if st == nil {
		return ""
	}
	return st.Digest
}

// rewriteLastTurn 替换会话最后一条用户消息和最后一条助手消息的内容。
func (m *memoryStore) rewriteLastTurn(key, user, assistant string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.chats[key]
	if st == nil {
		return
	}
	gotA, gotU := false, false
	for i := len(st.Messages) - 1; i >= 0; i-- {
		if !gotA && st.Messages[i].Role == "assistant" {
			st.Messages[i].Content = assistant
			gotA = true
			continue
		}
		if gotA && !gotU && st.Messages[i].Role == "user" {
			st.Messages[i].Content = user
			gotU = true
			break
		}
	}
	m.saveLocked(key)
}

func (m *memoryStore) digestGen(key string) uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.chats[key]
	if st == nil {
		return 0
	}
	return st.DigestGen
}
