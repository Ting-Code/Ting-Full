package system

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/redis/go-redis/v9"

	"ting/server/internal/httpx"
	"ting/server/internal/jsonx"
	"ting/server/internal/security"
	"ting/server/internal/store"
)

type OnlineSessionView struct {
	ID           string      `json:"id"`
	UserID       jsonx.ID    `json:"userId"`
	Username     string      `json:"username"`
	Nickname     *string     `json:"nickname"`
	DeptName     *string     `json:"deptName"`
	Client       string      `json:"client"`
	IP           string      `json:"ip"`
	UserAgent    string      `json:"userAgent"`
	LoginAt      *jsonx.Time `json:"loginAt"`
	LastAccessAt *jsonx.Time `json:"lastAccessAt"`
	ExpireAt     *jsonx.Time `json:"expireAt"`
	Current      bool        `json:"current"`
}

func (s *Service) OnlinePage(w http.ResponseWriter, r *http.Request) (any, error) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return nil, err
	}
	viewer := security.MustUser(r)
	username := httpx.Query(r, "username")
	ipFilter := httpx.Query(r, "ip")
	hashes, err := s.resolveTokenHashes(r.Context(), username)
	if err != nil {
		return nil, err
	}
	if len(hashes) == 0 {
		return httpx.NewPage([]OnlineSessionView{}, 0, page), nil
	}

	pipe := s.rdb.Pipeline()
	cmds := make([]*redis.MapStringStringCmd, len(hashes))
	for i, h := range hashes {
		cmds[i] = pipe.HGetAll(r.Context(), security.KeyToken+h)
	}
	if _, err := pipe.Exec(r.Context()); err != nil && err != redis.Nil {
		return nil, err
	}

	usernameFilter := strings.ToLower(username)
	var sessions []map[string]string
	var stale []any
	for i, cmd := range cmds {
		m := cmd.Val()
		if m[security.FieldUserID] == "" {
			stale = append(stale, hashes[i])
			continue
		}
		if usernameFilter != "" && !strings.Contains(strings.ToLower(m[security.FieldUsername]), usernameFilter) {
			continue
		}
		if ipFilter != "" && !strings.HasPrefix(m[security.FieldIP], ipFilter) {
			continue
		}
		m["id"] = hashes[i]
		sessions = append(sessions, m)
	}
	if len(stale) > 0 {
		s.rdb.ZRem(r.Context(), security.KeyOnline, stale...)
	}
	if len(sessions) == 0 {
		return httpx.NewPage([]OnlineSessionView{}, 0, page), nil
	}

	userIDSet := map[int64]bool{}
	for _, sess := range sessions {
		uid, _ := strconv.ParseInt(sess[security.FieldUserID], 10, 64)
		userIDSet[uid] = true
	}
	userIDs := make([]int64, 0, len(userIDSet))
	for id := range userIDSet {
		userIDs = append(userIDs, id)
	}
	users, err := s.loadUsersBrief(r.Context(), userIDs)
	if err != nil {
		return nil, err
	}
	deptIDs := map[int64]bool{}
	for _, u := range users {
		if u.deptID != nil {
			deptIDs[*u.deptID] = true
		}
	}
	deptNames, err := s.loadDeptNames(r.Context(), keys(deptIDs))
	if err != nil {
		return nil, err
	}

	views := make([]OnlineSessionView, 0, len(sessions))
	for _, sess := range sessions {
		uid, _ := strconv.ParseInt(sess[security.FieldUserID], 10, 64)
		user := users[uid]
		if !onlineVisible(user, viewer) {
			continue
		}
		v := OnlineSessionView{
			ID: sess["id"], UserID: jsonx.ID(uid), Username: sess[security.FieldUsername],
			Client: sess[security.FieldClient], IP: sess[security.FieldIP], UserAgent: sess[security.FieldUserAgent],
			LoginAt: jsonx.FromMillis(sess[security.FieldLoginAt]),
			ExpireAt: jsonx.FromMillis(sess[security.FieldExpireAt]),
			Current: sess["id"] == viewer.TokenHash,
		}
		last := sess[security.FieldLastAccessAt]
		if last == "" {
			last = sess[security.FieldLoginAt]
		}
		v.LastAccessAt = jsonx.FromMillis(last)
		if user != nil {
			v.Nickname = &user.nickname
			if user.deptID != nil {
				if n, ok := deptNames[*user.deptID]; ok {
					v.DeptName = &n
				}
			}
		}
		views = append(views, v)
	}
	slices.SortFunc(views, func(a, b OnlineSessionView) int {
		var am, bm int64
		if a.LoginAt != nil {
			am = a.LoginAt.UnixMilli()
		}
		if b.LoginAt != nil {
			bm = b.LoginAt.UnixMilli()
		}
		switch {
		case am > bm:
			return -1
		case am < bm:
			return 1
		default:
			return 0
		}
	})
	total := int64(len(views))
	from := page.Offset()
	if from > total {
		from = total
	}
	to := from + page.Size
	if to > total {
		to = total
	}
	return httpx.NewPage(views[from:to], total, page), nil
}

