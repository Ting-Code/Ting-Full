# 企业后台：现状与后续计划

给接手的模型看。先读完「执行规则」再动手。

## 1. 执行规则

1. 只改代码目录：`common/` `gateway/` `system/` `web/` `deploy/` 和根 `pom.xml`。不改 `docs/`（本文件除外）、`README.md`、`AGENTS.md`、`.cursor/`。
2. 不建分支，不提交、不推送，除非用户明确要求。
3. 每个里程碑做完就停，汇报结果等用户确认，再做下一个。
4. 每个里程碑先按「验收」写测试或脚本，跑通才算完成。改完必须跑：`mvn test`、`web` 下 `pnpm typecheck && pnpm lint && pnpm test`。
5. 写法跟现有代码一致：中文注释只写代码表达不了的约束；不加解释「我改了什么」的注释。

## 2. 目标与边界

- 企业管理后台：统一登录、RBAC、数据权限、监控审计。国内常见技术栈，免费组件。
- 版本：JDK 21、Spring Boot 4.0.10、Spring Cloud 2025.1.5、Spring Cloud Alibaba 2025.1.0.0、Nacos 3.1.1、Sentinel 1.8.9、MyBatis-Plus 3.5.19；前端 React 19、antd 6、React Router 8、TanStack Query 5、Zustand、Vite 8、TypeScript 6、pnpm + Turborepo。
- 一个网关 + 一个业务服务（`system`）+ 一个 MySQL 库 `admin`，不分库分表。Token 自己实现，不用 Sa-Token / Keycloak 等。
- 验证码走邮件；开发环境不发邮件，验证码打在 `system` 日志里。

## 3. 已完成（M0～M4）

| 里程碑 | 内容 |
| --- | --- |
| M0 | 多模块骨架、统一返回 `R`、全局异常、链路号、Flyway、Nacos 注册 |
| M1 | 账号密码 + 图形验证码登录、登出、`/auth/me`、动态菜单、连续 5 次失败锁 15 分钟 |
| M2 | 用户 / 角色 / 菜单 / 部门增删改查，按钮权限前后端一致，内置 admin 角色只读 |
| M3 | 邮箱验证码登录、在线用户与强制下线、登录日志、网关 Sentinel 限流 |
| M4 | 数据范围生效、操作日志、日志定时清理、单元测试、docker compose、可信代理取真实 IP |
| M5 | 个人中心、自助改密、绑邮箱、强制改密、scoped 部门树 |
| M7 | 设备码登录、网页授权页、ting CLI |
| M8 | OAuth2/OIDC 授权码+PKCE、demo-app、发现文档 |
| M6 | CI、Dockerfile 镜像参数、Testcontainers IT（远程 compose 置后） |

初始账号 `admin / admin123`（超级管理员），本地库里它的邮箱已设为 `admin@example.com`。

## 4. 架构与请求链路

```
浏览器 ──/api──> (Vite 5173 或 Nginx) ──> gateway 8080 ──lb://system──> system 8081 ──> MySQL / Redis
                                              │                              │
                                           Nacos 8848（注册、配置、Sentinel 规则）
```

- 网关路由：`/api/system/**` → `lb://system`，`StripPrefix=2`（下游看到的是 `/users/...`）。
- 网关过滤器顺序：`ClientAddressFilter`（最高优先级，按 `TRUSTED_PROXY_HOPS` 从 X-Forwarded-For 取真实 IP 并改写对端地址）→ Sentinel（`spring.cloud.sentinel.scg.order=-2147483000`）→ `AuthGlobalFilter`（-100）。
- `AuthGlobalFilter`：生成链路号；删掉客户端伪造的内部头；白名单直接放行；否则从 Cookie `ACCESS_TOKEN` 或 `Authorization: Bearer` 取 Token，到 Redis 查会话（Lua 脚本：存在才顺延并写 lastAccessAt）；写入 `X-User-Id`、`X-Token-Hash`、`X-Gateway-Ts`、`X-Gateway-Sign`（HMAC-SHA256）、`X-Trace-Id`、`X-Client-Ip`。
- `system` 的 `GatewayAuthFilter`：验签（时钟偏差 5 分钟）→ 用 `LoginUserLoader`（即 `PermissionService`）按用户编号加载权限快照 → 放进 Spring Security 上下文。

