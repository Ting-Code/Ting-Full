package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"ting/server/internal/httpx"
	"ting/server/internal/security"
)

const (
	devicePending  = "pending"
	deviceApproved = "approved"
)

type DeviceCodeResponse struct {
	DeviceCode      string `json:"deviceCode"`
	UserCode        string `json:"userCode"`
	VerificationURI string `json:"verificationUri"`
	ExpiresIn       int64  `json:"expiresIn"`
	Interval        int    `json:"interval"`
}

// createDeviceCode CLI 设备码登录（RFC 8628 简化版）：CLI 轮询 device_code，用户在网页输入 user_code 确认。
func (s *Service) createDeviceCode(ctx context.Context) (*DeviceCodeResponse, error) {
	deviceCode := security.RandomToken(32)
	userCode := randomString(captchaChars, 8)
	interval := max(1, s.cfg.Auth.DevicePollInterval)
	ttl := s.cfg.Auth.DeviceCodeTTL
	deviceKey := security.KeyDevice + deviceCode
	if _, err := s.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.HSet(ctx, deviceKey, "userCode", userCode, "status", devicePending,
			"interval", strconv.Itoa(interval), "lastPollAt", "0")
		p.Expire(ctx, deviceKey, ttl)
		p.Set(ctx, security.KeyDeviceUser+userCode, deviceCode, ttl)
		return nil
	}); err != nil {
		return nil, err
	}
	return &DeviceCodeResponse{
		DeviceCode:      deviceCode,
		UserCode:        userCode[:4] + "-" + userCode[4:],
		VerificationURI: s.cfg.Auth.DeviceVerificationURI,
		ExpiresIn:       int64(ttl / time.Second),
		Interval:        interval,
	}, nil
}

func normalizeUserCode(raw string) string {
	raw = strings.ReplaceAll(raw, "-", "")
	raw = strings.ReplaceAll(raw, " ", "")
	return strings.ToUpper(strings.TrimSpace(raw))
}

func (s *Service) deviceLockedMsg() string {
	return fmt.Sprintf("设备码错误次数过多，请 %d 分钟后再试", int(s.cfg.Auth.DeviceConfirmLock.Minutes()))
}

func (s *Service) authorizeDevice(ctx context.Context, p *security.Principal, rawUserCode string) error {
	failKey := security.KeyDeviceConfirmFail + itoa(p.UserID)
	if n, _ := s.rdb.Get(ctx, failKey).Int(); n >= s.cfg.Auth.DeviceConfirmMaxAttempts {
		return httpx.TooMany(s.deviceLockedMsg())
	}
	fail := func() error {
		n, err := s.rdb.Incr(ctx, failKey).Result()
		if err == nil && n == 1 {
			s.rdb.Expire(ctx, failKey, s.cfg.Auth.DeviceConfirmLock)
		}
		if err == nil && n >= int64(s.cfg.Auth.DeviceConfirmMaxAttempts) {
			return httpx.TooMany(s.deviceLockedMsg())
		}
		return httpx.Biz("设备码错误或已过期")
	}

	userCode := normalizeUserCode(rawUserCode)
	if userCode == "" {
		return fail()
	}
	deviceCode, err := s.rdb.Get(ctx, security.KeyDeviceUser+userCode).Result()
	if errors.Is(err, redis.Nil) {
		return fail()
	}
	if err != nil {
		return err
	}
	deviceKey := security.KeyDevice + deviceCode
	session, err := s.rdb.HGetAll(ctx, deviceKey).Result()
	if err != nil {
		return err
	}
	if len(session) == 0 {
		s.rdb.Del(ctx, security.KeyDeviceUser+userCode)
		return fail()
	}
	if session["status"] != devicePending {
		return httpx.Biz("该设备码已使用或已失效")
	}
	a, err := s.findAccount(ctx, s.db, "id", p.UserID)
	if err != nil {
		return err
	}
	if a == nil || a.status != 1 {
		return httpx.Forbidden("账号已停用，请联系管理员")
	}
	if a.passwordExpired {
		return httpx.Biz("请先修改密码后再授权设备")
	}
	if err := s.rdb.HSet(ctx, deviceKey, "status", deviceApproved, "userId", itoa(a.id)).Err(); err != nil {
		return err
	}
	s.rdb.Del(ctx, failKey)
	slog.InfoContext(ctx, "设备授权成功", "userId", a.id, "deviceCodePrefix", deviceCode[:min(8, len(deviceCode))])
	return nil
}

