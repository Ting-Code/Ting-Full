// Package jsonx 放与前端约定的 JSON 类型：雪花编号按字符串传，时间按 yyyy-MM-ddTHH:mm:ss 传。
package jsonx

import (
	"bytes"
	"fmt"
	"strconv"
	"time"
)

// Location 是数据库 DATETIME 与接口时间所在的时区，启动时设置。
var Location = time.Local

const layout = "2006-01-02T15:04:05"

// ID 超过 JavaScript 安全整数，输出为字符串；入参字符串、数字都接受，空串视为 0。
type ID int64

func (id ID) MarshalJSON() ([]byte, error) {
	b := make([]byte, 0, 22)
	b = append(b, '"')
	b = strconv.AppendInt(b, int64(id), 10)
	return append(b, '"'), nil
}

func (id *ID) UnmarshalJSON(data []byte) error {
	if len(data) >= 2 && data[0] == '"' && data[len(data)-1] == '"' {
		data = data[1 : len(data)-1]
	}
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		*id = 0
		return nil
	}
	v, err := strconv.ParseInt(string(data), 10, 64)
	if err != nil {
		return fmt.Errorf("invalid id %q", data)
	}
	*id = ID(v)
	return nil
}

func (id *ID) Scan(src any) error {
	switch v := src.(type) {
	case int64:
		*id = ID(v)
	case []byte:
		n, err := strconv.ParseInt(string(v), 10, 64)
		if err != nil {
			return err
		}
		*id = ID(n)
	case string:
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return err
		}
		*id = ID(n)
	case nil:
		*id = 0
	default:
		return fmt.Errorf("jsonx.ID: cannot scan %T", src)
	}
	return nil
}

func (id ID) Int64() int64 { return int64(id) }

// IDs 把 []ID 转成 []int64。
func IDs(ids []ID) []int64 {
	out := make([]int64, len(ids))
	for i, v := range ids {
		out[i] = int64(v)
	}
	return out
}

// Time 是不带时区的本地时间，与数据库 DATETIME 一致。
type Time time.Time

func Now() Time { return Time(time.Now().In(Location).Truncate(time.Second)) }

func (t Time) UnixMilli() int64 { return time.Time(t).UnixMilli() }

func (t *Time) IsNil() bool { return t == nil || time.Time(*t).IsZero() }

func (t Time) MarshalJSON() ([]byte, error) {
	b := make([]byte, 0, 21)
	b = append(b, '"')
	b = time.Time(t).In(Location).AppendFormat(b, layout)
	return append(b, '"'), nil
}

func (t *Time) Scan(src any) error {
	switch v := src.(type) {
	case time.Time:
		*t = Time(v)
	case []byte:
		return t.parse(string(v))
	case string:
		return t.parse(v)
	case nil:
		*t = Time{}
	default:
		return fmt.Errorf("jsonx.Time: cannot scan %T", src)
	}
	return nil
}

func (t *Time) parse(s string) error {
	v, err := time.ParseInLocation("2006-01-02 15:04:05", s, Location)
	if err != nil {
		return err
	}
	*t = Time(v)
	return nil
}

// FromMillis 把毫秒时间戳转成本地时间，空串返回 nil。
func FromMillis(s string) *Time {
	ms, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil
	}
	t := Time(time.UnixMilli(ms).In(Location))
	return &t
}