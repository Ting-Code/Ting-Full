package security

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"ting/server/internal/httpx"
)

// Principal 是当前登录用户：权限快照 + 本会话 Token 哈希（登出/踢人用）。
// 不内嵌 Session，避免与 Snapshot 的 UserID / Username 撞名。
type Principal struct {
	TokenHash string
	*Snapshot
}

type principalKey struct{}

func FromContext(ctx context.Context) *Principal {
	p, _ := ctx.Value(principalKey{}).(*Principal)
	return p
}

// MustUser 取当前用户；路由已要求登录时不会为空。
func MustUser(r *http.Request) *Principal {
	p := FromContext(r.Context())
	if p == nil {
		panic("security: route requires authentication")
	}
	return p
}

type Guard struct {
	sessions     *Sessions
	perms        *Perms
	cookieSecure bool
}

func NewGuard(s *Sessions, p *Perms, cookieSecure bool) *Guard {
	return &Guard{sessions: s, perms: p, cookieSecure: cookieSecure}
}

func TokenFrom(r *http.Request) string {
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimSpace(auth[len("Bearer "):])
	}
	if c, err := r.Cookie(AccessTokenCookie); err == nil {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

// Authenticate 校验会话并装配当前用户。optional 为真时登录态无效按匿名放行（如 CLI 授权跳转）。
func (g *Guard) Authenticate(optional bool) httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, err := g.resolve(r)
			if err != nil {
				if optional {
					next.ServeHTTP(w, r)
					return
				}
				httpx.Fail(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
		})
	}
}

func (g *Guard) resolve(r *http.Request) (*Principal, error) {
	token := TokenFrom(r)
	if token == "" {
		return nil, httpx.Unauthorized("")
	}
	sess, err := g.sessions.Touch(r.Context(), token)
	switch {
	case errors.Is(err, ErrSessionExpired):
		return nil, httpx.Unauthorized("登录已超过最长有效期，请重新登录")
	case errors.Is(err, ErrNoSession):
		return nil, httpx.Unauthorized("")
	case err != nil:
		return nil, err
	}
	snap, err := g.perms.Snapshot(r.Context(), sess.UserID)
	if errors.Is(err, ErrUserUnavailable) {
		return nil, httpx.Unauthorized("账号不存在或已停用")
	}
	if err != nil {
		return nil, err
	}
	return &Principal{TokenHash: sess.TokenHash, Snapshot: snap}, nil
}

// Need 要求具备任一权限码。
func Need(codes ...string) httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := FromContext(r.Context())
			if p == nil {
				httpx.Fail(w, r, httpx.Unauthorized(""))
				return
			}
			if !p.Any(codes...) {
				httpx.Fail(w, r, httpx.Forbidden(""))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// csrfExempt 是来自 CLI 的换票接口，没有 Cookie，无 CSRF 风险。
var csrfExempt = map[string]bool{
	"/api/system/auth/device/code":  true,
	"/api/system/auth/device/token": true,
	"/api/system/auth/cli/token":    true,
}

// CSRF 双提交 Cookie：页面脚本把 XSRF-TOKEN Cookie 的值放进 X-XSRF-TOKEN 头，别的站点读不到这个 Cookie。
// 带 Authorization 头的请求（CLI）不会被浏览器自动附带凭据，跳过。
func (g *Guard) CSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, _ := r.Cookie(CSRFCookie)
		if cookie == nil || cookie.Value == "" {
			http.SetCookie(w, &http.Cookie{Name: CSRFCookie, Value: newCSRFToken(), Path: "/", Secure: g.cookieSecure})
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		default:
			if r.Header.Get("Authorization") == "" && !csrfExempt[r.URL.Path] {
				header := r.Header.Get(CSRFHeader)
				if cookie == nil || header == "" || subtle.ConstantTimeCompare([]byte(header), []byte(cookie.Value)) != 1 {
					slog.DebugContext(r.Context(), "CSRF 校验失败", "path", r.URL.Path)
					httpx.Fail(w, r, httpx.Forbidden("页面已过期，请刷新后重试"))
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func newCSRFToken() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// SetTokenCookie 网页端 Token 只放 HttpOnly Cookie，页面脚本拿不到。maxAge 为 0 表示删除。
func (g *Guard) SetTokenCookie(w http.ResponseWriter, token string, maxAge int) {
	if maxAge <= 0 {
		maxAge = -1
	}
	http.SetCookie(w, &http.Cookie{
		Name: AccessTokenCookie, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: g.cookieSecure, SameSite: http.SameSiteLaxMode,
	})
}