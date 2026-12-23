package claw

import (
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
