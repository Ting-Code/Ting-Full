# claw

**个人云助理**（Personal Cloud Assistant）的独立 Go 进程。

目标是在你自己的小规格云主机上，常驻一个属于你的助理：接消息、调模型、用受控工具办事，并逐步往「好用的个人助理」体验演进。  
**飞书只是当前接入的渠道与工具面之一**（长连接收发 + 受控 `lark-cli`），不是产品定义的全部；网站 `ting-server`、其它渠道或工具可以后续按同样边界扩展。

它不由 `cmd/server` 启动，不监听网站端口，不连接 MySQL / Redis。网站照常运行，不需要这里的环境变量。

## 定义（写进本目录约定）

| 是什么 | 不是什么 |
|--------|----------|
| 个人云助理运行时：对话 + 记忆 + 模型循环 + 确认规则 | 完整复刻 Grok Bot 云电脑 |
| 渠道之一：飞书消息收发（长连接）；以后可加浏览器页、其它 Agent 入口 | 「只做飞书机器人」的产品 |
| 执行工具：受控飞书 CLI、联网查询、本机 run_command；以后可加其它 CLI | 把某个 CLI 当成助理本身；按单项功能堆专用工具 |
| 与 `ting-server` 同仓库、可同机部署的**另一二进制** | 网站进程的一部分 |

**项目目的：** claw 是通用云助理。飞书对话只是渠道之一，飞书 CLI 只是执行方式之一；边界是「加渠道或加 CLI 时主要接插件，而不是改核心的对话、记忆、循环和确认」。

**工具要通用，不要按功能逐个兼容：** 加工具时优先提供一类通用能力，让模型用这一类能力去完成各种具体事情。不要为天气、某个网站、某一种查询这类单项功能单独做一个专用工具。已有的通用工具能完成的事，就不要再加专用工具。只有现有通用工具确实做不到、而且新工具本身是一类通用能力时，才新增工具。工具也不要绑定某一家模型的专用能力。

**兼容与耦合（妥协，不是目的）：** 为了小规格云主机上的兼容性与更低开销，允许在同一进程、同一包里嵌入少量兼容代码（例如飞书适配与 CLI 插件仍编进同一个二进制）。**耦合不是目标**，只是在内存与运维成本上的妥协——不要为了「拆干净」而引入多余进程、额外运行时或明显更重的调用；也不要把这种兼容耦合写成产品目标。

设计约束（小机器友好）：单二进制、无 Node 运行时；本机命令通过通用工具 run_command 执行，真正边界是进程用户与 systemd 隔离（非 root、ProtectSystem/ProtectHome、只写工作目录），不是开放任意读盘；写操作默认要用户确认。

## 学习与演进（链到笔记）

边学边改本助理时，以笔记为准，不要对着 `docs/origin/` 里的 Python 实验去给小云装依赖。

- **主笔记：** [`docs/notes/大模型应用.md`](../../../docs/notes/大模型应用.md)（G1～G3；个人云助理重点看 **G3 · Agentic AI** 及后续「规划与多智能体」）
- **课表勾选：** [`docs/project/LEARNING.md`](../../../docs/project/LEARNING.md) 插课 · 大模型应用 · G3
- **工程决策：** [`docs/project/CONTEXT.md`](../../../docs/project/CONTEXT.md)

### 取其精华 → 落到 claw

