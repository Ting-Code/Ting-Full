package system

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"ting/server/internal/httpx"
	"ting/server/internal/jsonx"
	"ting/server/internal/security"
	"ting/server/internal/store"
)

type DeptNode struct {
	ID        jsonx.ID    `json:"id"`
	ParentID  jsonx.ID    `json:"parentId"`
	Name      string      `json:"name"`
	Sort      int         `json:"sort"`
	Leader    *string     `json:"leader"`
	Phone     *string     `json:"phone"`
	Status    int         `json:"status"`
	CreatedAt jsonx.Time  `json:"createdAt"`
	Disabled  bool        `json:"disabled"`
	Children  []*DeptNode `json:"children"`
}

type deptSaveRequest struct {
	ParentID *jsonx.ID `json:"parentId"`
	Name     string    `json:"name"`
	Sort     *int      `json:"sort"`
	Leader   string    `json:"leader"`
	Phone    string    `json:"phone"`
	Status   *int      `json:"status"`
}

type deptRow struct {
	id        int64
	parentID  int64
	ancestors string
	name      string
	sort      int
	leader    *string
	phone     *string
	status    int
	createdAt jsonx.Time
}

func (s *Service) DeptTree(w http.ResponseWriter, r *http.Request) (any, error) {
	name := httpx.Query(r, "name")
	status, err := httpx.QueryInt(r, "status")
	if err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	all, err := store.List(r.Context(), s.db, func(rows *sql.Rows, v *deptRow) error {
		return rows.Scan(&v.id, &v.parentID, &v.ancestors, &v.name, &v.sort, &v.leader, &v.phone, &v.status, &v.createdAt)
	}, "SELECT id, parent_id, ancestors, name, sort, leader, phone, status, created_at FROM sys_dept WHERE deleted = 0 ORDER BY sort, id")
	if err != nil {
		return nil, err
	}
	var selectable map[int64]bool
	candidates := all
	if !p.Scope.All {
		selectable = map[int64]bool{}
		for _, d := range all {
			if p.Scope.AllowsDept(&d.id) {
				selectable[d.id] = true
			}
		}
		keep := map[int64]bool{}
		for id := range selectable {
			keep[id] = true
			for _, a := range parseAncestors(findAncestors(all, id)) {
				keep[a] = true
			}
		}
		candidates = filterDepts(all, keep)
	}
	if name != "" || status != nil {
		keep := map[int64]bool{}
		for _, d := range candidates {
			if name != "" && !strings.Contains(d.name, name) {
				continue
			}
			if status != nil && d.status != *status {
				continue
			}
			keep[d.id] = true
			for _, a := range parseAncestors(d.ancestors) {
				keep[a] = true
			}
		}
		candidates = filterDepts(candidates, keep)
	}
	return buildDeptTree(candidates, selectable), nil
}

func findAncestors(all []deptRow, id int64) string {
	for _, d := range all {
		if d.id == id {
			return d.ancestors
		}
	}
	return ""
}

func filterDepts(all []deptRow, keep map[int64]bool) []deptRow {
	out := make([]deptRow, 0, len(keep))
	for _, d := range all {
		if keep[d.id] {
			out = append(out, d)
		}
	}
	return out
}

func buildDeptTree(depts []deptRow, selectable map[int64]bool) []*DeptNode {
	byID := map[int64]*DeptNode{}
	for _, d := range depts {
		n := &DeptNode{
			ID: jsonx.ID(d.id), ParentID: jsonx.ID(d.parentID), Name: d.name, Sort: d.sort,
			Leader: d.leader, Phone: d.phone, Status: d.status, CreatedAt: d.createdAt,
			Disabled: selectable != nil && !selectable[d.id], Children: []*DeptNode{},
		}
		byID[d.id] = n
	}
	roots := make([]*DeptNode, 0)
	for _, d := range depts {
		n := byID[d.id]
		if parent := byID[d.parentID]; parent != nil {
			parent.Children = append(parent.Children, n)
		} else {
			roots = append(roots, n)
		}
	}
	return roots
}

