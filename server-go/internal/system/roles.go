package system

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"ting/server/internal/httpx"
	"ting/server/internal/jsonx"
	"ting/server/internal/security"
	"ting/server/internal/store"
)

type RoleView struct {
	ID        jsonx.ID   `json:"id"`
	Code      string     `json:"code"`
	Name      string     `json:"name"`
	DataScope int        `json:"dataScope"`
	Sort      int        `json:"sort"`
	Status    int        `json:"status"`
	Remark    *string    `json:"remark"`
	CreatedAt jsonx.Time `json:"createdAt"`
}

type RoleOption struct {
	ID   jsonx.ID `json:"id"`
	Code string   `json:"code"`
	Name string   `json:"name"`
}

type RoleDetail struct {
	ID        jsonx.ID   `json:"id"`
	Code      string     `json:"code"`
	Name      string     `json:"name"`
	DataScope int        `json:"dataScope"`
	Sort      int        `json:"sort"`
	Status    int        `json:"status"`
	Remark    *string    `json:"remark"`
	MenuIDs   []jsonx.ID `json:"menuIds"`
	DeptIDs   []jsonx.ID `json:"deptIds"`
}

type roleSaveRequest struct {
	Code      string     `json:"code"`
	Name      string     `json:"name"`
	DataScope *int       `json:"dataScope"`
	Sort      *int       `json:"sort"`
	Status    *int       `json:"status"`
	Remark    string     `json:"remark"`
	MenuIDs   []jsonx.ID `json:"menuIds"`
	DeptIDs   []jsonx.ID `json:"deptIds"`
}

func (s *Service) RolesPage(w http.ResponseWriter, r *http.Request) (any, error) {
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
	var b strings.Builder
	args := make([]any, 0, 8)
	b.WriteString("FROM sys_role WHERE deleted = 0")
	if keyword != "" {
		like := store.Like(keyword)
		b.WriteString(" AND (name LIKE ? OR code LIKE ?)")
		args = append(args, like, like)
	}
	if status != nil {
		b.WriteString(" AND status = ?")
		args = append(args, *status)
	}
	where, a := p.Scope.WhereOwner("created_by", p.UserID)
	b.WriteString(where)
	args = append(args, a...)
	total, err := store.Count(r.Context(), s.db, "SELECT COUNT(*) "+b.String(), args...)
	if err != nil {
		return nil, err
	}
	q := "SELECT id, code, name, data_scope, sort, status, remark, created_at " + b.String() +
		" ORDER BY sort ASC, id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]any{}, args...), page.Size, page.Offset())
	list, err := store.List(r.Context(), s.db, func(rows *sql.Rows, v *RoleView) error {
		return rows.Scan(&v.ID, &v.Code, &v.Name, &v.DataScope, &v.Sort, &v.Status, &v.Remark, &v.CreatedAt)
	}, q, listArgs...)
	if err != nil {
		return nil, err
	}
	return httpx.NewPage(list, total, page), nil
}

func (s *Service) RoleOptions(w http.ResponseWriter, r *http.Request) (any, error) {
	list, err := store.List(r.Context(), s.db, func(rows *sql.Rows, v *RoleOption) error {
		return rows.Scan(&v.ID, &v.Code, &v.Name)
	}, "SELECT id, code, name FROM sys_role WHERE status = 1 AND deleted = 0 ORDER BY sort, id")
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []RoleOption{}
	}
	return list, nil
}

func (s *Service) RoleDetail(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	role, err := s.requireVisibleRole(r.Context(), security.MustUser(r), id)
	if err != nil {
		return nil, err
	}
	menuIDs, err := store.Int64s(r.Context(), s.db, "SELECT menu_id FROM sys_role_menu WHERE role_id = ?", id)
	if err != nil {
		return nil, err
	}
	deptIDs, err := store.Int64s(r.Context(), s.db, "SELECT dept_id FROM sys_role_dept WHERE role_id = ?", id)
	if err != nil {
		return nil, err
	}
	out := RoleDetail{
		ID: jsonx.ID(role.id), Code: role.code, Name: role.name, DataScope: role.dataScope,
		Sort: role.sort, Status: role.status, Remark: role.remark,
		MenuIDs: toIDs(menuIDs), DeptIDs: toIDs(deptIDs),
	}
	return out, nil
}

