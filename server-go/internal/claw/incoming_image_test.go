package claw

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestChatMessageImageParts(t *testing.T) {
	raw, err := json.Marshal(chatMessage{Role: "user", Content: "这是什么", Images: []string{"data:image/png;base64,abc"}})
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	if !strings.Contains(got, `"type":"image_url"`) || !strings.Contains(got, `"type":"text"`) {
		t.Fatalf("missing parts: %s", got)
	}
	plain, err := json.Marshal(chatMessage{Role: "user", Content: "你好"})
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != `{"role":"user","content":"你好"}` {
		t.Fatalf("plain changed: %s", plain)
	}
}

func TestFeishuImageKeys(t *testing.T) {
	if keys := feishuImageKeys("image", `{"image_key":"img_1"}`); len(keys) != 1 || keys[0] != "img_1" {
		t.Fatalf("image keys %v", keys)
	}
	post := `{"content":[[{"tag":"text","text":"看"},{"tag":"img","image_key":"img_2"}]]}`
	if keys := feishuImageKeys("post", post); len(keys) != 1 || keys[0] != "img_2" {
		t.Fatalf("post keys %v", keys)
	}
}

func TestNormalizeIncomingImage(t *testing.T) {
	png, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	url, ok := normalizeIncomingImage("data:image/png;base64," + base64.StdEncoding.EncodeToString(png))
	if !ok || !strings.HasPrefix(url, "data:image/png;base64,") {
		t.Fatalf("png rejected %v %s", ok, url)
	}
	if _, ok := normalizeIncomingImage(base64.StdEncoding.EncodeToString([]byte("not an image"))); ok {
		t.Fatal("text accepted as image")
	}
}
