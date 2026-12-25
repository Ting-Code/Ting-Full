package claw

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPathUnderRootAndResolveDeliver(t *testing.T) {
	dir := t.TempDir()
	work := filepath.Join(dir, "workspace")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	okFile := filepath.Join(work, "report.txt")
	if err := os.WriteFile(okFile, []byte("hello-deliver"), 0o600); err != nil {
		t.Fatal(err)
	}
	bot := New(context.Background(), Config{
		OwnerOpenID:    "ou_owner",
		SystemPrompt:   "test",
		CommandWorkDir: work,
		DataDir:        filepath.Join(dir, "data"),
	}, discardLog(), &fakeModel{text: "ok"}, &fakeReply{})

	scope := &turnScope{msg: Message{UserID: "ou_owner", SessionID: "web:1", ChatType: webChatType}}
	abs, name, err := bot.resolveDeliverPath(scope, "report.txt")
	if err != nil || name != "report.txt" || abs != okFile {
		t.Fatalf("ok path: abs=%q name=%q err=%v", abs, name, err)
	}

	if _, _, err := bot.resolveDeliverPath(scope, "../outside.txt"); err == nil {
		t.Fatal("expected reject traversal")
	}
	secret := filepath.Join(work, ".env")
	_ = os.WriteFile(secret, []byte("K=V"), 0o600)
	if _, _, err := bot.resolveDeliverPath(scope, ".env"); err == nil {
		t.Fatal("expected reject secret name")
	}

	outside := filepath.Join(dir, "outside.txt")
	_ = os.WriteFile(outside, []byte("x"), 0o600)
	if _, _, err := bot.resolveDeliverPath(scope, outside); err == nil {
		t.Fatal("expected reject outside workdir")
	}

	// symlink pointing outside must be rejected
	link := filepath.Join(work, "escape.txt")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := bot.resolveDeliverPath(scope, "escape.txt"); err == nil {
		t.Fatal("expected reject symlink escape")
	}
}

func TestDeliverFileWebStoresAndDownload(t *testing.T) {
	dir := t.TempDir()
	work := filepath.Join(dir, "workspace")
	_ = os.MkdirAll(work, 0o700)
	_ = os.WriteFile(filepath.Join(work, "out.txt"), []byte("payload-42"), 0o600)
	dataDir := filepath.Join(dir, "data")
	bot := New(context.Background(), Config{
		OwnerOpenID:    "ou_owner",
		SystemPrompt:   "test",
		CommandWorkDir: work,
		DataDir:        dataDir,
		HTTPToken:      "token-token-token",
	}, discardLog(), &fakeModel{text: "ok"}, &fakeReply{})

	if bot.lookupTool(toolNameDeliverFile) == nil {
		t.Fatal("deliver_file not registered")
	}

	p := newDeliverFilePlugin(bot)
	ctx := context.WithValue(context.Background(), turnScopeKey{}, &turnScope{
		msg: Message{UserID: "ou_owner", SessionID: "web:9", ChatType: webChatType, MessageID: "web_1"},
	})
	res := p.Handle(ctx, `{"path":"out.txt"}`)
	if res.Decision != toolAllow {
		t.Fatalf("decision=%v content=%s", res.Decision, res.Content)
	}
	scope := scopeFrom(ctx)
	delivered := scope.deliveredList()
	if len(delivered) != 1 || delivered[0].Name != "out.txt" {
		t.Fatalf("delivered=%+v", delivered)
	}
	id := delivered[0].ID

	marked := appendDeliveredMarkers("这是结果", delivered)
	if !strings.Contains(marked, "claw-file:"+id) || !strings.Contains(marked, "out.txt") {
		t.Fatalf("markers: %s", marked)
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/files/"+id+"?session_id=web:9", nil)
	req.Header.Set("Authorization", "Bearer token-token-token")
	req.SetPathValue("id", id)
	w := httptest.NewRecorder()
	handleHTTPOutboundFile(w, req, bot.cfg, bot)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d body %s", w.Code, w.Body.String())
	}
	if got := w.Body.String(); got != "payload-42" {
		t.Fatalf("body %q", got)
	}
	if !strings.Contains(w.Header().Get("Content-Disposition"), "out.txt") {
		t.Fatalf("disposition %q", w.Header().Get("Content-Disposition"))
	}

	// wrong session
	req2 := httptest.NewRequest(http.MethodGet, "/v1/files/"+id+"?session_id=web:8", nil)
	req2.Header.Set("Authorization", "Bearer token-token-token")
	req2.SetPathValue("id", id)
	w2 := httptest.NewRecorder()
	handleHTTPOutboundFile(w2, req2, bot.cfg, bot)
	if w2.Code != http.StatusNotFound {
		t.Fatalf("want 404 got %d", w2.Code)
	}
}

func TestDeliverFileTooManyAndEmpty(t *testing.T) {
	dir := t.TempDir()
	bot := New(context.Background(), Config{
		OwnerOpenID: "ou_owner", SystemPrompt: "test", CommandWorkDir: dir, DataDir: filepath.Join(dir, "d"),
	}, discardLog(), &fakeModel{text: "ok"}, &fakeReply{})
	p := newDeliverFilePlugin(bot)
	ctx := context.WithValue(context.Background(), turnScopeKey{}, &turnScope{
		msg: Message{UserID: "ou_owner", SessionID: "web:1", ChatType: webChatType},
	})
	res := p.Handle(ctx, `{"paths":["a","b","c","d"]}`)
	if res.Decision != toolDeny || !strings.Contains(res.Content, "最多") {
		t.Fatalf("%v %s", res.Decision, res.Content)
	}
	res = p.Handle(ctx, `{}`)
	if res.Decision != toolDeny {
		t.Fatalf("empty args should deny")
	}
}

func TestDeliverFileToolSchemaValid(t *testing.T) {
	bot := New(context.Background(), Config{OwnerOpenID: "ou_owner", SystemPrompt: "test", CommandWorkDir: t.TempDir()}, discardLog(), &fakeModel{}, &fakeReply{})
	for _, d := range bot.toolDefinitions() {
		if d.Function.Name != toolNameDeliverFile {
			continue
		}
		if !json.Valid(d.Function.Parameters) {
			t.Fatalf("invalid params: %s", d.Function.Parameters)
		}
		return
	}
	t.Fatal("deliver_file missing")
}

// silence unused in case of build tags
var _ = io.EOF