type roleRow struct {
	id         int64
	code       string
	name       string
	dataScope  int
	sort       int
	status     int
	remark     *string
	createdBy  *int64
}

func (s *Service) requireRole(ctx context.Context, id int64) (*roleRow, error) {
	r := &roleRow{}
	err := s.db.QueryRowContext(ctx, "SELECT id, code, name, data_scope, sort, status, remark, created_by"+
		" FROM sys_role WHERE id = ? AND deleted = 0", id).
		Scan(&r.id, &r.code, &r.name, &r.dataScope, &r.sort, &r.status, &r.remark, &r.createdBy)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.NotFound("角色不存在")
	}
	return r, err
}

func (s *Service) requireVisibleRole(ctx context.Context, p *security.Principal, id int64) (*roleRow, error) {
	r, err := s.requireRole(ctx, id)
	if err != nil {
		return nil, err
	}
	if p.Scope.All {
		return r, nil
	}
	if r.createdBy != nil && *r.createdBy == p.UserID {
		return r, nil
	}
	return nil, httpx.Forbidden("没有该角色的数据权限")
}

func (s *Service) CreateRole(w http.ResponseWriter, r *http.Request) (any, error) {
	var req roleSaveRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	if err := validateRoleSave(&req); err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	if err := s.checkRoleCodeUnique(r.Context(), req.Code, 0); err != nil {
		return nil, err
	}
	id := s.ids.Next()
	err := store.Tx(r.Context(), s.db, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(r.Context(), `INSERT INTO sys_role
			(id, code, name, data_scope, sort, status, remark, created_by, updated_by)
			VALUES (?,?,?,?,?,?,?,?,?)`,
			id, req.Code, strings.TrimSpace(req.Name), *req.DataScope, *req.Sort, *req.Status,
			httpx.BlankToNil(req.Remark), p.UserID, p.UserID)
		if err != nil {
			if store.IsDuplicate(err) {
				return httpx.Conflict("角色编码已存在")
			}
			return err
		}
		return s.saveRoleRelations(r.Context(), tx, p, id, &req)
	})
	if err != nil {
		return nil, err
	}
	return jsonx.ID(id), nil
}

func (s *Service) UpdateRole(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	var req roleSaveRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	if err := validateRoleSave(&req); err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	role, err := s.requireVisibleRole(r.Context(), p, id)
	if err != nil {
		return nil, err
	}
	if role.code == builtinAdmin {
		return nil, httpx.Biz("内置管理员角色不能修改")
	}
	if err := s.checkRoleCodeUnique(r.Context(), req.Code, id); err != nil {
		return nil, err
	}
	err = store.Tx(r.Context(), s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(), `UPDATE sys_role SET code=?, name=?, data_scope=?, sort=?, status=?,
			remark=?, updated_by=? WHERE id=? AND deleted=0`,
			req.Code, strings.TrimSpace(req.Name), *req.DataScope, *req.Sort, *req.Status,
			httpx.BlankToNil(req.Remark), p.UserID, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "DELETE FROM sys_role_menu WHERE role_id = ?", id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "DELETE FROM sys_role_dept WHERE role_id = ?", id); err != nil {
			return err
		}
		return s.saveRoleRelations(r.Context(), tx, p, id, &req)
	})
	if err != nil {
		return nil, err
	}
	s.perms.EvictByRole(r.Context(), id)
	return nil, nil
}

