package claw

import (
	"context"
	"time"
)

// scheduleDigestRewrite 在折叠之后后台改写滚动摘要，不挡住当前回复。
func (b *Bot) scheduleDigestRewrite(key string, gen uint64) {
	if b == nil || b.model == nil || b.memory == nil {
		return
	}
	go b.rewriteDigest(key, gen)
}

// resumePendingDigestRewrites 启动时继续尚未完成的后台摘要改写。
func (b *Bot) resumePendingDigestRewrites() {
	if b == nil || b.memory == nil {
		return
	}
	jobs := b.memory.pendingDigestJobs()
	for _, j := range jobs {
		b.scheduleDigestRewrite(j.key, j.gen)
	}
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
	if timeout > 45*time.Second {
		timeout = 45 * time.Second
	}
	base := b.base
	if base == nil {
		base = context.Background()
	}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-base.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
		ctx, cancel := context.WithTimeout(base, timeout)
		turn, err := b.model.Complete(ctx, []chatMessage{
			{Role: "system", Content: digestRewritePrompt},
			{Role: "user", Content: source},
		}, nil)
		cancel()
		if err != nil {
			lastErr = err
			continue
		}
		digest, ok := acceptModelDigest(turn.Content)
		if !ok {
			if b.log != nil {
				b.log.Warn("会话摘要后台改写结果不合格，保留抽取摘要")
			}
			return
		}
		if !b.memory.applyDigestRewrite(key, gen, digest) && b.log != nil {
			b.log.Info("会话摘要后台改写已过期，未覆盖更新的折叠")
		}
		return
	}
	if b.log != nil {
		if lastErr != nil {
			b.log.Warn("会话摘要后台改写失败，保留抽取摘要", "err", lastErr.Error())
		} else {
			b.log.Warn("会话摘要后台改写失败，保留抽取摘要")
		}
	}
}
