package middleware

import (
	"bufio"
	"net"
	"net/http"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/zeromicro/go-zero/core/logx"
)

// AccessLogHandler logs one structured lowercase access record per request containing only
// method, path (never query string), status, duration_ms and resolved client IP.
// Passwords, tokens, API keys, headers, request bodies and response bodies are never logged.
// (为每个请求记录一行英文小写结构化访问日志，仅含 method、path（不含查询串）、status、duration_ms、ip；
// 严禁打印密码、Token、API Key、请求头、请求体或响应体。)
func AccessLogHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		aw := &accessLogWriter{ResponseWriter: w}
		next.ServeHTTP(aw, r)

		status := aw.status
		if status == 0 {
			status = http.StatusOK
		}
		ip := resolveAccessLogIP(r)

		logx.WithContext(r.Context()).Infow(
			"http access",
			logx.Field("method", r.Method),
			logx.Field("path", r.URL.Path),
			logx.Field("status", status),
			logx.Field("duration_ms", time.Since(start).Milliseconds()),
			logx.Field("ip", ip),
		)
	})
}

func resolveAccessLogIP(r *http.Request) string {
	if info, err := request.InfoFrom(r.Context()); err == nil && info.IP.IsValid() {
		return info.IP.String()
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

type accessLogWriter struct {
	http.ResponseWriter
	status int
}

func (w *accessLogWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *accessLogWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *accessLogWriter) Flush() {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *accessLogWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, http.ErrNotSupported
}

func (w *accessLogWriter) Push(target string, opts *http.PushOptions) error {
	if p, ok := w.ResponseWriter.(http.Pusher); ok {
		return p.Push(target, opts)
	}
	return http.ErrNotSupported
}

func (w *accessLogWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
