package system

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"

	"ting/server/internal/httpx"
	"ting/server/internal/jsonx"
	"ting/server/internal/security"
	"ting/server/internal/store"
)

type UserView struct {
	ID          jsonx.ID    `json:"id"`
	Username    string      `json:"username"`
	Nickname    string      `json:"nickname"`
	Email       *string     `json:"email"`
	Phone       *string     `json:"phone"`
	DeptID      *jsonx.ID   `json:"deptId"`
	DeptName    *string     `json:"deptName"`
	Status      int         `json:"status"`
	SuperAdmin  bool        `json:"superAdmin"`
	RoleNames   []string    `json:"roleNames"`
	LastLoginAt *jsonx.Time `json:"lastLoginAt"`
	CreatedAt   jsonx.Time  `json:"createdAt"`
}

type UserDetail struct {
	ID         jsonx.ID   `json:"id"`
	Username   string     `json:"username"`
	Nickname   string     `json:"nickname"`
	Email      *string    `json:"email"`
	Phone      *string    `json:"phone"`
	DeptID     *jsonx.ID  `json:"deptId"`
	Status     int        `json:"status"`
	SuperAdmin bool       `json:"superAdmin"`
	Remark     *string    `json:"remark"`
	RoleIDs    []jsonx.ID `json:"roleIds"`
}

type userCreateRequest struct {
	Username string     `json:"username"`
	Nickname string     `json:"nickname"`
	Password string     `json:"password"`
	Email    string     `json:"email"`
	Phone    string     `json:"phone"`
	DeptID   *jsonx.ID  `json:"deptId"`
	Status   *int       `json:"status"`
	RoleIDs  []jsonx.ID `json:"roleIds"`
	Remark   string     `json:"remark"`
}

type userUpdateRequest struct {
	Nickname string     `json:"nickname"`
	Email    string     `json:"email"`
	Phone    string     `json:"phone"`
	DeptID   *jsonx.ID  `json:"deptId"`
	Status   *int       `json:"status"`
	RoleIDs  []jsonx.ID `json:"roleIds"`
	Remark   string     `json:"remark"`
}

func (s *Service) UsersPage(w http.ResponseWriter, r *http.Request) (any, error) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	keyword := httpx.Query(r, "keyword")
	status, err := httpx.QueryInt(r, "status")
	if err != nil {
		return nil, err
	}
	deptID, err := httpx.QueryInt64(r, "deptId")
	if err != nil {
		return nil, err
	}

	var b strings.Builder
	args := make([]any, 0, 16)
	b.WriteString("FROM sys_user u WHERE u.deleted = 0")
	if keyword != "" {
		like := store.Like(keyword)
		b.WriteString(" AND (u.username LIKE ? OR u.nickname LIKE ? OR u.email LIKE ?)")
		args = append(args, like, like, like)
	}
	if status != nil {
		b.WriteString(" AND u.status = ?")
		args = append(args, *status)
	}
	if deptID != nil {
		ids, err := s.selfAndDescendantIDs(r.Context(), *deptID)
		if err != nil {
			return nil, err
		}
		in, a := store.In(ids)
		b.WriteString(" AND u.dept_id IN " + in)
		args = append(args, a...)
	}
	where, a := p.Scope.Where("u.dept_id", "u.id", p.UserID)
	b.WriteString(where)
	args = append(args, a...)

	total, err := store.Count(r.Context(), s.db, "SELECT COUNT(*) "+b.String(), args...)
	if err != nil {
		return nil, err
	}
	query := "SELECT u.id, u.username, u.nickname, u.email, u.phone, u.dept_id, u.status, u.super_admin," +
		" u.last_login_at, u.created_at " + b.String() + " ORDER BY u.created_at DESC, u.id DESC LIMIT ? OFFSET ?"
	listArgs := append(append([]any{}, args...), page.Size, page.Offset())
	rows, err := s.db.QueryContext(r.Context(), query, listArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []UserView
	var ids []int64
	for rows.Next() {
		var u UserView
		if err := rows.Scan(&u.ID, &u.Username, &u.Nickname, &u.Email, &u.Phone, &u.DeptID, &u.Status,
			&u.SuperAdmin, &u.LastLoginAt, &u.CreatedAt); err != nil {
			return nil, err
		}
		u.RoleNames = []string{}
		users = append(users, u)
		ids = append(ids, int64(u.ID))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.fillUserViews(r.Context(), users); err != nil {
		return nil, err
	}
	_ = ids
	return httpx.NewPage(users, total, page), nil
}

func (s *Service) fillUserViews(ctx context.Context, users []UserView) error {
	if len(users) == 0 {
		return nil
	}
	deptSet := map[int64]bool{}
	userIDs := make([]int64, len(users))
	for i, u := range users {
		userIDs[i] = int64(u.ID)
		if u.DeptID != nil {
			deptSet[int64(*u.DeptID)] = true
		}
	}
	deptNames := map[int64]string{}
	if len(deptSet) > 0 {
		var ids []int64
		for id := range deptSet {
			ids = append(ids, id)
		}
		in, args := store.In(ids)
		rows, err := s.db.QueryContext(ctx, "SELECT id, name FROM sys_dept WHERE id IN "+in+" AND deleted = 0", args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return err
			}
			deptNames[id] = name
		}
		rows.Close()
	}
	type link struct {
		userID int64
		roleID int64
		name   string
	}
	in, args := store.In(userIDs)
	links, err := store.List(ctx, s.db, func(r *sql.Rows, v *link) error {
		return r.Scan(&v.userID, &v.roleID, &v.name)
	}, `SELECT ur.user_id, ur.role_id, r.name FROM sys_user_role ur
		JOIN sys_role r ON r.id = ur.role_id AND r.deleted = 0
		WHERE ur.user_id IN `+in, args...)
	if err != nil {
		return err
	}
	roleNames := map[int64][]string{}
	for _, l := range links {
		roleNames[l.userID] = append(roleNames[l.userID], l.name)
	}
	for i := range users {
		uid := int64(users[i].ID)
		if users[i].DeptID != nil {
			if n, ok := deptNames[int64(*users[i].DeptID)]; ok {
				users[i].DeptName = &n
			}
		}
		if names := roleNames[uid]; names != nil {
			users[i].RoleNames = names
		}
	}
	return nil
}

