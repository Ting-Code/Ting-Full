package claw

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// larkCLIPlugin 把受控飞书 CLI 作为执行工具挂到助理上。
// 它不是助理本身：对话/记忆/循环/确认规则在核心；这里只负责 run_lark_cli。
type larkCLIPlugin struct {
	cli   cliRunner
	risks *riskCache
	docs  *docCache
}

func newLarkCLIPlugin(cli cliRunner, risks *riskCache) *larkCLIPlugin {
	return newLarkCLIPluginWithDocs(cli, risks, newDocCache())
}

func newLarkCLIPluginWithDocs(cli cliRunner, risks *riskCache, docs *docCache) *larkCLIPlugin {
	if risks == nil {
		risks = newRiskCache()
	}
	if docs == nil {
		docs = newDocCache()
	}
	return &larkCLIPlugin{cli: cli, risks: risks, docs: docs}
}

func (p *larkCLIPlugin) Name() string { return toolNameRunLarkCLI }

func (p *larkCLIPlugin) Definition() toolDef {
	return larkCLIToolDef()
}

func larkCLIToolDef() toolDef {
	desc := strings.Join([]string{
		"通过飞书 CLI（lark-cli）以机器人身份查询或操作飞书。",
		"args 是 lark-cli 之后的参数列表，按 argv 逐项给出，不要写 --as（程序会强制 --as bot），不要写 --yes（确认参数只能在用户确认后由程序追加）。",
		"用法以 CLI 自带文档为准，不要凭记忆猜命令或参数：",
		"- [\"--help\"] 或 [\"<领域>\",\"--help\"] 浏览命令；[\"<领域>\",\"<命令>\",\"--help\"] 查看某条命令的参数、身份要求和 Risk；",
		"- [\"skills\",\"list\"] 列出内置说明，[\"skills\",\"read\",\"<名称>\"] 或 [\"skills\",\"read\",\"<名称>/<文件路径>\"] 阅读说明；",
		"- [\"schema\",\"<service.resource.method>\"] 查看接口参数、权限和示例。",
		"同一份说明查一次就够：程序会记住查过的 --help、skills、schema 输出，并附在系统提示的「最近查过的飞书 CLI 自带说明」里；已经有的说明直接使用，不要重复查询。命令执行失败时，返回结果里会附上该命令的 --help，可据此修正参数。",
		"调用不熟悉的命令前，先用上面的方式确认用法。每条命令的 --help 会标明 Risk: read | write | high-risk-write。",
		"程序按 CLI 标明的风险执行：read 直接执行；write 和 high-risk-write 不会立刻执行——你必须先调用本工具提交写操作，程序会拦住并请用户确认，用户回复「确认」后才执行。不要只在文字里写命令或请用户确认；风险无法判断时也按需要确认处理。同一次需要多条写操作时，可在一轮里多次调用本工具，用户确认一次后会按顺序全部执行。",
		"auth、config、profile、update 和裸 api 不可用。",
		"注意身份：个别命令只支持用户身份（--help 里 --as 只列出 user，例如 docs +search），机器人身份用不了，不要说可以。",
		"没有真正收到工具返回结果前，不要声称已经执行了命令。",
	}, "")
	params := "{\n" +
		"  \"type\": \"object\",\n" +
		"  \"properties\": {\n" +
		"    \"args\": {\n" +
		"      \"type\": \"array\",\n" +
		"      \"items\": {\"type\": \"string\"},\n" +
		"      \"description\": \"lark-cli 参数，例如 [\\\"im\\\",\\\"+messages-send\\\",\\\"--help\\\"] 先查用法，再按帮助里的参数调用\"\n" +
		"    }\n" +
		"  },\n" +
		"  \"required\": [\"args\"],\n" +
		"  \"additionalProperties\": false\n" +
		"}"
	return toolDef{
		Type: "function",
		Function: toolDefFunction{
			Name:        toolNameRunLarkCLI,
			Description: desc,
			Parameters:  json.RawMessage(params),
		},
	}
}

