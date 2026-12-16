package system

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"ting/server/internal/audit"
	"ting/server/internal/httpx"
	"ting/server/internal/jsonx"
	"ting/server/internal/security"
	"ting/server/internal/store"
)

type LoginLogView struct {
	ID        jsonx.ID   `json:"id"`
	UserID    *jsonx.ID  `json:"userId"`
	Username  string     `json:"username"`
	LoginType string     `json:"loginType"`
	Client    string     `json:"client"`
	IP        string     `json:"ip"`
	UserAgent string     `json:"userAgent"`
	Status    int        `json:"status"`
	Msg       string     `json:"msg"`
	CreatedAt jsonx.Time `json:"createdAt"`
}

type OperLogView struct {
	ID            jsonx.ID   `json:"id"`
	UserID        *jsonx.ID  `json:"userId"`
	Username      string     `json:"username"`
	Module        string     `json:"module"`
	Action        string     `json:"action"`
	RequestMethod string     `json:"requestMethod"`
	RequestURI    string     `json:"requestUri"`
	Handler       string     `json:"handler"`
	IP            string     `json:"ip"`
	UserAgent     string     `json:"userAgent"`
	Params        string     `json:"params"`
	Status        int        `json:"status"`
	ErrorMsg      string     `json:"errorMsg"`
	CostMs        int        `json:"costMs"`
	TraceID       string     `json:"traceId"`
	CreatedAt     jsonx.Time `json:"createdAt"`
}

func (s *Service) LoginLogsPage(w http.ResponseWriter, r *http.Request) (any, error) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	username := httpx.Query(r, "username")
	ip := httpx.Query(r, "ip")
	status, err := httpx.QueryInt(r, "status")
	if err != nil {
		return nil, err
	}
	loginType := httpx.Query(r, "loginType")
	begin, err := httpx.QueryDate(r, "beginDate")
	if err != nil {
		return nil, err
	}
	end, err := httpx.QueryDate(r, "endDate")
	if err != nil {
		return nil, err
	}

	var b strings.Builder
	args := make([]any, 0, 16)
	b.WriteString("FROM sys_login_log WHERE 1=1")
	if username != "" {
		b.WriteString(" AND username LIKE ?")
		args = append(args, store.Like(username))
	}
	if ip != "" {
		b.WriteString(" AND ip LIKE ?")
		args = append(args, ip+"%")
	}
	if status != nil {
		b.WriteString(" AND status = ?")
		args = append(args, *status)
	}
	if loginType != "" {
		b.WriteString(" AND login_type = ?")
		args = append(args, loginType)
	}
	if begin != nil {
		b.WriteString(" AND created_at >= ?")
		args = append(args, *begin)
	}
	if end != nil {
		b.WriteString(" AND created_at < ?")
		args = append(args, end.AddDate(0, 0, 1))
	}
	visible, err := s.visibleUserIDs(r.Context(), p)
	if err != nil {
		return nil, err
	}
	if visible != nil {
		if len(visible) == 0 {
			b.WriteString(" AND 1 = 0")
		} else {
			in, a := store.In(visible)
			b.WriteString(" AND user_id IN " + in)
			args = append(args, a...)
		}
	}
	total, err := store.Count(r.Context(), s.db, "SELECT COUNT(*) "+b.String(), args...)
	if err != nil {
		return nil, err
	}
	q := "SELECT id, user_id, username, login_type, client, ip, user_agent, status, msg, created_at " +
		b.String() + " ORDER BY id DESC LIMIT ? OFFSET ?"
	listArgs := append(append([]any{}, args...), page.Size, page.Offset())
	list, err := store.List(r.Context(), s.db, func(rows *sql.Rows, v *LoginLogView) error {
		return rows.Scan(&v.ID, &v.UserID, &v.Username, &v.LoginType, &v.Client, &v.IP, &v.UserAgent, &v.Status, &v.Msg, &v.CreatedAt)
	}, q, listArgs...)
	if err != nil {
		return nil, err
	}
	return httpx.NewPage(list, total, page), nil
}

