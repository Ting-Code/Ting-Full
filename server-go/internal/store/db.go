// Package store 管数据库、Redis、编号生成与建表迁移。
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"ting/server/internal/config"
)

// Querier 是 *sql.DB 与 *sql.Tx 的公共部分，仓储函数两种都能用。
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func DSN(c config.DB, loc *time.Location, multiStatements bool) string {
	mc := mysql.NewConfig()
	mc.User = c.User
	mc.Passwd = c.Password
	mc.Net = "tcp"
	mc.Addr = net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	mc.DBName = c.Name
	mc.ParseTime = true
	mc.Loc = loc
	// 客户端拼参数，省掉每条语句一次 prepare 往返
	mc.InterpolateParams = true
	mc.MultiStatements = multiStatements
	mc.Timeout = 5 * time.Second
	mc.ReadTimeout = 30 * time.Second
	mc.WriteTimeout = 30 * time.Second
	return mc.FormatDSN()
}

func OpenMySQL(ctx context.Context, c config.DB, loc *time.Location) (*sql.DB, error) {
	db, err := sql.Open("mysql", DSN(c, loc, false))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(c.MaxOpen)
	db.SetMaxIdleConns(c.MaxIdle)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(5 * time.Minute)
	if err := retry(ctx, "mysql", db.PingContext); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// retry 启动时等依赖就绪（容器编排下 MySQL、Redis 可能晚起）。
func retry(ctx context.Context, name string, ping func(context.Context) error) error {
	deadline := time.Now().Add(60 * time.Second)
	for attempt := 1; ; attempt++ {
		pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := ping(pctx)
		cancel()
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return fmt.Errorf("连接 %s 失败: %w", name, err)
		}
		slog.Warn("等待依赖就绪", "dep", name, "attempt", attempt, "err", err)
		time.Sleep(time.Second)
	}
}

// Tx 在事务里执行 fn，出错或 panic 回滚。
func Tx(ctx context.Context, db *sql.DB, fn func(tx *sql.Tx) error) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback()
			return
		}
		err = tx.Commit()
	}()
	return fn(tx)
}

// In 生成 "(?,?,?)" 与参数；调用方保证 vals 非空。
func In[T any](vals []T) (string, []any) {
	var b strings.Builder
	args := make([]any, len(vals))
	b.Grow(len(vals)*2 + 1)
	b.WriteByte('(')
	for i, v := range vals {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('?')
		args[i] = v
	}
	b.WriteByte(')')
	return b.String(), args
}

// Like 转义通配符后包成 %kw%。
func Like(kw string) string {
	r := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`)
	return "%" + r.Replace(kw) + "%"
}

func IsDuplicate(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}

// List 执行查询并逐行扫描。
func List[T any](ctx context.Context, q Querier, scan func(*sql.Rows, *T) error, query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]T, 0, 8)
	for rows.Next() {
		var v T
		if err := scan(rows, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func Int64s(ctx context.Context, q Querier, query string, args ...any) ([]int64, error) {
	return List(ctx, q, func(r *sql.Rows, v *int64) error { return r.Scan(v) }, query, args...)
}

func Strings(ctx context.Context, q Querier, query string, args ...any) ([]string, error) {
	return List(ctx, q, func(r *sql.Rows, v *string) error { return r.Scan(v) }, query, args...)
}

func Count(ctx context.Context, q Querier, query string, args ...any) (int64, error) {
	var n int64
	err := q.QueryRowContext(ctx, query, args...).Scan(&n)
	return n, err
}