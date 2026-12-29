package claw

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"
)

// 通用定时任务：一类通用能力（到点让助理自己去做一件事，再把结果发回原对话），
// 不为某一种提醒（天气、待办等）单独做工具。
// 时间一律按 Asia/Singapore 解释和显示。

const (
	scheduleTick       = 10 * time.Second
	maxSchedulesTotal  = 50
	maxSchedulesPerOwn = 20
	maxScheduleInstr   = 2000
	// scheduleCatchUp 是重启后补跑错过任务的最长时间；更早错过的重复任务直接顺延到下一次。
	scheduleCatchUp = 24 * time.Hour
	schedulePrefix  = "【定时任务】"
)

var scheduleLoc = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		return time.FixedZone("SGT", 8*3600)
	}
	return loc
}()

type scheduleJob struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	SessionID   string    `json:"session_id"`
	MessageID   string    `json:"message_id,omitempty"`
	ChatType    string    `json:"chat_type,omitempty"`
	Title       string    `json:"title,omitempty"`
	Instruction string    `json:"instruction"`
	Kind        string    `json:"kind"`               // once / daily / weekly
	Weekdays    []int     `json:"weekdays,omitempty"` // weekly：1=周一 … 7=周日
	At          time.Time `json:"at"`                 // once：执行时刻
	Hour        int       `json:"hour"`
	Minute      int       `json:"minute"`
	NextRun     time.Time `json:"next_run"`
	CreatedAt   time.Time `json:"created_at"`
	LastRun     time.Time `json:"last_run,omitempty"`
	Runs        int       `json:"runs,omitempty"`
	Failures    int       `json:"failures,omitempty"`
	ClaimedAt   time.Time `json:"claimed_at,omitempty"`
	Running     bool      `json:"running,omitempty"`
}

func (j scheduleJob) ownerKey() string { return memoryKey(j.UserID, j.SessionID) }

func (j scheduleJob) whenText() string {
	switch j.Kind {
	case "daily":
		return fmt.Sprintf("每天 %02d:%02d", j.Hour, j.Minute)
	case "weekly":
		names := []string{"", "周一", "周二", "周三", "周四", "周五", "周六", "周日"}
		var parts []string
		for _, d := range j.Weekdays {
			if d >= 1 && d <= 7 {
				parts = append(parts, names[d])
			}
		}
		return "每" + strings.Join(parts, "、") + fmt.Sprintf(" %02d:%02d", j.Hour, j.Minute)
	default:
		return "一次性 " + j.At.In(scheduleLoc).Format("2006-01-02 15:04")
	}
}

func (j scheduleJob) describe() string {
	title := strings.TrimSpace(j.Title)
	if title == "" {
		title = truncateRunes(strings.TrimSpace(j.Instruction), 40)
	}
	return fmt.Sprintf("%s | %s | 下次 %s | %s", j.ID, j.whenText(),
		j.NextRun.In(scheduleLoc).Format("2006-01-02 15:04"), title)
}

// nextAfter 计算重复任务在 after 之后的下一次执行时间。
func (j scheduleJob) nextAfter(after time.Time) time.Time {
	a := after.In(scheduleLoc)
	for i := 0; i < 8; i++ {
		cand := time.Date(a.Year(), a.Month(), a.Day()+i, j.Hour, j.Minute, 0, 0, scheduleLoc)
		if !cand.After(a) {
			continue
		}
		if j.Kind == "weekly" {
			wd := int(cand.Weekday())
			if wd == 0 {
				wd = 7
			}
			ok := false
			for _, d := range j.Weekdays {
				if d == wd {
					ok = true
				}
			}
			if !ok {
				continue
			}
		}
		return cand
	}
	return a.Add(24 * time.Hour)
}

type scheduleStore struct {
	mu   sync.Mutex
	path string
	jobs map[string]*scheduleJob
}

