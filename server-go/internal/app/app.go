// Package app 装配依赖并挂路由：一个进程顶替网关 + system + doc + 静态站。
package app

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"

	"ting/server/internal/agent"
	"ting/server/internal/audit"
	"ting/server/internal/auth"
	"ting/server/internal/config"
	"ting/server/internal/doc"
	"ting/server/internal/httpx"
	"ting/server/internal/security"
	"ting/server/internal/store"
	"ting/server/internal/system"
	"ting/server/internal/web"
	"ting/server/migrations"
)

type App struct {
	Cfg     *config.Config
	DB      *sql.DB
	RDB     *redis.Client
	Audit   *audit.Writer
	Handler http.Handler
	cancel  context.CancelFunc
}

func New(ctx context.Context, cfg *config.Config) (*App, error) {
	if cfg.DB.AutoMigrate {
		if err := store.Migrate(ctx, cfg.DB, migrations.FS); err != nil {
			return nil, err
		}
	}
	db, err := store.OpenMySQL(ctx, cfg.DB, cfg.Location)
	if err != nil {
		return nil, err
	}
	rdb, err := store.OpenRedis(ctx, cfg.Redis)
	if err != nil {
		_ = db.Close()
		return nil, err
	}

	ids := store.NewSnowflake(cfg.NodeID)
	sessions := security.NewSessions(rdb, cfg.Auth.IdleTimeout, cfg.Auth.MaxLifetime)
	perms := security.NewPerms(db, rdb, cfg.Auth.PermCacheTTL)
	guard := security.NewGuard(sessions, perms, cfg.Auth.CookieSecure)
	aw := audit.NewWriter(db, ids)
	mailer := auth.NewMailer(cfg.Mail)
	authSvc := auth.NewService(db, rdb, cfg, sessions, perms, guard, aw, mailer)
	sysSvc := system.New(db, rdb, ids, sessions, perms, aw)
	docSvc := doc.New(db, ids)
	agentSvc := agent.New(cfg.ClawURL, cfg.ClawToken)

	jobCtx, cancel := context.WithCancel(context.Background())
	go audit.RunRetention(jobCtx, db, cfg.LogRetention, cfg.Location)

	mux := http.NewServeMux()
	a := &App{Cfg: cfg, DB: db, RDB: rdb, Audit: aw, cancel: cancel}
	a.routes(mux, guard, authSvc, sysSvc, docSvc, agentSvc)

	h := httpx.Chain(mux,
		httpx.Recover,
		httpx.Trace,
		httpx.RealIP(cfg.TrustedProxyHops),
		httpx.LimitBody(1<<20, "/api/doc/", 10<<20),
		// 文档接口允许最大约 10MB 的请求体，慢网络下 30 秒读不完，单独放宽到 3 分钟。
		httpx.ExtendBodyDeadline("/api/doc/", 3*time.Minute),
		httpx.AccessLog(2*time.Second),
		guard.CSRF,
	)
	a.Handler = h
	return a, nil
}

func (a *App) Close() {
	a.cancel()
	a.Audit.Close()
	_ = a.RDB.Close()
	_ = a.DB.Close()
}

