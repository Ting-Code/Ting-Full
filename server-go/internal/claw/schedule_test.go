package claw

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestBuildSchedule(t *testing.T) {
	now := time.Date(2026, 12, 24, 17, 0, 0, 0, scheduleLoc)
	j, err := buildSchedule("", "+2m", "", nil, now)
	if err != nil || j.Kind != "once" || !j.NextRun.Equal(now.Add(2*time.Minute)) {
		t.Fatalf("相对时间: %+v %v", j, err)
	}
	j, err = buildSchedule("daily", "", "08:00", nil, now)
	if err != nil || j.Kind != "daily" {
		t.Fatalf("daily: %+v %v", j, err)
	}
	want := time.Date(2026, 12, 25, 8, 0, 0, 0, scheduleLoc)
	if !j.NextRun.Equal(want) {
		t.Fatalf("daily 下次 = %v, want %v", j.NextRun, want)
	}
	// 2026-12-24 是周四；每周一 09:30 的下一次是 12-28。
	j, err = buildSchedule("weekly", "", "09:30", []string{"周一"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if got := j.NextRun.In(scheduleLoc); got.Day() != 28 || got.Hour() != 9 || got.Minute() != 30 {
		t.Fatalf("weekly 下次 = %v", got)
	}
	j, err = buildSchedule("once", "08:30", "", nil, now)
	if err != nil || j.NextRun.In(scheduleLoc).Day() != 25 {
		t.Fatalf("HH:MM 已过应顺延到明天: %+v %v", j, err)
	}
	if _, err := buildSchedule("once", "2026-12-20 08:00", "", nil, now); err == nil {
		t.Fatal("过去的时间应报错")
	}
	if _, err := buildSchedule("once", "blah", "", nil, now); err == nil {
		t.Fatal("无法识别的时间应报错")
	}
}

func TestScheduleStorePersists(t *testing.T) {
	dir := t.TempDir()
	s, err := newScheduleStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	j, err := s.add(scheduleJob{UserID: "u", SessionID: "web:1", Kind: "daily", Hour: 8, NextRun: time.Now().Add(time.Hour), CreatedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	s2, err := newScheduleStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s2.count() != 1 || len(s2.listFor("u")) != 1 || s2.listFor("u")[0].ID != j.ID {
		t.Fatalf("重新加载后任务丢失")
	}
	if _, err := os.Stat(filepath.Join(dir, "schedules.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.cancel("other", "web:1", j.ID); err == nil {
		t.Fatal("别人的任务不能取消")
	}
	if _, err := s2.cancel("u", "web:1", j.ID); err != nil {
		t.Fatal(err)
	}
	s3, _ := newScheduleStore(dir)
	if s3.count() != 0 {
		t.Fatal("取消后应落盘")
	}
}

func TestTakeDueAdvancesAndRemoves(t *testing.T) {
	s, _ := newScheduleStore(t.TempDir())
	now := time.Now()
	once, _ := s.add(scheduleJob{UserID: "u", Kind: "once", NextRun: now.Add(-time.Second)})
	daily, _ := s.add(scheduleJob{UserID: "u", Kind: "daily", Hour: 8, NextRun: now.Add(-time.Second)})
	_, _ = s.add(scheduleJob{UserID: "u", Kind: "daily", Hour: 8, NextRun: now.Add(time.Hour)})
	due := s.takeDue(now)
	if len(due) != 2 {
		t.Fatalf("due = %d", len(due))
	}
	// 认领后仍保留在存储里，避免执行中途重启丢任务。
	if s.count() != 3 {
		t.Fatalf("claim should keep jobs until finish, count=%d", s.count())
	}
	if again := s.takeDue(now); len(again) != 0 {
		t.Fatal("执行中的任务不应重复触发")
	}
	s.finishDue(once.ID, now, true)
	s.finishDue(daily.ID, now, true)
	if s.count() != 2 {
		t.Fatalf("一次性任务成功后应移除, count=%d", s.count())
	}
	if again := s.takeDue(now); len(again) != 0 {
		t.Fatal("刚完成的任务不应立刻再触发")
	}
}

// scheduleModel 按脚本回应；遇到定时触发的提示时按 scheduled 脚本回应，并记录看到的工具结果。
type scheduleModel struct {
	mu        sync.Mutex
	script    []turnResult
	scheduled []turnResult
	toolSeen  []string
	i, si     int
}

func (m *scheduleModel) Complete(_ context.Context, msgs []chatMessage, _ []toolDef) (turnResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, msg := range msgs {
		if msg.Role == "tool" {
			m.toolSeen = append(m.toolSeen, msg.Content)
		}
	}
	isSched := false
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			isSched = strings.HasPrefix(msgs[i].Content, schedulePrefix+"到点执行")
			break
		}
	}
	if isSched {
		if m.si >= len(m.scheduled) {
			return turnResult{Content: "定时结果"}, nil
		}
		tr := m.scheduled[m.si]
		m.si++
		return tr, nil
	}
	if m.i >= len(m.script) {
		return turnResult{Content: "好的"}, nil
	}
	tr := m.script[m.i]
	m.i++
	return tr, nil
}

func call(id, name, args string) turnResult {
	return turnResult{ToolCalls: []toolCall{{ID: id, Type: "function", Function: toolCallFn{Name: name, Arguments: args}}}}
}

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestScheduleCreateViaChatAndListCancel(t *testing.T) {
	dir := t.TempDir()
	model := &scheduleModel{script: []turnResult{
		call("c1", toolNameSchedule, `{"action":"create","repeat":"daily","time":"08:00","instruction":"告诉我天气和待办","title":"早报"}`),
		{Content: "已设好每天 08:00 的早报。"},
		call("c2", toolNameSchedule, `{"action":"list"}`),
		{Content: "列表如上。"},
	}}
	reply := &recordingReply{}
	bot := NewWithCLI(context.Background(), Config{DataDir: dir, ModelTimeout: 5 * time.Second}, quietLog(), model, reply, nil)
	bot.Accept(Message{UserID: "owner", SessionID: "web:7", MessageID: "web_a", ChatType: webChatType, Text: "每天早上告诉我天气和待办", Kind: KindOK})
	jobs := bot.sched.listFor("owner")
	if len(jobs) != 1 || jobs[0].Kind != "daily" || jobs[0].ChatType != webChatType || jobs[0].SessionID != "web:7" {
		t.Fatalf("任务未正确创建: %+v", jobs)
	}
	bot.Accept(Message{UserID: "owner", SessionID: "web:7", MessageID: "web_b", ChatType: webChatType, Text: "看看我的定时任务", Kind: KindOK})
	texts := reply.snapshot()
	if len(texts) != 2 || !strings.Contains(texts[1], "列表如上") {
		t.Fatalf("回复: %v", texts)
	}
	seen := strings.Join(model.toolSeen, "")
	if !strings.Contains(seen, "已创建定时任务") || !strings.Contains(seen, jobs[0].ID) {
		t.Fatalf("工具结果: %s", seen)
	}
	// 取消
	p := newSchedulePlugin(bot)
	ctx := context.WithValue(context.Background(), turnScopeKey{}, &turnScope{msg: Message{UserID: "owner", SessionID: "web:7"}})
	res := p.Handle(ctx, `{"action":"cancel","id":"`+jobs[0].ID+`"}`)
	if !strings.HasPrefix(res.Content, "已取消") || bot.sched.count() != 0 {
		t.Fatalf("取消失败: %s", res.Content)
	}
}

func TestScheduledRunWritesWebHistoryAndBlocksWrites(t *testing.T) {
	dir := t.TempDir()
	model := &scheduleModel{scheduled: []turnResult{
		call("s1", toolNameRunCommand, `{"command":"touch /tmp/claw-sched-should-not-exist"}`),
		call("s2", toolNameSchedule, `{"action":"cancel","id":"all"}`),
		{Content: "今天晴，25 度。"},
	}}
	reply := &recordingReply{}
	bot := NewWithCLI(context.Background(), Config{DataDir: dir, ModelTimeout: 5 * time.Second}, quietLog(), model, reply, nil)
	job, err := bot.sched.add(scheduleJob{UserID: "owner", SessionID: "web:9", ChatType: webChatType, Kind: "once",
		Instruction: "告诉我天气，并新建一个文件", Title: "测试", NextRun: time.Now().Add(-time.Second), CreatedAt: time.Now()})
	_, _ = bot.sched.add(scheduleJob{UserID: "owner", SessionID: "web:9", ChatType: webChatType, Kind: "daily", Hour: 8, Title: "保留",
		Instruction: "x", NextRun: time.Now().Add(time.Hour), CreatedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	bot.runDueSchedules(time.Now())
	if _, err := os.Stat("/tmp/claw-sched-should-not-exist"); err == nil {
		t.Fatal("定时执行不应执行写命令")
	}
	if bot.sched.count() != 1 || bot.sched.listFor("owner")[0].Title != "保留" {
		t.Fatal("定时执行不应取消任务")
	}
	msgs, pending := bot.memory.snapshot(memoryKey("owner", "web:9"), time.Now())
	if pending != nil {
		t.Fatal("定时执行不应登记待确认操作")
	}
	if len(msgs) == 0 {
		t.Fatal("网页会话历史里没有定时结果")
	}
	last := msgs[len(msgs)-1]
	if last.Role != "assistant" || !strings.HasPrefix(last.Content, schedulePrefix+"测试") || !strings.Contains(last.Content, "今天晴") {
		t.Fatalf("历史最后一条: %+v", last)
	}
	if !strings.Contains(last.Content, "需要你确认") || !strings.Contains(last.Content, "touch /tmp/claw-sched-should-not-exist") {
		t.Fatalf("应告诉创建者需要确认的操作: %s", last.Content)
	}
	if len(reply.snapshot()) != 0 {
		t.Fatal("网页任务不应经回复通道发送")
	}
	_ = job
}

func TestScheduledFeishuDeliversToOriginalChat(t *testing.T) {
	model := &scheduleModel{}
	reply := &recordingReply{}
	bot := NewWithCLI(context.Background(), Config{DataDir: t.TempDir(), ModelTimeout: 5 * time.Second}, quietLog(), model, reply, nil)
	_, _ = bot.sched.add(scheduleJob{UserID: "ou_x", SessionID: "oc_chat", MessageID: "om_1", ChatType: "p2p", Kind: "daily", Hour: 8,
		Instruction: "问好", NextRun: time.Now().Add(-time.Second), CreatedAt: time.Now()})
	bot.runDueSchedules(time.Now())
	reply.mu.Lock()
	defer reply.mu.Unlock()
	if len(reply.outs) != 1 || reply.outs[0].ChatID != "oc_chat" || !strings.Contains(reply.outs[0].Text, "定时结果") {
		b, _ := json.Marshal(reply.outs)
		t.Fatalf("飞书投递: %s", b)
	}
	if bot.sched.count() != 1 {
		t.Fatal("每日任务执行后应保留")
	}
}

func TestToolSchemasAreValidJSON(t *testing.T) {
	bot := NewWithCLI(context.Background(), Config{DataDir: t.TempDir()}, quietLog(), &fakeModel{text: "ok"}, &fakeReply{}, nil)
	for _, d := range bot.toolDefinitions() {
		if !json.Valid(d.Function.Parameters) {
			t.Errorf("工具 %s 的参数 schema 不是合法 JSON", d.Function.Name)
		}
	}
	if _, err := json.Marshal(bot.toolDefinitions()); err != nil {
		t.Fatalf("工具定义无法编码: %v", err)
	}
}