func (s *Service) DeleteRole(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	role, err := s.requireVisibleRole(r.Context(), security.MustUser(r), id)
	if err != nil {
		return nil, err
	}
	if role.code == builtinAdmin {
		return nil, httpx.Biz("内置管理员角色不能删除")
	}
	users, err := store.Count(r.Context(), s.db, "SELECT COUNT(*) FROM sys_user_role WHERE role_id = ?", id)
	if err != nil {
		return nil, err
	}
	if users > 0 {
		return nil, httpx.Biz(fmt.Sprintf("角色已分配给 %d 个用户，请先取消分配", users))
	}
	err = store.Tx(r.Context(), s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(), "DELETE FROM sys_role_menu WHERE role_id = ?", id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "DELETE FROM sys_role_dept WHERE role_id = ?", id); err != nil {
			return err
		}
		_, err := tx.ExecContext(r.Context(), "UPDATE sys_role SET deleted = 1, updated_by = ? WHERE id = ? AND deleted = 0",
			security.MustUser(r).UserID, id)
		return err
	})
	return nil, err
}

func (s *Service) checkRoleCodeUnique(ctx context.Context, code string, excludeID int64) error {
	n, err := store.Count(ctx, s.db, "SELECT COUNT(*) FROM sys_role WHERE code = ? AND id <> ?", code, excludeID)
	if err != nil {
		return err
	}
	if n > 0 {
		return httpx.Conflict("角色编码已存在")
	}
	return nil
}

func (s *Service) saveRoleRelations(ctx context.Context, q store.Querier, p *security.Principal, roleID int64, req *roleSaveRequest) error {
	menuIDs := uniqueIDs(jsonx.IDs(req.MenuIDs))
	if len(menuIDs) > 0 {
		in, args := store.In(menuIDs)
		n, err := store.Count(ctx, q, "SELECT COUNT(*) FROM sys_menu WHERE id IN "+in+" AND deleted = 0", args...)
		if err != nil {
			return err
		}
		if n != int64(len(menuIDs)) {
			return httpx.Biz("所选菜单有的已被删除，请刷新后重试")
		}
		for _, mid := range menuIDs {
			if _, err := q.ExecContext(ctx, "INSERT INTO sys_role_menu (role_id, menu_id) VALUES (?, ?)", roleID, mid); err != nil {
				return err
			}
		}
	}
	if *req.DataScope == security.ScopeCustom {
		for _, did := range uniqueIDs(jsonx.IDs(req.DeptIDs)) {
			if !p.Scope.AllowsDept(&did) {
				return httpx.Forbidden("自定义数据范围只能选择有权限的部门")
			}
			if _, err := q.ExecContext(ctx, "INSERT INTO sys_role_dept (role_id, dept_id) VALUES (?, ?)", roleID, did); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateRoleSave(req *roleSaveRequest) error {
	var c httpx.Checker
	c.Required("code", req.Code, "请输入角色编码").MaxLen("code", req.Code, 64, "角色编码最多 64 个字符").
		Check(roleCodeRe.MatchString(req.Code), "code", "角色编码只能用小写字母、数字、下划线和短横线，且以字母开头")
	c.Required("name", req.Name, "请输入角色名称").MaxLen("name", req.Name, 64, "角色名称最多 64 个字")
	c.MaxLen("remark", req.Remark, 255, "备注最多 255 个字")
	if err := c.Err(); err != nil {
		return err
	}
	if req.DataScope == nil {
		return httpx.Invalid("dataScope", "请选择数据范围")
	}
	if *req.DataScope < 1 || *req.DataScope > 5 {
		return httpx.Invalid("dataScope", "数据范围无效")
	}
	if req.Sort == nil {
		return httpx.Invalid("sort", "请输入排序")
	}
	if *req.Sort < 0 {
		return httpx.Invalid("sort", "排序不能小于 0")
	}
	return status01(req.Status, "status")
}

func toIDs(ids []int64) []jsonx.ID {
	out := make([]jsonx.ID, len(ids))
	for i, id := range ids {
		out[i] = jsonx.ID(id)
	}
	if out == nil {
		out = []jsonx.ID{}
	}
	return out
}