func (s *Service) UserDetail(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	user, err := s.requireVisibleUser(r.Context(), security.MustUser(r), id)
	if err != nil {
		return nil, err
	}
	roleIDs, err := store.Int64s(r.Context(), s.db, "SELECT role_id FROM sys_user_role WHERE user_id = ?", id)
	if err != nil {
		return nil, err
	}
	out := UserDetail{
		ID: jsonx.ID(user.id), Username: user.username, Nickname: user.nickname, Email: user.email,
		Phone: user.phone, Status: user.status, SuperAdmin: user.superAdmin, Remark: user.remark,
		RoleIDs: make([]jsonx.ID, len(roleIDs)),
	}
	if user.deptID != nil {
		d := jsonx.ID(*user.deptID)
		out.DeptID = &d
	}
	for i, rid := range roleIDs {
		out.RoleIDs[i] = jsonx.ID(rid)
	}
	return out, nil
}

type userRow struct {
	id         int64
	username   string
	nickname   string
	email      *string
	phone      *string
	deptID     *int64
	status     int
	superAdmin bool
	remark     *string
}

func (s *Service) loadUser(ctx context.Context, id int64) (*userRow, error) {
	u := &userRow{}
	err := s.db.QueryRowContext(ctx, "SELECT id, username, nickname, email, phone, dept_id, status, super_admin, remark"+
		" FROM sys_user WHERE id = ? AND deleted = 0", id).
		Scan(&u.id, &u.username, &u.nickname, &u.email, &u.phone, &u.deptID, &u.status, &u.superAdmin, &u.remark)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.NotFound("用户不存在")
	}
	return u, err
}

func (s *Service) requireVisibleUser(ctx context.Context, p *security.Principal, id int64) (*userRow, error) {
	u, err := s.loadUser(ctx, id)
	if err != nil {
		return nil, err
	}
	if !p.Scope.Allows(u.deptID, u.id, p.UserID) {
		return nil, httpx.Forbidden("没有该用户的数据权限")
	}
	return u, nil
}

func (s *Service) CreateUser(w http.ResponseWriter, r *http.Request) (any, error) {
	var req userCreateRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	if err := validateUserCreate(&req); err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	username := strings.TrimSpace(req.Username)
	n, err := store.Count(r.Context(), s.db, "SELECT COUNT(*) FROM sys_user WHERE username = ?", username)
	if err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, httpx.Conflict("用户名已存在（含已删除的用户）")
	}
	email := normalizeEmail(req.Email)
	if err := s.checkEmailUnique(r.Context(), email, 0); err != nil {
		return nil, err
	}
	deptID := ptrID(req.DeptID)
	if err := s.checkDept(r.Context(), deptID); err != nil {
		return nil, err
	}
	if !p.Scope.AllowsDept(deptID) {
		return nil, httpx.Forbidden("只能把用户放到有数据权限的部门")
	}
	roleIDs := jsonx.IDs(req.RoleIDs)
	if err := s.requireEnabledRoles(r.Context(), roleIDs); err != nil {
		return nil, err
	}
	if err := s.guardAdminRole(r.Context(), p, nil, roleIDs); err != nil {
		return nil, err
	}
	hash, err := security.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}
	id := s.ids.Next()
	err = store.Tx(r.Context(), s.db, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(r.Context(), `INSERT INTO sys_user
			(id, dept_id, username, nickname, email, phone, password_hash, password_expired, status, super_admin, remark, created_by, updated_by)
			VALUES (?,?,?,?,?,?,?,1,?,?,?,?,?)`,
			id, nullInt64(deptID), username, strings.TrimSpace(req.Nickname), nullStr(email),
			httpx.BlankToNil(req.Phone), hash, *req.Status, 0, httpx.BlankToNil(req.Remark), p.UserID, p.UserID)
		if err != nil {
			if store.IsDuplicate(err) {
				return httpx.Conflict("用户名已存在（含已删除的用户）")
			}
			return err
		}
		return s.replaceRoles(r.Context(), tx, id, roleIDs)
	})
	if err != nil {
		return nil, err
	}
	return jsonx.ID(id), nil
}

