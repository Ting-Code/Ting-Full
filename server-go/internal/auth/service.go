// Package auth 是登录与账号：图形验证码、密码/邮箱登录、CLI 设备码与浏览器登录、个人资料。
package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"ting/server/internal/audit"
	"ting/server/internal/config"
	"ting/server/internal/httpx"
	"ting/server/internal/jsonx"
	"ting/server/internal/security"
	"ting/server/internal/store"
)

const (
	ClientWeb = "WEB"
	ClientCLI = "CLI"

	typePassword = "PASSWORD"
	typeEmail    = "EMAIL"
	typeDevice   = "DEVICE"
)

type Service struct {
	db       *sql.DB
	rdb      *redis.Client
	cfg      *config.Config
	sessions *security.Sessions
	perms    *security.Perms
	guard    *security.Guard
	audit    *audit.Writer
	mailer   Mailer
}

func NewService(db *sql.DB, rdb *redis.Client, cfg *config.Config, sessions *security.Sessions,
	perms *security.Perms, guard *security.Guard, aw *audit.Writer, mailer Mailer) *Service {
	return &Service{db: db, rdb: rdb, cfg: cfg, sessions: sessions, perms: perms, guard: guard, audit: aw, mailer: mailer}
}

type LoginResponse struct {
	// 网页登录不返回：Token 只在 HttpOnly Cookie 里，XSS 偷不走
	Token            string `json:"token,omitempty"`
	ExpiresInSeconds int64  `json:"expiresInSeconds"`
}

type attempt struct {
	username  string
	loginType string
	client    string
	ip        string
	userAgent string
}

func newAttempt(r *http.Request, username, loginType, client string) attempt {
	return attempt{username: username, loginType: loginType, client: client,
		ip: httpx.ClientIP(r.Context()), userAgent: r.UserAgent()}
}

type account struct {
	id              int64
	username        string
	passwordHash    string
	status          int
	passwordExpired bool
}

func (s *Service) findAccount(ctx context.Context, q store.Querier, column string, value any) (*account, error) {
	a := &account{}
	err := q.QueryRowContext(ctx, "SELECT id, username, password_hash, status, password_expired FROM sys_user WHERE "+
		column+" = ? AND deleted = 0", value).Scan(&a.id, &a.username, &a.passwordHash, &a.status, &a.passwordExpired)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return a, err
}

func requireEnabled(a *account) error {
	if a.status != 1 {
		return httpx.Forbidden("账号已停用，请联系管理员")
	}
	return nil
}

func (s *Service) maxLifetimeSeconds() int64 { return int64(s.cfg.Auth.MaxLifetime / time.Second) }

func (s *Service) passwordLogin(ctx context.Context, req *loginRequest, username string) (*account, error) {
	if err := s.verifyCaptcha(ctx, req.CaptchaID, req.CaptchaCode); err != nil {
		return nil, err
	}
	failKey := security.KeyLoginFail + username
	if n, _ := s.rdb.Get(ctx, failKey).Int(); n >= s.cfg.Auth.MaxLoginFails {
		return nil, httpx.TooMany(fmt.Sprintf("密码错误次数过多，请 %d 分钟后再试", int(s.cfg.Auth.LockDuration.Minutes())))
	}
	a, err := s.findAccount(ctx, s.db, "username", username)
	if err != nil {
		return nil, err
	}
	hash := security.DummyHash()
	if a != nil {
		hash = a.passwordHash
	}
	ok := security.CheckPassword(req.Password, hash)
	if a == nil || !ok {
		if n, err := s.rdb.Incr(ctx, failKey).Result(); err == nil && n == 1 {
			s.rdb.Expire(ctx, failKey, s.cfg.Auth.LockDuration)
		}
		return nil, httpx.Biz("用户名或密码错误")
	}
	if err := requireEnabled(a); err != nil {
		return nil, err
	}
	s.rdb.Del(ctx, failKey)
	return a, nil
}

func (s *Service) emailLogin(ctx context.Context, email, code string) (*account, error) {
	if err := s.verifyEmailCode(ctx, security.KeyEmailCode+email, code); err != nil {
		return nil, err
	}
	a, err := s.findAccount(ctx, s.db, "email", email)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, httpx.Biz("验证码错误或已过期")
	}
	return a, requireEnabled(a)
}

