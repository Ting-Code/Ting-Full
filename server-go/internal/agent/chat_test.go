package agent

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// wrapped 模拟 httpx 访问日志里的包装：只通过 Unwrap 暴露底层连接。
type wrapped struct{ http.ResponseWriter }

func (w wrapped) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// TestChatWriteDeadlineOutlivesGlobalWriteTimeout 验证对话接口放宽写出时限后，
// 处理时间超过服务器全局 WriteTimeout 仍能把响应写回。
func TestChatWriteDeadlineOutlivesGlobalWriteTimeout(t *testing.T) {
	const globalWrite = 300 * time.Millisecond
	const slow = 900 * time.Millisecond

	run := func(extend bool) (string, error) {
		srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if extend {
				extendWriteDeadline(wrapped{w}, 5*time.Second)
			}
			time.Sleep(slow)
			_, _ = w.Write([]byte("done"))
		}))
		srv.Config.WriteTimeout = globalWrite
		srv.Start()
		defer srv.Close()
		resp, err := srv.Client().Get(srv.URL)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		return string(b), err
	}

	if body, err := run(false); err == nil && body == "done" {
		t.Fatalf("baseline: global WriteTimeout should cut the slow response, got %q", body)
	}
	body, err := run(true)
	if err != nil || body != "done" {
		t.Fatalf("extended deadline: body %q err %v", body, err)
	}
}

func TestChatWriteTimeoutCoversProxyWait(t *testing.T) {
	if chatWriteTimeout <= proxyTimeout || proxyTimeout != 180*time.Second {
		t.Fatalf("chatWriteTimeout %v proxyTimeout %v", chatWriteTimeout, proxyTimeout)
	}
}
