package claw

import (
	"encoding/json"
	"strings"
	"testing"

	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

func TestChooseFeishuMessageFormat(t *testing.T) {
	plain := []string{
		"好的，已经记下了。",
		"需要你确认后才会执行：\n操作：执行命令 im +messages-send\n对象：用户 ou_example\n\n回复「确认」继续，回复「取消」放弃。",
		"已执行：执行命令 im +messages-send；用户 ou_example；「你好」",
		"2 * 3 = 6，字段 user_open_id",
	}
	for _, s := range plain {
		m, err := chooseFeishuMessage(s)
		if err != nil || m.MsgType != larkim.MsgTypeText {
			t.Errorf("plain should stay text: %q -> %s %v", s, m.MsgType, err)
		}
	}
	md := []string{
		"## 摘要\n内容",
		"目录里有 **项目信息**",
		"- 第一点\n- 第二点",
		"1. 甲\n2. 乙",
		"| 项目 | 金额 |\n| --- | --- |\n| 午饭 | 30 |",
		"执行 `im +chat-list`",
		"```\ncode\n```",
		"> 引用",
		"见 [文档](https://example.com/a)",
		"- [ ] 待办",
	}
	for _, s := range md {
		m, err := chooseFeishuMessage(s)
		if err != nil || m.MsgType != larkim.MsgTypePost {
			t.Errorf("markdown should be post: %q -> %s %v", s, m.MsgType, err)
			continue
		}
		var body struct {
			ZhCN struct {
				Content [][]struct {
					Tag  string `json:"tag"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"zh_cn"`
		}
		if err := json.Unmarshal([]byte(m.Content), &body); err != nil {
			t.Fatal(err)
		}
		c := body.ZhCN.Content
		if len(c) != 1 || len(c[0]) != 1 || c[0][0].Tag != "md" || c[0][0].Text != s {
			t.Errorf("post body should be one md paragraph: %s", m.Content)
		}
	}
}

func TestNormalizeMarkdownAddsBlankLinesAroundTables(t *testing.T) {
	in := "说明：\n| a | b |\n| --- | --- |\n| 1 | 2 |\n后面的话\n\n```\nx | y\n| - | - |\nz\n```"
	got := normalizeMarkdownForFeishu(in)
	want := "说明：\n\n| a | b |\n| --- | --- |\n| 1 | 2 |\n\n后面的话\n\n```\nx | y\n| - | - |\nz\n```"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	already := "说明\n\n| a | b |\n| --- | --- |\n| 1 | 2 |\n\n后"
	if got := normalizeMarkdownForFeishu(already); got != already {
		t.Errorf("should not duplicate blank lines: %q", got)
	}
}

func TestReadableTextFallback(t *testing.T) {
	in := "## 摘要\n**加粗** 和 `代码`，见 [文档](https://example.com/a)\n\n| 项目 | 金额 |\n| --- | --- |\n| 午饭 | 30 |\n\n- [x] 完成\n- [ ] 待办"
	got := readableText(in)
	for _, bad := range []string{"##", "**", "`", "](", "| --- |"} {
		if strings.Contains(got, bad) {
			t.Errorf("fallback still has %q: %q", bad, got)
		}
	}
	for _, want := range []string{"摘要", "加粗", "代码", "文档（https://example.com/a）", "| 午饭 | 30 |"} {
		if !strings.Contains(got, want) {
			t.Errorf("fallback missing %q: %q", want, got)
		}
	}
}

func TestConfirmResultTextIsShortExplanation(t *testing.T) {
	what := "操作：发送消息（im +messages-send）\n对象：用户 ou_example\n内容：「你好」\n命令：lark-cli im +messages-send --user-id ou_example --text 你好 --as bot"
	out := "{\n  \"ok\": true,\n  \"identity\": \"bot\",\n  \"data\": {\"chat_id\": \"oc_x\", \"message_id\": \"om_x\"},\n  \"_notice\": {\"update\": {\"message\": \"lark-cli 1.0.101 available, run: lark-cli update\"}}\n}"
	got := confirmDoneReply(what, out)
	if got != "已执行：发送消息（im +messages-send）；用户 ou_example；「你好」" {
		t.Errorf("done reply %q", got)
	}
	for _, bad := range []string{"ok", "identity", "chat_id", "message_id", "_notice", "lark-cli", "{"} {
		if strings.Contains(got, bad) {
			t.Errorf("done reply leaks %q: %q", bad, got)
		}
	}
	if got := confirmDoneReply(what, `{"ok":true,"data":{"title":"十二月记账"}}`); !strings.Contains(got, "说明：「十二月记账」") {
		t.Errorf("title should be kept: %q", got)
	}

	fail := confirmFailReply(what, `飞书 CLI 失败: {"ok":false,"identity":"bot","error":{"message":"permission denied"},"_notice":{"update":{}}}`)
	if !strings.HasPrefix(fail, "没有执行成功：发送消息") || !strings.Contains(fail, "原因：「permission denied」") {
		t.Errorf("fail reply %q", fail)
	}
	for _, bad := range []string{"_notice", "identity", "{"} {
		if strings.Contains(fail, bad) {
			t.Errorf("fail reply leaks %q: %q", bad, fail)
		}
	}
	if got := confirmFailReply(what, "飞书 CLI 失败: permission denied"); !strings.Contains(got, "原因：「permission denied」") {
		t.Errorf("plain fail %q", got)
	}
}
