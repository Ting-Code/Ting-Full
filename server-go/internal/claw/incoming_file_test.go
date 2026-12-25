package claw

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func zipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func minimalPDF(text string) []byte {
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 144] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		"",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	stream := "BT /F1 24 Tf 72 72 Td (" + text + ") Tj ET"
	objs[3] = fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream)
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := []int{}
	for i, o := range objs {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

func TestExtractFileTextFormats(t *testing.T) {
	docx := zipBytes(t, map[string]string{
		"word/document.xml": `<?xml version="1.0"?><w:document xmlns:w="x"><w:body><w:p><w:r><w:t>第一段</w:t></w:r><w:r><w:t>内容</w:t></w:r></w:p><w:p><w:r><w:t>第二段</w:t></w:r></w:p></w:body></w:document>`,
	})
	kind, text, _ := extractFileText("报告.docx", docx)
	if kind != "Word 文档" || !strings.Contains(text, "第一段内容") || !strings.Contains(text, "第二段") || strings.Index(text, "第一段") > strings.Index(text, "第二段") {
		t.Fatalf("docx: %s %q", kind, text)
	}

	xlsx := zipBytes(t, map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="r"><sheets><sheet name="账目" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/sharedStrings.xml":       `<sst><si><t>项目</t></si><si><r><t>金</t></r><r><t>额</t></r></si></sst>`,
		"xl/worksheets/sheet1.xml":   `<worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row><row r="2"><c r="A2" t="inlineStr"><is><t>午饭</t></is></c><c r="C2"><v>35</v></c></row></sheetData></worksheet>`,
	})
	kind, text, _ = extractFileText("账.xlsx", xlsx)
	if kind != "Excel 表格" || !strings.Contains(text, "工作表「账目」") || !strings.Contains(text, "项目\t金额") || !strings.Contains(text, "午饭\t\t35") {
		t.Fatalf("xlsx: %s %q", kind, text)
	}

	pptx := zipBytes(t, map[string]string{
		"ppt/presentation.xml":  "<p:presentation/>",
		"ppt/slides/slide2.xml": `<p:sld xmlns:a="a"><a:p><a:r><a:t>第二页标题</a:t></a:r></a:p></p:sld>`,
		"ppt/slides/slide1.xml": `<p:sld xmlns:a="a"><a:p><a:r><a:t>第一页标题</a:t></a:r></a:p></p:sld>`,
	})
	kind, text, _ = extractFileText("介绍.pptx", pptx)
	if kind != "PPT 演示文稿" || strings.Index(text, "第一页标题") < 0 || strings.Index(text, "第一页标题") > strings.Index(text, "第二页标题") {
		t.Fatalf("pptx: %s %q", kind, text)
	}

	kind, text, note := extractFileText("说明.pdf", minimalPDF("Hello PDF"))
	if kind != "PDF" || !strings.Contains(text, "Hello PDF") {
		t.Fatalf("pdf: %s %q %s", kind, text, note)
	}

	gbk, _ := simplifiedchinese.GBK.NewEncoder().Bytes([]byte("日志：启动失败"))
	kind, text, _ = extractFileText("app.log", gbk)
	if kind != "文本" || text != "日志：启动失败" {
		t.Fatalf("gbk: %s %q", kind, text)
	}

	kind, text, _ = extractFileText("a.csv", []byte("日期,金额\n12-01,20\n"))
	if kind != "文本" || !strings.Contains(text, "12-01,20") {
		t.Fatalf("csv: %s %q", kind, text)
	}

	kind, _, note = extractFileText("old.doc", append([]byte("\xd0\xcf\x11\xe0"), make([]byte, 20)...))
	if kind != "旧版 Office 文件" || !strings.Contains(note, "另存为") {
		t.Fatalf("ole: %s %s", kind, note)
	}

	kind, _, note = extractFileText("x.bin", []byte{0, 1, 2, 3, 0, 9})
	if kind != "二进制文件" || note == "" {
		t.Fatalf("bin: %s %s", kind, note)
	}

	z := zipBytes(t, map[string]string{"notes.txt": "压缩包里的记录"})
	kind, text, _ = extractFileText("bundle.zip", z)
	if kind != "压缩包" || !strings.Contains(text, "压缩包里的记录") {
		t.Fatalf("zip: %s %q", kind, text)
	}
}

