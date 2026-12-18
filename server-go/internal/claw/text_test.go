package claw

import (
	"strings"
	"testing"
)

func TestExtractTextAndMentions(t *testing.T) {
	kind, text := Extract("text", `{"text":"@_user_1 你好"}`, []Mention{{Key: "@_user_1", Name: "机器人"}})
	if kind != KindOK || text != "@机器人 你好" {
		t.Fatalf("%v %q", kind, text)
	}

	kind, text = Extract("post", `{"title":"题目","content":[[{"tag":"text","text":"第一行"},{"tag":"at","user_name":"小明"}],[{"tag":"img","image_key":"img_x"}]]}`, nil)
	if kind != KindOK || text != "题目\n第一行@小明" {
		t.Fatalf("%v %q", kind, text)
	}

	kind, text = Extract("post", `{"zh_cn":{"content":[[{"tag":"text","text":"中文"}]]}}`, nil)
	if kind != KindOK || text != "中文" {
		t.Fatalf("%v %q", kind, text)
	}
}

func TestExtractRejectsNonText(t *testing.T) {
	cases := []struct {
		typ, content string
		want         TextKind
	}{
		{"image", `{"image_key":"img_x"}`, KindUnsupported},
		{"text", `{"text":"  "}`, KindEmpty},
		{"text", `{`, KindUnsupported},
		{"post", `{"content":[[{"tag":"img","image_key":"img_x"}]]}`, KindUnsupported},
		{"sticker", `{}`, KindUnsupported},
	}
	for _, tc := range cases {
		kind, text := Extract(tc.typ, tc.content, nil)
		if kind != tc.want || text != "" {
			t.Fatalf("%s %s -> %v %q", tc.typ, tc.content, kind, text)
		}
	}

	long := strings.Repeat("字", maxInputRunes+1)
	kind, _ := Extract("text", `{"text":"`+long+`"}`, nil)
	if kind != KindTooLong {
		t.Fatalf("long: %v", kind)
	}
}

func TestTruncateRunes(t *testing.T) {
	got := truncateRunes(strings.Repeat("字", maxReplyRunes+10), maxReplyRunes)
	if len([]rune(got)) != maxReplyRunes {
		t.Fatalf("len %d", len([]rune(got)))
	}
	if !strings.HasSuffix(got, "（回复过长，已截断）") {
		t.Fatal(got[len(got)-40:])
	}
}
