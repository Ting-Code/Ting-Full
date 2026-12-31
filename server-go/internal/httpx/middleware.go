package httpx

import (
	"context"
	"encoding/hex"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
)

type ctxKey int

const (
	traceKey ctxKey = iota
	ipKey
)

func TraceID(ctx context.Context) string {
	s, _ := ctx.Value(traceKey).(string)
	return s
}

func ClientIP(ctx context.Context) string {
	s, _ := ctx.Value(ipKey).(string)
	return s
}

func newTraceID() string {
	var b [16]byte
	for i := 0; i < 16; i += 8 {
		v := rand.Uint64()
		for j := 0; j < 8; j++ {
			b[i+j] = byte(v >> (8 * j))
		}
	}
	return hex.EncodeToString(b[:])
}

type Middleware func(http.Handler) http.Handler

// Chain 让 Chain(h, a, b) 等价于 a(b(h))，请求先经过 a。
func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

// Trace 每个请求生成链路号，写入响应头 X-Trace-Id 与返回体。
func Trace(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := newTraceID()
		w.Header().Set("X-Trace-Id", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), traceKey, id)))
	})
}

// RealIP 取客户端地址。hops 是前面可信反向代理的层数：0 只认 TCP 对端；
// 大于 0 时取 X-Forwarded-For 从右数第 hops 个，此时服务端口不能直接对外。
func RealIP(hops int) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := resolveIP(r, hops)
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ipKey, ip)))
		})
	}
}

func resolveIP(r *http.Request, hops int) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if hops > 0 {
		var parts []string
		for _, v := range r.Header.Values("X-Forwarded-For") {
			for _, p := range strings.Split(v, ",") {
				if p = strings.TrimSpace(p); p != "" {
					parts = append(parts, p)
				}
			}
		}
		if len(parts) > 0 {
			host = parts[max(0, len(parts)-hops)]
		}
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() {
			return "127.0.0.1"
		}
		return ip.String()
	}
	return host
}

// Recover 兜住 panic，返回 500 统一体。
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				slog.ErrorContext(r.Context(), "panic", "err", v, "path", r.URL.Path,
					"traceId", TraceID(r.Context()), "stack", string(debug.Stack()))
				Fail(w, r, Internal(""))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// ExtendBodyDeadline 给 prefix 命中的路径（如保存大页面）更长的读写期限，
// 避免慢速上传在读完请求体之前被服务器统一的 ReadTimeout 掐断。其他路径不受影响。
// 期限从延长时算起，同时放宽写期限，保证读完后还能把响应写回去。
func ExtendBodyDeadline(prefix string, d time.Duration) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, prefix) && r.Body != nil && r.Body != http.NoBody {
				rc := http.NewResponseController(w)
				deadline := time.Now().Add(d)
				if err := rc.SetReadDeadline(deadline); err != nil {
					slog.DebugContext(r.Context(), "延长读取期限失败", "path", r.URL.Path, "err", err)
				}
				if err := rc.SetWriteDeadline(deadline); err != nil {
					slog.DebugContext(r.Context(), "延长写入期限失败", "path", r.URL.Path, "err", err)
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// LimitBody 限制请求体大小；prefix 命中的路径用更大的上限（如发布 HTML）。
func LimitBody(def int64, prefix string, large int64) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil && r.Body != http.NoBody {
				n := def
				if strings.HasPrefix(r.URL.Path, prefix) {
					n = large
				}
				if strings.HasPrefix(r.URL.Path, "/api/agent/chat") && n < 24<<20 {
					n = 24 << 20
				}
				r.Body = http.MaxBytesReader(w, r.Body, n)
			}
			next.ServeHTTP(w, r)
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (s *statusWriter) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += n
	return n, err
}

func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// AccessLog 记录接口请求；5xx 记 error，慢请求记 warn，其余 debug。
func AccessLog(slow time.Duration) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w}
			next.ServeHTTP(sw, r)
			cost := time.Since(start)
			level := slog.LevelDebug
			switch {
			case sw.status >= 500:
				level = slog.LevelError
			case cost >= slow:
				level = slog.LevelWarn
			}
			slog.Log(r.Context(), level, "http", "method", r.Method, "path", r.URL.Path, "status", sw.status,
				"bytes", sw.bytes, "costMs", cost.Milliseconds(), "ip", ClientIP(r.Context()), "traceId", TraceID(r.Context()))
		})
	}
}