func newScheduleStore(dataDir string) (*scheduleStore, error) {
	s := &scheduleStore{jobs: map[string]*scheduleJob{}}
	if strings.TrimSpace(dataDir) == "" {
		return s, nil
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("定时任务目录不可用: %w", err)
	}
	s.path = filepath.Join(dataDir, "schedules.json")
	b, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, fmt.Errorf("定时任务文件读取失败: %w", err)
	}
	var list []*scheduleJob
	if err := json.Unmarshal(b, &list); err != nil {
		// 文件损坏时不要静默改成空内存表，避免下次保存覆盖坏文件。
		return nil, fmt.Errorf("定时任务文件无法解析（请检查或修复 %s）: %w", s.path, err)
	}
	for _, j := range list {
		if j != nil && j.ID != "" {
			s.jobs[j.ID] = j
		}
	}
	return s, nil
}

func (s *scheduleStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	list := make([]*scheduleJob, 0, len(s.jobs))
	for _, j := range s.jobs {
		list = append(list, j)
	}
	sort.Slice(list, func(i, k int) bool { return list[i].CreatedAt.Before(list[k].CreatedAt) })
	b, err := json.MarshalIndent(list, "", " ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func newScheduleID(existing map[string]*scheduleJob) string {
	for {
		var b [3]byte
		_, _ = rand.Read(b[:])
		id := "t" + hex.EncodeToString(b[:])
		if _, ok := existing[id]; !ok {
			return id
		}
	}
}

func (s *scheduleStore) add(j scheduleJob) (scheduleJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.jobs) >= maxSchedulesTotal {
		return j, fmt.Errorf("定时任务总数已达上限 %d，请先取消一些", maxSchedulesTotal)
	}
	own := 0
	for _, e := range s.jobs {
		if e.UserID == j.UserID {
			own++
		}
	}
	if own >= maxSchedulesPerOwn {
		return j, fmt.Errorf("你的定时任务已达上限 %d，请先取消一些", maxSchedulesPerOwn)
	}
	j.ID = newScheduleID(s.jobs)
	cp := j
	s.jobs[j.ID] = &cp
	if err := s.saveLocked(); err != nil {
		delete(s.jobs, j.ID)
		return j, fmt.Errorf("保存定时任务失败: %v", err)
	}
	return j, nil
}

func (s *scheduleStore) listFor(userID string) []scheduleJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []scheduleJob
	for _, j := range s.jobs {
		if j.UserID == userID {
			out = append(out, *j)
		}
	}
	sort.Slice(out, func(i, k int) bool { return out[i].NextRun.Before(out[k].NextRun) })
	return out
}

func (s *scheduleStore) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.jobs)
}

// cancel 取消同一用户的任务。ref 可以是任务 ID，或 "all" 表示该会话创建的全部任务。
func (s *scheduleStore) cancel(userID, sessionID, ref string) ([]scheduleJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ref = strings.TrimSpace(ref)
	var removed []scheduleJob
	if ref == "all" || ref == "全部" {
		for id, j := range s.jobs {
			if j.UserID == userID && j.SessionID == sessionID {
				removed = append(removed, *j)
				delete(s.jobs, id)
			}
		}
	} else {
		ref = strings.TrimPrefix(ref, "#")
		for id, j := range s.jobs {
			if j.UserID == userID && (id == ref || (ref != "" && strings.EqualFold(j.Title, ref))) {
				removed = append(removed, *j)
				delete(s.jobs, id)
				break
			}
		}
	}
	if len(removed) == 0 {
		return nil, fmt.Errorf("没有找到可取消的任务 %q（只能取消你自己创建的任务；可先用 list 查看任务 ID）", ref)
	}
	if err := s.saveLocked(); err != nil {
		return removed, fmt.Errorf("保存失败: %v", err)
	}
	return removed, nil
}

