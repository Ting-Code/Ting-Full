package claw

import (
	"context"
	"fmt"
)

// toolPlugin 是模型可调用的一个执行工具（例如飞书 CLI；以后可加抖音 CLI 等）。
// 对话渠道（飞书消息、浏览器页）与执行工具分开：渠道只负责收发 Message，工具只负责办事。
type toolPlugin interface {
	Name() string
	Definition() toolDef
	// Handle 解析参数、判定风险并执行或请求确认。
	Handle(ctx context.Context, rawArgs string) pluginResult
	// Resume 在用户确认后执行挂起的写操作。
	Resume(ctx context.Context, pending *pendingAction) (string, error)
}

// pluginResult 是一次工具调用的结果，供助理核心的确认门与模型循环使用。
type pluginResult struct {
	Decision   toolDecision
	Content    string // 回给模型的 tool 消息
	Preview    string // 需要确认时展示给用户的命令摘要
	RiskNote   string // 附在确认文案后的风险说明
	Pending    *pendingAction
	LogRisk    string
	LogReason  string
	LogPreview string
}

func (b *Bot) lookupTool(name string) toolPlugin {
	for _, p := range b.tools {
		if p.Name() == name {
			return p
		}
	}
	return nil
}

func (b *Bot) toolDefinitions() []toolDef {
	defs := make([]toolDef, 0, len(b.tools))
	for _, p := range b.tools {
		defs = append(defs, p.Definition())
	}
	return defs
}

func (b *Bot) toolsEnabled() bool {
	for _, p := range b.tools {
		if p.Name() != toolNameMemory {
			return true
		}
	}
	return false
}

// registerDefaultTools 装入核心记忆工具，以及当前已配置的 CLI 执行工具。
// 以后加抖音 CLI 等：实现 toolPlugin 并 append 到 b.tools，不必改对话/记忆/循环/确认门。
func (b *Bot) registerDefaultTools(cli cliRunner) {
	b.tools = []toolPlugin{newMemoryPlugin(b)}
	if cli != nil && b.cfg.ToolsEnabled() {
		if b.docs == nil {
			b.docs = newDocCache()
		}
		b.tools = append(b.tools, newLarkCLIPluginWithDocs(cli, b.risks, b.docs))
	}
	// 联网查询由 claw 自己执行，不依赖具体模型，始终挂上。
	for _, w := range newWebPlugins() {
		b.tools = append(b.tools, w)
	}
	// 本机命令执行：通用能力，始终挂上；隔离靠进程用户与 systemd。
	b.tools = append(b.tools, newShellPlugin(ensureCommandWorkDir(b.cfg), b.cfg.CommandTimeout, b.cfg.Redact))
}

// RegisterTool 供测试或后续扩展挂接额外 CLI/工具。同名工具会被替换。
func (b *Bot) RegisterTool(p toolPlugin) {
	if p == nil {
		return
	}
	name := p.Name()
	for i, existing := range b.tools {
		if existing.Name() == name {
			b.tools[i] = p
			return
		}
	}
	b.tools = append(b.tools, p)
}

func unknownToolResult(name string) pluginResult {
	return pluginResult{
		Decision:  toolDeny,
		Content:   fmt.Sprintf("未知工具 %s", name),
		LogReason: "unknown_tool",
	}
}
