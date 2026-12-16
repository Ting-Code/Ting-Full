package security

import (
	"slices"
	"strings"

	"ting/server/internal/store"
)

const (
	ScopeAll             = 1
	ScopeCustom          = 2
	ScopeDept            = 3
	ScopeDeptAndChildren = 4
	ScopeSelf            = 5
)

// DataScope 是多个角色数据范围的并集。All 为真时其余字段不看。
type DataScope struct {
	All     bool    `json:"all"`
	DeptIDs []int64 `json:"deptIds"`
	Self    bool    `json:"self"`
}

// Allows 判断一行数据是否可见。
func (d DataScope) Allows(deptID *int64, ownerID, userID int64) bool {
	return d.All || d.AllowsDept(deptID) || (d.Self && ownerID != 0 && ownerID == userID)
}

func (d DataScope) AllowsDept(deptID *int64) bool {
	return d.All || (deptID != nil && slices.Contains(d.DeptIDs, *deptID))
}

// Where 生成 " AND (dept IN (...) OR owner = ?)"；范围为空时恒假。All 时返回空串。
func (d DataScope) Where(deptCol, ownerCol string, userID int64) (string, []any) {
	if d.All {
		return "", nil
	}
	byDept := len(d.DeptIDs) > 0
	bySelf := d.Self && userID != 0
	if !byDept && !bySelf {
		return " AND 1 = 0", nil
	}
	var b strings.Builder
	var args []any
	b.WriteString(" AND (")
	if byDept {
		in, a := store.In(d.DeptIDs)
		b.WriteString(deptCol + " IN " + in)
		args = append(args, a...)
	}
	if byDept && bySelf {
		b.WriteString(" OR ")
	}
	if bySelf {
		b.WriteString(ownerCol + " = ?")
		args = append(args, userID)
	}
	b.WriteByte(')')
	return b.String(), args
}

// WhereOwner 用于没有部门字段的表（如角色）：非「全部」只看归属人是自己的行。
func (d DataScope) WhereOwner(ownerCol string, userID int64) (string, []any) {
	if d.All {
		return "", nil
	}
	return " AND " + ownerCol + " = ?", []any{userID}
}