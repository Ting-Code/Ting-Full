package claw

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type memoryPlugin struct {
	bot *Bot
}

func newMemoryPlugin(bot *Bot) *memoryPlugin {
	return &memoryPlugin{bot: bot}
}

func (m *memoryPlugin) Name() string { return toolNameMemory }

func (m *memoryPlugin) Definition() toolDef {
	memParams := "{\n" +
		"  \"type\": \"object\",\n" +
		"  \"properties\": {\n" +
		"    \"action\": {\"type\": \"string\", \"enum\": [\"add\", \"remove\"], \"description\": \"add 追加一条长期记忆，remove 删除包含 text 的记忆\"},\n" +
		"    \"text\": {\"type\": \"string\", \"description\": \"一条简短、长期有效的事实，例如称呼、常用群、固定口径\"}\n" +
		"  },\n" +
		"  \"required\": [\"action\", \"text\"],\n" +
		"  \"additionalProperties\": false\n" +
		"}"
	return toolDef{
		Type: "function",
		Function: toolDefFunction{
			Name: toolNameMemory,
			Description: "维护当前用户的长期记忆（重启后仍保留）。只记录长期有效的信息，例如称呼、偏好、常用群或文档、固定口径；" +
				"不要记录一次性内容、临时状态、任何密钥，也不要记录「某文档读不到、没有权限」这类失败结论。已有的长期记忆会附在系统提示里，不需要再读取。",
			Parameters: json.RawMessage(memParams),
		},
	}
}

func (m *memoryPlugin) Handle(_ context.Context, _ string) pluginResult {
	return pluginResult{Decision: toolAllow, Content: "工具参数错误: 缺少用户上下文"}
}

// HandleForUser 在已知会话用户时更新长期记忆。
func (m *memoryPlugin) HandleForUser(userID, rawArgs string) pluginResult {
	var ma memoryArgs
	if err := json.Unmarshal([]byte(strings.TrimSpace(rawArgs)), &ma); err != nil {
		return pluginResult{Decision: toolAllow, Content: "工具参数错误: 不是合法 JSON"}
	}
	res, err := m.bot.long.Update(userID, strings.TrimSpace(ma.Action), ma.Text)
	if err != nil {
		return pluginResult{Decision: toolAllow, Content: "长期记忆未更新: " + err.Error()}
	}
	return pluginResult{Decision: toolAllow, Content: res, LogPreview: "memory"}
}

func (m *memoryPlugin) Resume(context.Context, *pendingAction) (string, error) {
	return "", fmt.Errorf("长期记忆工具不需要确认")
}