func parseAncestors(ancestors string) []int64 {
	if ancestors == "" {
		return nil
	}
	parts := strings.Split(ancestors, ",")
	out := make([]int64, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.ParseInt(p, 10, 64)
		if err == nil && n != rootID {
			out = append(out, n)
		}
	}
	return out
}

func (s *Service) selfAndDescendantIDs(ctx context.Context, deptID int64) ([]int64, error) {
	ids, err := store.Int64s(ctx, s.db, "SELECT id FROM sys_dept WHERE deleted = 0 AND FIND_IN_SET(?, ancestors)", deptID)
	if err != nil {
		return nil, err
	}
	return append([]int64{deptID}, ids...), nil
}

func (s *Service) CreateDept(w http.ResponseWriter, r *http.Request) (any, error) {
	var req deptSaveRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	if err := validateDeptSave(&req); err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	parentID := int64(*req.ParentID)
	if err := s.requireParentWritable(p, parentID); err != nil {
		return nil, err
	}
	ancestors, err := s.ancestorsUnder(r.Context(), parentID)
	if err != nil {
		return nil, err
	}
	if err := s.checkSiblingName(r.Context(), parentID, req.Name, 0); err != nil {
		return nil, err
	}
	id := s.ids.Next()
	_, err = s.db.ExecContext(r.Context(), `INSERT INTO sys_dept
		(id, parent_id, ancestors, name, sort, leader, phone, status, created_by, updated_by)
		VALUES (?,?,?,?,?,?,?,?,?,?)`,
		id, parentID, ancestors, strings.TrimSpace(req.Name), *req.Sort,
		httpx.BlankToNil(req.Leader), httpx.BlankToNil(req.Phone), *req.Status, p.UserID, p.UserID)
	if err != nil {
		return nil, err
	}
	s.perms.EvictAll(r.Context())
	return jsonx.ID(id), nil
}

