package security

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Session 是一次登录会话。TokenHash 是 Token 的 SHA-256，服务端只存它。
type Session struct {
	UserID    int64
	Username  string
	TokenHash string
}

type Sessions struct {
	rdb         *redis.Client
	idleTimeout time.Duration
	maxLifetime time.Duration
}

func NewSessions(rdb *redis.Client, idle, max time.Duration) *Sessions {
	return &Sessions{rdb: rdb, idleTimeout: idle, maxLifetime: max}
}

func (s *Sessions) MaxLifetime() time.Duration { return s.maxLifetime }

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func RandomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Create 签发 Token；明文只在返回值里出现一次。
func (s *Sessions) Create(ctx context.Context, userID int64, username, client, ip, userAgent string) (string, error) {
	token := RandomToken(32)
	hash := HashToken(token)
	now := time.Now().UnixMilli()
	if len(userAgent) > 255 {
		userAgent = truncateRunes(userAgent, 255)
	}
	tokenKey := KeyToken + hash
	userKey := KeyUserTokens + strconv.FormatInt(userID, 10)
	_, err := s.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.HSet(ctx, tokenKey,
			FieldUserID, strconv.FormatInt(userID, 10),
			FieldUsername, username,
			FieldClient, client,
			FieldIP, ip,
			FieldUserAgent, userAgent,
			FieldLoginAt, strconv.FormatInt(now, 10),
			FieldExpireAt, strconv.FormatInt(now+s.maxLifetime.Milliseconds(), 10),
			FieldLastAccessAt, strconv.FormatInt(now, 10))
		p.PExpire(ctx, tokenKey, s.idleTimeout)
		p.SAdd(ctx, userKey, hash)
		p.Expire(ctx, userKey, s.maxLifetime)
		p.ZAdd(ctx, KeyOnline, redis.Z{Score: float64(now), Member: hash})
		return nil
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

// touchScript 一次往返完成：取会话、判断最长有效期、顺延空闲过期。
// 会话已被删（踢人、登出）时不会被 HSET 写回来。
var touchScript = redis.NewScript(`
local v = redis.call('hmget', KEYS[1], 'userId', 'username', 'expireAt')
if not v[1] then return {0} end
if tonumber(ARGV[1]) > tonumber(v[3] or '0') then
  redis.call('del', KEYS[1])
  return {2}
end
redis.call('hset', KEYS[1], 'lastAccessAt', ARGV[1])
redis.call('pexpire', KEYS[1], ARGV[2])
return {1, v[1], v[2] or ''}
`)

var (
	ErrNoSession      = errors.New("no session")
	ErrSessionExpired = errors.New("session expired")
)

// Touch 校验 Token 并顺延空闲期。
func (s *Sessions) Touch(ctx context.Context, token string) (*Session, error) {
	hash := HashToken(token)
	now := time.Now().UnixMilli()
	res, err := touchScript.Run(ctx, s.rdb, []string{KeyToken + hash},
		now, s.idleTimeout.Milliseconds()).Slice()
	if err != nil {
		return nil, err
	}
	status, _ := res[0].(int64)
	switch status {
	case 1:
		uid, err := strconv.ParseInt(res[1].(string), 10, 64)
		if err != nil {
			return nil, ErrNoSession
		}
		username, _ := res[2].(string)
		return &Session{UserID: uid, Username: username, TokenHash: hash}, nil
	case 2:
		return nil, ErrSessionExpired
	default:
		return nil, ErrNoSession
	}
}

func (s *Sessions) Find(ctx context.Context, hash string) (map[string]string, error) {
	return s.rdb.HGetAll(ctx, KeyToken+hash).Result()
}

func (s *Sessions) Revoke(ctx context.Context, userID int64, hash string) error {
	_, err := s.rdb.Pipelined(ctx, func(p redis.Pipeliner) error {
		p.Del(ctx, KeyToken+hash)
		p.SRem(ctx, KeyUserTokens+strconv.FormatInt(userID, 10), hash)
		p.ZRem(ctx, KeyOnline, hash)
		return nil
	})
	return err
}

// RevokeOthers 踢掉该用户除 keep 外的全部会话（改密后用）。
func (s *Sessions) RevokeOthers(ctx context.Context, userID int64, keep string) error {
	userKey := KeyUserTokens + strconv.FormatInt(userID, 10)
	hashes, err := s.rdb.SMembers(ctx, userKey).Result()
	if err != nil {
		return err
	}
	var drop []string
	for _, h := range hashes {
		if h != keep {
			drop = append(drop, h)
		}
	}
	return s.revokeHashes(ctx, userKey, drop, false)
}

func (s *Sessions) RevokeAll(ctx context.Context, userID int64) error {
	userKey := KeyUserTokens + strconv.FormatInt(userID, 10)
	hashes, err := s.rdb.SMembers(ctx, userKey).Result()
	if err != nil {
		return err
	}
	return s.revokeHashes(ctx, userKey, hashes, true)
}

func (s *Sessions) revokeHashes(ctx context.Context, userKey string, hashes []string, dropSet bool) error {
	if len(hashes) == 0 && !dropSet {
		return nil
	}
	_, err := s.rdb.Pipelined(ctx, func(p redis.Pipeliner) error {
		if len(hashes) > 0 {
			keys := make([]string, len(hashes))
			members := make([]any, len(hashes))
			for i, h := range hashes {
				keys[i] = KeyToken + h
				members[i] = h
			}
			p.Del(ctx, keys...)
			p.ZRem(ctx, KeyOnline, members...)
			if !dropSet {
				p.SRem(ctx, userKey, members...)
			}
		}
		if dropSet {
			p.Del(ctx, userKey)
		}
		return nil
	})
	return err
}

func truncateRunes(s string, n int) string {
	i := 0
	for pos := range s {
		if i == n {
			return s[:pos]
		}
		i++
	}
	return s
}