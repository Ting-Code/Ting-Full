package claw

import (
	"context"
	"strings"
	"sync"
)

// riskInfo 是按飞书 CLI 文档判断出的风险。
type riskInfo struct {
	Decision toolDecision
	Risk     string // read | write | high-risk-write | unknown | doc
	Reason   string // 拒绝原因
	NeedYes  bool   // high-risk-write，用户确认后需要追加 --yes
}

type riskCache struct {
	mu sync.Mutex
	m  map[string]riskInfo
}

func newRiskCache() *riskCache { return &riskCache{m: make(map[string]riskInfo)} }

// classify 依据 CLI 自己的 --help 输出（Risk: read | write | high-risk-write）判断。
// 规则：
//   - 按类别拦截 auth/config/profile/update/裸 api（只看帮助除外）；
//   - 查看帮助（--help/-h、help）、skills、schema 属于读文档，直接执行；
//   - --dry-run 只预览请求，不执行，直接执行；
//   - read 直接执行；write、high-risk-write 需要用户确认；
//   - 读不到 Risk 时，如果命令本身只是打印帮助（分组命令）按读处理，否则按需要确认处理。
func (b *Bot) classify(ctx context.Context, args []string) riskInfo {
	if reason := blockedCategory(args); reason != "" {
		return riskInfo{Decision: toolDeny, Reason: reason}
	}
	path := commandPath(args)
	if hasHelpFlag(args) || (len(path) > 0 && (path[0] == "help" || path[0] == "skills" || path[0] == "schema")) {
		return riskInfo{Decision: toolAllow, Risk: "doc"}
	}
	if len(path) == 0 {
		// 只有选项，例如 --version，CLI 只打印信息。
		return riskInfo{Decision: toolAllow, Risk: "doc"}
	}
	if hasDryRunFlag(args) {
		return riskInfo{Decision: toolAllow, Risk: "dry-run"}
	}
	if b.cli == nil {
		return riskInfo{Decision: toolConfirm, Risk: "unknown"}
	}
	key := strings.Join(path, "\x00")
	if b.risks != nil {
		b.risks.mu.Lock()
		ri, ok := b.risks.m[key]
		b.risks.mu.Unlock()
		if ok {
			return ri
		}
	}
	helpArgs := append(append([]string(nil), path...), "--help")
	out, err := b.cli.Run(ctx, helpArgs)
	if err != nil {
		// 帮助读取失败不缓存，按需要确认处理。
		return riskInfo{Decision: toolConfirm, Risk: "unknown"}
	}
	ri := riskFromHelp(out)
	if b.risks != nil && ri.Risk != "unknown" {
		b.risks.mu.Lock()
		if len(b.risks.m) > 512 {
			b.risks.m = make(map[string]riskInfo)
		}
		b.risks.m[key] = ri
		b.risks.mu.Unlock()
	}
	return ri
}

func riskFromHelp(help string) riskInfo {
	switch parseRisk(help) {
	case "read":
		return riskInfo{Decision: toolAllow, Risk: "read"}
	case "write":
		return riskInfo{Decision: toolConfirm, Risk: "write"}
	case "high-risk-write":
		return riskInfo{Decision: toolConfirm, Risk: "high-risk-write", NeedYes: true}
	default:
		if strings.Contains(help, "Available Commands:") || strings.Contains(help, "AGENT QUICKSTART") {
			// 分组命令或顶层帮助：执行它只会打印帮助。
			return riskInfo{Decision: toolAllow, Risk: "doc"}
		}
		return riskInfo{Decision: toolConfirm, Risk: "unknown"}
	}
}

// confirmedArgs 返回用户确认后真正执行的参数。只有 high-risk-write 才追加 --yes。
func confirmedArgs(p *pendingAction) []string {
	args := append([]string(nil), p.Args...)
	if !p.NeedYes {
		return args
	}
	for _, a := range args {
		if isYesFlag(a) {
			return args
		}
	}
	return append(args, "--yes")
}
