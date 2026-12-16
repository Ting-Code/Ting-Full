// Package audit 异步写登录日志、操作日志，并定期清理过期记录。
package audit

import (
	"context"
	"database/sql"
	"log/slog"
	"strings"
	"sync"
	"time"

	"ting/server/internal/store"
)

type LoginLog struct {
	UserID    *int64
	Username  string
	LoginType string
	Client    string
	IP        string
	UserAgent string
	Success   bool
	Msg       string
	At        time.Time
}

type OperLog struct {
	UserID        *int64
	Username      string
	Module        string
	Action        string
	RequestMethod string
	RequestURI    string
	Handler       string
	IP            string
	UserAgent     string
	Params        string
	Success       bool
	ErrorMsg      string
	CostMs        int64
	TraceID       string
	At            time.Time
}

// Writer 把日志攒批写库。队列满时阻塞调用方：宁可请求慢一点，也不丢审计记录。
type Writer struct {
	db    *sql.DB
	ids   *store.Snowflake
	ch    chan any
	wg    sync.WaitGroup
	close sync.Once
}

const (
	queueSize = 2048
	batchSize = 200
	flushGap  = 300 * time.Millisecond
)

func NewWriter(db *sql.DB, ids *store.Snowflake) *Writer {
	w := &Writer{db: db, ids: ids, ch: make(chan any, queueSize)}
	w.wg.Add(1)
	go w.loop()
	return w
}

func (w *Writer) Login(e LoginLog) {
	if e.At.IsZero() {
		e.At = time.Now()
	}
	w.ch <- e
}

func (w *Writer) Oper(e OperLog) {
	if e.At.IsZero() {
		e.At = time.Now()
	}
	w.ch <- e
}

// Close 写完队列里剩下的日志再返回。
func (w *Writer) Close() {
	w.close.Do(func() { close(w.ch) })
	w.wg.Wait()
}

func (w *Writer) loop() {
	defer w.wg.Done()
	var logins []LoginLog
	var opers []OperLog
	timer := time.NewTimer(flushGap)
	defer timer.Stop()
	flush := func() {
		if len(logins) > 0 {
			w.insertLogins(logins)
			logins = logins[:0]
		}
		if len(opers) > 0 {
			w.insertOpers(opers)
			opers = opers[:0]
		}
	}
	for {
		select {
		case v, ok := <-w.ch:
			if !ok {
				flush()
				return
			}
			switch e := v.(type) {
			case LoginLog:
				logins = append(logins, e)
			case OperLog:
				opers = append(opers, e)
			}
			if len(logins)+len(opers) >= batchSize {
				flush()
			}
		case <-timer.C:
			flush()
			timer.Reset(flushGap)
		}
	}
}

func (w *Writer) insertLogins(list []LoginLog) {
	var b strings.Builder
	b.WriteString("INSERT INTO sys_login_log (id, user_id, username, login_type, client, ip, user_agent, status, msg, created_at) VALUES ")
	args := make([]any, 0, len(list)*10)
	for i, e := range list {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString("(?,?,?,?,?,?,?,?,?,?)")
		args = append(args, w.ids.Next(), e.UserID, Truncate(e.Username, 128), e.LoginType, e.Client,
			e.IP, Truncate(e.UserAgent, 255), status(e.Success), Truncate(e.Msg, 255), e.At)
	}
	w.exec("登录日志", b.String(), args)
}

func (w *Writer) insertOpers(list []OperLog) {
	var b strings.Builder
	b.WriteString("INSERT INTO sys_oper_log (id, user_id, username, module, action, request_method, request_uri, handler," +
		" ip, user_agent, params, status, error_msg, cost_ms, trace_id, created_at) VALUES ")
	args := make([]any, 0, len(list)*16)
	for i, e := range list {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString("(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)")
		args = append(args, w.ids.Next(), e.UserID, Truncate(e.Username, 64), e.Module, e.Action, e.RequestMethod,
			Truncate(e.RequestURI, 255), Truncate(e.Handler, 200), e.IP, Truncate(e.UserAgent, 255), e.Params,
			status(e.Success), Truncate(e.ErrorMsg, 500), e.CostMs, e.TraceID, e.At)
	}
	w.exec("操作日志", b.String(), args)
}

func (w *Writer) exec(kind, query string, args []any) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := w.db.ExecContext(ctx, query, args...); err != nil {
		slog.Error("写"+kind+"失败", "err", err)
	}
}

func status(ok bool) int {
	if ok {
		return 1
	}
	return 0
}

// Truncate 按字符截断，不切坏中文。
func Truncate(s string, n int) string {
	i := 0
	for pos := range s {
		if i == n {
			return s[:pos]
		}
		i++
	}
	return s
}

// RunRetention 每天 03:30 分批删除过期日志，避免一条大 DELETE 长时间锁表。
func RunRetention(ctx context.Context, db *sql.DB, retention time.Duration, loc *time.Location) {
	for {
		now := time.Now().In(loc)
		next := time.Date(now.Year(), now.Month(), now.Day(), 3, 30, 0, 0, loc)
		if !next.After(now) {
			next = next.AddDate(0, 0, 1)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
		}
		before := time.Now().Add(-retention)
		login := purge(ctx, db, "sys_login_log", before)
		oper := purge(ctx, db, "sys_oper_log", before)
		if login+oper > 0 {
			slog.Info("清理过期日志", "before", before.Format(time.DateTime), "login", login, "oper", oper)
		}
	}
}

func purge(ctx context.Context, db *sql.DB, table string, before time.Time) int64 {
	const batch = 5000
	var total int64
	for {
		res, err := db.ExecContext(ctx, "DELETE FROM "+table+" WHERE created_at < ? LIMIT 5000", before)
		if err != nil {
			slog.Error("清理日志失败", "table", table, "err", err)
			return total
		}
		n, _ := res.RowsAffected()
		total += n
		if n < batch {
			return total
		}
	}
}