# claw

单独的 Go 进程。用飞书官方长连接收消息，把允许名单里的文字发给外部模型，再回复到飞书。

它不由 `cmd/server` 启动，不监听网站端口，不连接 MySQL / Redis。网站照常运行，不需要这里的环境变量。

## 这一版做什么

收到飞书消息后立刻确认（长连接要求处理要快），再调用模型。只回复允许名单里的人。名单是 `FEISHU_OWNER_OPEN_ID` 加上 `FEISHU_ALLOWED_OPEN_IDS`。两项都空时谁都不回复，也不会把消息发给模型。日志里会打出发送者的 `open_id`，方便你填上后重启。

单聊和群里 @ 机器人都处理。代码不按会话类型丢掉群消息。群里其他人的消息仍然忽略。飞书只会把 @ 了机器人的群消息推过来，所以两个人的群里要 @ 机器人。

同一条 `message_id` 在进程内大约 10 分钟只处理一次。重启之后飞书若重推，可能再答一次。

## 先在飞书准备一个新应用

用一个新的企业自建应用。不要复用本仓库其它地方的凭据。仓库里的「飞书式登录」是本机回跳，不是这个机器人。

1. 打开机器人能力，把要用的人放进可用范围，并发布版本。机器人要在群里，并且能发言。
2. 权限至少开通这三项：`im:message.p2p_msg:readonly`（单聊消息）、`im:message.group_at_msg:readonly`（群里 @ 机器人）、`im:message:send_as_bot`（以应用身份发消息）。
3. 事件订阅选择「使用长连接接收事件」，订阅 `im.message.receive_v1`。保存前要先把本进程跑起来，控制台会检查连接是否在线。不需要公网回调地址，也不需要域名。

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
| `FEISHU_OWNER_OPEN_ID` | 一个人的 `ou_` open_id。只填这一项时，行为和以前一样 |
| `FEISHU_ALLOWED_OPEN_IDS` | 更多 open_id，英文逗号、中文逗号或换行分隔。和上面合并，重复的只算一次。两项都空则全部忽略 |
| `FEISHU_DOMAIN` | `feishu`（默认）或 `lark` |
| `MODEL_BASE_URL` | OpenAI 兼容根地址，例如 `https://api.example.com/v1`。本机模型可用 `http://127.0.0.1:端口/v1` |
| `MODEL_API_KEY` / `MODEL_NAME` | 模型密钥和模型名 |
| `MODEL_TIMEOUT` / `MODEL_MAX_TOKENS` | 默认 `45s` / `1024` |
| `LOG_LEVEL` | 默认 `info`。`debug` 时官方 SDK 会记下事件原文，平时用 `info` |

密钥只放环境变量。示例文件里全是占位符。

怎么拿到 open_id：先把两个名单都留空再启动，用飞书给机器人发一条文字（群里要 @ 机器人），在日志「忽略未授权消息」里复制 `open_id`，写进环境变量后重启。

回复出现在哪里：单聊仍调用飞书的回复接口，并设置 `reply_in_thread=false`，不把回复收进话题。私聊里原来的「1 条回复」是这条回复关系的展示，这条路径保持不变。群聊改成往群会话发一条普通消息，两个人都能在群里直接看到，而不是只挂在某条消息下面的回复里。

## 运行

需要 Go 1.24+，与 `server-go` 相同。

```bash
cd server-go
go run ./cmd/claw
```

编译后给 systemd 用：

```bash
cd server-go
go build -trimpath -ldflags="-s -w" -o claw ./cmd/claw
```

`cmd/claw/claw.service` 是示例单元，指定 `User=claw`，不是 root。不会自动安装，也不会改正在跑的 ting-server。机器内存紧时，单元里把进程软限制在 `GOMEMLIMIT=128MiB`、硬限制 `MemoryMax=256M`。

进程只主动连出飞书和模型地址，自己不监听端口。

## 还没做

- 不执行 shell，不读写任意文件，没有工具调用
- 不保存多轮对话，每条消息单独问模型
- 不把机器人放进网站进程，也不做 Docker 镜像