func (s *Service) UpdateDept(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	var req deptSaveRequest
	if err := httpx.Decode(r, &req); err != nil {
		return nil, err
	}
	if err := validateDeptSave(&req); err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	dept, err := s.requireWritableDept(r.Context(), p, id)
	if err != nil {
		return nil, err
	}
	parentID := int64(*req.ParentID)
	if parentID == id {
		return nil, httpx.Biz("上级部门不能是自己")
	}
	if err := s.requireParentWritable(p, parentID); err != nil {
		return nil, err
	}
	newAncestors, err := s.ancestorsUnder(r.Context(), parentID)
	if err != nil {
		return nil, err
	}
	if slicesContains(parseAncestors(newAncestors), id) {
		return nil, httpx.Biz("不能把部门移到自己的下级下面")
	}
	if err := s.checkSiblingName(r.Context(), parentID, req.Name, id); err != nil {
		return nil, err
	}
	oldAncestors := dept.ancestors
	err = store.Tx(r.Context(), s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(r.Context(), `UPDATE sys_dept SET parent_id=?, ancestors=?, name=?, sort=?,
			leader=?, phone=?, status=?, updated_by=? WHERE id=? AND deleted=0`,
			parentID, newAncestors, strings.TrimSpace(req.Name), *req.Sort,
			httpx.BlankToNil(req.Leader), httpx.BlankToNil(req.Phone), *req.Status, p.UserID, id); err != nil {
			return err
		}
		if newAncestors == oldAncestors {
			return nil
		}
		oldPrefix := oldAncestors + "," + strconv.FormatInt(id, 10)
		newPrefix := newAncestors + "," + strconv.FormatInt(id, 10)
		children, err := store.List(r.Context(), tx, func(rows *sql.Rows, v *deptRow) error {
			return rows.Scan(&v.id, &v.ancestors)
		}, "SELECT id, ancestors FROM sys_dept WHERE deleted = 0 AND FIND_IN_SET(?, ancestors)", id)
		if err != nil {
			return err
		}
		for _, child := range children {
			if !strings.HasPrefix(child.ancestors, oldPrefix) {
				continue
			}
			updated := newPrefix + child.ancestors[len(oldPrefix):]
			if _, err := tx.ExecContext(r.Context(), "UPDATE sys_dept SET ancestors = ? WHERE id = ?", updated, child.id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if newAncestors != oldAncestors {
		s.perms.EvictAll(r.Context())
	}
	return nil, nil
}

func (s *Service) DeleteDept(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	if _, err := s.requireWritableDept(r.Context(), p, id); err != nil {
		return nil, err
	}
	n, err := store.Count(r.Context(), s.db, "SELECT COUNT(*) FROM sys_dept WHERE parent_id = ? AND deleted = 0", id)
	if err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, httpx.Biz("请先删除下级部门")
	}
	users, err := store.Count(r.Context(), s.db, "SELECT COUNT(*) FROM sys_user WHERE dept_id = ? AND deleted = 0", id)
	if err != nil {
		return nil, err
	}
	if users > 0 {
		return nil, httpx.Biz("部门下还有用户，请先调走")
	}
	if _, err := s.db.ExecContext(r.Context(), "UPDATE sys_dept SET deleted = 1, updated_by = ? WHERE id = ? AND deleted = 0",
		p.UserID, id); err != nil {
		return nil, err
	}
	s.perms.EvictAll(r.Context())
	return nil, nil
}

func (s *Service) requireWritableDept(ctx context.Context, p *security.Principal, id int64) (*deptRow, error) {
	d := &deptRow{}
	err := s.db.QueryRowContext(ctx, "SELECT id, parent_id, ancestors, name FROM sys_dept WHERE id = ? AND deleted = 0", id).
		Scan(&d.id, &d.parentID, &d.ancestors, &d.name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.NotFound("部门不存在")
	}
	if err != nil {
		return nil, err
	}
	if !p.Scope.AllowsDept(&id) {
		return nil, httpx.Forbidden("没有该部门的数据权限")
	}
	return d, nil
}

func (s *Service) requireParentWritable(p *security.Principal, parentID int64) error {
	if p.Scope.All {
		return nil
	}
	if parentID == rootID {
		return httpx.Forbidden("只能在有数据权限的部门下新建或移动")
	}
	if !p.Scope.AllowsDept(&parentID) {
		return httpx.Forbidden("只能在有数据权限的部门下新建或移动")
	}
	return nil
}

func (s *Service) ancestorsUnder(ctx context.Context, parentID int64) (string, error) {
	if parentID == rootID {
		return "0", nil
	}
	var ancestors string
	var id int64
	err := s.db.QueryRowContext(ctx, "SELECT id, ancestors FROM sys_dept WHERE id = ? AND deleted = 0", parentID).Scan(&id, &ancestors)
	if errors.Is(err, sql.ErrNoRows) {
		return "", httpx.Biz("上级部门不存在")
	}
	if err != nil {
		return "", err
	}
	return ancestors + "," + strconv.FormatInt(id, 10), nil
}

func (s *Service) checkSiblingName(ctx context.Context, parentID int64, name string, excludeID int64) error {
	n, err := store.Count(ctx, s.db, "SELECT COUNT(*) FROM sys_dept WHERE parent_id = ? AND name = ? AND id <> ? AND deleted = 0",
		parentID, strings.TrimSpace(name), excludeID)
	if err != nil {
		return err
	}
	if n > 0 {
		return httpx.Conflict("同级下已有同名部门")
	}
	return nil
}

func validateDeptSave(req *deptSaveRequest) error {
	if req.ParentID == nil {
		return httpx.Invalid("parentId", "请选择上级部门")
	}
	var c httpx.Checker
	c.Required("name", req.Name, "请输入部门名称").MaxLen("name", req.Name, 64, "部门名称最多 64 个字")
	c.MaxLen("leader", req.Leader, 64, "负责人最多 64 个字")
	c.MaxLen("phone", req.Phone, 32, "电话最多 32 位")
	if err := c.Err(); err != nil {
		return err
	}
	if req.Sort == nil {
		return httpx.Invalid("sort", "请输入排序")
	}
	if *req.Sort < 0 {
		return httpx.Invalid("sort", "排序不能小于 0")
	}
	return status01(req.Status, "status")
}

func slicesContains(ids []int64, id int64) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}