package httpx

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

type body struct {
	Code    int    `json:"code"`
	Msg     string `json:"msg"`
	Data    any    `json:"data"`
	TraceID string `json:"traceId"`
}

// HandlerFunc 返回数据或错误，由 Handle 写成统一返回体。
type HandlerFunc func(w http.ResponseWriter, r *http.Request) (any, error)

func Handle(fn HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := fn(w, r)
		if err != nil {
			Fail(w, r, err)
			return
		}
		OK(w, r, data)
	})
}

func OK(w http.ResponseWriter, r *http.Request, data any) {
	WriteJSON(w, http.StatusOK, body{Code: 0, Msg: "ok", Data: data, TraceID: TraceID(r.Context())})
}

func Fail(w http.ResponseWriter, r *http.Request, err error) {
	var e *Error
	if !errors.As(err, &e) {
		slog.ErrorContext(r.Context(), "未处理的异常", "err", err, "method", r.Method, "path", r.URL.Path)
		e = Internal("")
	}
	WriteJSON(w, e.Status, body{Code: e.Code, Msg: e.Msg, TraceID: TraceID(r.Context())})
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// NotFoundJSON 兜底未知接口。
func NotFoundJSON() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		Fail(w, r, NotFound(""))
	})
}