// finish 认证结束后统一处理：失败记日志；成功签发 Token、写最后登录信息、记日志。
func (s *Service) finish(w http.ResponseWriter, r *http.Request, at attempt, a *account, authErr error) (any, error) {
	if authErr != nil {
		var he *httpx.Error
		if errors.As(authErr, &he) {
			s.audit.Login(audit.LoginLog{Username: at.username, LoginType: at.loginType, Client: at.client,
				IP: at.ip, UserAgent: at.userAgent, Msg: he.Msg})
		}
		return nil, authErr
	}
	token, err := s.issue(r.Context(), a, at)
	if err != nil {
		return nil, err
	}
	if at.client == ClientCLI {
		return LoginResponse{Token: token, ExpiresInSeconds: s.maxLifetimeSeconds()}, nil
	}
	s.guard.SetTokenCookie(w, token, int(s.maxLifetimeSeconds()))
	return LoginResponse{ExpiresInSeconds: s.maxLifetimeSeconds()}, nil
}

func (s *Service) issue(ctx context.Context, a *account, at attempt) (string, error) {
	token, err := s.sessions.Create(ctx, a.id, a.username, at.client, at.ip, at.userAgent)
	if err != nil {
		return "", err
	}
	if _, err := s.db.ExecContext(ctx, "UPDATE sys_user SET last_login_ip = ?, last_login_at = ? WHERE id = ?",
		at.ip, time.Now(), a.id); err != nil {
		slog.WarnContext(ctx, "更新最后登录信息失败", "userId", a.id, "err", err)
	}
	uid := a.id
	s.audit.Login(audit.LoginLog{UserID: &uid, Username: at.username, LoginType: at.loginType, Client: at.client,
		IP: at.ip, UserAgent: at.userAgent, Success: true})
	slog.InfoContext(ctx, "登录成功", "userId", a.id, "type", at.loginType, "client", at.client, "ip", at.ip)
	return token, nil
}

type MeUser struct {
	ID              jsonx.ID  `json:"id"`
	Username        string    `json:"username"`
	Nickname        string    `json:"nickname"`
	Email           *string   `json:"email"`
	Avatar          *string   `json:"avatar"`
	DeptID          *jsonx.ID `json:"deptId"`
	PasswordExpired bool      `json:"passwordExpired"`
}

type MeResponse struct {
	User        MeUser      `json:"user"`
	Roles       []string    `json:"roles"`
	Permissions []string    `json:"permissions"`
	Menus       []*MenuNode `json:"menus"`
}

type MenuNode struct {
	ID        jsonx.ID    `json:"id"`
	ParentID  jsonx.ID    `json:"parentId"`
	Type      string      `json:"type"`
	Name      string      `json:"name"`
	Path      *string     `json:"path"`
	Component *string     `json:"component"`
	Icon      *string     `json:"icon"`
	Visible   bool        `json:"visible"`
	Children  []*MenuNode `json:"children"`
}

func (s *Service) me(ctx context.Context, p *security.Principal) (*MeResponse, error) {
	var u MeUser
	err := s.db.QueryRowContext(ctx, "SELECT id, username, nickname, email, avatar, dept_id, password_expired"+
		" FROM sys_user WHERE id = ? AND deleted = 0", p.UserID).
		Scan(&u.ID, &u.Username, &u.Nickname, &u.Email, &u.Avatar, &u.DeptID, &u.PasswordExpired)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.Unauthorized("")
	}
	if err != nil {
		return nil, err
	}
	menus, err := s.menuTree(ctx, p.Snapshot)
	if err != nil {
		return nil, err
	}
	return &MeResponse{User: u, Roles: p.Roles, Permissions: p.Permissions, Menus: menus}, nil
}

