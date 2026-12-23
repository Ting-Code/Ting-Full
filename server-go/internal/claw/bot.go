package claw

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

const (
	replyUnsupported         = "这一版只接收文字消息。"
	replyEmpty               = "没有读到文字，请发文本。"
	replyTooLong             = "这条消息太长了，请缩短后再发。"
	replyBusy                = "上一条还在处理，请稍后再发。"
	replyModelFail           = "模型暂时没有回应，请稍后再试。"
	replyModelEmpty          = "模型没有返回文字。"
	replyToolRoundsExhausted = "这次需要的查询步骤太多，还没有得到最终结果。我先停在这里，可以把问题拆小一点后再交给我处理。"
	replyConfirmAsk          = "需要你确认后才会执行：\n%s\n\n回复「确认」继续，回复「取消」放弃。"
	replyConfirmOK           = "已执行：\n%s\n\n结果：\n%s"
	replyConfirmFail         = "确认后执行失败：\n%s\n\n原因：%s"
	replyCancelled           = "已取消刚才的操作。"
	replyNoPending           = "当前没有等待确认的操作。"
)

type completer interface {
	Complete(ctx context.Context, messages []chatMessage, tools []toolDef) (turnResult, error)
}

// Bot 是个人云助理的运行时：对话、记忆、模型循环与确认规则在核心；
// 飞书等渠道只负责把 Message 送进来，CLI 等执行能力以 toolPlugin 挂接。
type Bot struct {
	log    *slog.Logger
	cfg    Config
	model  completer
	reply  replier
	tools  []toolPlugin
	memory *memoryStore
	long   *longMemory
	risks  *riskCache
	docs   *docCache
	dedup  *deduper
	sem    chan struct{}
	base   context.Context
	wg     sync.WaitGroup
}

func New(base context.Context, cfg Config, log *slog.Logger, model completer, reply replier) *Bot {
	return NewWithCLI(base, cfg, log, model, reply, newLarkCLI(cfg))
}

func NewWithCLI(base context.Context, cfg Config, log *slog.Logger, model completer, reply replier, cli cliRunner) *Bot {
	if base == nil {
		base = context.Background()
	}
	if log == nil {
		log = slog.Default()
	}
	if cfg.ModelTimeout <= 0 {
		cfg.ModelTimeout = defaultModelTimeout
	}
	if cfg.ToolMaxRounds <= 0 {
		cfg.ToolMaxRounds = defaultMaxRounds
	}
	mem := newMemoryStore()
	var long *longMemory
	if cfg.DataDir != "" {
		if m, err := newPersistentMemoryStore(cfg.DataDir); err != nil {
			log.Warn("对话记录目录不可写，改为只放内存", "dir", cfg.DataDir, "err", err.Error())
		} else {
			mem = m
		}
		if l, err := newLongMemory(cfg.DataDir); err != nil {
			log.Warn("长期记忆目录不可写，改为只放内存", "dir", cfg.DataDir, "err", err.Error())
			long, _ = newLongMemory("")
		} else {
			long = l
		}
	} else {
		long, _ = newLongMemory("")
	}
	b := &Bot{
		log:    log,
		cfg:    cfg,
		model:  model,
		reply:  reply,
		memory: mem,
		long:   long,
		risks:  newRiskCache(),
		dedup:  newDeduper(10 * time.Minute),
		sem:    make(chan struct{}, 1),
		base:   base,
	}
	b.registerDefaultTools(cli)
	return b
}

// Wait 等到已经收下的消息处理完。
func (b *Bot) Wait() { b.wg.Wait() }

