# ting CLI

设备码登录到企业管理后台。

```bash
cd cli && npm link

ting login
# 浏览器打开提示地址，输入设备码授权

ting whoami
ting logout
```

默认 API：`http://127.0.0.1:8080/api/system`。可用 `--api` 或环境变量 `TING_API_BASE`。

Token：`~/.ting/credentials`（尽量仅本人可读）。
