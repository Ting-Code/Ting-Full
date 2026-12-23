// Package config 从环境变量读取配置。变量名沿用原 Java 部署（DB_HOST、REDIS_PASSWORD 等），可直接替换。
package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr             string
	PublicBaseURL    string
	LoginURL         string
	StaticDir        string
	Location         *time.Location
	NodeID           int64
	TrustedProxyHops int
	LogLevel         slog.Level
	ShutdownTimeout  time.Duration
	LogRetention     time.Duration

	DB    DB
	Redis Redis
	Auth  Auth
	Mail  Mail

	// Claw 是独立进程 ting-claw 的本机对话接口；空表示网页 Agent 对话不可用。
	ClawURL   string
	ClawToken string
}

type DB struct {
	Host        string
	Port        int
	Name        string
	User        string
	Password    string
	MaxOpen     int
	MaxIdle     int
	AutoMigrate bool
}

type Redis struct {
	Addr     string
	Password string
	DB       int
	PoolSize int
}

type Auth struct {
	IdleTimeout              time.Duration
	MaxLifetime              time.Duration
	CookieSecure             bool
	MaxLoginFails            int
	LockDuration             time.Duration
	CaptchaTTL               time.Duration
	PermCacheTTL             time.Duration
	EmailCodeTTL             time.Duration
	EmailCodeCooldown        time.Duration
	EmailCodeMaxAttempts     int
	DeviceCodeTTL            time.Duration
	DevicePollInterval       int
	DeviceVerificationURI    string
	DeviceConfirmMaxAttempts int
	DeviceConfirmLock        time.Duration
	CLICodeTTL               time.Duration
}

type Mail struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
}