// takeDue 取出到期任务，先标记为执行中并落盘，成功后再移除/推进；失败可有限次重试。
func (s *scheduleStore) takeDue(now time.Time) []scheduleJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	var due []scheduleJob
	changed := false
	const maxFailures = 3
	const claimStale = 30 * time.Minute
	for id, j := range s.jobs {
		if j.Running {
			// 上次执行中途重启：超过认领窗口则允许重试。
			if !j.ClaimedAt.IsZero() && now.Sub(j.ClaimedAt) < claimStale {
				continue
			}
			j.Running = false
			j.ClaimedAt = time.Time{}
			changed = true
		}
		if j.NextRun.After(now) {
			continue
		}
		late := now.Sub(j.NextRun)
		if j.Kind != "once" && late > scheduleCatchUp {
			j.NextRun = j.nextAfter(now)
			changed = true
			continue
		}
		if j.Failures >= maxFailures {
			// 连续失败太多次：一次性任务丢掉；重复任务推到下一周期并清零失败计数。
			changed = true
			if j.Kind == "once" {
				delete(s.jobs, id)
				continue
			}
			j.Failures = 0
			j.NextRun = j.nextAfter(now)
			continue
		}
		changed = true
		j.Running = true
		j.ClaimedAt = now
		due = append(due, *j)
	}
	if changed {
		_ = s.saveLocked()
	}
	sort.Slice(due, func(i, k int) bool { return due[i].NextRun.Before(due[k].NextRun) })
	return due
}

// finishDue 在任务执行结束后推进或移除；ok=false 时记失败并安排有限重试。
func (s *scheduleStore) finishDue(id string, now time.Time, ok bool) {
	if s == nil || id == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil {
		return
	}
	j.Running = false
	j.ClaimedAt = time.Time{}
	if ok {
		j.Failures = 0
		j.LastRun = now
		j.Runs++
		if j.Kind == "once" {
			delete(s.jobs, id)
		} else {
			j.NextRun = j.nextAfter(now)
		}
	} else {
		j.Failures++
		// 失败后稍后再试，避免立刻打满。
		retry := now.Add(2 * time.Minute)
		if j.Kind != "once" {
			next := j.nextAfter(now)
			if retry.After(next) {
				retry = next
			}
		}
		j.NextRun = retry
	}
	_ = s.saveLocked()
}

// ---------- 时间解析 ----------

var (
	hhmmRe     = regexp.MustCompile(`\A(\d{1,2}):(\d{2})\z`)
	afterRe    = regexp.MustCompile(`\A(?:after\s*[:：]?\s*|\+\s*)?(\d+)\s*(s|sec|secs|second|seconds|秒|m|min|mins|minute|minutes|分钟|分|h|hr|hour|hours|小时|d|day|days|天)(?:后| later)?\z`)
	dateTimeRe = regexp.MustCompile(`\A(\d{4})[-/](\d{1,2})[-/](\d{1,2})[ T]+(\d{1,2}):(\d{2})(?::\d{2})?\z`)
	mdTimeRe   = regexp.MustCompile(`\A(\d{1,2})[-/月](\d{1,2})日?[ T]+(\d{1,2}):(\d{2})\z`)
)

func parseHHMM(s string) (int, int, bool) {
	m := hhmmRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, 0, false
	}
	h, _ := strconv.Atoi(m[1])
	mi, _ := strconv.Atoi(m[2])
	if h > 23 || mi > 59 {
		return 0, 0, false
	}
	return h, mi, true
}

func parseAfter(s string) (time.Duration, bool) {
	m := afterRe.FindStringSubmatch(strings.ToLower(strings.TrimSpace(s)))
	if m == nil {
		return 0, false
	}
	n, _ := strconv.Atoi(m[1])
	var unit time.Duration
	switch m[2] {
	case "s", "sec", "secs", "second", "seconds", "秒":
		unit = time.Second
	case "m", "min", "mins", "minute", "minutes", "分钟", "分":
		unit = time.Minute
	case "h", "hr", "hour", "hours", "小时":
		unit = time.Hour
	default:
		unit = 24 * time.Hour
	}
	return time.Duration(n) * unit, true
}

