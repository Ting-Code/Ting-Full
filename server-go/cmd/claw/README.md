# claw

单独的 Go 进程。用飞书官方长连接收消息，把允许名单里的文字发给外部模型；模型可通过受控的飞书 CLI（lark-cli）查询飞书，发消息前会征求确认。

它不由 `cmd/server` 启动，不监听网站端口，不连接 MySQL / Redis。网站照常运行，不需要这里的环境变量。

## 这一版做什么

收到飞书消息后立刻确认（长连接要求处理要快），再调用模型。只回复允许名单里的人。名单是 `FEISHU_OWNER_OPEN_ID` 加上 `FEISHU_ALLOWED_OPEN_IDS`。两项都空时谁都不回复，也不会把消息发给模型。日志里会打出发送者的 `open_id`，方便你填上后重启。

单聊和群里 @ 机器人都处理。群里其他人的消息仍然忽略。飞书只会把 @ 了机器人的群消息推过来。

同一条 `message_id` 在进程内大约 10 分钟只处理一次。重启之后飞书若重推，可能再答一次。

### 飞书 CLI 工具

模型可以调用 `run_lark_cli` 和 `update_long_term_memory`。程序用 `exec` 直接跑 `LARK_CLI_PATH` 指向的二进制，并强制 `--as bot`，不是用户身份，也不会开 shell。

- **直接执行（读）**：CLI 帮助里标为 `Risk: read` 的命令，以及查看帮助、`skills`、`schema`、`--dry-run` 预览。不按命令清单授权。
- **先确认再执行（写）**：CLI 标为 `write` 或 `high-risk-write` 的命令，以及读不到风险等级的命令。机器人会先发确认文案；同一人在同一会话回复「确认」后才执行，「取消」则放弃。`high-risk-write` 只在确认后追加 `--yes`。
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

- 不提供任意 shell，不读写任意文件
- 不把机器人放进网站进程，也不做 Docker 镜像
- 不以用户身份跑 CLI；日历/部分文档若应用权限不足会失败
- 不对接 Grok Bot

## 飞书 CLI 与记忆

- 不再维护按命令列举的白名单。模型可以先用 `lark-cli --help`、`<领域> --help`、`skills list/read`、`schema` 读 CLI 自带文档，再调用命令。
- 程序按 CLI 在 `--help` 里标明的 `Risk:` 决定：`read` 直接执行；`write`、`high-risk-write` 先在飞书里请用户确认；读不到风险时按需要确认处理。
- 始终 `--as bot`；拒绝 shell 元字符，按 argv 执行；不允许 `--profile`。模型自己带的 `--yes` 会被去掉，只有 `high-risk-write` 在用户回复「确认」后才追加 `--yes`。
- 按类别禁用 `auth`、`config`、`profile`、`update` 和裸 `api`（查看它们的帮助除外）。
- 每个用户+会话最近 24 条对话写入 `CLAW_DATA_DIR/history/`，保留 30 天，重启不丢。
- 每个用户一个长期记忆文件 `CLAW_DATA_DIR/memory/<hash>.md`，最多约 3000 字，模型可用 `update_long_term_memory` 追加或删除。
