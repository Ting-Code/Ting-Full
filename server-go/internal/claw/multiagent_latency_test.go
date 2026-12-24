package claw

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

// delayModel 在脚本模型外包一层固定延时，模拟一次模型调用的耗时。
type delayModel struct {
	inner completer
	d     time.Duration
}

func (m *delayModel) Complete(ctx context.Context, msgs []chatMessage, tools []toolDef) (turnResult, error) {
	select {
	case <-time.After(m.d):
	case <-ctx.Done():
		return turnResult{}, ctx.Err()
	}
	return m.inner.Complete(ctx, msgs, tools)
}

// TestMultiAgentLatencySimulated 只在 CLAW_LATENCY_SIM=1 时运行：用固定延时的假模型对比开关前后耗时。
func TestMultiAgentLatencySimulated(t *testing.T) {
	if os.Getenv("CLAW_LATENCY_SIM") != "1" {
		t.Skip("simulated latency disabled")
	}
	const d = 300 * time.Millisecond
	cases := []struct {
		name string
		q    string
	}{{"complex", maComplex}, {"simple", maSimple}}
	for _, c := range cases {
		for _, on := range []bool{false, true} {
			var total time.Duration
			const n = 3
			calls := 0
			for i := 0; i < n; i++ {
				inner := &recordingModel{turns: append(maGatherTurns(), turnResult{Content: "整理后的三点总结"})}
				model := &delayModel{inner: inner, d: d}
				reply := &recordingReply{}
				bot := maBot(model, reply, &fakeCLI{out: "项目信息正文", help: testHelp}, on)
				start := time.Now()
				maSend(bot, fmt.Sprintf("om_lat_%s_%v_%d", c.name, on, i), c.q)
				total += time.Since(start)
				calls = len(inner.requests)
			}
			fmt.Printf("SIM %s switch_on=%v model_calls=%d avg_elapsed=%s\n", c.name, on, calls, (total / n).Round(time.Millisecond))
		}
	}
}