func (b *Bot) runTurn(ctx context.Context, key, userText string, now time.Time) (string, error) {
	hist, _ := b.memory.snapshot(key, now)
	msgs := make([]chatMessage, 0, len(hist)+2+b.cfg.ToolMaxRounds*4)
	// 文档查找说明在挂了飞书 CLI 时附上；其它渠道/工具不硬塞飞书专用说明。
	sys := b.cfg.SystemPrompt
	if b.lookupTool(toolNameRunLarkCLI) != nil {
		sys += "\n\n" + docLookupPrompt
		if b.docs != nil {
			if notes := b.docs.notes(); notes != "" {
				sys += "\n\n" + notes
			}
		}
	}
	if notes := b.long.Read(userIDFromKey(key)); notes != "" {
		sys += "\n\n当前用户的长期记忆：\n" + notes +
			"\n（长期记忆只作参考。涉及能否读取、有没有权限这类说法时，以这次实际调用工具的结果为准。）"
	} else {
		sys += "\n\n当前用户还没有长期记忆。"
	}
	// G3.5：仅多步请求追加短计划提示，单步不规划。
	if needsShortPlan(userText) {
		sys += "\n\n" + shortPlanPrompt
	}
	msgs = append(msgs, chatMessage{Role: "system", Content: sys})
	for _, h := range hist {
		// 旧记录里可能存着之前漏出去的工具调用标记，不要再喂给模型。
		if h.Role == "assistant" && leakedToolCallText(h.Content) {
			h.Content = stripToolMarkup(h.Content)
			if h.Content == "" {
				h.Content = leakedCallNotice
			}
		}
		msgs = append(msgs, h)
	}
	msgs = append(msgs, chatMessage{Role: "user", Content: userText})

	tools := b.toolsForModel()
	withTools := len(tools) > 0
	rounds := b.cfg.ToolMaxRounds
	if rounds <= 0 {
		rounds = defaultMaxRounds
	}

	var final string
	retried := false
	finished := false
	// recoverLeaked 处理模型把工具调用标记写进正文的情况：能解析就转成结构化调用执行；
	// 解析不了就提醒模型重试一次；仍不行就去掉标记，避免把标记发给用户。
	recoverLeaked := func(turn turnResult) turnResult {
		if len(turn.ToolCalls) != 0 || !leakedToolCallText(turn.Content) {
			return turn
		}
		calls, rest, ok := parseLeakedToolCalls(turn.Content)
		if ok && withTools {
			b.log.Info("模型把工具调用写进了正文，已解析后执行", "calls", len(calls))
			turn.ToolCalls, turn.Content = calls, rest
			return turn
		}
		if !retried {
			// 解析不出可执行的调用：重试一次，提醒模型用正式的工具调用。
			retried = true
			b.log.Info("模型把工具调用标记写进了正文且无法解析，重试一次")
			retry := append(append([]chatMessage(nil), msgs...), chatMessage{Role: "user", Content: retryToolMarkupNote})
			if t2, err2 := b.model.Complete(ctx, retry, tools); err2 == nil {
				turn = t2
				if len(turn.ToolCalls) == 0 && leakedToolCallText(turn.Content) {
					if c2, r2, ok2 := parseLeakedToolCalls(turn.Content); ok2 && withTools {
						turn.ToolCalls, turn.Content = c2, r2
					}
				}
			}
		}
		if len(turn.ToolCalls) == 0 {
			turn.Content = stripToolMarkup(turn.Content)
			if strings.TrimSpace(turn.Content) == "" {
				turn.Content = leakedCallNotice
			}
		}
		return turn
	}
	// 工具轮数用完但模型仍要调用工具时，不再关掉 tools 去要“纯文本总结”：
	// 关掉 tools 后模型只能把调用写成正文标记，标记会被丢掉并换成提示语。
	// 改为继续带 tools 多给同样多的轮数。
	limit := rounds
	extended := false
	for round := 0; round < limit; round++ {
		turn, err := b.model.Complete(ctx, msgs, tools)
		if err != nil {
			return "", err
		}
		turn = recoverLeaked(turn)
		if len(turn.ToolCalls) == 0 {
			b.log.Info("模型回合", "round", round+1, "tool_calls", 0, "reply_chars", len([]rune(strings.TrimSpace(turn.Content))))
			final = turn.Content
			finished = true
			break
		}

		names := make([]string, 0, len(turn.ToolCalls))
		for _, c := range turn.ToolCalls {
			names = append(names, c.Function.Name)
		}
		b.log.Info("模型回合", "round", round+1, "tool_calls", len(turn.ToolCalls), "tools", strings.Join(names, ","))

		msgs = append(msgs, chatMessage{Role: "assistant", Content: turn.Content, ToolCalls: turn.ToolCalls})
		stop, confirmPreview, toolMsgs, err := b.applyToolCalls(ctx, key, now, turn.ToolCalls)
		if err != nil {
			return "", err
		}
		msgs = append(msgs, toolMsgs...)
		if stop {
			if confirmPreview != "" {
				final = confirmPreview
			} else if strings.TrimSpace(turn.Content) != "" {
				final = turn.Content
			} else {
				final = replyModelEmpty
			}
			finished = true
			break
		}
		if round == limit-1 && !extended && withTools {
			extended = true
			limit += rounds
			b.log.Info("工具轮数用完但模型仍要调用工具，继续带工具处理", "extra_rounds", rounds)
		}
	}
	if !finished {
		// 延续轮数也用完了：再问一次（仍带 tools），把写进正文的调用解析出来执行。
		b.log.Info("工具轮次用尽，继续带工具再问一次", "rounds", limit)
		turn2, err := b.model.Complete(ctx, msgs, tools)
		if err != nil {
			return "", err
		}
		turn2 = recoverLeaked(turn2)
		if len(turn2.ToolCalls) > 0 {
			stop, confirmPreview, _, err := b.applyToolCalls(ctx, key, now, turn2.ToolCalls)
			if err != nil {
				return "", err
			}
			if stop && confirmPreview != "" {
				final = confirmPreview
			} else {
				final = replyToolRoundsExhausted
			}
		} else {
			final = turn2.Content
		}
	}

	final = strings.TrimSpace(final)
	if leakedToolCallText(final) {
		final = stripToolMarkup(final)
		if final == "" {
			final = leakedCallNotice
		}
	}
	// G3.2：只在空答、工具调用失败提示、轮数用尽时，最多再做一轮批评再答。
	final, _, notes := b.reflect(ctx, key, now, msgs, final, tools)
	stored := truncateRunes(final, 1000)
	if len(notes) > 0 {
		// 反思中真正执行过的工具结果写进历史，下一轮用户回复「确认」或追问时模型能看到。
		stored = truncateRunes(final+"\n（上一轮工具返回："+strings.Join(notes, "；")+"）", 1600)
	}
	// 只把用户话与最终助手回复写入短历史，避免把 tool 明细撑爆内存。
	b.memory.append(key, now,
		chatMessage{Role: "user", Content: userText},
		chatMessage{Role: "assistant", Content: stored},
	)
	return final, nil
}

