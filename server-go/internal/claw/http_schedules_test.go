package claw

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHTTPSchedulesFiltersByWebSession(t *testing.T) {
	cfg := Config{OwnerOpenID: "ou_owner", HTTPToken: "test-token-at-least-16"}
	bot := NewWithCLI(context.Background(), Config{DataDir: t.TempDir(), OwnerOpenID: "ou_owner"}, quietLog(), &fakeModel{text: "ok"}, &fakeReply{}, nil)
	now := time.Now()
	_, _ = bot.sched.add(scheduleJob{UserID: "ou_owner", SessionID: "web:9", ChatType: webChatType, Kind: "daily", Hour: 8, Title: "我的早报", Instruction: "天气", NextRun: now.Add(time.Hour), CreatedAt: now})
	_, _ = bot.sched.add(scheduleJob{UserID: "ou_owner", SessionID: "web:10", ChatType: webChatType, Kind: "once", Title: "别人的任务", Instruction: "x", NextRun: now.Add(time.Hour), CreatedAt: now})
	_, _ = bot.sched.add(scheduleJob{UserID: "ou_owner", SessionID: "oc_feishu", ChatType: "p2p", Kind: "once", Title: "飞书任务", Instruction: "x", NextRun: now.Add(time.Hour), CreatedAt: now})

	get := func(query, auth string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/v1/schedules"+query, nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		rr := httptest.NewRecorder()
		handleHTTPSchedules(rr, req, cfg, bot)
		return rr
	}
	if rr := get("?session_id=web:9", ""); rr.Code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", rr.Code)
	}
	if rr := get("?session_id=oc_feishu", "Bearer test-token-at-least-16"); rr.Code != http.StatusBadRequest {
		t.Fatalf("feishu session should be rejected: %d", rr.Code)
	}
	rr := get("?session_id=web:9", "Bearer test-token-at-least-16")
	var got httpSchedulesResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if rr.Code != http.StatusOK || len(got.Schedules) != 1 || got.Schedules[0].Title != "我的早报" || got.Schedules[0].When != "每天 08:00" {
		t.Fatalf("schedules %d %#v", rr.Code, got)
	}
	if strings.Contains(rr.Body.String(), "别人的任务") || strings.Contains(rr.Body.String(), "飞书任务") {
		t.Fatal("不应返回其他会话的任务")
	}
	rr = get("?session_id=web:11", "Bearer test-token-at-least-16")
	var empty httpSchedulesResponse
	_ = json.Unmarshal(rr.Body.Bytes(), &empty)
	if rr.Code != http.StatusOK || empty.Schedules == nil || len(empty.Schedules) != 0 {
		t.Fatalf("empty %d %s", rr.Code, rr.Body.String())
	}
}