// pollDeviceToken CLI 轮询：未确认 authorization_pending，过快 slow_down，成功返回 Token。
func (s *Service) pollDeviceToken(ctx context.Context, r *http.Request, deviceCode string) (*LoginResponse, error) {
	deviceKey := security.KeyDevice + strings.TrimSpace(deviceCode)
	session, err := s.rdb.HGetAll(ctx, deviceKey).Result()
	if err != nil {
		return nil, err
	}
	if len(session) == 0 {
		return nil, httpx.Biz("expired_token")
	}
	interval, err := strconv.Atoi(session["interval"])
	if err != nil {
		interval = s.cfg.Auth.DevicePollInterval
	}
	lastPoll, _ := strconv.ParseInt(session["lastPollAt"], 10, 64)
	now := time.Now().UnixMilli()
	if lastPoll > 0 && now-lastPoll < int64(interval)*1000 {
		return nil, httpx.TooMany("slow_down")
	}
	s.rdb.HSet(ctx, deviceKey, "lastPollAt", strconv.FormatInt(now, 10))

	switch session["status"] {
	case devicePending:
		return nil, httpx.Biz("authorization_pending")
	case deviceApproved:
	default:
		return nil, httpx.Biz("access_denied")
	}
	cleanup := func() {
		keys := []string{deviceKey}
		if uc := session["userCode"]; uc != "" {
			keys = append(keys, security.KeyDeviceUser+uc)
		}
		s.rdb.Del(ctx, keys...)
	}
	userID, err := strconv.ParseInt(session["userId"], 10, 64)
	if err != nil {
		cleanup()
		return nil, httpx.Biz("access_denied")
	}
	a, err := s.findAccount(ctx, s.db, "id", userID)
	if err != nil {
		return nil, err
	}
	if a == nil || a.status != 1 {
		cleanup()
		return nil, httpx.Biz("access_denied")
	}
	token, err := s.issue(ctx, a, newAttempt(r, a.username, typeDevice, ClientCLI))
	if err != nil {
		return nil, err
	}
	cleanup()
	return &LoginResponse{Token: token, ExpiresInSeconds: s.maxLifetimeSeconds()}, nil
}

// checkLocalCallback CLI 浏览器登录只允许回跳本机 http://127.0.0.1|localhost:端口/callback。
func checkLocalCallback(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return httpx.BadRequest("redirect_uri 无效")
	}
	host := u.Hostname()
	if host != "127.0.0.1" && host != "localhost" {
		return httpx.BadRequest("redirect_uri 只允许本机回跳")
	}
	if !strings.EqualFold(u.Scheme, "http") {
		return httpx.BadRequest("redirect_uri 须为 http")
	}
	if port, err := strconv.Atoi(u.Port()); err != nil || port <= 0 || port > 65535 {
		return httpx.BadRequest("redirect_uri 端口无效")
	}
	if u.Path != "/callback" {
		return httpx.BadRequest("redirect_uri 路径须为 /callback")
	}
	return nil
}

// cliAuthorizeURL 未登录时跳前端登录页，登录后回到本授权地址。
func (s *Service) cliLoginRedirect(redirectURI, state string) string {
	authorize := s.cfg.PublicBaseURL + "/api/system/auth/cli/authorize?" +
		url.Values{"redirect_uri": {redirectURI}, "state": {state}}.Encode()
	sep := "?"
	if strings.Contains(s.cfg.LoginURL, "?") {
		sep = "&"
	}
	return s.cfg.LoginURL + sep + url.Values{"redirect": {authorize}}.Encode()
}

func (s *Service) createCLICode(ctx context.Context, userID int64, state, redirectURI string) (string, error) {
	code := security.RandomToken(24)
	key := security.KeyCLICode + code
	if _, err := s.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.HSet(ctx, key, "userId", itoa(userID), "state", state, "redirectUri", redirectURI)
		p.Expire(ctx, key, s.cfg.Auth.CLICodeTTL)
		return nil
	}); err != nil {
		return "", err
	}
	return code, nil
}

func (s *Service) exchangeCLICode(ctx context.Context, r *http.Request, req *cliTokenRequest) (string, error) {
	if err := checkLocalCallback(req.RedirectURI); err != nil {
		return "", err
	}
	key := security.KeyCLICode + req.Code
	var get *redis.MapStringStringCmd
	if _, err := s.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		get = p.HGetAll(ctx, key)
		p.Del(ctx, key)
		return nil
	}); err != nil {
		return "", err
	}
	raw := get.Val()
	if len(raw) == 0 {
		return "", httpx.Unauthorized("授权码无效或已过期，请重试 ting login")
	}
	if raw["state"] != req.State {
		return "", httpx.BadRequest("state 不匹配")
	}
	if raw["redirectUri"] != req.RedirectURI {
		return "", httpx.BadRequest("redirect_uri 不匹配")
	}
	userID, _ := strconv.ParseInt(raw["userId"], 10, 64)
	a, err := s.findAccount(ctx, s.db, "id", userID)
	if err != nil {
		return "", err
	}
	if a == nil || a.status != 1 {
		return "", httpx.Unauthorized("账号不可用")
	}
	return s.sessions.Create(ctx, a.id, a.username, ClientCLI, httpx.ClientIP(r.Context()), r.UserAgent())
}