func (a *App) routes(mux *http.ServeMux, g *security.Guard, authSvc *auth.Service, sys *system.Service, docs *doc.Service, agents *agent.Service) {
	loginLimit := security.NewRateLimit(20, time.Minute)
	emailLimit := security.NewRateLimit(5, time.Minute)
	captchaLimit := security.NewRateLimit(60, time.Minute)

	public := func(pattern string, fn httpx.HandlerFunc, extra ...httpx.Middleware) {
		h := httpx.Handle(fn)
		h = httpx.Chain(h, extra...)
		mux.Handle(pattern, h)
	}
	optional := func(pattern string, h http.Handler) {
		mux.Handle(pattern, httpx.Chain(h, g.Authenticate(true)))
	}
	authed := func(pattern string, fn httpx.HandlerFunc, extra ...httpx.Middleware) {
		h := httpx.Handle(fn)
		mws := append([]httpx.Middleware{g.Authenticate(false)}, extra...)
		mux.Handle(pattern, httpx.Chain(h, mws...))
	}
	perm := func(pattern string, codes []string, fn httpx.HandlerFunc, extra ...httpx.Middleware) {
		mws := append([]httpx.Middleware{security.Need(codes...)}, extra...)
		authed(pattern, fn, mws...)
	}

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := a.DB.PingContext(ctx); err != nil {
			http.Error(w, "db", http.StatusServiceUnavailable)
			return
		}
		if err := a.RDB.Ping(ctx).Err(); err != nil {
			http.Error(w, "redis", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// —— auth ——
	public("GET /api/system/auth/captcha", authSvc.Captcha, captchaLimit.Middleware)
	public("POST /api/system/auth/login", authSvc.Login, loginLimit.Middleware)
	public("POST /api/system/auth/login/email", authSvc.LoginByEmail, loginLimit.Middleware)
	public("POST /api/system/auth/email-code", authSvc.SendEmailCode, emailLimit.Middleware)
	public("POST /api/system/auth/device/code", authSvc.DeviceCode)
	public("POST /api/system/auth/device/token", authSvc.DeviceToken)
	public("POST /api/system/auth/cli/token", authSvc.CLIToken)
	optional("GET /api/system/auth/cli/authorize", http.HandlerFunc(authSvc.CLIAuthorize))

	authed("POST /api/system/auth/logout", authSvc.Logout)
	authed("GET /api/system/auth/me", authSvc.Me)
	authed("GET /api/system/auth/profile", authSvc.Profile)
	authed("PUT /api/system/auth/profile", authSvc.UpdateProfile)
	authed("PUT /api/system/auth/password", authSvc.ChangePassword)
	authed("POST /api/system/auth/email-code/bind", authSvc.SendBindEmailCode)
	authed("PUT /api/system/auth/email", authSvc.BindEmail)
	authed("POST /api/system/auth/device/authorize", authSvc.DeviceAuthorize)

	// —— users ——
	perm("GET /api/system/users/page", []string{"system:user:list"}, sys.UsersPage)
	perm("GET /api/system/users/{id}", []string{"system:user:query"}, sys.UserDetail)
	perm("POST /api/system/users", []string{"system:user:create"},
		sys.Oper("用户管理", "新增用户", "UserController#create", sys.CreateUser))
	perm("PUT /api/system/users/{id}", []string{"system:user:update"},
		sys.Oper("用户管理", "修改用户", "UserController#update", sys.UpdateUser))
	perm("PUT /api/system/users/{id}/password", []string{"system:user:reset-password"},
		sys.Oper("用户管理", "重置密码", "UserController#resetPassword", sys.ResetPassword))
	perm("DELETE /api/system/users/{id}", []string{"system:user:delete"},
		sys.Oper("用户管理", "删除用户", "UserController#delete", sys.DeleteUser))

	// —— roles ——
	perm("GET /api/system/roles/page", []string{"system:role:list"}, sys.RolesPage)
	perm("GET /api/system/roles/options", []string{"system:user:create", "system:user:update", "system:role:list"}, sys.RoleOptions)
	perm("GET /api/system/roles/{id}", []string{"system:role:query"}, sys.RoleDetail)
	perm("POST /api/system/roles", []string{"system:role:create"},
		sys.Oper("角色管理", "新增角色", "RoleController#create", sys.CreateRole))
	perm("PUT /api/system/roles/{id}", []string{"system:role:update"},
		sys.Oper("角色管理", "修改角色", "RoleController#update", sys.UpdateRole))
	perm("DELETE /api/system/roles/{id}", []string{"system:role:delete"},
		sys.Oper("角色管理", "删除角色", "RoleController#delete", sys.DeleteRole))

	// —— menus ——
	perm("GET /api/system/menus/tree", []string{"system:menu:list", "system:role:query"}, sys.MenuTree)
	perm("POST /api/system/menus", []string{"system:menu:create"},
		sys.Oper("菜单管理", "新增菜单", "MenuController#create", sys.CreateMenu))
	perm("PUT /api/system/menus/{id}", []string{"system:menu:update"},
		sys.Oper("菜单管理", "修改菜单", "MenuController#update", sys.UpdateMenu))
	perm("DELETE /api/system/menus/{id}", []string{"system:menu:delete"},
		sys.Oper("菜单管理", "删除菜单", "MenuController#delete", sys.DeleteMenu))

	// —— depts ——
	perm("GET /api/system/depts/tree", []string{"system:dept:list", "system:user:list", "system:role:query"}, sys.DeptTree)
	perm("POST /api/system/depts", []string{"system:dept:create"},
		sys.Oper("部门管理", "新增部门", "DeptController#create", sys.CreateDept))
	perm("PUT /api/system/depts/{id}", []string{"system:dept:update"},
		sys.Oper("部门管理", "修改部门", "DeptController#update", sys.UpdateDept))
	perm("DELETE /api/system/depts/{id}", []string{"system:dept:delete"},
		sys.Oper("部门管理", "删除部门", "DeptController#delete", sys.DeleteDept))

	// —— monitor ——
	perm("GET /api/system/online/page", []string{"monitor:online:list"}, sys.OnlinePage)
	perm("DELETE /api/system/online/{id}", []string{"monitor:online:kick"},
		sys.Oper("在线用户", "强制下线", "OnlineController#kick", sys.KickOnline))
	perm("GET /api/system/login-logs/page", []string{"monitor:login-log:list"}, sys.LoginLogsPage)
	perm("GET /api/system/oper-logs/page", []string{"monitor:oper-log:list"}, sys.OperLogsPage)
	perm("GET /api/system/oper-logs/{id}", []string{"monitor:oper-log:list"}, sys.OperLogDetail)

	// —— docs ——
	perm("POST /api/doc/docs", []string{"doc:doc:create"}, docs.Create)
	perm("POST /api/doc/docs/publish", []string{"doc:doc:create"}, docs.Publish)
	perm("GET /api/doc/docs", []string{"doc:doc:list"}, docs.Page)
	perm("GET /api/doc/docs/{id}", []string{"doc:doc:list"}, docs.Detail)
	perm("PUT /api/doc/docs/{id}", []string{"doc:doc:update"}, docs.Update)
	perm("DELETE /api/doc/docs/{id}", []string{"doc:doc:delete"}, docs.Delete)
	authed("POST /api/doc/docs/{docId}/proposals", docs.Propose)
	authed("GET /api/doc/docs/{docId}/proposals", docs.ListProposals)
	authed("POST /api/doc/proposals/{id}/accept", docs.AcceptProposal)

	mux.Handle("GET /p/{slug}", http.HandlerFunc(docs.Public))

	// —— agent（转发到独立 claw 进程）——
	perm("POST /api/agent/chat", []string{"agent:chat:use"}, agents.Chat)
	// 流式对话：SSE 响应，不包 JSON。
	mux.Handle("POST /api/agent/chat/stream", httpx.Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := agents.ChatStream(w, r); err != nil {
			httpx.Fail(w, r, err)
		}
	}), g.Authenticate(false), security.Need("agent:chat:use")))
	perm("GET /api/agent/chat", []string{"agent:chat:use"}, agents.History)
	perm("GET /api/agent/schedules", []string{"agent:chat:use"}, agents.Schedules)
	perm("GET /api/agent/skills", []string{"agent:chat:use"}, agents.Skills)

	// 交回文件的下载：流式响应，不包 JSON。
	mux.Handle("GET /api/agent/chat/files/{id}", httpx.Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := agents.DownloadFile(w, r); err != nil {
			httpx.Fail(w, r, err)
		}
	}), g.Authenticate(false), security.Need("agent:chat:use")))

	if spa := web.NewSPA(a.Cfg.StaticDir); spa != nil && web.Exists(a.Cfg.StaticDir) {
		slog.Info("托管前端静态资源", "dir", a.Cfg.StaticDir)
		mux.Handle("/", spa.Handler())
	} else {
		mux.Handle("/", httpx.NotFoundJSON())
	}
}