## 5. 关键设计

### Token 与会话

- Token：32 字节随机数，Base64URL。Redis 只存 SHA-256：`auth:token:{hash}`（Hash：userId、username、client、ip、userAgent、loginAt、expireAt、lastAccessAt），空闲 2 小时过期、最长 7 天；`auth:user-tokens:{userId}` 记录用户全部会话。
- 网页端 Token 只放 HttpOnly Cookie（SameSite=Lax，HTTPS 时 Secure）；`client=CLI` 时在响应体返回，用 Bearer。
- CSRF：`CookieCsrfTokenRepository`，前端读 `XSRF-TOKEN` Cookie 放到 `X-XSRF-TOKEN` 头；登录后令牌会变，前端每次请求重新读。
- 改密、停用、删除用户 → 删该用户全部会话；踢人 → 删单个会话。

### 登录防护

- 图形验证码 `auth:captcha:{id}`，2 分钟，一次性。
- 失败计数 `auth:login-fail:{username}`，5 次锁 15 分钟。
- 邮箱验证码：`auth:email-code:{email}`（code、attempts）5 分钟；冷却 `auth:email-cooldown:{email}` 60 秒；错 5 次作废；校验用 Lua 原子执行。邮箱未绑定也返回成功（防枚举）。配了 `spring.mail.host` 用 SMTP 发，否则打日志。

### 权限

- 菜单三类：D 目录、M 页面、B 按钮；按钮只承载权限码（如 `system:user:create`）。
- 接口：`@PreAuthorize("@perm.has('system:user:create')")`；超级管理员权限码为 `*`。
- 权限快照 `auth:perms:{userId}`（30 分钟）：用户名、部门、角色、权限码、数据范围。角色 / 菜单 / 部门 / 用户变化时清除，且在事务提交后才清（`PermissionService.afterCommit`）。
- 前端：`/auth/me` 返回菜单树和权限码；页面按 `import.meta.glob('../pages/**/index.tsx')` 和菜单的 `component` 字段懒加载；按钮用 `usePermission()` / `<Auth>` 控制。

### 数据范围

- 角色 `data_scope`：1 全部、2 自定义部门（`sys_role_dept`）、3 本部门、4 本部门及下级、5 仅本人。
- `DataScopeResolver` 合并多个角色：任一为「全部」即全部；否则部门取并集（下级已展开成编号），有「仅本人」则加本人。无角色视为仅本人。超级管理员为全部。
- 结果 `DataScope(all, deptIds, self)` 存在权限快照里，`LoginUser.dataScope()` 取用。
- 查询时在 Service 里显式调用 `DataScopes.apply(wrapper, scope, userId, 部门列, 归属人列)`，不用 SQL 拦截器自动改写，看代码就知道哪条查询受约束。
- 按编号操作也要校验（`UserService.requireVisible`），越权返回 403 「没有该用户的数据权限」。
- 已生效：用户、部门树（范围外祖先保留但禁用）、部门增删改、角色列表/详情/改删（按创建人）、登录/操作日志、在线用户与踢人；角色自定义部门只能选范围内部门。
- 只有超级管理员能分配或收回内置 admin 角色。

### 日志与审计

- 登录日志 `sys_login_log`：每次尝试都记，异步写（`logExecutor` 线程池，有界队列，满了调用线程自己写）。
- 操作日志 `sys_oper_log`：Controller 方法上加 `@OperLog(module, action)`，切面在请求线程收集用户、IP、URI、参数、耗时、链路号，异步落库。参数里名字含 password / secret / token 或叫 captchaCode 的字段打码，超 2000 字符截断。权限校验和参数校验没过的请求不记。
- 两类日志只读，`LogRetentionJob` 每天 03:30 分批删除 180 天前的数据（`app.log.retention`）。

### 限流

