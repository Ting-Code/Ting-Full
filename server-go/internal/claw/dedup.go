package claw

import (
	"sync"
	"time"
)

type deduper struct {
	mu  sync.Mutex
	ttl time.Duration
	m   map[string]time.Time
}

func newDeduper(ttl time.Duration) *deduper {
	return &deduper{ttl: ttl, m: make(map[string]time.Time)}
}

// First 在 ttl 内只放行第一次见到的 message_id。
func (d *deduper) First(id string, now time.Time) bool {
	if id == "" {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if t, ok := d.m[id]; ok && now.Sub(t) < d.ttl {
		return false
	}
	d.m[id] = now
	if len(d.m) > 1024 {
		for k, t := range d.m {
			if now.Sub(t) >= d.ttl {
				delete(d.m, k)
			}
		}
	}
	if len(d.m) > 2048 {
		d.m = map[string]time.Time{id: now}
	}
	return true
}