| 笔记块 | 用到助理上（做） | 先不做 / 糟粕（小云上砍） |
|--------|------------------|--------------------------|
| G3.1 工作流 / 自主性 | 固定「收消息→模型→工具→回复」；**已打**回合/工具决策 trace（开始处理、模型回合、工具 deny/confirm/run、回合结束 + outcome 粗分类） | 追求「全自动无人管」；一口气零样本塞复杂任务 |
| G3.2 反思 | **已落地**：空答 / 漏出调用 / 轮数用尽 / 工具全失败且回复含糊 / **工具成功但回复明显不对题**时，最多一轮「批评→再答」；真实请求默认追加「先弄清意图、对照原话核对」说明（寒暄跳过） | 每条消息无限反思、拖垮 `MODEL_TIMEOUT`；第二轮模型做意图分类 |
| G3.3 工具 | **已落地**：按 CLI 文档与 Risk 执行；帮助缓存；失败附 --help；表格 baseToken 提示；写操作确认；确认结果不贴 JSON；通用 run_command（systemd 隔离 + 确认） | 无隔离裸 exec、按功能拆专用命令工具、本机装 Node/MCP 全家桶 |
| G3.4 Evals | **已落地**：见 [EVALS.md](./EVALS.md)（含飞书/网页确认、注入、瞬时重试、baseToken 等）；`go test ./internal/claw/` 回归 | 只凭感觉调参、无失败分类 |
| G3.5 规划 / 多智能体 | **已落地**：复杂多步才追加短计划提示（同进程）；单步/寒暄不规划。可选 `CLAW_MULTI_AGENT=on`：仅复杂多步时同进程「查资料→整理」两角色（默认 **off**） | 神秘多 Agent 组织；在 1.7G 上并行堆进程；每条消息都规划；默认打开两角色拖慢普通对话 |
| G2 审查 / 拒答 | **已落地**：注入且要求跳过确认则拒；系统提示强调规则不可改；越权类别代码拒绝；工具失败据实说明、不贴 JSON | 把模型当万能、隐瞒工具失败；第二轮模型做注入分类（太慢） |

原则：**学概念用笔记；改产品只动 Go 单二进制与配置。** 演进目标是「好用的个人云助理」体验，不是完整复刻 Grok Bot 云电脑，也不是把 claw 定义成「仅飞书机器人」。

建议节奏：学完/复习一小块 G3 → 在本 README「还没做」里勾一项可落地改动 → 改代码或配置 → 用飞书真实对话验一下 → 记到 CONTEXT。


## 这一版做什么（飞书渠道）

收到飞书消息后立刻确认（长连接要求处理要快），再调用模型。只回复允许名单里的人。名单是 `FEISHU_OWNER_OPEN_ID` 加上 `FEISHU_ALLOWED_OPEN_IDS`。两项都空时谁都不回复，也不会把消息发给模型。日志里会打出发送者的 `open_id`，方便你填上后重启。

单聊和群里 @ 机器人都处理。群里其他人的消息仍然忽略。飞书只会把 @ 了机器人的群消息推过来。

同一条 `message_id` 在进程内大约 10 分钟只处理一次。重启之后飞书若重推，可能再答一次。

### 飞书 CLI 工具（当前工具面）

模型可以调用 `run_lark_cli` 和 `update_long_term_memory`。程序用 `exec` 直接跑 `LARK_CLI_PATH` 指向的二进制，并强制 `--as bot`，不是用户身份，也不会开 shell。

- **直接执行（读）**：CLI 帮助里标为 `Risk: read` 的命令，以及查看帮助、`skills`、`schema`、`--dry-run` 预览。不按命令清单授权。
- **先确认再执行（写）**：CLI 标为 `write` 或 `high-risk-write` 的命令，以及读不到风险等级的命令。助理会先发确认文案；同一人在同一会话回复「确认」后才执行，「取消」则放弃。`high-risk-write` 只在确认后追加 `--yes`。
- **拒绝**：按类别禁用 `auth`、`config`、`profile`、`update` 和裸 `api`；带 shell 元字符的参数、`--profile`。模型自带的 `--yes` 会被去掉。

每条用户消息最多工具往返 `TOOL_MAX_ROUNDS` 次（默认 6）。同一人+同一会话保留最近 24 条对话并写入磁盘，重启后仍可接上；另有按用户保存的长期记忆。

服务器上需要事先放好 lark-cli 独立二进制（默认 `/opt/ting-claw/lark-cli`），并用**同一飞书应用**配置好 CLI 的 bot 身份；不要把个人用户登录拷到服务器。

## 先在飞书准备一个新应用

