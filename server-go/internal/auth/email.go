package auth

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"ting/server/internal/httpx"
	"ting/server/internal/security"
)

// verifyEmailScript 比对、计数、删除放在一个脚本里：并发提交不会一码多用。
// 返回 1 通过、0 错误、-1 不存在或过期、-2 错太多已作废。
var verifyEmailScript = redis.NewScript(`
local code = redis.call('hget', KEYS[1], 'code')
if not code then return -1 end
if code == ARGV[1] then
  redis.call('del', KEYS[1])
  return 1
end
local attempts = redis.call('hincrby', KEYS[1], 'attempts', 1)
if attempts >= tonumber(ARGV[2]) then
  redis.call('del', KEYS[1])
  return -2
end
return 0
`)

func (s *Service) verifyEmailCode(ctx context.Context, key, input string) error {
	res, err := verifyEmailScript.Run(ctx, s.rdb, []string{key}, strings.TrimSpace(input), s.cfg.Auth.EmailCodeMaxAttempts).Int()
	if err != nil {
		return err
	}
	switch res {
	case 1:
		return nil
	case -2:
		return httpx.Biz("验证码错误次数过多，请重新获取")
	default:
		return httpx.Biz("验证码错误或已过期")
	}
}

// sendLoginCode 邮箱没绑定可用账号时同样返回成功，接口不能被用来探测邮箱是否注册。
func (s *Service) sendLoginCode(ctx context.Context, req *emailCodeRequest) error {
	if err := s.verifyCaptcha(ctx, req.CaptchaID, req.CaptchaCode); err != nil {
		return err
	}
	email := normalizeEmail(req.Email)
	if err := s.cooldown(ctx, security.KeyEmailCooldown+email); err != nil {
		return err
	}
	a, err := s.findAccount(ctx, s.db, "email", email)
	if err != nil {
		return err
	}
	if a == nil || a.status != 1 {
		slog.InfoContext(ctx, "邮箱验证码：未绑定可用账号，不发送", "email", email)
		return nil
	}
	return s.issueEmailCode(ctx, security.KeyEmailCode+email, email)
}

// sendBindCode 绑定/更换邮箱：始终向目标邮箱发码。
func (s *Service) sendBindCode(ctx context.Context, req *emailCodeRequest) error {
	if err := s.verifyCaptcha(ctx, req.CaptchaID, req.CaptchaCode); err != nil {
		return err
	}
	email := normalizeEmail(req.Email)
	if err := s.cooldown(ctx, security.KeyEmailCooldownBind+email); err != nil {
		return err
	}
	return s.issueEmailCode(ctx, security.KeyEmailCodeBind+email, email)
}

func (s *Service) cooldown(ctx context.Context, key string) error {
	first, err := s.rdb.SetNX(ctx, key, "1", s.cfg.Auth.EmailCodeCooldown).Result()
	if err != nil {
		return err
	}
	if first {
		return nil
	}
	ttl, _ := s.rdb.TTL(ctx, key).Result()
	secs := int64(ttl / time.Second)
	if secs < 1 {
		secs = 1
	}
	return httpx.TooMany(fmt.Sprintf("发送太频繁，请 %d 秒后再试", secs))
}

func (s *Service) issueEmailCode(ctx context.Context, key, email string) error {
	n, _ := rand.Int(rand.Reader, big.NewInt(1_000_000))
	code := fmt.Sprintf("%06d", n.Int64())
	ttl := s.cfg.Auth.EmailCodeTTL
	if _, err := s.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.Del(ctx, key)
		p.HSet(ctx, key, "code", code, "attempts", "0")
		p.Expire(ctx, key, ttl)
		return nil
	}); err != nil {
		return err
	}
	body := fmt.Sprintf("你的登录验证码是 %s，%d 分钟内有效。如非本人操作请忽略。", code, int(ttl.Minutes()))
	sendCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := s.mailer.Send(sendCtx, email, "登录验证码", body); err != nil {
		slog.ErrorContext(ctx, "发送验证码邮件失败", "email", email, "err", err)
		return httpx.Internal("邮件发送失败，请稍后再试")
	}
	return nil
}