func (s *Service) KickOnline(w http.ResponseWriter, r *http.Request) (any, error) {
	hash := r.PathValue("id")
	if !tokenHashRe.MatchString(hash) {
		return nil, httpx.NotFound("会话不存在或已下线")
	}
	operator := security.MustUser(r)
	if hash == operator.TokenHash {
		return nil, httpx.Biz("不能强制下线自己当前的会话，请用退出登录")
	}
	session, err := s.sessions.Find(r.Context(), hash)
	if err != nil {
		return nil, err
	}
	userIDStr := session[security.FieldUserID]
	if userIDStr == "" {
		return nil, httpx.NotFound("会话不存在或已下线")
	}
	userID, _ := strconv.ParseInt(userIDStr, 10, 64)
	target, _ := s.loadUser(r.Context(), userID)
	if !onlineVisible(target, operator) {
		return nil, httpx.Forbidden("没有该用户的数据权限")
	}
	if !operator.SuperAdmin && target != nil && target.superAdmin {
		return nil, httpx.Forbidden("不能强制下线超级管理员")
	}
	if err := s.sessions.Revoke(r.Context(), userID, hash); err != nil {
		return nil, err
	}
	slog.InfoContext(r.Context(), "强制下线", "operator", operator.UserID, "target", userID, "session", hash[:8])
	return nil, nil
}

func onlineVisible(user *userRow, viewer *security.Principal) bool {
	if user == nil {
		return viewer.Scope.All
	}
	return viewer.Scope.Allows(user.deptID, user.id, viewer.UserID)
}

func (s *Service) resolveTokenHashes(ctx context.Context, username string) ([]string, error) {
	if username != "" {
		ids, err := store.Int64s(ctx, s.db, "SELECT id FROM sys_user WHERE username LIKE ? AND deleted = 0 LIMIT 500", store.Like(username))
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			return nil, nil
		}
		seen := map[string]bool{}
		var out []string
		for _, id := range ids {
			members, err := s.rdb.SMembers(ctx, security.KeyUserTokens+strconv.FormatInt(id, 10)).Result()
			if err != nil {
				return nil, err
			}
			for _, m := range members {
				if !seen[m] {
					seen[m] = true
					out = append(out, m)
				}
			}
		}
		return out, nil
	}
	return s.rdb.ZRevRange(ctx, security.KeyOnline, 0, -1).Result()
}

func (s *Service) loadUsersBrief(ctx context.Context, ids []int64) (map[int64]*userRow, error) {
	out := map[int64]*userRow{}
	if len(ids) == 0 {
		return out, nil
	}
	in, args := store.In(ids)
	rows, err := s.db.QueryContext(ctx, "SELECT id, username, nickname, email, phone, dept_id, status, super_admin, remark"+
		" FROM sys_user WHERE id IN "+in+" AND deleted = 0", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		u := &userRow{}
		if err := rows.Scan(&u.id, &u.username, &u.nickname, &u.email, &u.phone, &u.deptID, &u.status, &u.superAdmin, &u.remark); err != nil {
			return nil, err
		}
		out[u.id] = u
	}
	return out, rows.Err()
}

func (s *Service) loadDeptNames(ctx context.Context, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	in, args := store.In(ids)
	rows, err := s.db.QueryContext(ctx, "SELECT id, name FROM sys_dept WHERE id IN "+in+" AND deleted = 0", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

func keys(m map[int64]bool) []int64 {
	out := make([]int64, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}