# ting CLI

给人和 Agent 用的同一套命令：登录一次，Token 落本机；`publish` / `docs` / `agent` 都走网关身份，命令里不要传 `userId`。

## 安装

```bash
cd cli && npm link
# 需要 Node >= 20
ting --help
```

前提：本机已起 **gateway(8080) + system(8081) + doc(8083)**；首次登录还要能打开管理端登录页（默认 `http://127.0.0.1:5173`）。

## 登录（飞书式）

```bash
ting login
# 打开浏览器 → 账号登录（已登录会自动跳回）→ CLI 拿 Token
# 备用（抄设备码）：ting login --device

ting whoami
ting logout
```

- Token 文件：`~/.ting/credentials`（JSON：`token` + `apiBase`）
- 未登录或 401：`publish` / `docs` / `agent` 会**自动**走一遍浏览器登录
- **无头/纯自动化环境**：浏览器回跳需要本机 GUI；请先人工 `ting login`，再让 Agent 复用已有 Token

## 环境变量

| 变量 | 默认 | 含义 |
|------|------|------|
| `TING_API_BASE` | `http://127.0.0.1:8080/api/system` | 鉴权 / whoami |
| `TING_DOC_API_BASE` | 把上面的 `/api/system` 换成 `/api/doc` | 文档与 publish |
| `TING_PUBLIC_ORIGIN` | `http://127.0.0.1:8080` | 拼公开页完整 URL |

也可用每条命令的 `--api <systemBase>`。

## 给 Agent：发布 HTML（主路径）

1. 写好本地 `.html`（可参考 `cli/examples/hello.html`）
2. 执行：

```bash
ting publish ./page.html
ting publish ./cli/examples/hello.html --title "演示页" --slug demo
```

3. 标准输出两段：先一段 JSON（含 `id` / `slug` / `publicPath` / `url` 等），**最后一行**是可打开的完整 URL，例如：

```text
http://127.0.0.1:8080/p/demo
```

公开页：`{TING_PUBLIC_ORIGIN}/p/{slug}`（网关白名单，无需登录即可 GET）。

### Agent 推荐流程

```text
1. 确保已登录（ting whoami 成功；失败则 ting login）
2. 生成完整 HTML 文件到工作区
3. ting publish <file> [--title] [--slug]
4. 取 stdout 最后一行 URL，交给人或浏览器打开
```

不要在命令参数里塞 `userId`；不要用 agent 工具直接改库（写操作用 `docs propose` → 人 `accept`）。

## 文档命令

```bash
ting docs create --title "草稿"
ting docs list [--page 1] [--size 20]
ting docs get <id>
ting docs save <id> --title "标题" --body "正文" --version <n>
ting docs propose <id> --body "建议正文" --version <n>
ting docs accept <proposalId>
ting docs delete <id>
```

- `save` / `propose` 必须带当前 `version`（乐观锁；冲突请先 `get` 再重试）
- **改内容不要直接让模型落库**：先 `propose`，人再 `accept`

## Agent 只读工具

```bash
ting agent "我那篇文档写了什么"
ting agent --plan "{\"tool\":\"docs.get\",\"args\":{\"id\":\"1\"}}"
```

- 只允许工具：`docs.list`、`docs.get`
- 最多 2 步；要改文档用 `docs propose`，不要发明写工具

## 失败时怎么处理

| 现象 | 处理 |
|------|------|
| 连不上 / 超时 | 检查 gateway 是否在 8080；不要编造内容 |
| 401 / 登录失效 | 再跑 `ting login`（或等命令自动弹浏览器） |
| 403 | 当前账号无权限或越权读别人的文档 |
| version 冲突 | `docs get` 取新 version 后再 save/propose |
| slug 冲突 | 换 `--slug` 或不传（服务端生成） |

## 闭环验收（本机）

服务起来后，按序应全部成功：

```bash
ting login          # 或已有 ~/.ting/credentials
ting whoami         # 能看到当前用户
ting publish ./cli/examples/hello.html --title "CLI Loop" --slug cli-loop-demo
# 浏览器打开打印出的 /p/cli-loop-demo ，正文含页面内容
ting docs list      # 列表里能看到刚发布的标题
ting agent --plan "{\"tool\":\"docs.list\",\"args\":{}}"
```

已验收过的链路：`/auth/cli/authorize` → `/auth/cli/token` → `whoami` → `publish` → `GET /p/{slug}` → `docs list` → `agent --plan`。

## 命令一览

```text
ting login [--api <baseUrl>] [--device]
ting whoami | logout
ting publish <file.html> [--title] [--slug]
ting docs list|get|create|save|propose|accept ...
ting agent "<问题>" | --plan '<json>'
```