- Sentinel 规则在 Nacos 分组 `SENTINEL_GROUP`：`gateway-api-groups.json`、`gateway-flow-rules.json`。Nacos 里没有时，网关启动用 `gateway/src/main/resources/sentinel/` 的默认值写入；之后以 Nacos 为准。
- 默认：登录每 IP 每分钟 20 次，发邮箱验证码 5 次，图形验证码 60 次；整个 system 路由 500 QPS。超限返回 JSON 429。

### MyBatis-Plus 注意

- `updateById` 跳过 null；可空字段要清空时用 `lambdaUpdate().set(...)`。
- 唯一性检查要包含已逻辑删除的行（mapper 里的 `count...IncludingDeleted`），否则插入时撞唯一索引。
- 分页上限 100；`BlockAttackInnerInterceptor` 禁止无条件更新 / 删除。
- 参数校验在 `@PreAuthorize` 之前执行：没权限但参数非法的请求先得到 400。

## 6. 目录速查

```
common/common-core      R、ErrorCode、BizException、AuthConstants、GatewaySigner、TokenHasher、DataScope
common/common-web       全局异常、TraceIdFilter、ClientIp
common/common-redis     RedisJson
common/common-mybatis   分页 Pages、审计字段、DataScopes
common/common-security  GatewayAuthFilter、LoginUser、PermissionChecker(@perm)、CSRF
gateway/                AuthGlobalFilter、ClientAddressFilter、Sentinel 配置与默认规则
system/                 auth（登录、Token、权限、邮件）、user、role、menu、dept、monitor（在线、登录日志、操作日志）
doc/                     文档工作台（归属校验、版本字段；Flyway 表 flyway_doc_history）
system/src/main/resources/db/migration   V1 表结构、V2 初始数据、V3 登录日志、V4 操作日志
web/packages/shared     http、类型、接口、权限码常量 PERMS
web/apps/admin          页面在 src/pages/{component}/index.tsx
deploy/                 docker-compose.yml、java.Dockerfile、web.Dockerfile、nginx.conf、.env.example
```

新增菜单页面的步骤：Flyway 新脚本插 `sys_menu`（页面 + 按钮权限码，并给 admin 角色 `sys_role_menu`）→ 后端接口加 `@PreAuthorize` 和必要的 `@OperLog` → `shared` 加接口和 `PERMS` → `src/pages/<component>/index.tsx`。

## 7. 本地运行与验证

- 依赖：本机 MySQL（root / 123456，库 `admin`）、Redis 6379、Nacos 单机（`D:\project\ting\nacos-local`，8848，控制台 8090）。
- 启动：`mvn -q package -DskipTests`；`java -jar system/target/system-0.1.0-SNAPSHOT.jar`；`java -jar gateway/target/gateway-0.1.0-SNAPSHOT.jar`；`web` 下 `pnpm dev`（5173，/api 代理到 8080）。
- Windows 上重启服务：要结束的是 `java.exe` 进程本身，只结束外层 PowerShell 不会释放 jar，重新打包会失败。
- 接口回归脚本（本机临时目录，不在仓库）：`%TEMP%\e2e_m2.py`、`e2e_m3.py`、`e2e_m4.py`、`e2e_proxy.py`。用 requests + redis 直接读验证码。注意 Sentinel 每 IP 每分钟 20 次登录，连续跑脚本之间等 60 秒。
- 单元测试：后端 41 个，前端 9 个。

## 8. 后续计划

当前顺序：后台里程碑已齐（M6 compose 置后）。**业务：** 文档工作台模块 `doc`（8083，`/api/doc/**`）已开干，先做 R4 只读+创建。

### M5 个人中心与账号安全（已完成）

1. 后端 `/auth/profile`：GET 本人资料；PUT 改显示名、手机号。只能改自己，不受数据范围影响。
2. `PUT /auth/password`：校验旧密码 → 新密码规则同 `UserPasswordRule` → 更新 → 删除本人其他会话，保留当前会话。
3. 绑定 / 更换邮箱：先向新邮箱发验证码（复用 `EmailCodeService`，用途区分 key 前缀如 `auth:email-code:bind:`），校验通过再写入；邮箱唯一。
4. 首次登录强制改密：`sys_user` 加 `password_expired TINYINT`（Flyway V5），管理员新建和重置密码时置 1；`/auth/me` 返回该标志，前端拦截所有页面跳到改密页，改完置 0。
5. 前端：右上角头像菜单加「个人中心」，页面含资料、改密、邮箱三块。
6. 用户表单的部门选择只显示数据范围内的部门（后端 `/depts/tree?scoped=true` 按 `DataScope.allowsDept` 过滤，保留祖先节点但禁用）。