func (s *Service) UpdateUser(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	var req userUpdateRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	if err := validateUserUpdate(&req); err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	user, err := s.requireVisibleUser(r.Context(), p, id)
	if err != nil {
		return nil, err
	}
	if err := s.guardSuperAdmin(p, user); err != nil {
		return nil, err
	}
	if *req.Status == 0 {
		if user.superAdmin {
			return nil, httpx.Biz("超级管理员不能停用")
		}
		if id == p.UserID {
			return nil, httpx.Biz("不能停用自己")
		}
	}
	email := normalizeEmail(req.Email)
	if err := s.checkEmailUnique(r.Context(), email, id); err != nil {
		return nil, err
	}
	deptID := ptrID(req.DeptID)
	if err := s.checkDept(r.Context(), deptID); err != nil {
		return nil, err
	}
	if !samePtr(user.deptID, deptID) && !p.Scope.AllowsDept(deptID) {
		return nil, httpx.Forbidden("只能把用户放到有数据权限的部门")
	}
	roleIDs := jsonx.IDs(req.RoleIDs)
	if err := s.requireEnabledRoles(r.Context(), roleIDs); err != nil {
		return nil, err
	}
	oldRoles, err := store.Int64s(r.Context(), s.db, "SELECT role_id FROM sys_user_role WHERE user_id = ?", id)
	if err != nil {
		return nil, err
	}
	if err := s.guardAdminRole(r.Context(), p, oldRoles, roleIDs); err != nil {
		return nil, err
	}
	err = store.Tx(r.Context(), s.db, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(r.Context(), `UPDATE sys_user SET nickname=?, email=?, phone=?, dept_id=?, status=?,
			remark=?, updated_by=? WHERE id=? AND deleted=0`,
			strings.TrimSpace(req.Nickname), nullStr(email), httpx.BlankToNil(req.Phone), nullInt64(deptID),
			*req.Status, httpx.BlankToNil(req.Remark), p.UserID, id)
		if err != nil {
			return err
		}
		return s.replaceRoles(r.Context(), tx, id, roleIDs)
	})
	if err != nil {
		return nil, err
	}
	s.perms.Evict(r.Context(), id)
	if *req.Status == 0 {
		_ = s.sessions.RevokeAll(r.Context(), id)
	}
	return nil, nil
}

func (s *Service) ResetPassword(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	if httpx.Blank(req.Password) {
		return nil, httpx.Invalid("password", "请输入新密码")
	}
	if !security.ValidPassword(req.Password) {
		return nil, httpx.Invalid("password", security.PasswordRuleMsg)
	}
	p := security.MustUser(r)
	user, err := s.requireVisibleUser(r.Context(), p, id)
	if err != nil {
		return nil, err
	}
	if err := s.guardSuperAdmin(p, user); err != nil {
		return nil, err
	}
	hash, err := security.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}
	if _, err := s.db.ExecContext(r.Context(), "UPDATE sys_user SET password_hash=?, password_expired=1, updated_by=? WHERE id=?",
		hash, p.UserID, id); err != nil {
		return nil, err
	}
	_ = s.sessions.RevokeAll(r.Context(), id)
	return nil, nil
}

