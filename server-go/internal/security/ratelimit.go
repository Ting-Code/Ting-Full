package security

import (
	"net/http"
	"sync"
	"time"

	"ting/server/internal/httpx"
)

// RateLimit 按客户端 IP 固定窗口限流，对应原网关 Sentinel 的登录、验证码规则。
// 单实例内存计数；多实例部署时每个实例各自计数，上限按实例数放大。
type RateLimit struct {
	limit  int
	window time.Duration
	mu     sync.Mutex
	hits   map[string]*window
	last   time.Time
}

type window struct {
	start time.Time
	count int
}

func NewRateLimit(limit int, per time.Duration) *RateLimit {
	return &RateLimit{limit: limit, window: per, hits: map[string]*window{}}
}

func (l *RateLimit) Allow(key string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.last) > l.window {
		for k, w := range l.hits {
			if now.Sub(w.start) >= l.window {
				delete(l.hits, k)
			}
		}
		l.last = now
	}
	w := l.hits[key]
	if w == nil || now.Sub(w.start) >= l.window {
		l.hits[key] = &window{start: now, count: 1}
		return true
	}
	if w.count >= l.limit {
		return false
	}
	w.count++
	return true
}

func (l *RateLimit) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !l.Allow(httpx.ClientIP(r.Context())) {
			httpx.Fail(w, r, httpx.TooMany("请求过于频繁，请稍后再试"))
			return
		}
		next.ServeHTTP(w, r)
	})
}