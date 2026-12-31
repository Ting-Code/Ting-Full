package httpx

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func decodeHandler() http.Handler {
	return Chain(Handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var req struct {
			Body string `json:"body"`
		}
		if err := Decode(r, &req); err != nil {
			return nil, err
		}
		return len(req.Body), nil
	}), AccessLog(time.Hour))
}

func serve(t *testing.T, h http.Handler, read time.Duration) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: read, WriteTimeout: read + time.Second}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return ln.Addr().String()
}

// slowPut 以每片间隔发送请求体，模拟慢速上传，返回状态行与响应体。
func slowPut(t *testing.T, addr, path, body string, chunk int, gap time.Duration) (string, string) {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fmt.Fprintf(c, "PUT %s HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n", path, len(body))
	for i := 0; i < len(body); i += chunk {
		if _, err := c.Write([]byte(body[i:min(i+chunk, len(body))])); err != nil {
			break
		}
		time.Sleep(gap)
	}
	c.SetReadDeadline(time.Now().Add(10 * time.Second))
	raw, _ := io.ReadAll(c)
	parts := strings.SplitN(string(raw), "\r\n\r\n", 2)
	status := strings.SplitN(parts[0], "\r\n", 2)[0]
	if len(parts) < 2 {
		return status, ""
	}
	return status, parts[1]
}

func TestSlowUploadPastReadTimeoutIsNotBadRequest(t *testing.T) {
	addr := serve(t, decodeHandler(), time.Second)
	body := `{"body":"` + strings.Repeat("a", 1000) + `"}`
	status, resp := slowPut(t, addr, "/api/other", body, 200, 300*time.Millisecond)
	if !strings.Contains(status, "408") {
		t.Fatalf("慢速上传超时应当返回 408，实际 %q %s", status, resp)
	}
	var b struct {
		Msg string `json:"msg"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(resp)), &b)
	if !strings.Contains(b.Msg, "上传超时") {
		t.Fatalf("超时应提示上传超时，实际 %s", resp)
	}
}

func TestDocPathAllowsSlowUpload(t *testing.T) {
	h := Chain(decodeHandler(), ExtendBodyDeadline("/api/doc/", 10*time.Second))
	addr := serve(t, h, time.Second)
	body := `{"body":"` + strings.Repeat("a", 1000) + `"}`
	status, resp := slowPut(t, addr, "/api/doc/docs/1", body, 200, 300*time.Millisecond)
	if !strings.Contains(status, "200") {
		t.Fatalf("文档接口的慢速上传应当成功，实际 %q %s", status, resp)
	}
	status, resp = slowPut(t, addr, "/api/other", body, 200, 300*time.Millisecond)
	if !strings.Contains(status, "408") {
		t.Fatalf("其他路径仍应受统一读取期限限制并返回 408，实际 %q %s", status, resp)
	}
}

func TestMalformedBodyStillBadRequest(t *testing.T) {
	addr := serve(t, decodeHandler(), 5*time.Second)
	status, resp := slowPut(t, addr, "/api/doc/docs/1", "{not json", 100, 0)
	if !strings.Contains(status, "400") || !strings.Contains(resp, "请求参数格式不正确") {
		t.Fatalf("格式错误仍应返回 400，实际 %q %s", status, resp)
	}
}