// menuTree 侧边栏菜单：只含目录和页面，按钮只体现在权限码里。
func (s *Service) menuTree(ctx context.Context, snap *security.Snapshot) ([]*MenuNode, error) {
	const cols = "m.id, m.parent_id, m.type, m.name, m.path, m.component, m.icon, m.visible"
	var query string
	var args []any
	if snap.SuperAdmin {
		query = "SELECT " + cols + " FROM sys_menu m WHERE m.status = 1 AND m.deleted = 0 AND m.type <> 'B'" +
			" ORDER BY m.sort, m.id"
	} else {
		query = "SELECT DISTINCT " + cols + ", m.sort FROM sys_menu m" +
			" JOIN sys_role_menu rm ON rm.menu_id = m.id" +
			" JOIN sys_user_role ur ON ur.role_id = rm.role_id" +
			" JOIN sys_role r ON r.id = ur.role_id" +
			" WHERE ur.user_id = ? AND r.status = 1 AND r.deleted = 0 AND m.status = 1 AND m.deleted = 0 AND m.type <> 'B'" +
			" ORDER BY m.sort, m.id"
		args = []any{snap.UserID}
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []*MenuNode
	byID := map[jsonx.ID]*MenuNode{}
	for rows.Next() {
		n := &MenuNode{Children: []*MenuNode{}}
		var visible int
		dest := []any{&n.ID, &n.ParentID, &n.Type, &n.Name, &n.Path, &n.Component, &n.Icon, &visible}
		if !snap.SuperAdmin {
			var sort int
			dest = append(dest, &sort)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		n.Visible = visible == 1
		list = append(list, n)
		byID[n.ID] = n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	roots := make([]*MenuNode, 0)
	for _, n := range list {
		if parent := byID[n.ParentID]; parent != nil {
			parent.Children = append(parent.Children, n)
		} else {
			roots = append(roots, n)
		}
	}
	return roots, nil
}

type Profile struct {
	ID              jsonx.ID  `json:"id"`
	Username        string    `json:"username"`
	Nickname        string    `json:"nickname"`
	Email           *string   `json:"email"`
	Phone           *string   `json:"phone"`
	Avatar          *string   `json:"avatar"`
	DeptID          *jsonx.ID `json:"deptId"`
	PasswordExpired bool      `json:"passwordExpired"`
}

func (s *Service) profile(ctx context.Context, userID int64) (*Profile, error) {
	var p Profile
	err := s.db.QueryRowContext(ctx, "SELECT id, username, nickname, email, phone, avatar, dept_id, password_expired"+
		" FROM sys_user WHERE id = ? AND deleted = 0", userID).
		Scan(&p.ID, &p.Username, &p.Nickname, &p.Email, &p.Phone, &p.Avatar, &p.DeptID, &p.PasswordExpired)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.Unauthorized("")
	}
	return &p, err
}

func (s *Service) changePassword(ctx context.Context, p *security.Principal, oldPwd, newPwd string) error {
	a, err := s.findAccount(ctx, s.db, "id", p.UserID)
	if err != nil {
		return err
	}
	if a == nil {
		return httpx.Unauthorized("")
	}
	if !security.CheckPassword(oldPwd, a.passwordHash) {
		return httpx.Biz("当前密码错误")
	}
	if security.CheckPassword(newPwd, a.passwordHash) {
		return httpx.Biz("新密码不能与当前密码相同")
	}
	hash, err := security.HashPassword(newPwd)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, "UPDATE sys_user SET password_hash = ?, password_expired = 0, updated_by = ?"+
		" WHERE id = ? AND deleted = 0", hash, p.UserID, p.UserID); err != nil {
		return err
	}
	return s.sessions.RevokeOthers(ctx, p.UserID, p.TokenHash)
}

func (s *Service) bindEmail(ctx context.Context, p *security.Principal, email, code string) error {
	if err := s.verifyEmailCode(ctx, security.KeyEmailCodeBind+email, code); err != nil {
		return err
	}
	var current sql.NullString
	err := s.db.QueryRowContext(ctx, "SELECT email FROM sys_user WHERE id = ? AND deleted = 0", p.UserID).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.Unauthorized("")
	}
	if err != nil {
		return err
	}
	if current.String == email {
		return nil
	}
	// 唯一索引不区分逻辑删除，查重要把已删除的也算上
	n, err := store.Count(ctx, s.db, "SELECT COUNT(*) FROM sys_user WHERE email = ? AND id <> ?", email, p.UserID)
	if err != nil {
		return err
	}
	if n > 0 {
		return httpx.Conflict("邮箱已被其他用户使用")
	}
	if _, err := s.db.ExecContext(ctx, "UPDATE sys_user SET email = ?, updated_by = ? WHERE id = ?",
		email, p.UserID, p.UserID); err != nil {
		if store.IsDuplicate(err) {
			return httpx.Conflict("邮箱已被其他用户使用")
		}
		return err
	}
	s.perms.Evict(ctx, p.UserID)
	return nil
}

func normalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func itoa(v int64) string { return strconv.FormatInt(v, 10) }