package claw

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// deliverFilePlugin 是通用的「把工作区里的文件交回当前对话」能力。
// 不按 csv/xlsx/pdf 等类型拆专用工具；模型指定路径，渠道负责交给当前用户。
type deliverFilePlugin struct {
	bot *Bot
}

func newDeliverFilePlugin(b *Bot) *deliverFilePlugin { return &deliverFilePlugin{bot: b} }

func (p *deliverFilePlugin) Name() string { return toolNameDeliverFile }

func (p *deliverFilePlugin) Definition() toolDef {
	params := `{
  "type": "object",
  "properties": {
    "path": {
      "type": "string",
      "description": "要交回的单个文件路径。相对路径相对于命令工作目录；也可给绝对路径。必须位于工作目录或当前会话收件箱内。"
    },
    "paths": {
      "type": "array",
      "items": { "type": "string" },
      "description": "一次交回多个文件时用这个（最多 3 个）。与 path 可同时提供，合并后去重。"
    }
  }
}`
	return toolDef{
		Type: "function",
		Function: toolDefFunction{
			Name: toolNameDeliverFile,
			Description: "把已经存在于本机工作目录或当前会话收件箱里的文件，交回给当前对话的用户。" +
				"用户说「把这个文件发给我」「导出结果给我下载」「把报告交回来」时使用。" +
				"飞书对话会把文件（或图片）作为消息发回原会话；网页对话会在回复里给出需登录才能下载的链接。" +
				"不要用来给其他人发消息；不要交回密钥、环境文件、SSH 私钥或工作区以外的路径。" +
				"一次最多 3 个文件，单个最多 8MB。只交回已经生成好的文件；如果文件还不存在，先用 run_command 生成。" +
				"把已有文件交回当前用户不需要额外确认；若生成文件本身需要确认，仍按原规则确认。",
			Parameters: json.RawMessage(params),
		},
	}
}

type deliverFileArgs struct {
	Path  string   `json:"path"`
	Paths []string `json:"paths"`
}

func deliverDeny(msg, reason string) pluginResult {
	return pluginResult{Decision: toolDeny, Content: msg, LogReason: reason}
}

func (p *deliverFilePlugin) Handle(ctx context.Context, rawArgs string) pluginResult {
	if p.bot == nil {
		return deliverDeny("交回文件功能不可用。", "no_bot")
	}
	scope := scopeFrom(ctx)
	if scope == nil {
		return deliverDeny("无法确定当前对话，不能交回文件。", "no_scope")
	}
	var a deliverFileArgs
	if err := json.Unmarshal([]byte(strings.TrimSpace(rawArgs)), &a); err != nil {
		return deliverDeny("工具参数错误: 不是合法 JSON", "bad_args")
	}
	paths := collectDeliverPaths(a.Path, a.Paths)
	if len(paths) == 0 {
		return deliverDeny("请提供 path 或 paths。", "no_path")
	}
	if len(paths) > maxDeliverFiles {
		return deliverDeny(fmt.Sprintf("一次最多交回 %d 个文件（你给了 %d 个）。", maxDeliverFiles, len(paths)), "too_many")
	}

	var okParts []string
	var failParts []string
	web := scope.msg.ChatType == webChatType
	for _, raw := range paths {
		abs, name, err := p.bot.resolveDeliverPath(scope, raw)
		if err != nil {
			failParts = append(failParts, fmt.Sprintf("「%s」：%s", strings.TrimSpace(raw), err.Error()))
			continue
		}
		ref, err := p.bot.storeOutboundFile(scope, abs, name)
		if err != nil {
			failParts = append(failParts, fmt.Sprintf("「%s」：%s", name, err.Error()))
			continue
		}
		scope.addDelivered(ref)

		if web {
			okParts = append(okParts, fmt.Sprintf("「%s」（%s）已登记，回复里会给出下载链接", name, formatByteSize(ref.Size)))
			continue
		}

		data, err := os.ReadFile(abs)
		if err != nil || len(data) == 0 {
			failParts = append(failParts, fmt.Sprintf("「%s」：读取失败", name))
			continue
		}
		if len(data) > maxDeliverFileBytes {
			failParts = append(failParts, fmt.Sprintf("「%s」：超过 8MB", name))
			continue
		}
		sender, ok := p.bot.reply.(fileSender)
		if !ok || sender == nil {
			failParts = append(failParts, fmt.Sprintf("「%s」：当前渠道不能发文件消息", name))
			continue
		}
		to := outboundFile{
			MessageID: scope.msg.MessageID,
			ChatID:    scope.msg.SessionID,
			ChatType:  scope.msg.ChatType,
			Name:      name,
			Data:      data,
			IsImage:   isImageFileName(name),
		}
		sendCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err = sender.ReplyFile(sendCtx, to)
		cancel()
		if err != nil {
			failParts = append(failParts, fmt.Sprintf("「%s」：发送失败：%s", name, err.Error()))
			continue
		}
		kind := "文件"
		if to.IsImage {
			kind = "图片"
		}
		okParts = append(okParts, fmt.Sprintf("「%s」已作为%s消息发回当前飞书对话", name, kind))
	}

	var b strings.Builder
	if len(okParts) > 0 {
		b.WriteString("已交回：\n")
		for _, s := range okParts {
			b.WriteString("- ")
			b.WriteString(s)
			b.WriteByte('\n')
		}
	}
	if len(failParts) > 0 {
		if b.Len() > 0 {
			b.WriteString("没有交回：\n")
		} else {
			b.WriteString("交回失败：\n")
		}
		for _, s := range failParts {
			b.WriteString("- ")
			b.WriteString(s)
			b.WriteByte('\n')
		}
	}
	content := strings.TrimSpace(b.String())
	if content == "" {
		return deliverDeny("没有可交回的文件。", "empty")
	}
	if len(okParts) == 0 {
		return pluginResult{Decision: toolDeny, Content: content, LogReason: "all_failed", LogPreview: "deliver fail"}
	}
	return pluginResult{
		Decision:   toolAllow,
		Content:    content,
		LogPreview: fmt.Sprintf("deliver %d ok", len(okParts)),
	}
}

func (p *deliverFilePlugin) Resume(context.Context, *pendingAction) (string, error) {
	return "", fmt.Errorf("交回文件不需要确认恢复")
}

func collectDeliverPaths(one string, many []string) []string {
	seen := map[string]struct{}{}
	var out []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	add(one)
	for _, p := range many {
		add(p)
	}
	return out
}
