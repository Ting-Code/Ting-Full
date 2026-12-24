package claw

import (
	"context"
	"strings"
	"testing"
)

func TestPrepareFeishuImagesLeavesPlainText(t *testing.T) {
	f := &feishuReply{}
	in := "普通回复，没有图片。"
	if got := f.prepareFeishuImages(context.Background(), in); got != in {
		t.Fatalf("got %q", got)
	}
}

func TestPrepareFeishuImagesFallsBackWhenDownloadFails(t *testing.T) {
	f := &feishuReply{}
	got := f.prepareFeishuImages(context.Background(), "看这张 ![示意图](http://127.0.0.1/a.png)")
	if strings.Contains(got, "![") {
		t.Fatalf("failed image should not stay as markdown image: %q", got)
	}
	if !strings.Contains(got, "示意图") || !strings.Contains(got, "http://127.0.0.1/a.png") {
		t.Fatalf("fallback should keep alt and url: %q", got)
	}
}

func TestRejectPrivateImageHost(t *testing.T) {
	if err := rejectPrivateHost("127.0.0.1"); err == nil {
		t.Fatal("loopback should be rejected")
	}
	if err := rejectPrivateHost("localhost"); err == nil {
		t.Fatal("localhost should be rejected")
	}
}