验收：改密后其他会话 401、当前会话可用；旧密码错 400；新管理员登录后只能看到改密页；邮箱验证码错 5 次作废；`mvn test` 新增 Service 单测。

### M6 部署验证与 CI（部分完成：远程 compose 置后）

1. 远程机按 `deploy/docker-compose.yml` 头部注释跑通：Nacos 3 镜像必填环境变量、健康检查 `/nacos/v3/admin/core/state/readiness`、服务启动顺序。跑不通就修，不改业务代码。（**置后：用户提起再做**）
2. 国内网络：Dockerfile 支持 build-arg `MAVEN_MIRROR_URL` / `NPM_REGISTRY`；compose 与 `.env.example` 已接好。（**已完成**）
3. 集成测试：`AuthSessionIT`（Testcontainers MySQL+Redis）覆盖登录 → `/auth/me` → 踢人 → Redis 会话删除；`@Testcontainers(disabledWithoutDocker = true)`，本机无 Docker 自动跳过。（**已完成**）
4. CI：GitHub Actions `.github/workflows/ci.yml` — 后端 `mvn verify`，前端 `pnpm typecheck && lint && test && build`。（**已完成**）

验收：远程 `docker compose up -d --build` 能登录；限流与登录日志 IP 为真实客户端；CI 绿。

### M7 CLI 与设备码登录（已完成）

1. 设备码流程（参考 RFC 8628）：`POST /auth/device/code` 返回 device_code、user_code、验证地址、轮询间隔；用户在网页登录后输入 user_code 确认；CLI 轮询 `POST /auth/device/token`，确认后签发 `client=CLI` 的 Token。Redis 存状态，10 分钟过期，轮询过快返回 slow_down。
2. 网页加「设备授权」确认页；在线用户页能看到 CLI 会话并可踢下线（已支持 client 字段）。
3. 最小 CLI（Node 或 Java 均可，放 `cli/`）：`login`、`whoami`、`logout`，Token 存用户目录并限制文件权限。

验收：CLI 登录后调用接口成功；网页踢掉 CLI 会话后 CLI 收到 401；user_code 输错 5 次作废。

### M8 单点登录（已完成：授权码 + PKCE）

本系统作为 OAuth2 / OIDC 授权服务器（Spring Authorization Server），用户/角色表不变；后台仍用 Redis Cookie 会话。

1. Issuer：`http://127.0.0.1:8080/api/system`（经网关）。发现文档：`{issuer}/.well-known/openid-configuration`。
2. 演示客户端：`demo-app`（公钥客户端，强制 PKCE，回调默认 `http://127.0.0.1:5174/callback`）。
3. 未登录访问 `/oauth2/authorize` → 跳转前端登录，登录后整页回跳授权地址。
4. 验收脚本：`node cli/oauth-pkce-demo.mjs`。
5. RSA JWK 存 oauth_jwk，客户端 / 授权记录用 JDBC（oauth2_registered_*）；首次启动自动写入 demo-app，重启后 JWT 仍可验签。


## 9. 已知限制

- docker compose 尚未在远程实跑；本机不装 Docker。CI / 镜像参数 / Testcontainers IT 已就绪。
- 在线用户：`auth:online` ZSET 索引 + `/online/page` 分页；按用户名时走用户 token 集合。进程升级后旧会话需重新登录才会进索引。
- 未接 Sentinel 控制台，规则在 Nacos 控制台改。
- 前端主包超过 500 KB（antd），可按需拆包。
- `mvn test` 会打印一行 JVM 类共享警告，无害；加 `-Xshare:off` 能去掉但测试明显变慢。
