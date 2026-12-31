package httpx

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ting/server/internal/jsonx"
)

// Decode 解析 JSON 请求体；未知字段忽略，格式错误统一提示。
func Decode(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return BadRequest("请求体过大")
		}
		if IsBodyTimeout(err) {
			return Timeout("上传超时，请检查网络后重试")
		}
		return BadFormat()
	}
	return nil
}

// IsBodyTimeout 判断读取请求体时是否因连接超时（如超过服务器 ReadTimeout）而中断。
// 这种情况是上传太慢，不是请求内容有错。
func IsBodyTimeout(err error) bool {
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	return false
}

func PathID(r *http.Request, name string) (int64, error) {
	v, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		return 0, BadFormat()
	}
	return v, nil
}

// Query 取查询参数并去掉首尾空白。
func Query(r *http.Request, name string) string {
	return strings.TrimSpace(r.URL.Query().Get(name))
}

func QueryInt(r *http.Request, name string) (*int, error) {
	s := Query(r, name)
	if s == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return nil, BadFormat()
	}
	return &n, nil
}

func QueryInt64(r *http.Request, name string) (*int64, error) {
	s := Query(r, name)
	if s == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil, BadFormat()
	}
	return &n, nil
}

// QueryDate 解析 YYYY-MM-DD，返回当天零点。
func QueryDate(r *http.Request, name string) (*time.Time, error) {
	s := Query(r, name)
	if s == "" {
		return nil, nil
	}
	t, err := time.ParseInLocation("2006-01-02", s, jsonx.Location)
	if err != nil {
		return nil, BadFormat()
	}
	return &t, nil
}

// Page 是分页参数，每页最多 100 条，防止一次拉全表。
type Page struct {
	Num  int64
	Size int64
}

func (p Page) Offset() int64 { return (p.Num - 1) * p.Size }

func ParsePage(r *http.Request) (Page, error) {
	p := Page{Num: 1, Size: 10}
	if n, err := QueryInt64(r, "pageNum"); err != nil {
		return p, err
	} else if n != nil {
		p.Num = *n
	}
	if n, err := QueryInt64(r, "pageSize"); err != nil {
		return p, err
	} else if n != nil {
		p.Size = *n
	}
	switch {
	case p.Num < 1:
		return p, Invalid("pageNum", "页码从 1 开始")
	case p.Size < 1:
		return p, Invalid("pageSize", "每页至少 1 条")
	case p.Size > 100:
		return p, Invalid("pageSize", "每页最多 100 条")
	}
	return p, nil
}

type PageResult[T any] struct {
	Records  []T   `json:"records"`
	Total    int64 `json:"total"`
	PageNum  int64 `json:"pageNum"`
	PageSize int64 `json:"pageSize"`
}

func NewPage[T any](records []T, total int64, p Page) PageResult[T] {
	if records == nil {
		records = []T{}
	}
	return PageResult[T]{Records: records, Total: total, PageNum: p.Num, PageSize: p.Size}
}

// Checker 按顺序校验字段，记住第一个错误。
type Checker struct{ err error }

func (c *Checker) Check(ok bool, field, msg string) *Checker {
	if c.err == nil && !ok {
		c.err = Invalid(field, msg)
	}
	return c
}

func (c *Checker) Required(field, value, msg string) *Checker {
	return c.Check(!Blank(value), field, msg)
}

func (c *Checker) MaxLen(field, value string, n int, msg string) *Checker {
	return c.Check(utf8.RuneCountInString(value) <= n, field, msg)
}

func (c *Checker) Err() error { return c.err }

func Blank(s string) bool { return strings.TrimSpace(s) == "" }

// BlankToNil 去空白后为空返回 nil，可空字段写库用。
func BlankToNil(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}

// Deref 返回指针指向的字符串，nil 为空串。
func Deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}