var weekdayNames = map[string]int{
	"1": 1, "2": 2, "3": 3, "4": 4, "5": 5, "6": 6, "7": 7,
	"mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6, "sun": 7,
	"一": 1, "二": 2, "三": 3, "四": 4, "五": 5, "六": 6, "日": 7, "天": 7,
	"周一": 1, "周二": 2, "周三": 3, "周四": 4, "周五": 5, "周六": 6, "周日": 7, "周天": 7,
	"星期一": 1, "星期二": 2, "星期三": 3, "星期四": 4, "星期五": 5, "星期六": 6, "星期日": 7, "星期天": 7,
}

func parseWeekdays(in []string) ([]int, error) {
	seen := map[int]bool{}
	var out []int
	for _, raw := range in {
		for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '，' || r == '、' || r == ' ' }) {
			p := strings.ToLower(strings.TrimSpace(part))
			d, ok := weekdayNames[p]
			if !ok {
				return nil, fmt.Errorf("无法识别星期 %q", part)
			}
			if !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
		}
	}
	sort.Ints(out)
	if len(out) == 0 {
		return nil, fmt.Errorf("weekly 需要 weekdays，例如 [1,3] 或 [\"周一\"]")
	}
	return out, nil
}

// buildSchedule 根据参数算出任务的类型与首次执行时间。
func buildSchedule(repeat, at, tm string, weekdays []string, now time.Time) (scheduleJob, error) {
	var j scheduleJob
	repeat = strings.ToLower(strings.TrimSpace(repeat))
	at = strings.TrimSpace(at)
	tm = strings.TrimSpace(tm)
	now = now.In(scheduleLoc)
	switch repeat {
	case "", "once", "一次", "一次性":
		j.Kind = "once"
	case "daily", "每天", "每日":
		j.Kind = "daily"
	case "weekly", "每周":
		j.Kind = "weekly"
	default:
		return j, fmt.Errorf("repeat 只能是 once、daily 或 weekly")
	}
	if j.Kind == "weekly" {
		wd, err := parseWeekdays(weekdays)
		if err != nil {
			return j, err
		}
		j.Weekdays = wd
	}
	if j.Kind != "once" {
		spec := tm
		if spec == "" {
			spec = at
		}
		h, m, ok := parseHHMM(spec)
		if !ok {
			fields := strings.Fields(spec)
			if len(fields) > 0 {
				h, m, ok = parseHHMM(fields[len(fields)-1])
			}
		}
		if !ok {
			return j, fmt.Errorf("重复任务需要 time，格式 HH:MM（Asia/Singapore），例如 08:00")
		}
		j.Hour, j.Minute = h, m
		j.NextRun = j.nextAfter(now)
		return j, nil
	}

	if at == "" {
		return j, fmt.Errorf("一次性任务需要 at：可用 \"+2m\"（多久之后）、\"HH:MM\"（今天或明天的这个时刻）或 \"YYYY-MM-DD HH:MM\"")
	}
	if d, ok := parseAfter(at); ok {
		if d < 10*time.Second {
			return j, fmt.Errorf("定时任务至少要在 10 秒之后")
		}
		if d > 366*24*time.Hour {
			return j, fmt.Errorf("定时任务最远只能设到一年内")
		}
		j.At = now.Add(d).Truncate(time.Second)
		j.NextRun = j.At
		return j, nil
	}
	if h, m, ok := parseHHMM(at); ok {
		cand := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, scheduleLoc)
		if !cand.After(now) {
			cand = cand.AddDate(0, 0, 1)
		}
		j.At, j.NextRun = cand, cand
		return j, nil
	}
	if m := dateTimeRe.FindStringSubmatch(at); m != nil {
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		h, _ := strconv.Atoi(m[4])
		mi, _ := strconv.Atoi(m[5])
		cand := time.Date(y, time.Month(mo), d, h, mi, 0, 0, scheduleLoc)
		if cand.Year() != y || int(cand.Month()) != mo || cand.Day() != d || h > 23 || mi > 59 {
			return j, fmt.Errorf("at 里的日期或时间不合法")
		}
		if !cand.After(now) {
			return j, fmt.Errorf("at 指向的时间已经过去（当前 %s，Asia/Singapore）", now.Format("2006-01-02 15:04"))
		}
		j.At, j.NextRun = cand, cand
		return j, nil
	}
	if m := mdTimeRe.FindStringSubmatch(at); m != nil {
		mo, _ := strconv.Atoi(m[1])
		d, _ := strconv.Atoi(m[2])
		h, _ := strconv.Atoi(m[3])
		mi, _ := strconv.Atoi(m[4])
		cand := time.Date(now.Year(), time.Month(mo), d, h, mi, 0, 0, scheduleLoc)
		if !cand.After(now) {
			cand = cand.AddDate(1, 0, 0)
		}
		j.At, j.NextRun = cand, cand
		return j, nil
	}
	if t, err := time.Parse(time.RFC3339, at); err == nil {
		if !t.After(now) {
			return j, fmt.Errorf("at 指向的时间已经过去（当前 %s，Asia/Singapore）", now.Format("2006-01-02 15:04"))
		}
		j.At, j.NextRun = t, t
		return j, nil
	}
	return j, fmt.Errorf("看不懂 at=%q。可用 \"+2m\"、\"HH:MM\"、\"YYYY-MM-DD HH:MM\"（Asia/Singapore）", at)
}