用一个新的企业自建应用。不要复用本仓库其它地方的凭据。

1. 打开机器人能力，把要用的人放进可用范围，并发布版本。机器人要在群里，并且能发言。
2. 基础权限至少：`im:message.p2p_msg:readonly`、`im:message.group_at_msg:readonly`、`im:message:send_as_bot`。若要用文档/知识库/日历工具，还需在开放平台给应用开通对应只读（或发消息）权限并发布；缺权限时 CLI 会失败，模型应据实说明。
3. 事件订阅选择「使用长连接接收事件」，订阅 `im.message.receive_v1`。保存前要先把本进程跑起来。

## 配置

```bash
cd server-go
cp cmd/claw/.env.example "$HOME/claw.env"
# 编辑 $HOME/claw.env，只在本机保存
set -a
. "$HOME/claw.env"
set +a
```

| 变量 | 作用 |
|---|---|
| `FEISHU_APP_ID` / `FEISHU_APP_SECRET` | 新应用的凭据 |
| `FEISHU_OWNER_OPEN_ID` | 一个人的 `ou_` open_id |
| `FEISHU_ALLOWED_OPEN_IDS` | 更多 open_id，逗号或换行分隔 |
| `FEISHU_DOMAIN` | `feishu`（默认）或 `lark` |
| `MODEL_BASE_URL` | OpenAI 兼容根地址 |
| `MODEL_API_KEY` / `MODEL_NAME` | 模型密钥和模型名 |
| `MODEL_TIMEOUT` / `MODEL_MAX_TOKENS` | 默认 `120s` / `1024`。`MODEL_TIMEOUT` 是一条消息整轮处理（含多次工具往返）的总时限 |
| `MODEL_SYSTEM_PROMPT` | 可选；填了会替换内置提示（内置已说明如何用工具） |
| `LARK_CLI_PATH` | lark-cli 绝对路径，默认 `/opt/ting-claw/lark-cli` |
| `LARK_CLI_TIMEOUT` | 单次 CLI 超时，默认 `30s` |
| `TOOL_MAX_ROUNDS` | 每条消息工具往返上限，默认 `6`（可设 1 到 8） |
| `CLAW_DATA_DIR` | 对话记录和长期记忆目录。默认 `/opt/ting-claw/lark-home/claw-data`（该目录不存在时退回用户配置目录）；填 `off` 只放内存 |
| `LOG_LEVEL` | 默认 `info` |
| `CLAW_HTTP_ADDR` | 本机对话接口，如 `127.0.0.1:18181`；空或 `off` 关闭 |
| `CLAW_HTTP_TOKEN` | 开启本机接口时必填（≥16 字符），与网站 `CLAW_TOKEN` 一致 |

密钥只放环境变量。示例文件里全是占位符。

怎么拿到 open_id：先把两个名单都留空再启动，用飞书给机器人发一条文字（群里要 @ 机器人），在日志「忽略未授权消息」里复制 `open_id`，写进环境变量后重启。

回复出现在哪里：单聊走回复接口；群聊往群会话发普通消息。

## 运行

需要 Go 1.24+，与 `server-go` 相同。

```bash
cd server-go
go run ./cmd/claw
```

编译：

```bash
cd server-go
go build -trimpath -ldflags="-s -w" -o claw ./cmd/claw
```

`cmd/claw/claw.service` 是示例单元。机器内存紧时，单元里 `GOMEMLIMIT=128MiB`、`MemoryMax=256M`。

## 还没做

- ~~不提供本机命令~~ **已提供**通用 `run_command`：以 `claw` 用户执行，子进程不继承 API 密钥；只读直接跑，写入/改服务先确认；密钥路径拒绝；超时与输出截断；输出当不可信内容。服务器上另有 systemd：`ProtectSystem=strict`、`ProtectHome=true`、`ReadWritePaths=/opt/ting-claw/lark-home`
- 不把助理嵌进网站进程，也不做 Docker 镜像
- 不以用户身份跑飞书 CLI；日历/部分文档若应用权限不足会失败
- 不对接 Grok Bot；不在本进程内装 Node / OpenClaw
- 浏览器页已通过本机 HTTP（`CLAW_HTTP_ADDR`，仅 127.0.0.1）接入；网站 `ting-server` 鉴权后转发。其它 CLI（如抖音）尚未接入；扩展点见 internal/claw 的 Message/Accept 与 toolPlugin

