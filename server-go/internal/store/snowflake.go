package store

import (
	"sync"
	"time"
)

// 与 MyBatis-Plus 默认雪花算法同纪元、同位布局（41 位毫秒 + 10 位节点 + 12 位序列），
// 新旧数据的编号大小顺序一致，按 id 倒序仍等于按时间倒序。
const snowflakeEpoch = 1288834974657

type Snowflake struct {
	mu     sync.Mutex
	node   int64
	lastMs int64
	seq    int64
}

func NewSnowflake(node int64) *Snowflake { return &Snowflake{node: node & 1023} }

func (s *Snowflake) Next() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	if now <= s.lastMs {
		// 同一毫秒或时钟回拨：沿用上次时间继续加序列，序列用完借下一毫秒，不阻塞等待
		now = s.lastMs
		s.seq = (s.seq + 1) & 4095
		if s.seq == 0 {
			now++
		}
	} else {
		s.seq = 0
	}
	s.lastMs = now
	return (now-snowflakeEpoch)<<22 | s.node<<12 | s.seq
}