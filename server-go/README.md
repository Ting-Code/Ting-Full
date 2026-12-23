# Ting Server (Go)

用**一个** Go 进程替换 Java 版的 Gateway + system + doc + Nginx，对接同一套 MySQL / Redis 与管理端前端，面向云上小规格机器：内存占用低、启动快、无 Nacos。

## 与 Java 版的关系

| | Java（学习） | Go（部署） |
|---|---|---|
| 目录 | 仓库根下 `gateway/` `system/` `doc/` … | 仅本目录 `server-go/` |
| 库表 | Flyway | 内嵌同一批 SQL，写同一张历史表，校验和算法一致 |
| Redis 会话 | `auth:token:*` 等 | 键与字段相同，可热切换 |
| 权限快照 | `auth:perms:{uid}` | `auth:perms:go:{uid}`（格式不同，互不覆盖） |
| 前端 | `web/apps/admin` | 原样；生产由本进程托管 `dist` |
| CLI | `cli/` | 把 `TING_API_BASE` 指到本服务即可 |

**不搬迁：** OAuth2 授权服务器（`/oauth2/*`）、Nacos、Sentinel。登录鉴权、RBAC、文档发布预览、CLI 飞书式登录均已覆盖。

## 本地跑

前置：Go 1.24+、本机 MySQL / Redis（可与 Java 版共用 `admin` 库）。

```bash
cd server-go
go mod tidy
# 可选：托管已构建的前端
# pnpm --filter @app/admin build
# set STATIC_DIR=..\web\apps\admin\dist

set HTTP_ADDR=:8090
set PUBLIC_BASE_URL=http://127.0.0.1:8090
set COOKIE_SECURE=false
go run ./cmd/server
```

健康检查：`GET /healthz`、`GET /readyz`。

API 前缀与 Java 经网关后一致：

- 系统：`/api/system/...`
- 文档：`/api/doc/...`
- 公开页：`GET /p/{slug}`

CLI：

```bash
ting login --api http://127.0.0.1:8090/api/system
ting publish ./page.html --api http://127.0.0.1:8090/api/system --doc-api http://127.0.0.1:8090/api/doc
```

## Docker

在仓库根目录（构建上下文要能读到 `web/` 与 `server-go/`）：

```bash
cd server-go
docker compose up -d --build
```

默认映射 `8080`。环境变量见 `.env.example`。镜像为 distroless 静态二进制，`GOMEMLIMIT` 默认 128MiB。

## 配置要点

- `PUBLIC_BASE_URL` / `LOGIN_URL`：CLI 浏览器登录回跳与登录页地址
- `COOKIE_SECURE`：HTTPS 生产设 `true`；本地 http 设 `false`
- `TRUSTED_PROXY_HOPS`：前面几层可信反向代理；大于 0 时端口勿直接暴露公网
- `NODE_ID`：0–1023，多实例雪花编号用
- `DB_AUTO_MIGRATE`：默认 true；已有 Java Flyway 历史会跳过已执行脚本

## claw

`cmd/claw` 是另一个二进制，个人云助理（当前以飞书为渠道之一：长连接收消息、受控 lark-cli、外部模型）。说明见 [`cmd/claw/README.md`](cmd/claw/README.md)。

网站进程不会启动它，也不读取它的飞书或模型环境变量。不要把它和本服务的 `.env` 混在一起。

边学边优化：见 [cmd/claw/README.md](cmd/claw/README.md)「学习与演进」；主笔记 [docs/notes/大模型应用.md](../docs/notes/大模型应用.md)（G3 Agentic）。

## 目录

```
cmd/server          网站入口
cmd/claw            个人云助理（独立进程；飞书为当前渠道之一）
internal/
  app               路由装配
  auth              登录 / CLI / 设备码 / 个人资料
  system            用户角色菜单部门与监控
  doc               文档与公开页
  security          会话、权限、CSRF、限流
  audit             异步审计日志
  store             MySQL / Redis / 雪花 / 迁移
  claw              个人云助理核心（模型/记忆/工具；渠道适配目前含飞书）
  httpx / jsonx / config / web
migrations/         与 Java Flyway 逐字节一致的 SQL
```