func Load() (*Config, error) {
	e := &env{}
	c := &Config{}
	c.Addr = e.str("HTTP_ADDR", ":8080")
	c.PublicBaseURL = strings.TrimRight(e.str("PUBLIC_BASE_URL", "http://127.0.0.1:8080"), "/")
	c.LoginURL = e.str("LOGIN_URL", c.PublicBaseURL+"/login")
	c.StaticDir = e.str("STATIC_DIR", "")
	c.NodeID = int64(e.int("NODE_ID", 1))
	c.TrustedProxyHops = e.int("TRUSTED_PROXY_HOPS", 0)
	c.ShutdownTimeout = e.dur("SHUTDOWN_TIMEOUT", 15*time.Second)
	c.LogRetention = e.dur("LOG_RETENTION", 180*24*time.Hour)

	tz := e.str("APP_TIMEZONE", "Asia/Shanghai")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		e.fail("APP_TIMEZONE", err)
		loc = time.Local
	}
	c.Location = loc

	if err := c.LogLevel.UnmarshalText([]byte(e.str("LOG_LEVEL", "info"))); err != nil {
		e.fail("LOG_LEVEL", err)
	}

	c.DB = DB{
		Host:        e.str("DB_HOST", "127.0.0.1"),
		Port:        e.int("DB_PORT", 3306),
		Name:        e.str("DB_NAME", "admin"),
		User:        e.str("DB_USERNAME", "root"),
		Password:    e.str("DB_PASSWORD", "123456"),
		MaxOpen:     e.int("DB_MAX_OPEN", 20),
		MaxIdle:     e.int("DB_MAX_IDLE", 10),
		AutoMigrate: e.bool("DB_AUTO_MIGRATE", true),
	}
	c.Redis = Redis{
		Addr:     fmt.Sprintf("%s:%d", e.str("REDIS_HOST", "127.0.0.1"), e.int("REDIS_PORT", 6379)),
		Password: e.str("REDIS_PASSWORD", ""),
		DB:       e.int("REDIS_DB", 0),
		PoolSize: e.int("REDIS_POOL_SIZE", 20),
	}
	c.Auth = Auth{
		IdleTimeout:              e.dur("AUTH_IDLE_TIMEOUT", 2*time.Hour),
		MaxLifetime:              e.dur("AUTH_MAX_LIFETIME", 7*24*time.Hour),
		CookieSecure:             e.bool("COOKIE_SECURE", strings.HasPrefix(c.PublicBaseURL, "https://")),
		MaxLoginFails:            e.int("AUTH_MAX_LOGIN_FAILS", 5),
		LockDuration:             e.dur("AUTH_LOCK_DURATION", 15*time.Minute),
		CaptchaTTL:               e.dur("AUTH_CAPTCHA_TTL", 2*time.Minute),
		PermCacheTTL:             e.dur("AUTH_PERMISSION_CACHE_TTL", 30*time.Minute),
		EmailCodeTTL:             e.dur("AUTH_EMAIL_CODE_TTL", 5*time.Minute),
		EmailCodeCooldown:        e.dur("AUTH_EMAIL_CODE_COOLDOWN", 60*time.Second),
		EmailCodeMaxAttempts:     e.int("AUTH_EMAIL_CODE_MAX_ATTEMPTS", 5),
		DeviceCodeTTL:            e.dur("AUTH_DEVICE_CODE_TTL", 10*time.Minute),
		DevicePollInterval:       e.int("AUTH_DEVICE_POLL_INTERVAL_SECONDS", 5),
		DeviceVerificationURI:    e.str("DEVICE_VERIFICATION_URI", c.PublicBaseURL+"/device"),
		DeviceConfirmMaxAttempts: e.int("AUTH_DEVICE_CONFIRM_MAX_ATTEMPTS", 5),
		DeviceConfirmLock:        e.dur("AUTH_DEVICE_CONFIRM_LOCK_DURATION", 15*time.Minute),
		CLICodeTTL:               e.dur("AUTH_CLI_CODE_TTL", 2*time.Minute),
	}
	c.Mail = Mail{
		Host:     e.str("SMTP_HOST", ""),
		Port:     e.int("SMTP_PORT", 465),
		Username: e.str("SMTP_USERNAME", ""),
		Password: e.str("SMTP_PASSWORD", ""),
		From:     e.str("MAIL_FROM", "no-reply@localhost"),
	}
	c.ClawURL = strings.TrimRight(e.str("CLAW_URL", ""), "/")
	c.ClawToken = e.str("CLAW_TOKEN", "")
	if c.ClawURL != "" && c.ClawToken == "" {
		e.fail("CLAW_TOKEN", fmt.Errorf("配置了 CLAW_URL 时必须同时设置 CLAW_TOKEN"))
	}

	if c.NodeID < 0 || c.NodeID > 1023 {
		e.fail("NODE_ID", fmt.Errorf("必须在 0-1023"))
	}
	if len(e.errs) > 0 {
		return nil, fmt.Errorf("配置错误：%s", strings.Join(e.errs, "；"))
	}
	return c, nil
}

type env struct{ errs []string }

func (e *env) fail(key string, err error) {
	e.errs = append(e.errs, key+" "+err.Error())
}

func (e *env) str(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func (e *env) int(key string, def int) int {
	v := e.str(key, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		e.fail(key, err)
		return def
	}
	return n
}

func (e *env) bool(key string, def bool) bool {
	v := e.str(key, "")
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		e.fail(key, err)
		return def
	}
	return b
}

func (e *env) dur(key string, def time.Duration) time.Duration {
	v := e.str(key, "")
	if v == "" {
		return def
	}
	d, err := ParseDuration(v)
	if err != nil {
		e.fail(key, err)
		return def
	}
	return d
}

// ParseDuration 在标准格式之外支持天，如 7d、180d。
func ParseDuration(s string) (time.Duration, error) {
	if days, ok := strings.CutSuffix(s, "d"); ok {
		n, err := strconv.Atoi(days)
		if err != nil {
			return 0, err
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}
	return time.ParseDuration(s)
}