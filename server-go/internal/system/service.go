// Package system 是后台管理：用户、角色、菜单、部门、在线会话、登录/操作日志。
package system

import (
	"context"
	"database/sql"
	"regexp"

	"github.com/redis/go-redis/v9"

	"ting/server/internal/audit"
	"ting/server/internal/httpx"
	"ting/server/internal/jsonx"
	"ting/server/internal/security"
	"ting/server/internal/store"
)

const (
	builtinAdmin = "admin"
	rootID       = int64(0)
)

var (
	usernameRe  = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_.-]{2,31}$`)
	roleCodeRe  = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	permCodeRe  = regexp.MustCompile(`^$|^[a-z][a-z0-9-]*(:[a-z][a-z0-9-]*)+$`)
	menuTypeRe  = regexp.MustCompile(`^[DMB]$`)
	tokenHashRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type Service struct {
	db       *sql.DB
	rdb      *redis.Client
	ids      *store.Snowflake
	sessions *security.Sessions
	perms    *security.Perms
	audit    *audit.Writer
}

func New(db *sql.DB, rdb *redis.Client, ids *store.Snowflake, sessions *security.Sessions,
	perms *security.Perms, aw *audit.Writer) *Service {
	return &Service{db: db, rdb: rdb, ids: ids, sessions: sessions, perms: perms, audit: aw}
}

func (s *Service) visibleUserIDs(ctx context.Context, p *security.Principal) ([]int64, error) {
	if p.Scope.All {
		return nil, nil
	}
	where, args := p.Scope.Where("dept_id", "id", p.UserID)
	return store.Int64s(ctx, s.db, "SELECT id FROM sys_user WHERE deleted = 0"+where, args...)
}

func nullInt64(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

func nullStr(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func ptrID(v *jsonx.ID) *int64 {
	if v == nil {
		return nil
	}
	n := int64(*v)
	return &n
}

func status01(v *int, field string) error {
	if v == nil {
		return httpx.Invalid(field, "请选择状态")
	}
	if *v != 0 && *v != 1 {
		return httpx.Invalid(field, "状态只能是 0 或 1")
	}
	return nil
}