// ---------- 运行与投递 ----------

type turnScopeKey struct{}

// turnScope 记录当前回合来自哪个对话，以及是否是定时任务触发的回合。
type turnScope struct {
	msg       Message
	scheduled bool
	mu        sync.Mutex
	blocked   []string
	delivered []deliveredFile
}

func (s *turnScope) addBlocked(what string) {
	s.mu.Lock()
	s.blocked = append(s.blocked, what)
	s.mu.Unlock()
}

func (s *turnScope) blockedList() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.blocked...)
}

func scopeFrom(ctx context.Context) *turnScope {
	s, _ := ctx.Value(turnScopeKey{}).(*turnScope)
	return s
}

func scheduledScope(ctx context.Context) *turnScope {
	if s := scopeFrom(ctx); s != nil && s.scheduled {
		return s
	}
	return nil
}

// startScheduler 启动定时任务循环；没有任务存储时不启动。
func (b *Bot) startScheduler() {
	if b.sched == nil {
		return
	}
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		t := time.NewTicker(scheduleTick)
		defer t.Stop()
		b.log.Info("定时任务循环已启动", "count", b.sched.count(), "tz", "Asia/Singapore")
		for {
			select {
			case <-b.base.Done():
				return
			case <-t.C:
				b.runDueSchedules(time.Now())
			}
		}
	}()
}

func (b *Bot) runDueSchedules(now time.Time) {
	for _, job := range b.sched.takeDue(now) {
		if b.base.Err() != nil {
			return
		}
		b.runScheduledJob(job)
	}
}