func (s *Service) DeleteUser(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	user, err := s.requireVisibleUser(r.Context(), p, id)
	if err != nil {
		return nil, err
	}
	if user.superAdmin {
		return nil, httpx.Biz("超级管理员不能删除")
	}
	if id == p.UserID {
		return nil, httpx.Biz("不能删除自己")
	}
	err = store.Tx(r.Context(), s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(), "DELETE FROM sys_user_role WHERE user_id = ?", id); err != nil {
			return err
		}
		_, err := tx.ExecContext(r.Context(), "UPDATE sys_user SET deleted = 1, updated_by = ? WHERE id = ? AND deleted = 0", p.UserID, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	_ = s.sessions.RevokeAll(r.Context(), id)
	s.perms.Evict(r.Context(), id)
	return nil, nil
}

func validateUserCreate(req *userCreateRequest) error {
	var c httpx.Checker
	c.Required("username", req.Username, "请输入用户名").
		Check(usernameRe.MatchString(strings.TrimSpace(req.Username)), "username", "用户名 3-32 位，字母开头，可含数字、下划线、点、短横线")
	c.Required("nickname", req.Nickname, "请输入显示名").MaxLen("nickname", req.Nickname, 64, "显示名最多 64 个字")
	c.Required("password", req.Password, "请输入初始密码").
		Check(security.ValidPassword(req.Password), "password", security.PasswordRuleMsg)
	c.MaxLen("email", req.Email, 128, "邮箱最多 128 个字符").
		Check(httpx.ValidEmail(strings.TrimSpace(req.Email)), "email", "邮箱格式不正确")
	c.MaxLen("phone", req.Phone, 32, "手机号最多 32 位")
	c.MaxLen("remark", req.Remark, 255, "备注最多 255 个字")
	if err := c.Err(); err != nil {
		return err
	}
	return status01(req.Status, "status")
}

func validateUserUpdate(req *userUpdateRequest) error {
	var c httpx.Checker
	c.Required("nickname", req.Nickname, "请输入显示名").MaxLen("nickname", req.Nickname, 64, "显示名最多 64 个字")
	c.MaxLen("email", req.Email, 128, "邮箱最多 128 个字符").
		Check(httpx.ValidEmail(strings.TrimSpace(req.Email)), "email", "邮箱格式不正确")
	c.MaxLen("phone", req.Phone, 32, "手机号最多 32 位")
	c.MaxLen("remark", req.Remark, 255, "备注最多 255 个字")
	if err := c.Err(); err != nil {
		return err
	}
	return status01(req.Status, "status")
}

func normalizeEmail(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	s = strings.ToLower(s)
	return &s
}

func (s *Service) checkEmailUnique(ctx context.Context, email *string, excludeID int64) error {
	if email == nil {
		return nil
	}
	n, err := store.Count(ctx, s.db, "SELECT COUNT(*) FROM sys_user WHERE email = ? AND id <> ?", *email, excludeID)
	if err != nil {
		return err
	}
	if n > 0 {
		return httpx.Conflict("邮箱已被其他用户使用")
	}
	return nil
}

func (s *Service) checkDept(ctx context.Context, deptID *int64) error {
	if deptID == nil {
		return nil
	}
	n, err := store.Count(ctx, s.db, "SELECT COUNT(*) FROM sys_dept WHERE id = ? AND deleted = 0", *deptID)
	if err != nil {
		return err
	}
	if n == 0 {
		return httpx.NotFound("部门不存在")
	}
	return nil
}

func (s *Service) requireEnabledRoles(ctx context.Context, roleIDs []int64) error {
	if len(roleIDs) == 0 {
		return nil
	}
	uniq := uniqueIDs(roleIDs)
	in, args := store.In(uniq)
	n, err := store.Count(ctx, s.db, "SELECT COUNT(*) FROM sys_role WHERE id IN "+in+" AND status = 1 AND deleted = 0", args...)
	if err != nil {
		return err
	}
	if n != int64(len(uniq)) {
		return httpx.Biz("所选角色不存在或已停用")
	}
	return nil
}

func (s *Service) guardAdminRole(ctx context.Context, p *security.Principal, old, neu []int64) error {
	if p.SuperAdmin {
		return nil
	}
	var adminID int64
	err := s.db.QueryRowContext(ctx, "SELECT id FROM sys_role WHERE code = ? AND deleted = 0", builtinAdmin).Scan(&adminID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	had := slices.Contains(old, adminID)
	has := slices.Contains(neu, adminID)
	if had != has {
		return httpx.Forbidden("只有超级管理员能分配或收回管理员角色")
	}
	return nil
}

func (s *Service) guardSuperAdmin(p *security.Principal, target *userRow) error {
	if target.superAdmin && !p.SuperAdmin {
		return httpx.Forbidden("无权修改超级管理员")
	}
	return nil
}

func (s *Service) replaceRoles(ctx context.Context, q store.Querier, userID int64, roleIDs []int64) error {
	if _, err := q.ExecContext(ctx, "DELETE FROM sys_user_role WHERE user_id = ?", userID); err != nil {
		return err
	}
	for _, rid := range uniqueIDs(roleIDs) {
		if _, err := q.ExecContext(ctx, "INSERT INTO sys_user_role (user_id, role_id) VALUES (?, ?)", userID, rid); err != nil {
			return err
		}
	}
	return nil
}

func uniqueIDs(ids []int64) []int64 {
	seen := map[int64]bool{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func samePtr(a, b *int64) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}