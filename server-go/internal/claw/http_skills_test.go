package claw

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPSkillsListsCurrentUserOnly(t *testing.T) {
	cfg := Config{OwnerOpenID: "ou_owner", HTTPToken: "test-token-at-least-16", DataDir: t.TempDir()}
	bot := New(context.Background(), cfg, quietLog(), &fakeModel{text: "ok"}, &fakeReply{})
	if _, err := bot.skills.Save("ou_owner", "早报流程", "每天整理早报", "1. 查天气\n2. 发摘要"); err != nil {
		t.Fatal(err)
	}
	if _, err := bot.skills.Save("ou_other", "别人的", "不该看到", "x"); err != nil {
		t.Fatal(err)
	}

	get := func(query, auth string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/v1/skills"+query, nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		rr := httptest.NewRecorder()
		handleHTTPSkills(rr, req, cfg, bot)
		return rr
	}
	if rr := get("?session_id=web:9", ""); rr.Code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", rr.Code)
	}
	if rr := get("?session_id=oc_feishu", "Bearer test-token-at-least-16"); rr.Code != http.StatusBadRequest {
		t.Fatalf("feishu session should be rejected: %d", rr.Code)
	}
	rr := get("?session_id=web:9", "Bearer test-token-at-least-16")
	var got httpSkillsResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if rr.Code != http.StatusOK || len(got.Skills) != 1 || got.Skills[0].Name != "早报流程" || got.Skills[0].Summary != "每天整理早报" {
		t.Fatalf("skills %d %#v body=%s", rr.Code, got, rr.Body.String())
	}
	if strings.Contains(rr.Body.String(), "别人的") || strings.Contains(rr.Body.String(), "1. 查天气") {
		t.Fatal("不应返回其他用户技能或步骤全文")
	}
}
