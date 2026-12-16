package system

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"ting/server/internal/httpx"
	"ting/server/internal/jsonx"
	"ting/server/internal/security"
	"ting/server/internal/store"
)

type MenuView struct {
	ID        jsonx.ID    `json:"id"`
	ParentID  jsonx.ID    `json:"parentId"`
	Type      string      `json:"type"`
	Name      string      `json:"name"`
	Path      *string     `json:"path"`
	Component *string     `json:"component"`
	Icon      *string     `json:"icon"`
	PermCode  *string     `json:"permCode"`
	Sort      int         `json:"sort"`
	Visible   int         `json:"visible"`
	Status    int         `json:"status"`
	Children  []*MenuView `json:"children"`
}

type menuSaveRequest struct {
	ParentID  *jsonx.ID `json:"parentId"`
	Type      string    `json:"type"`
	Name      string    `json:"name"`
	Path      string    `json:"path"`
	Component string    `json:"component"`
	Icon      string    `json:"icon"`
	PermCode  string    `json:"permCode"`
	Sort      *int      `json:"sort"`
	Visible   *int      `json:"visible"`
	Status    *int      `json:"status"`
}

func (s *Service) MenuTree(w http.ResponseWriter, r *http.Request) (any, error) {
	list, err := store.List(r.Context(), s.db, func(rows *sql.Rows, v *MenuView) error {
		v.Children = []*MenuView{}
		return rows.Scan(&v.ID, &v.ParentID, &v.Type, &v.Name, &v.Path, &v.Component, &v.Icon, &v.PermCode, &v.Sort, &v.Visible, &v.Status)
	}, "SELECT id, parent_id, type, name, path, component, icon, perm_code, sort, visible, status FROM sys_menu WHERE deleted = 0 ORDER BY sort, id")
	if err != nil {
		return nil, err
	}
	byID := map[jsonx.ID]*MenuView{}
	for i := range list {
		byID[list[i].ID] = &list[i]
	}
	roots := make([]*MenuView, 0)
	for i := range list {
		n := &list[i]
		if parent := byID[n.ParentID]; parent != nil && parent != n {
			parent.Children = append(parent.Children, n)
		} else {
			roots = append(roots, n)
		}
	}
	return roots, nil
}

