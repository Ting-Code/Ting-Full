package claw

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

// 程序检查「先理解再行动」：真实请求的第一步模型如果直接发起工具调用，
// 且没有在正文里说明理解了什么，就先不执行，给模型一次机会说出用户想要什么、
// 为什么所选操作符合需求，然后再继续。不额外对每条消息单独调用模型；
// 寒暄跳过；剩余时间不够时跳过，按原调用继续。

const intentCheckPrompt = "你刚才直接发起了工具调用，但没有说明你对用户需求的理解。先不要急着执行。" +
	"请先用一两句话说明：用户真正想要什么、怎样才算做完，以及下面这些操作为什么符合这个需求。" +
	"说明后继续处理：如果这些操作合适，就再次发起它们（或改成更合适的操作）；" +
	"如果其实不需要工具，就直接回答用户。不要把说明本身当作给用户的最终回复。" +
	"写入、发送等写操作仍须等用户确认。下面是你刚才准备执行的操作：\n"

// intentCheckMinRemaining 是发起理解检查前要求的最少剩余时间。
const intentCheckMinRemaining = 15 * time.Second

// showsIntentDigest 判断工具调用同一步的正文是否已经体现对需求的理解。
// 除固定措辞外，也接受复述用户请求要点的说明（用字重叠判断），避免只能靠关键词。
func showsIntentDigest(content, userText string) bool {
	t := strings.TrimSpace(content)
	if leakedToolCallText(t) {
		t = strings.TrimSpace(stripToolMarkup(t))
	}
	if utf8.RuneCountInString(t) < 5 {
		return false
	}
	for _, cue := range []string{
		"想要", "想看", "想查", "想知道", "想了解", "希望", "需求", "目的", "目标",
		"你是想", "你想", "用户想", "意思是", "是为了", "为了", "以便", "需要的是", "要的是", "怎样才算",
		"我理解", "先确认", "你是要", "你要的是", "先弄清", "先搞清", "对应的是",
	} {
		if strings.Contains(t, cue) {
			return true
		}
	}
	// 无套话时：正文够长，且与用户请求有足够实义重叠，也算已经理解。
	if utf8.RuneCountInString(t) < 12 {
		return false
	}
	grams := requestGrams(userText)
	if len(grams) == 0 {
		return false
	}
	hit := gramOverlap(t, grams)
	need := 2
	if len(grams) >= 4 {
		need = (len(grams) + 1) / 2
		if need > 4 {
			need = 4
		}
	} else if len(grams) == 1 {
		need = 1
	}
	return hit >= need
}

func intentCheckTimeOK(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
	}
	if dl, ok := ctx.Deadline(); ok && time.Until(dl) < intentCheckMinRemaining {
		return false
	}
	return true
}

// describeProposedCalls 用命令路径描述准备执行的操作，不贴原始参数 JSON。
func describeProposedCalls(calls []toolCall) string {
	var parts []string
	for _, c := range calls {
		label := c.Function.Name
		switch c.Function.Name {
		case toolNameRunLarkCLI:
			if args, err := parseToolArgs(toolNameRunLarkCLI, c.Function.Arguments); err == nil {
				if path := commandPath(args); len(path) > 0 {
					label = "飞书CLI " + strings.Join(path, " ")
				} else {
					label = "飞书CLI"
				}
			} else {
				label = "飞书CLI"
			}
		case toolNameMemory:
			label = "长期记忆"
		}
		parts = append(parts, "- "+truncateRunes(label, 60))
	}
	return strings.Join(parts, "\n")
}

// looksLikeIntentNoteOnly 判断理解检查后的纯文字是否只是内部说明，而不是给用户的回答。
func looksLikeIntentNoteOnly(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return true
	}
	for _, m := range []string{"用户真正想要", "用户想要", "怎样才算做完", "符合这个需求", "符合用户", "我准备", "我将调用", "我会调用"} {
		if strings.Contains(t, m) {
			return true
		}
	}
	return false
}

// checkIntentBeforeTools 在第一步直接调用工具且未体现理解时，给模型一次说明机会。
// 返回：要执行的调用、是否改为直接用文字回复、文字回复内容。
func (b *Bot) checkIntentBeforeTools(ctx context.Context, msgs []chatMessage, tools []toolDef, userText string, turn turnResult) (turnResult, bool) {
	if len(turn.ToolCalls) == 0 || len(tools) == 0 || !needsIntentDigest(userText) || simpleDirectRequest(userText) || showsIntentDigest(turn.Content, userText) {
		return turn, false
	}
	if !intentCheckTimeOK(ctx) {
		b.log.Info("理解检查", "decision", "skip_time")
		return turn, false
	}
	req := append(append([]chatMessage(nil), msgs...),
		chatMessage{Role: "user", Content: intentCheckPrompt + describeProposedCalls(turn.ToolCalls)},
	)
	t2, err := b.model.Complete(ctx, req, tools)
	if err != nil {
		b.log.Info("理解检查", "decision", "keep_original", "err", b.cfg.Redact(err.Error()))
		return turn, false
	}
	if len(t2.ToolCalls) == 0 && leakedToolCallText(t2.Content) {
		if calls, rest, ok := parseLeakedToolCalls(t2.Content); ok {
			t2.ToolCalls, t2.Content = calls, rest
		} else {
			t2.Content = stripToolMarkup(t2.Content)
		}
	}
	if len(t2.ToolCalls) > 0 {
		b.log.Info("理解检查", "decision", "continue_tools", "calls", len(t2.ToolCalls))
		return t2, false
	}
	text := strings.TrimSpace(t2.Content)
	if looksLikeIntentNoteOnly(text) {
		// 只写了说明：按原来的调用继续，说明不发给用户。
		b.log.Info("理解检查", "decision", "note_only_run_original")
		return turn, false
	}
	b.log.Info("理解检查", "decision", "answer_without_tools")
	return turnResult{Content: text}, true
}