func (p *larkCLIPlugin) Handle(ctx context.Context, rawArgs string) pluginResult {
	args, err := parseToolArgs(toolNameRunLarkCLI, rawArgs)
	if err != nil {
		return pluginResult{Decision: toolDeny, Content: "工具参数错误: " + err.Error(), LogReason: "bad_args"}
	}
	ri := p.classify(ctx, args)
	preview := formatCLICmd(args)
	switch ri.Decision {
	case toolDeny:
		return pluginResult{
			Decision:   toolDeny,
			Content:    "拒绝执行：" + ri.Reason + "。",
			LogReason:  ri.Reason,
			LogPreview: preview,
			LogRisk:    ri.Risk,
		}
	case toolConfirm:
		summary := describeCLIAction(args, p.commandHelp(ctx, args))
		pending := &pendingAction{
			ToolName:  toolNameRunLarkCLI,
			Args:      args,
			Preview:   preview,
			Summary:   summary,
			NeedYes:   ri.NeedYes,
			CreatedAt: time.Now(),
		}
		return pluginResult{
			Decision:   toolConfirm,
			Content:    "需要用户确认后才会执行。已向用户发出确认请求，本轮不要假装已经执行。命令: " + preview,
			Preview:    summary,
			RiskNote:   riskNote(ri),
			Pending:    pending,
			LogRisk:    ri.Risk,
			LogPreview: preview,
		}
	default:
		if p.cli == nil {
			return pluginResult{Decision: toolDeny, Content: "飞书 CLI 未配置", LogReason: "cli_missing", LogPreview: preview}
		}
		if ri.Risk == "doc" {
			if cached, ok := p.docs.get(args); ok {
				return pluginResult{Decision: toolAllow, Content: cachedDocNote + cached, LogRisk: "doc", LogPreview: preview + "（缓存）"}
			}
		}
		result, rerr := p.cli.Run(ctx, args)
		if rerr != nil && exitCodeOf(rerr) == exitConfirmationRequired {
			summary := describeCLIAction(args, p.commandHelp(ctx, args))
			pending := &pendingAction{
				ToolName:  toolNameRunLarkCLI,
				Args:      args,
				Preview:   preview,
				Summary:   summary,
				NeedYes:   true,
				CreatedAt: time.Now(),
			}
			return pluginResult{
				Decision:   toolConfirm,
				Content:    "飞书 CLI 要求确认（high-risk-write），尚未执行。已向用户发出确认请求，本轮不要假装已经执行。命令: " + preview,
				Preview:    summary,
				RiskNote:   "\n（飞书 CLI 标记为 high-risk-write）",
				Pending:    pending,
				LogRisk:    "high-risk-write",
				LogPreview: preview,
			}
		}
		if rerr != nil {
			content := "执行失败: " + rerr.Error()
			if hint := invalidBaseTokenHint(rerr.Error()); hint != "" {
				content += "\n\n" + hint
			}
			if help := p.commandHelp(ctx, args); help != "" {
				content += "\n\n这条命令的 --help（CLI 原文，可据此修正参数，不必再单独查）：\n" + help
			}
			return pluginResult{Decision: toolAllow, Content: content, LogRisk: ri.Risk, LogPreview: preview}
		}
		if result == "" {
			result = "（命令执行成功，没有输出）"
		}
		if ri.Risk == "doc" || (!hasDocAffectingFlags(args) && looksLikeDocOutput(result)) {
			p.docs.put(args, result)
		}
		return pluginResult{Decision: toolAllow, Content: result, LogRisk: ri.Risk, LogPreview: preview}
	}
}