func (s *Service) CreateMenu(w http.ResponseWriter, r *http.Request) (any, error) {
	var req menuSaveRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	if err := s.validateMenu(r.Context(), &req, 0); err != nil {
		return nil, err
	}
	id := s.ids.Next()
	path, component, icon, perm := menuFields(&req)
	p := security.MustUser(r)
	_, err := s.db.ExecContext(r.Context(), `INSERT INTO sys_menu
		(id, parent_id, type, name, path, component, icon, perm_code, sort, visible, status, created_by, updated_by)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, int64(*req.ParentID), req.Type, strings.TrimSpace(req.Name), path, component, icon, perm,
		*req.Sort, *req.Visible, *req.Status, p.UserID, p.UserID)
	if err != nil {
		return nil, err
	}
	s.perms.EvictAll(r.Context())
	return jsonx.ID(id), nil
}

func (s *Service) UpdateMenu(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	var req menuSaveRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	if _, err := s.requireMenu(r.Context(), id); err != nil {
		return nil, err
	}
	if req.ParentID != nil && int64(*req.ParentID) == id {
		return nil, httpx.Biz("上级菜单不能是自己")
	}
	if req.ParentID != nil {
		ok, err := s.isMenuDescendant(r.Context(), int64(*req.ParentID), id)
		if err != nil {
			return nil, err
		}
		if ok {
			return nil, httpx.Biz("不能把菜单移到自己的下级下面")
		}
	}
	if err := s.validateMenu(r.Context(), &req, id); err != nil {
		return nil, err
	}
	path, component, icon, perm := menuFields(&req)
	p := security.MustUser(r)
	_, err = s.db.ExecContext(r.Context(), `UPDATE sys_menu SET parent_id=?, type=?, name=?, path=?, component=?,
		icon=?, perm_code=?, sort=?, visible=?, status=?, updated_by=? WHERE id=? AND deleted=0`,
		int64(*req.ParentID), req.Type, strings.TrimSpace(req.Name), path, component, icon, perm,
		*req.Sort, *req.Visible, *req.Status, p.UserID, id)
	if err != nil {
		return nil, err
	}
	s.perms.EvictAll(r.Context())
	return nil, nil
}

func (s *Service) DeleteMenu(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	if _, err := s.requireMenu(r.Context(), id); err != nil {
		return nil, err
	}
	n, err := store.Count(r.Context(), s.db, "SELECT COUNT(*) FROM sys_menu WHERE parent_id = ? AND deleted = 0", id)
	if err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, httpx.Biz("请先删除下级菜单或按钮")
	}
	err = store.Tx(r.Context(), s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(), "DELETE FROM sys_role_menu WHERE menu_id = ?", id); err != nil {
			return err
		}
		_, err := tx.ExecContext(r.Context(), "UPDATE sys_menu SET deleted = 1, updated_by = ? WHERE id = ? AND deleted = 0",
			security.MustUser(r).UserID, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.perms.EvictAll(r.Context())
	return nil, nil
}

func (s *Service) requireMenu(ctx context.Context, id int64) (string, error) {
	var typ string
	err := s.db.QueryRowContext(ctx, "SELECT type FROM sys_menu WHERE id = ? AND deleted = 0", id).Scan(&typ)
	if errors.Is(err, sql.ErrNoRows) {
		return "", httpx.NotFound("菜单不存在")
	}
	return typ, err
}

func (s *Service) validateMenu(ctx context.Context, req *menuSaveRequest, excludeID int64) error {
	var c httpx.Checker
	if req.ParentID == nil {
		return httpx.Invalid("parentId", "请选择上级菜单")
	}
	c.Required("type", req.Type, "请选择类型").Check(menuTypeRe.MatchString(req.Type), "type", "类型只能是 D、M、B")
	c.Required("name", req.Name, "请输入名称").MaxLen("name", req.Name, 64, "名称最多 64 个字")
	c.MaxLen("path", req.Path, 200, "路由最多 200 个字符")
	c.MaxLen("component", req.Component, 200, "组件最多 200 个字符")
	c.MaxLen("icon", req.Icon, 64, "图标名最多 64 个字符")
	c.MaxLen("permCode", req.PermCode, 128, "权限码最多 128 个字符").
		Check(permCodeRe.MatchString(strings.TrimSpace(req.PermCode)), "permCode", "权限码格式如 system:user:create")
	if err := c.Err(); err != nil {
		return err
	}
	if req.Sort == nil {
		return httpx.Invalid("sort", "请输入排序")
	}
	if *req.Sort < 0 {
		return httpx.Invalid("sort", "排序不能小于 0")
	}
	if req.Visible == nil {
		return httpx.Invalid("visible", "请选择是否显示")
	}
	if *req.Visible != 0 && *req.Visible != 1 {
		return httpx.Invalid("visible", "可见性只能是 0 或 1")
	}
	if err := status01(req.Status, "status"); err != nil {
		return err
	}
	parentID := int64(*req.ParentID)
	if parentID != rootID {
		parentType, err := s.requireMenu(ctx, parentID)
		if err != nil {
			return err
		}
		if parentType == "B" {
			return httpx.Biz("按钮下面不能再加菜单")
		}
		if parentType == "M" && req.Type != "B" {
			return httpx.Biz("页面下面只能加按钮")
		}
	} else if req.Type == "B" {
		return httpx.Biz("按钮必须挂在页面下面")
	}
	if req.Type != "B" && httpx.Blank(req.Path) {
		return httpx.Biz("目录和页面必须填写路由")
	}
	if req.Type == "M" && httpx.Blank(req.Component) {
		return httpx.Biz("页面必须填写组件")
	}
	if req.Type == "B" && httpx.Blank(req.PermCode) {
		return httpx.Biz("按钮必须填写权限码")
	}
	if !httpx.Blank(req.PermCode) {
		n, err := store.Count(ctx, s.db, "SELECT COUNT(*) FROM sys_menu WHERE perm_code = ? AND id <> ? AND deleted = 0",
			strings.TrimSpace(req.PermCode), excludeID)
		if err != nil {
			return err
		}
		if n > 0 {
			return httpx.Conflict("权限码已被其他菜单使用")
		}
	}
	if req.Type == "B" {
		one := 1
		req.Visible = &one
	}
	return nil
}

func (s *Service) isMenuDescendant(ctx context.Context, candidateID, ancestorID int64) (bool, error) {
	current := candidateID
	for current != 0 {
		if current == ancestorID {
			return true, nil
		}
		var parent sql.NullInt64
		err := s.db.QueryRowContext(ctx, "SELECT parent_id FROM sys_menu WHERE id = ? AND deleted = 0", current).Scan(&parent)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		current = parent.Int64
	}
	return false, nil
}

func menuFields(req *menuSaveRequest) (path, component, icon, perm any) {
	button := req.Type == "B"
	if !button {
		path = httpx.BlankToNil(req.Path)
		icon = httpx.BlankToNil(req.Icon)
	}
	if req.Type == "M" {
		component = httpx.BlankToNil(req.Component)
	}
	perm = httpx.BlankToNil(req.PermCode)
	return
}