package claw

import (
	"encoding/json"
	"regexp"
	"strings"
)

// DeepSeek 偶尔不返回结构化的 tool_calls，而是把工具调用以 DSML 标记写进正文，例如：
//
//	<｜｜DSML｜｜ calls>
//	<｜｜DSML｜｜ invoke name="run_lark_cli">
//	<｜｜DSML｜｜ parameter name="args" string="false">["drive", "files", "list"]</｜｜DSML｜｜ parameter>
//	</｜｜DSML｜｜ invoke>
//	</｜｜DSML｜｜ calls>
//
// 这里把这类标记解析成结构化调用；解析不了时也要把标记从给用户的文字里去掉。

const leakedCallNotice = "刚才模型没有正确发起工具调用，请再说一次，我会重新处理。"

// dsmlTag 匹配 DSML 标记的开头：<、可选的 /、若干竖线（全角或半角）、DSML。
var dsmlTag = regexp.MustCompile(`<\s*/?\s*[｜|]+\s*DSML\s*[｜|]+`)

// otherToolMarkup 匹配其他常见的、写进正文的工具调用标记。
var otherToolMarkup = regexp.MustCompile(`(?i)<\s*/?\s*(?:[｜|]\s*)?(?:tool[▁_\s]?calls?(?:[▁_s](?:begin|end))?|function[▁_\s]?calls?|tool[▁_\s]sep|invoke|parameter)\b[^>]*>`)

var dsmlInvoke = regexp.MustCompile(`(?s)<\s*[｜|]+\s*DSML\s*[｜|]+\s*invoke\s+name\s*=\s*"([^"]*)"\s*>(.*?)<\s*/\s*[｜|]+\s*DSML\s*[｜|]+\s*invoke\s*>`)

var dsmlParam = regexp.MustCompile(`(?s)<\s*[｜|]+\s*DSML\s*[｜|]+\s*parameter\s+name\s*=\s*"([^"]*)"(?:\s+string\s*=\s*"([^"]*)")?\s*>(.*?)<\s*/\s*[｜|]+\s*DSML\s*[｜|]+\s*parameter\s*>`)

var xmlToolCall = regexp.MustCompile(`(?s)<\s*tool_calls*>(.*?)<\s*/\s*tool_calls*>`)

// hasToolMarkup 判断正文里是否夹带了工具调用标记。
func hasToolMarkup(s string) bool {
	return dsmlTag.MatchString(s) || otherToolMarkup.MatchString(s)
}

// parseLeakedToolCalls 从正文里解析出工具调用。
// 返回：调用列表、去掉标记后的正文、是否解析出了至少一个调用。
func parseLeakedToolCalls(content string) ([]toolCall, string, bool) {
	if !hasToolMarkup(content) {
		return nil, content, false
	}
	var calls []toolCall
	rest := content

	for _, m := range dsmlInvoke.FindAllStringSubmatch(content, -1) {
		name := strings.TrimSpace(m[1])
		if name == "" {
			continue
		}
		args := map[string]json.RawMessage{}
		for _, p := range dsmlParam.FindAllStringSubmatch(m[2], -1) {
			pname := strings.TrimSpace(p[1])
			val := strings.TrimSpace(p[3])
			if pname == "" {
				continue
			}
			if p[2] == "false" && json.Valid([]byte(val)) {
				args[pname] = json.RawMessage(val)
				continue
			}
			if p[2] == "" && json.Valid([]byte(val)) && !strings.HasPrefix(val, `"`) {
				// 没写 string 属性时，合法 JSON（数组、对象、数字等）按 JSON 处理。
				args[pname] = json.RawMessage(val)
				continue
			}
			b, _ := json.Marshal(p[3])
			args[pname] = b
		}
		// 有的调用把整个参数 JSON 直接放在 invoke 里，不包 parameter。
		if len(args) == 0 {
			inner := strings.TrimSpace(m[2])
			inner = strings.TrimPrefix(inner, "```json")
			inner = strings.Trim(inner, "`")
			inner = strings.TrimSpace(inner)
			if strings.HasPrefix(inner, "{") && json.Valid([]byte(inner)) {
				var obj map[string]json.RawMessage
				if json.Unmarshal([]byte(inner), &obj) == nil {
					args = obj
				}
			} else if strings.HasPrefix(inner, "[") && json.Valid([]byte(inner)) {
				args["args"] = json.RawMessage(inner)
			}
		}
		raw, err := json.Marshal(args)
		if err != nil {
			continue
		}
		calls = append(calls, toolCall{
			ID:       "call_dsml_" + itoa(len(calls)+1),
			Type:     "function",
			Function: toolCallFn{Name: name, Arguments: string(raw)},
		})
	}

	for _, m := range xmlToolCall.FindAllStringSubmatch(content, -1) {
		inner := strings.TrimSpace(m[1])
		var obj struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal([]byte(inner), &obj) != nil || obj.Name == "" {
			continue
		}
		a := strings.TrimSpace(string(obj.Arguments))
		if strings.HasPrefix(a, `"`) {
			var s string
			if json.Unmarshal(obj.Arguments, &s) == nil {
				a = s
			}
		}
		if a == "" {
			a = "{}"
		}
		calls = append(calls, toolCall{
			ID:       "call_dsml_" + itoa(len(calls)+1),
			Type:     "function",
			Function: toolCallFn{Name: obj.Name, Arguments: a},
		})
	}

	rest = stripToolMarkup(rest)
	return calls, rest, len(calls) > 0
}

// stripToolMarkup 去掉正文里的工具调用标记及其包裹的调用内容。
func stripToolMarkup(s string) string {
	if !hasToolMarkup(s) {
		return s
	}
	// 整块 DSML calls 区域（含未闭合的情况）。
	s = regexp.MustCompile(`(?s)<\s*[｜|]+\s*DSML\s*[｜|]+\s*(?:calls|function_calls|tool_calls)\s*>.*?(?:<\s*/\s*[｜|]+\s*DSML\s*[｜|]+\s*(?:calls|function_calls|tool_calls)\s*>|$)`).ReplaceAllString(s, "")
	s = dsmlInvoke.ReplaceAllString(s, "")
	s = xmlToolCall.ReplaceAllString(s, "")
	// 残留的单个标记及其后内容：从第一个 DSML 标记开始截断。
	if loc := dsmlTag.FindStringIndex(s); loc != nil {
		s = s[:loc[0]]
	}
	s = otherToolMarkup.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