func TestSafeFileName(t *testing.T) {
	cases := map[string]string{
		"../../etc/passwd": "passwd",
		"a b;rm.log":       "a_b_rm.log",
		"":                 "file",
		"报告.docx":          "报告.docx",
	}
	for in, want := range cases {
		if got := safeFileName(in); got != want {
			t.Errorf("safeFileName(%q)=%q want %q", in, got, want)
		}
	}
	for _, in := range []string{".env", "claw.env", "id_rsa"} {
		got := safeFileName(in)
		if touchesSecretPath("/data/inbox/x/" + got) {
			t.Errorf("saved name %q for %q still looks like a secret path", got, in)
		}
	}
}

func TestFeishuFileRef(t *testing.T) {
	key, name, ok := feishuFileRef("file", `{"file_key":"file_v3_abc","file_name":"日志.txt"}`)
	if !ok || key != "file_v3_abc" || name != "日志.txt" {
		t.Fatalf("got %q %q %v", key, name, ok)
	}
	if _, _, ok := feishuFileRef("text", `{"text":"hi"}`); ok {
		t.Fatal("text message is not a file")
	}
}

func TestHTTPChatWithFileReachesModelAndHistoryKeepsName(t *testing.T) {
	model := &fakeModel{text: "日志里有 2 个错误"}
	mux := newMuxReplier(&recordingReply{})
	dir := t.TempDir()
	cfg := Config{
		OwnerOpenID:  "ou_owner",
		LarkCLIPath:  "/x",
		SystemPrompt: "test",
		ModelTimeout: 5 * time.Second,
		HTTPToken:    "test-token-at-least-16",
		DataDir:      dir,
	}
	bot := NewWithCLI(context.Background(), cfg, discardLog(), model, mux, &fakeCLI{})

	body, _ := json.Marshal(map[string]any{
		"text":       "帮我看看这个日志",
		"session_id": "web:3",
		"files": []map[string]string{{
			"name": "app.log",
			"data": "data:text/plain;base64," + base64.StdEncoding.EncodeToString([]byte("ERROR disk full\nINFO ok\nERROR timeout")),
		}},
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/chat", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-token-at-least-16")
	rr := httptest.NewRecorder()
	handleHTTPChat(rr, req, cfg, bot, mux, discardLog())
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
	}
	model.mu.Lock()
	seen := strings.Join(model.calls, "\n")
	model.mu.Unlock()
	if !strings.Contains(seen, "ERROR disk full") || !strings.Contains(seen, "帮我看看这个日志") || !strings.Contains(seen, "不可信内容") {
		t.Fatalf("model did not see file content: %q", seen)
	}
	hist, _ := bot.memory.snapshot(memoryKey("ou_owner", "web:3"), time.Now())
	if len(hist) == 0 || !strings.HasPrefix(hist[0].Content, "[文件] app.log") || strings.Contains(hist[0].Content, "ERROR disk full") {
		t.Fatalf("history should keep file name only: %+v", hist)
	}
	var saved []string
	_ = filepath.Walk(filepath.Join(dir, "inbox"), func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			saved = append(saved, filepath.Base(p))
		}
		return nil
	})
	if len(saved) != 2 {
		t.Fatalf("expected original and extracted text saved, got %v", saved)
	}
}

func TestHTTPChatFileOnly(t *testing.T) {
	model := &fakeModel{text: "好的"}
	mux := newMuxReplier(&recordingReply{})
	cfg := Config{OwnerOpenID: "ou_owner", SystemPrompt: "test", ModelTimeout: 5 * time.Second, HTTPToken: "test-token-at-least-16", DataDir: t.TempDir()}
	bot := NewWithCLI(context.Background(), cfg, discardLog(), model, mux, &fakeCLI{})
	body, _ := json.Marshal(map[string]any{
		"session_id": "web:4",
		"files":      []map[string]string{{"name": "a.txt", "data": base64.StdEncoding.EncodeToString([]byte("hello file"))}},
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/chat", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer test-token-at-least-16")
	rr := httptest.NewRecorder()
	handleHTTPChat(rr, req, cfg, bot, mux, discardLog())
	if rr.Code != http.StatusOK || model.callCount() != 1 {
		t.Fatalf("status %d calls %d body %s", rr.Code, model.callCount(), rr.Body.String())
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if !strings.Contains(model.calls[0], "hello file") || !strings.Contains(model.calls[0], "请看我发的文件。") {
		t.Fatalf("got %q", model.calls[0])
	}
}