func (b *Bot) runScheduledJob(job scheduleJob) {
	ok := false
	defer func() {
		if r := recover(); r != nil {
			b.log.Error("定时任务异常", "job", job.ID, "err", r)
			ok = false
		}
		if b.sched != nil {
			b.sched.finishDue(job.ID, time.Now(), ok)
		}
	}()
	// 与普通对话共用同一个回合锁，避免同时改同一会话。
	select {
	case b.sem <- struct{}{}:
	case <-b.base.Done():
		return
	}
	defer func() { <-b.sem }()

	started := time.Now()
	scope := &turnScope{scheduled: true, msg: Message{
		UserID: job.UserID, SessionID: job.SessionID, MessageID: job.MessageID, ChatType: job.ChatType,
	}}
	timeout := b.cfg.ModelTimeout
	if timeout <= 0 {
		timeout = defaultModelTimeout
	}
	ctx, cancel := context.WithTimeout(context.WithValue(b.base, turnScopeKey{}, scope), timeout)
	defer cancel()

	nowText := time.Now().In(scheduleLoc).Format("2006-01-02 15:04")
	prompt := fmt.Sprintf("%s到点执行（%s，Asia/Singapore）。任务内容：%s\n"+
		"请现在完成这件事，并直接写出要发给用户的结果。这是定时触发，用户此刻不在对话里，不要反问用户。"+
		"定时执行只能做读取和查询：如果需要写入、删除、改服务、改记忆或给别人发消息，不要尝试绕过，直接在结果里说明需要用户确认的具体操作。",
		schedulePrefix, nowText, job.Instruction)
	b.log.Info("定时任务开始", "job", job.ID, "kind", job.Kind, "chat_type", job.ChatType)
	answer, err := b.runTurn(ctx, job.ownerKey(), prompt, time.Now(), nil, nil)
	failed := err != nil
	if failed {
		answer = "这次定时任务没有完成：模型暂时没有回应。"
	}
	answer = strings.TrimSpace(answer)
	if blocked := scope.blockedList(); len(blocked) > 0 {
		var sb strings.Builder
		sb.WriteString("\n\n以下操作需要你确认，定时执行时没有执行：")
		for i, s := range blocked {
			fmt.Fprintf(&sb, "\n%d. %s", i+1, strings.TrimSpace(s))
		}
		sb.WriteString("\n如果仍要执行，请在这个对话里直接告诉我，我会按平时的确认流程处理。")
		answer += sb.String()
	}
	title := strings.TrimSpace(job.Title)
	head := schedulePrefix
	if title != "" {
		head += title
	}
	text := head + "\n" + answer
	text = outboundReply(text)
	// runTurn 已把「【定时任务】到点执行…」作为用户侧记录写入历史；把最终发出的内容同步进历史，
	// 这样网页会话看到的记录与实际结果（含需要确认的说明）一致。
	if failed {
		// 模型失败时 runTurn 没有写历史，补一条结果，不要改掉之前的回复。
		b.memory.append(job.ownerKey(), time.Now(), chatMessage{Role: "assistant", Content: text})
	} else {
		// 历史里的用户侧记录换成简短的任务说明，助手侧换成最终发出的内容（含需要确认的说明）。
		label := schedulePrefix + "到点执行"
		if t := strings.TrimSpace(job.Title); t != "" {
			label += "：" + t
		}
		b.memory.rewriteLastTurn(job.ownerKey(), label, text)
	}
	b.deliverScheduled(job, text)
	ok = !failed
	b.log.Info("定时任务结束", "job", job.ID, "elapsed_ms", time.Since(started).Milliseconds(), "blocked", len(scope.blockedList()), "ok", ok)
}

// deliverScheduled 把结果送回创建任务的原对话。
// 网页对话是同步请求-响应，没有推送通道：结果已写进该会话的对话记录，
// 网页通过历史记录（GET /v1/history）看到；这里不再经回复通道发送。
// 飞书对话则主动发到原会话。
func (b *Bot) deliverScheduled(job scheduleJob, text string) {
	if leakedToolCallText(text) {
		text = stripToolMarkup(text)
	}
	if job.ChatType == webChatType {
		b.log.Info("定时任务结果已写入网页会话记录", "job", job.ID)
		return
	}
	ctx, cancel := context.WithTimeout(b.base, 20*time.Second)
	defer cancel()
	if job.SessionID != "" {
		// 主动发到会话本身（单聊和群聊的 chat_id 都可以），不依赖原消息是否还能回复。
		to := outbound{ChatID: job.SessionID, ChatType: "group", Text: text}
		if err := b.reply.ReplyText(ctx, to); err == nil {
			return
		} else {
			b.log.Error("定时任务结果发送失败", "job", job.ID, "err", b.cfg.Redact(err.Error()))
		}
	}
	if job.MessageID != "" {
		to := outbound{MessageID: job.MessageID, ChatID: job.SessionID, ChatType: job.ChatType, Text: text}
		if err := b.reply.ReplyText(ctx, to); err != nil {
			b.log.Error("定时任务结果改用回复也失败", "job", job.ID, "err", b.cfg.Redact(err.Error()))
		}
	}
}