func (s *Service) OperLogsPage(w http.ResponseWriter, r *http.Request) (any, error) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	username := httpx.Query(r, "username")
	module := httpx.Query(r, "module")
	action := httpx.Query(r, "action")
	status, err := httpx.QueryInt(r, "status")
	if err != nil {
		return nil, err
	}
	begin, err := httpx.QueryDate(r, "beginDate")
	if err != nil {
		return nil, err
	}
	end, err := httpx.QueryDate(r, "endDate")
	if err != nil {
		return nil, err
	}

	var b strings.Builder
	args := make([]any, 0, 16)
	b.WriteString("FROM sys_oper_log WHERE 1=1")
	if username != "" {
		b.WriteString(" AND username LIKE ?")
		args = append(args, store.Like(username))
	}
	if module != "" {
		b.WriteString(" AND module = ?")
		args = append(args, module)
	}
	if action != "" {
		b.WriteString(" AND action LIKE ?")
		args = append(args, store.Like(action))
	}
	if status != nil {
		b.WriteString(" AND status = ?")
		args = append(args, *status)
	}
	if begin != nil {
		b.WriteString(" AND created_at >= ?")
		args = append(args, *begin)
	}
	if end != nil {
		b.WriteString(" AND created_at < ?")
		args = append(args, end.AddDate(0, 0, 1))
	}
	visible, err := s.visibleUserIDs(r.Context(), p)
	if err != nil {
		return nil, err
	}
	if visible != nil {
		if len(visible) == 0 {
			b.WriteString(" AND 1 = 0")
		} else {
			in, a := store.In(visible)
			b.WriteString(" AND user_id IN " + in)
			args = append(args, a...)
		}
	}
	total, err := store.Count(r.Context(), s.db, "SELECT COUNT(*) "+b.String(), args...)
	if err != nil {
		return nil, err
	}
	// 列表不查 params、user_agent
	q := "SELECT id, user_id, username, module, action, request_method, request_uri, handler, ip, '' AS user_agent," +
		" '' AS params, status, error_msg, cost_ms, trace_id, created_at " + b.String() +
		" ORDER BY id DESC LIMIT ? OFFSET ?"
	listArgs := append(append([]any{}, args...), page.Size, page.Offset())
	list, err := store.List(r.Context(), s.db, scanOperLog, q, listArgs...)
	if err != nil {
		return nil, err
	}
	return httpx.NewPage(list, total, page), nil
}

func (s *Service) OperLogDetail(w http.ResponseWriter, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	var v OperLogView
	err = s.db.QueryRowContext(r.Context(), `SELECT id, user_id, username, module, action, request_method, request_uri,
		handler, ip, user_agent, params, status, error_msg, cost_ms, trace_id, created_at
		FROM sys_oper_log WHERE id = ?`, id).Scan(&v.ID, &v.UserID, &v.Username, &v.Module, &v.Action, &v.RequestMethod,
		&v.RequestURI, &v.Handler, &v.IP, &v.UserAgent, &v.Params, &v.Status, &v.ErrorMsg, &v.CostMs, &v.TraceID, &v.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.NotFound("操作日志不存在")
	}
	if err != nil {
		return nil, err
	}
	p := security.MustUser(r)
	var ownerID *int64
	if v.UserID != nil {
		n := int64(*v.UserID)
		ownerID = &n
	}
	if !s.canSeeUser(r, p, ownerID) {
		return nil, httpx.Forbidden("没有该操作日志的数据权限")
	}
	return v, nil
}

func (s *Service) canSeeUser(r *http.Request, p *security.Principal, userID *int64) bool {
	if p.Scope.All {
		return true
	}
	if userID == nil {
		return false
	}
	user, err := s.loadUser(r.Context(), *userID)
	if err != nil {
		var he *httpx.Error
		if errors.As(err, &he) && he.Code == 404 {
			return false
		}
		return false
	}
	return p.Scope.Allows(user.deptID, user.id, p.UserID)
}

func scanOperLog(rows *sql.Rows, v *OperLogView) error {
	return rows.Scan(&v.ID, &v.UserID, &v.Username, &v.Module, &v.Action, &v.RequestMethod, &v.RequestURI,
		&v.Handler, &v.IP, &v.UserAgent, &v.Params, &v.Status, &v.ErrorMsg, &v.CostMs, &v.TraceID, &v.CreatedAt)
}

// Oper 包装写操作：记操作日志（异步），参数打码。
func (s *Service) Oper(module, action, handler string, fn httpx.HandlerFunc) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) (any, error) {
		start := time.Now()
		data, err := fn(w, r)
		entry := audit.OperLog{
			Module: module, Action: action, Handler: handler,
			RequestMethod: r.Method, RequestURI: r.URL.Path,
			IP: httpx.ClientIP(r.Context()), UserAgent: r.UserAgent(),
			CostMs: costMs(start), TraceID: httpx.TraceID(r.Context()),
		}
		if p := security.FromContext(r.Context()); p != nil {
			uid := p.UserID
			entry.UserID = &uid
			entry.Username = p.Username
		}
		if err != nil {
			entry.ErrorMsg = errMsg(err)
		} else {
			entry.Success = true
		}
		s.audit.Oper(entry)
		return data, err
	}
}

func costMs(start time.Time) int64 {
	ms := time.Since(start).Milliseconds()
	if ms < 0 {
		return 0
	}
	return ms
}

func errMsg(err error) string {
	var he *httpx.Error
	if errors.As(err, &he) {
		return he.Msg
	}
	return err.Error()
}