func (p *larkCLIPlugin) Resume(ctx context.Context, pending *pendingAction) (string, error) {
	if p.cli == nil {
		return "", errString("未配置飞书 CLI")
	}
	out, err := p.cli.Run(ctx, confirmedArgs(pending))
	if err != nil && exitCodeOf(err) == exitConfirmationRequired && !pending.NeedYes {
		cp := *pending
		cp.NeedYes = true
		out, err = p.cli.Run(ctx, confirmedArgs(&cp))
	}
	return out, err
}

type errString string

func (e errString) Error() string { return string(e) }

func (p *larkCLIPlugin) classify(ctx context.Context, args []string) riskInfo {
	if reason := blockedCategory(args); reason != "" {
		return riskInfo{Decision: toolDeny, Reason: reason}
	}
	path := commandPath(args)
	if hasHelpFlag(args) || (len(path) > 0 && (path[0] == "help" || path[0] == "skills" || path[0] == "schema")) {
		return riskInfo{Decision: toolAllow, Risk: "doc"}
	}
	if len(path) == 0 {
		return riskInfo{Decision: toolAllow, Risk: "doc"}
	}
	if hasDryRunFlag(args) {
		return riskInfo{Decision: toolAllow, Risk: "dry-run"}
	}
	if p.cli == nil {
		return riskInfo{Decision: toolConfirm, Risk: "unknown"}
	}
	key := strings.Join(path, "\x00")
	if p.risks != nil {
		p.risks.mu.Lock()
		ri, ok := p.risks.m[key]
		p.risks.mu.Unlock()
		if ok {
			return ri
		}
	}
	helpArgs := append(append([]string(nil), path...), "--help")
	out, err := p.cli.Run(ctx, helpArgs)
	if err != nil {
		return riskInfo{Decision: toolConfirm, Risk: "unknown"}
	}
	// 判定风险时已经读过这条命令的 --help，顺手记住，模型之后再查时直接用缓存。
	p.docs.put(append(append([]string(nil), path...), "--help"), out)
	ri := riskFromHelp(out)
	if p.risks != nil && ri.Risk != "unknown" {
		p.risks.mu.Lock()
		if len(p.risks.m) > 512 {
			p.risks.m = make(map[string]riskInfo)
		}
		p.risks.m[key] = ri
		p.risks.mu.Unlock()
	}
	return ri
}

const cachedDocNote = "（这份说明之前已经查过，下面直接给出缓存的 CLI 原文。请按它继续，不要再重复查询同一份说明。）\n"

// hasDocAffectingFlags 判断除 --as 外是否还有别的选项。
func hasDocAffectingFlags(args []string) bool {
	for i := 0; i < len(args); i++ {
		if args[i] == "--as" {
			i++
			continue
		}
		if strings.HasPrefix(args[i], "-") && !strings.HasPrefix(args[i], "--as=") {
			return true
		}
	}
	return false
}

// commandHelp 返回命令路径对应的 --help 原文，优先用缓存；只对非说明类调用使用。
func (p *larkCLIPlugin) commandHelp(ctx context.Context, args []string) string {
	path := commandPath(args)
	if p.cli == nil || len(path) == 0 || isDocQuery(args) {
		return ""
	}
	helpArgs := append(append([]string(nil), path...), "--help")
	if cached, ok := p.docs.get(helpArgs); ok {
		return cached
	}
	out, err := p.cli.Run(ctx, helpArgs)
	if err != nil {
		return ""
	}
	p.docs.put(helpArgs, out)
	return out
}

// invalidBaseTokenHint 在多维表格拒绝 base token 时，说明知识库节点要先换成表格自己的 token。
// 不写入任何具体文档或表格 ID。
func invalidBaseTokenHint(errText string) string {
	if !strings.Contains(errText, "param baseToken is invalid") {
		return ""
	}
	return "这个 --base-token 不是多维表格自己的 token。如果它来自知识库节点，先用 wiki +node-get 查看该节点；节点类型是 bitable 时，改用返回结果里的 obj_token 作为 --base-token，不要再用原来的节点 token 重试。"
}
