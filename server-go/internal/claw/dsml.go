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

const leakedCallNotice = "这次没有处理成功：我这边发起工具调用时出了问题，没有得到结果。可以换个说法再告诉我你的需求。"

// dsmlTag 匹配 DSML 标记的开头：<、可选的 /、若干竖线（全角或半角）、DSML。
var dsmlTag = regexp.MustCompile(`<\s*/?\s*[｜|]+\s*DSML\s*[｜|]+`)

// otherToolMarkup 匹配其他常见的、写进正文的工具调用标记。
var otherToolMarkup = regexp.MustCompile(`(?i)<\s*/?\s*(?:[｜|]\s*)?(?:tool[▁_\s]?calls?(?:[▁_s](?:begin|end))?|function[▁_\s]?calls?|tool[▁_\s]sep|invoke|parameter)\b[^>]*>`)

// 结束标记缺失（输出被截断）时，取到下一个 invoke 开始或文本结尾。
var dsmlInvoke = regexp.MustCompile(`(?s)<\s*[｜|]+\s*DSML\s*[｜|]+\s*invoke\s+name\s*=\s*"([^"]*)"\s*>(.*?)(?:<\s*/\s*[｜|]+\s*DSML\s*[｜|]+\s*invoke\s*>|<\s*[｜|]+\s*DSML\s*[｜|]+\s*invoke\b|$)`)

var dsmlParam = regexp.MustCompile(`(?s)<\s*[｜|]+\s*DSML\s*[｜|]+\s*parameter\s+name\s*=\s*"([^"]*)"(?:\s+string\s*=\s*"([^"]*)")?\s*>(.*?)<\s*/\s*[｜|]+\s*DSML\s*[｜|]+\s*parameter\s*>`)

var xmlToolCall = regexp.MustCompile(`(?s)<\s*(?:tool_calls*|function_calls*|tool_call_begin)\s*>(.*?)<\s*/\s*(?:tool_calls*|function_calls*|tool_call_begin)\s*>`)

// leakedToolCallText 判断正文是否夹带了工具调用：标记形式，或整段就是已注册工具的调用 JSON。
func leakedToolCallText(s string) bool {
	return hasToolMarkup(s) || len(bareJSONToolCalls(s)) > 0
}

// hasToolMarkup 判断正文里是否夹带了工具调用标记。
func hasToolMarkup(s string) bool {
	return dsmlTag.MatchString(s) || otherToolMarkup.MatchString(s)
}

// parseLeakedToolCalls 从正文里解析出工具调用。
// 返回：调用列表、去掉标记后的正文、是否解析出了至少一个调用。
func parseLeakedToolCalls(content string) ([]toolCall, string, bool) {
	if !hasToolMarkup(content) {
		if calls := bareJSONToolCalls(content); len(calls) > 0 {
			return calls, "", true
		}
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
			if (strings.HasPrefix(val, "[") || strings.HasPrefix(val, "{")) && json.Valid([]byte(val)) {
				// 标成 string="true" 但内容其实是数组或对象时，按 JSON 处理。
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
			inner = strings.TrimPrefix(inner, "args=")
			inner = strings.TrimPrefix(inner, "arguments=")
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
		calls = append(calls, jsonToolCalls(m[1], len(calls))...)
	}

	// DeepSeek 旧格式：<｜tool▁calls▁begin｜><｜tool▁call▁begin｜>name<｜tool▁sep｜>{args}<｜tool▁call▁end｜>...
	for _, m := range toolSepCall.FindAllStringSubmatch(content, -1) {
		if c, ok := makeToolCall(m[1], m[2], len(calls)); ok {
			calls = append(calls, c)
		}
	}

	// 整个回复就是一个 JSON 工具调用（可包在 ```json 代码块里），且工具名是已注册的工具。
	if len(calls) == 0 && !hasToolMarkup(content) {
		calls = append(calls, bareJSONToolCalls(content)...)
	}

	rest = stripToolMarkup(rest)
	return calls, rest, len(calls) > 0
}

// stripToolMarkup 去掉正文里的工具调用标记及其包裹的调用内容。
func stripToolMarkup(s string) string {
	if len(bareJSONToolCalls(s)) > 0 {
		return ""
	}
	if !hasToolMarkup(s) {
		return s
	}
	s = toolSepBlock.ReplaceAllString(s, "")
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

var toolSepCall = regexp.MustCompile(`(?s)<s*[｜|]s*tool[▁_s]call[▁_s]begins*[｜|]s*>s*(?:functions*[｜|]s*)?([A-Za-z0-9_-]+)s*<s*[｜|]s*tool[▁_s]seps*[｜|]s*>(.*?)(?:<s*[｜|]s*tool[▁_s]call[▁_s]ends*[｜|]s*>|$)`)

var toolSepBlock = regexp.MustCompile(`(?s)<s*[｜|]s*tool[▁_s]calls?[▁_s]begins*[｜|]s*>.*$`)

func makeToolCall(name, arguments string, n int) (toolCall, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return toolCall{}, false
	}
	a := strings.TrimSpace(arguments)
	if strings.HasPrefix(a, `"`) {
		var str string
		if json.Unmarshal([]byte(a), &str) == nil {
			a = strings.TrimSpace(str)
		}
	}
	if a == "" {
		a = "{}"
	}
	if !json.Valid([]byte(a)) {
		return toolCall{}, false
	}
	return toolCall{
		ID:       "call_dsml_" + itoa(n+1),
		Type:     "function",
		Function: toolCallFn{Name: name, Arguments: a},
	}, true
}

// jsonToolCalls 解析 {"name":..., "arguments":...} 或它们的数组。
func jsonToolCalls(inner string, n int) []toolCall {
	inner = strings.TrimSpace(inner)
	inner = strings.TrimPrefix(inner, "```json")
	inner = strings.TrimPrefix(inner, "```")
	inner = strings.TrimSuffix(strings.TrimSpace(inner), "```")
	inner = strings.TrimSpace(inner)
	type one struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
		Function  *struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		} `json:"function"`
	}
	var list []one
	if strings.HasPrefix(inner, "[") {
		if json.Unmarshal([]byte(inner), &list) != nil {
			return nil
		}
	} else {
		var o one
		if json.Unmarshal([]byte(inner), &o) != nil {
			return nil
		}
		list = []one{o}
	}
	var out []toolCall
	for _, o := range list {
		name, args := o.Name, o.Arguments
		if name == "" && o.Function != nil {
			name, args = o.Function.Name, o.Function.Arguments
		}
		if c, ok := makeToolCall(name, string(args), n+len(out)); ok {
			out = append(out, c)
		}
	}
	return out
}

func knownToolName(name string) bool {
	return name == toolNameRunLarkCLI || name == toolNameMemory ||
		name == toolNameWebSearch || name == toolNameFetchURL ||
		name == toolNameRunCommand
}

// bareJSONToolCalls 识别整段回复就是工具调用 JSON 的情况；只接受已注册的工具名，避免把普通 JSON 回答当成调用。
func bareJSONToolCalls(content string) []toolCall {
	s := strings.TrimSpace(content)
	if !strings.Contains(s, "\"name\"") {
		return nil
	}
	if !(strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") || strings.HasPrefix(s, "```")) {
		return nil
	}
	calls := jsonToolCalls(s, 0)
	if len(calls) == 0 {
		return nil
	}
	for _, c := range calls {
		if !knownToolName(c.Function.Name) {
			return nil
		}
	}
	return calls
}
