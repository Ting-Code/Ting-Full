package security

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"ting/server/internal/store"
)

// Snapshot 是缓存在 Redis 的用户权限，每个请求不必查库。
type Snapshot struct {
	UserID      int64     `json:"userId"`
	Username    string    `json:"username"`
	DeptID      *int64    `json:"deptId"`
	SuperAdmin  bool      `json:"superAdmin"`
	Roles       []string  `json:"roles"`
	Permissions []string  `json:"permissions"`
	Scope       DataScope `json:"dataScope"`
}

// Has 与原 @perm.has 一致：超级管理员放行，否则看权限码。
func (s *Snapshot) Has(code string) bool {
	return s.SuperAdmin || slices.Contains(s.Permissions, code)
}

func (s *Snapshot) Any(codes ...string) bool {
	for _, c := range codes {
		if s.Has(c) {
			return true
		}
	}
	return false
}

type Perms struct {
	db  *sql.DB
	rdb *redis.Client
	ttl time.Duration
}

func NewPerms(db *sql.DB, rdb *redis.Client, ttl time.Duration) *Perms {
	return &Perms{db: db, rdb: rdb, ttl: ttl}
}

// ErrUserUnavailable 表示用户不存在或已停用。
var ErrUserUnavailable = errors.New("user unavailable")

func (p *Perms) Snapshot(ctx context.Context, userID int64) (*Snapshot, error) {
	key := KeyPerms + strconv.FormatInt(userID, 10)
	if raw, err := p.rdb.Get(ctx, key).Bytes(); err == nil {
		var s Snapshot
		if json.Unmarshal(raw, &s) == nil {
			return &s, nil
		}
	} else if !errors.Is(err, redis.Nil) {
		slog.WarnContext(ctx, "读权限缓存失败，改查库", "err", err)
	}
	s, err := p.build(ctx, userID)
	if err != nil {
		return nil, err
	}
	if raw, err := json.Marshal(s); err == nil {
		_ = p.rdb.Set(ctx, key, raw, p.ttl).Err()
	}
	return s, nil
}

// Evict 用户的角色、状态等变化后调用（须在事务提交之后）。
func (p *Perms) Evict(ctx context.Context, userIDs ...int64) {
	if len(userIDs) == 0 {
		return
	}
	keys := make([]string, 0, len(userIDs)*2)
	for _, id := range userIDs {
		s := strconv.FormatInt(id, 10)
		keys = append(keys, KeyPerms+s, keyPermsAll+s)
	}
	if err := p.rdb.Del(ctx, keys...).Err(); err != nil {
		slog.WarnContext(ctx, "清权限缓存失败", "err", err)
	}
}

// EvictByRole 角色的菜单或状态变了：拥有这个角色的用户都要重算。
func (p *Perms) EvictByRole(ctx context.Context, roleID int64) {
	ids, err := store.Int64s(ctx, p.db, "SELECT user_id FROM sys_user_role WHERE role_id = ?", roleID)
	if err != nil {
		slog.WarnContext(ctx, "查询角色用户失败，清全部权限缓存", "err", err)
		p.EvictAll(ctx)
		return
	}
	p.Evict(ctx, ids...)
}

// EvictAll 菜单、权限码或部门树变了：影响面不好算，全部清掉。
func (p *Perms) EvictAll(ctx context.Context) {
	iter := p.rdb.Scan(ctx, 0, keyPermsAll+"*", 500).Iterator()
	var batch []string
	for iter.Next(ctx) {
		batch = append(batch, iter.Val())
		if len(batch) >= 500 {
			_ = p.rdb.Del(ctx, batch...).Err()
			batch = batch[:0]
		}
	}
	if len(batch) > 0 {
		_ = p.rdb.Del(ctx, batch...).Err()
	}
	if err := iter.Err(); err != nil {
		slog.WarnContext(ctx, "清权限缓存失败", "err", err)
	}
}

type roleRow struct {
	id        int64
	code      string
	dataScope int
}

func (p *Perms) build(ctx context.Context, userID int64) (*Snapshot, error) {
	s := &Snapshot{UserID: userID}
	var status int
	err := p.db.QueryRowContext(ctx,
		"SELECT username, dept_id, super_admin, status FROM sys_user WHERE id = ? AND deleted = 0", userID).
		Scan(&s.Username, &s.DeptID, &s.SuperAdmin, &status)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && status != 1) {
		return nil, ErrUserUnavailable
	}
	if err != nil {
		return nil, err
	}

	roles, err := store.List(ctx, p.db, func(r *sql.Rows, v *roleRow) error {
		return r.Scan(&v.id, &v.code, &v.dataScope)
	}, `SELECT r.id, r.code, r.data_scope FROM sys_role r
		JOIN sys_user_role ur ON ur.role_id = r.id
		WHERE ur.user_id = ? AND r.status = 1 AND r.deleted = 0`, userID)
	if err != nil {
		return nil, err
	}
	s.Roles = make([]string, 0, len(roles))
	for _, r := range roles {
		if !slices.Contains(s.Roles, r.code) {
			s.Roles = append(s.Roles, r.code)
		}
	}

	if s.SuperAdmin {
		s.Permissions = []string{"*"}
	} else {
		s.Permissions, err = store.Strings(ctx, p.db, `SELECT DISTINCT m.perm_code FROM sys_menu m
			JOIN sys_role_menu rm ON rm.menu_id = m.id
			JOIN sys_user_role ur ON ur.role_id = rm.role_id
			JOIN sys_role r ON r.id = ur.role_id
			WHERE ur.user_id = ? AND r.status = 1 AND r.deleted = 0
			  AND m.status = 1 AND m.deleted = 0 AND m.perm_code IS NOT NULL AND TRIM(m.perm_code) <> ''`, userID)
		if err != nil {
			return nil, err
		}
	}

	s.Scope, err = p.resolveScope(ctx, s, roles)
	return s, err
}

// resolveScope 任一角色是「全部」就是全部，否则部门取并集；没有角色至少能看自己。
func (p *Perms) resolveScope(ctx context.Context, s *Snapshot, roles []roleRow) (DataScope, error) {
	if s.SuperAdmin || slices.ContainsFunc(roles, func(r roleRow) bool { return r.dataScope == ScopeAll }) {
		return DataScope{All: true, DeptIDs: []int64{}}, nil
	}
	scope := DataScope{Self: len(roles) == 0}
	seen := map[int64]bool{}
	add := func(ids ...int64) {
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				scope.DeptIDs = append(scope.DeptIDs, id)
			}
		}
	}
	var custom []int64
	for _, r := range roles {
		switch r.dataScope {
		case ScopeCustom:
			custom = append(custom, r.id)
		case ScopeDept:
			if s.DeptID != nil {
				add(*s.DeptID)
			}
		case ScopeDeptAndChildren:
			if s.DeptID != nil {
				add(*s.DeptID)
				ids, err := store.Int64s(ctx, p.db,
					"SELECT id FROM sys_dept WHERE deleted = 0 AND FIND_IN_SET(?, ancestors)", *s.DeptID)
				if err != nil {
					return scope, err
				}
				add(ids...)
			}
		case ScopeSelf:
			scope.Self = true
		}
	}
	if len(custom) > 0 {
		in, args := store.In(custom)
		ids, err := store.Int64s(ctx, p.db, "SELECT dept_id FROM sys_role_dept WHERE role_id IN "+in, args...)
		if err != nil {
			return scope, err
		}
		add(ids...)
	}
	if scope.DeptIDs == nil {
		scope.DeptIDs = []int64{}
	}
	return scope, nil
}