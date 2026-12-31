// Package httpx 是 HTTP 层的公共件：统一返回体、业务错误、参数解析与中间件。
package httpx

// Error 是可预期的失败，会转成统一返回体，不打堆栈。Status 是 HTTP 状态码，Code 给前端判断业务。
type Error struct {
	Status int
	Code   int
	Msg    string
}

func (e *Error) Error() string { return e.Msg }

func newError(status, code int, def, msg string) *Error {
	if msg == "" {
		msg = def
	}
	return &Error{Status: status, Code: code, Msg: msg}
}

func BadRequest(msg string) *Error   { return newError(400, 400, "请求参数错误", msg) }
func Unauthorized(msg string) *Error { return newError(401, 401, "未登录或登录已失效", msg) }
func Forbidden(msg string) *Error    { return newError(403, 403, "没有访问权限", msg) }
func NotFound(msg string) *Error     { return newError(404, 404, "资源不存在", msg) }
func Conflict(msg string) *Error     { return newError(409, 409, "数据已被他人修改，请刷新后重试", msg) }
func TooMany(msg string) *Error      { return newError(429, 429, "操作太频繁，请稍后再试", msg) }

// Timeout 是读取请求体超时（HTTP 408），与请求格式错误区分开。
func Timeout(msg string) *Error { return newError(408, 408, "上传超时，请稍后再试", msg) }

func Internal(msg string) *Error     { return newError(500, 500, "服务器开小差了，请稍后再试", msg) }

// Biz 是一般业务失败（HTTP 400，code 1000）。
func Biz(msg string) *Error { return newError(400, 1000, "业务处理失败", msg) }

// Invalid 是字段校验失败，提示形如「username：请输入用户名」。
func Invalid(field, msg string) *Error { return BadRequest(field + "：" + msg) }

// BadFormat 是请求体或参数无法解析。
func BadFormat() *Error { return BadRequest("请求参数格式不正确") }