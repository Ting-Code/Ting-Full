package claw

import (
	"encoding/json"
	"fmt"
	"strings"
)

// 确认后的执行结果只给用户看简短说明，不贴 CLI 返回的原始 JSON、消息 ID、会话 ID 或更新提示。
// 这些说明由助理核心生成，飞书和网页两个渠道拿到的是同一份文字。

const (
	replyConfirmDone = "已执行：%s"
	replyConfirmErr  = "没有执行成功：%s"
)

// confirmDoneReply 生成确认执行成功后的说明。what 是给用户看的操作说明。
func confirmDoneReply(what, out string) string {
	text := fmt.Sprintf(replyConfirmDone, actionHeadline(what))
	if detail := cliResultDetail(out); detail != "" {
		text += "\n" + detail
	}
	return text
}

// confirmFailReply 生成确认执行失败后的说明。
func confirmFailReply(what, reason string) string {
	text := fmt.Sprintf(replyConfirmErr, actionHeadline(what))
	if r := cliErrorReason(reason); r != "" {
		text += "\n原因：" + r
	}
	return text
}

// actionHeadline 取操作说明里描述“做什么、对谁、内容”的几行，去掉原始命令行，合成一句。
func actionHeadline(what string) string {
	var parts []string
	for _, line := range strings.Split(what, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "命令：") || strings.HasPrefix(line, "（") {
			continue
		}
		for _, prefix := range []string{"操作：", "对象：", "内容：", "其他参数："} {
			line = strings.TrimPrefix(line, prefix)
		}
		parts = append(parts, line)
	}
	if len(parts) == 0 {
		return "刚才确认的操作"
	}
	return strings.Join(parts, "；")
}

// cliEnvelope 是飞书 CLI JSON 输出的外层结构。
type cliEnvelope struct {
	OK    *bool           `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error *struct {
		Message string `json:"message"`
		Hint    string `json:"hint"`
	} `json:"error"`
}

func parseCLIJSON(s string) (*cliEnvelope, bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "{") {
		return nil, false
	}
	var env cliEnvelope
	if err := json.Unmarshal([]byte(s), &env); err != nil {
		return nil, false
	}
	return &env, true
}

// cliResultDetail 从成功输出里挑出对人有意义的一句；只有 ID 之类的元数据时不附带任何内容。
func cliResultDetail(out string) string {
	out = strings.TrimSpace(out)
	if out == "" || out == "（命令执行成功，没有输出）" {
		return ""
	}
	env, ok := parseCLIJSON(out)
	if !ok {
		if strings.HasPrefix(out, "{") || strings.HasPrefix(out, "[") {
			return ""
		}
		return "说明：" + quoteShort(stripNoticeLines(out), 200)
	}
	if len(env.Data) == 0 {
		return ""
	}
	var data map[string]any
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return ""
	}
	for _, key := range []string{"title", "name", "summary"} {
		if v, ok := data[key].(string); ok && strings.TrimSpace(v) != "" && !looksLikeID(v) {
			return "说明：" + quoteShort(strings.TrimSpace(v), 120)
		}
	}
	return ""
}

// cliErrorReason 把失败原因整理成一句可读文字；原因是 JSON 时只取其中的错误信息。
func cliErrorReason(reason string) string {
	reason = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(reason), "飞书 CLI 失败:"))
	if env, ok := parseCLIJSON(reason); ok {
		if env.Error != nil && strings.TrimSpace(env.Error.Message) != "" {
			return quoteShort(strings.TrimSpace(env.Error.Message), 200)
		}
		return "飞书 CLI 返回了错误"
	}
	if strings.HasPrefix(reason, "{") || strings.HasPrefix(reason, "[") {
		return "飞书 CLI 返回了错误"
	}
	reason = stripNoticeLines(reason)
	if reason == "" {
		return "未知原因"
	}
	return quoteShort(reason, 200)
}

// stripNoticeLines 去掉 CLI 更新提示之类的行。
func stripNoticeLines(s string) string {
	var keep []string
	for _, line := range strings.Split(s, "\n") {
		l := strings.TrimSpace(line)
		if strings.Contains(l, "_notice") || strings.Contains(l, "lark-cli update") {
			continue
		}
		keep = append(keep, l)
	}
	return strings.TrimSpace(strings.Join(keep, " "))
}

func looksLikeID(s string) bool {
	for _, p := range []string{"om_", "oc_", "ou_", "on_", "cli_", "dox", "fld", "bas"} {
		if strings.HasPrefix(s, p) && !strings.ContainsAny(s, " \u3000") {
			return true
		}
	}
	return false
}
