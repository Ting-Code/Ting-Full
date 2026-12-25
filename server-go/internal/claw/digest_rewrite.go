package claw

import (
	"context"
)

// scheduleDigestRewrite 在折叠之后后台改写滚动摘要，不挡住当前回复。
func (b *Bot) scheduleDigestRewrite(key string, gen uint64) {
	if b == nil || b.model == nil || b.memory == nil {
		return
	}
	go b.rewriteDigest(key, gen)
}

func (b *Bot) rewriteDigest(key string, gen uint64) {
	source, ok := b.memory.digestRewriteJob(key, gen)
	if !ok {
		return
	}
	timeout := b.cfg.ModelTimeout
	if timeout <= 0 {
		timeout = defaultModelTimeout
	}
	base := b.base
	if base == nil {
		base = context.Background()
	}
	ctx, cancel := context.WithTimeout(base, timeout)
	defer cancel()
	turn, err := b.model.Complete(ctx, []chatMessage{
		{Role: "system", Content: digestRewritePrompt},
		{Role: "user", Content: source},
	}, nil)
	if err != nil {
		if b.log != nil {
			b.log.Info("会话摘要后台改写失败，保留抽取摘要", "err", err.Error())
		}
		return
	}
	digest, ok := acceptModelDigest(turn.Content)
	if !ok {
		if b.log != nil {
			b.log.Info("会话摘要后台改写结果不合格，保留抽取摘要")
		}
		return
	}
	if !b.memory.applyDigestRewrite(key, gen, digest) && b.log != nil {
		b.log.Info("会话摘要后台改写已过期，未覆盖更新的折叠")
	}
}