func (b *Bot) toolsForModel() []toolDef {
	if !b.toolsEnabled() {
		return nil
	}
	return b.toolDefinitions()
}

func (b *Bot) applyToolCalls(ctx context.Context, key string, now time.Time, calls []toolCall) (stop bool, confirmPreview string, out []chatMessage, err error) {
	out = make([]chatMessage, 0, len(calls))
	toolMsg := func(id, content string) chatMessage {
		return chatMessage{Role: "tool", ToolCallID: id, Content: redactSecrets(content)}
	}
	for _, call := range calls {
		name := call.Function.Name
		if name == toolNameMemory {
			b.log.Info("工具", "name", toolNameMemory, "decision", "run")
			if mp, ok := b.lookupTool(toolNameMemory).(*memoryPlugin); ok && mp != nil {
				res := mp.HandleForUser(userIDFromKey(key), call.Function.Arguments)
				out = append(out, toolMsg(call.ID, res.Content))
			} else {
				out = append(out, toolMsg(call.ID, "长期记忆工具不可用"))
			}
			continue
		}
		p := b.lookupTool(name)
		if p == nil {
			b.log.Info("工具", "name", name, "decision", "deny", "reason", "unknown_tool")
			out = append(out, toolMsg(call.ID, unknownToolResult(name).Content))
			continue
		}
		res := p.Handle(ctx, call.Function.Arguments)
		switch res.Decision {
		case toolDeny:
			b.log.Info("工具", "name", name, "decision", "deny", "reason", res.LogReason, "cmd", res.LogPreview)
			out = append(out, toolMsg(call.ID, res.Content))
		case toolConfirm:
			b.log.Info("工具", "name", name, "decision", "confirm", "risk", res.LogRisk, "cmd", res.LogPreview)
			if res.Pending != nil {
				b.memory.setPending(key, now, res.Pending)
			}
			confirmPreview = fmt.Sprintf(replyConfirmAsk, res.Preview+res.RiskNote)
			out = append(out, toolMsg(call.ID, res.Content))
			stop = true
			return stop, confirmPreview, out, nil
		default:
			b.log.Info("工具", "name", name, "decision", "run", "risk", res.LogRisk, "cmd", res.LogPreview)
			out = append(out, toolMsg(call.ID, res.Content))
		}
	}
	return false, "", out, nil
}

func riskNote(ri riskInfo) string {
	switch ri.Risk {
	case "high-risk-write":
		return "\n（飞书 CLI 标记为 high-risk-write）"
	case "write":
		return "\n（飞书 CLI 标记为 write）"
	case "unknown":
		return "\n（未能从飞书 CLI 帮助中确认风险等级，按需要确认处理）"
	}
	return ""
}

func userIDFromKey(key string) string {
	if i := strings.Index(key, "\x1f"); i >= 0 {
		return key[:i]
	}
	return key
}