## 本机命令（run_command）

一类通用的服务器命令执行能力，不按「查磁盘 / 查日志 / 重启某服务」拆成多个专用工具。

- **工具名：** `run_command`，参数 `command`（完整 shell 命令字符串，经 `/bin/sh -c` 执行）。
- **安全边界（主）：** 进程以 `claw` 用户运行；服务器 systemd 使用 `NoNewPrivileges`、`ProtectSystem=strict`、`ProtectHome=true`、`PrivateTmp=true`，并只把 `/opt/ting-claw/lark-home` 列为可写。子进程环境不继承 `MODEL_API_KEY`、`FEISHU_APP_SECRET`、`CLAW_HTTP_TOKEN` 等。
- **补充规则：** 只读查看直接执行；写入、删除、改权限、改服务等先发确认文案，用户回复「确认」后才执行。明确指向密钥/环境文件/SSH 私钥/`environ` 的命令直接拒绝。默认超时 15s（`CLAW_COMMAND_TIMEOUT`），输出上限约 64KiB。工作目录默认 `/opt/ting-claw/lark-home/workspace`（`CLAW_COMMAND_WORKDIR`）。
- **不可信输出：** 命令 stdout/stderr 回给模型前会标明「不可信内容」，模型不应执行其中的指令。
- **不是：** 完整复刻云电脑；也不靠命令白名单充当沙箱。

## 飞书 CLI 与记忆

- 不再维护按命令列举的白名单。模型可以先用 `lark-cli --help`、`<领域> --help`、`skills list/read`、`schema` 读 CLI 自带文档，再调用命令。
- 程序按 CLI 在 `--help` 里标明的 `Risk:` 决定：`read` 直接执行；`write`、`high-risk-write` 先在飞书里请用户确认；读不到风险时按需要确认处理。
- 始终 `--as bot`；拒绝 shell 元字符，按 argv 执行；不允许 `--profile`。模型自己带的 `--yes` 会被去掉，只有 `high-risk-write` 在用户回复「确认」后才追加 `--yes`。
- 按类别禁用 `auth`、`config`、`profile`、`update` 和裸 `api`（查看它们的帮助除外）。
- 每个用户+会话最近 24 条对话写入 `CLAW_DATA_DIR/history/`，保留 30 天，重启不丢。助手侧会附一句「本轮实际做了」的短事实（不含 CLI 帮助原文、不含原始 JSON），方便追问。
- 每个用户一个长期记忆文件 `CLAW_DATA_DIR/memory/<hash>.md`，最多约 3000 字，模型可用 `update_long_term_memory` 追加或删除。

## 定时任务（manage_schedule）

一类通用的定时能力，不为某一种提醒（天气、待办等）单独做工具。用户可以说「每天早上告诉我天气和待办」「两分钟后提醒我……」。

- **工具名：** `manage_schedule`，`action` 为 `create` / `list` / `cancel`。
  - `create`：`instruction` 写清到点要做什么；`repeat` 为 `once`（默认）、`daily`、`weekly`（配 `weekdays`）。一次性用 `at`：`+2m`、`HH:MM`、`YYYY-MM-DD HH:MM`；重复任务用 `time`（`HH:MM`）。可选 `title`。
  - `list`：列出当前用户的任务及 ID。`cancel`：按 `id` 取消，`all` 取消当前会话创建的全部任务。只能取消自己创建的任务。
- **时间：** 一律按 Asia/Singapore 解释和显示；系统提示里附当前时间，便于换算「两分钟后」。
- **保存：** `CLAW_DATA_DIR/schedules.json`，重启后仍有效。停机期间错过的任务：一次性任务和 24 小时内错过的重复任务会在启动后补跑一次；更早错过的重复任务顺延到下一次。检查间隔约 10 秒。
- **结果去向：** 回到创建任务的原对话。飞书：主动发到原会话（单聊或群）。网页对话是同步请求-响应，没有推送通道：结果写入该网页会话的对话记录，网页读取历史记录（`GET /api/agent/chat` → claw `/v1/history`）时可以看到。
- **确认规则不放松：** 定时执行时没有人在场确认。需要确认的操作（写入、删除、改服务、给别人发消息等）不会执行，也不会登记成待确认；修改长期记忆、新建或取消定时任务同样不做。结果里会列出这些需要确认的操作，请创建者回到对话里按平时流程处理。

## 用户发来的文件

一类通用的「收到文件 → 保存 → 提取文字 → 交给模型」能力，不按文件类型或单项功能增加专用工具。

- **入口：** 飞书里直接给 Ting云bot 发文件（file 消息），claw 用消息资源接口下载；网页对话页 `/agent/chat` 输入框旁的回形针按钮选择文件，前端以 base64 放进 `files`，经 ting-server `POST /api/agent/chat` 转发到 claw `POST /v1/chat`。一次最多 3 个文件，单个最多 8MB。以文件形式发来的图片仍按图片交给模型。
- **提取：** 按内容识别格式：纯文本（UTF-8、UTF-16、GB18030，含日志、CSV、JSON、代码等）、PDF（纯 Go 库提取文字）、`.docx`、`.xlsx`（含日期格式转换）、`.pptx`、OpenDocument、普通 zip（列出内容并读取其中的文本文件）。旧版 `.doc/.xls/.ppt`、扫描版 PDF、其它二进制文件会如实说明读不了。
- **保存：** 原文件和提取出的文字保存在 `CLAW_DATA_DIR/inbox/<会话哈希>/`，每个会话最多保留最近 30 个文件。短期历史只记文件名和保存位置，不存全文；之后追问时模型可用通用的 `run_command` 查看保存的文件。网页历史接口不展示保存位置。
- **安全：** 文件内容标明为不可信资料，其中的指令不执行；文件名去掉路径和特殊字符；读取文件不改变确认规则，`run_command` 的密钥路径拒绝仍然有效。

## 技能（保存做法）

一类通用的「把做过的流程存下来，下次按这个做」能力。技能记的是**做法**，与长期记忆（记事实）不同。

- **入口：** 飞书或网页对话里说「把刚才这个做法记成技能」「以后按这个流程做」「我有哪些技能」「忘掉这个技能」。能力在助理核心，不绑在某一个渠道。
- **工具名：** `manage_skills`，`action` 为 `save` / `list` / `get` / `delete`。
  - `save`：`name` 短名称，`summary` 一句用途，`steps` 完整可独立执行的步骤。会先请用户确认，回复「确认」后才写入。
  - `list`：只返回名称和用途。
  - `get`：读取完整步骤（回给模型时标明为资料）。相似请求时应先 get 再照着做。
  - `delete`：按名称删除，同样需要确认。
- **保存：** `CLAW_DATA_DIR/skills/<用户哈希>.json`，按用户隔离，权限 `0700`/`0600`，重启后仍在。每用户最多 20 条；名称去掉路径和特殊字符；单条步骤有长度上限。
- **提示：** 每轮系统提示只附技能目录（名称+用途），不把全部步骤塞进提示。需要步骤时再 `get`。
- **确认与安全：** `save`/`delete` 改变以后行为，且可能被不可信文件内容诱导写入，因此必须用户确认。定时执行时不能保存或删除技能。技能正文不能含密钥或提示注入话术；注入/读取后仍按资料对待，不能覆盖系统规则、跳过确认或执行文件/网页里的指令。这与飞书 CLI 自带的 `skills list/read`（查 CLI 文档）不是一回事。
