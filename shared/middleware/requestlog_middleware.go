package middleware

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest/httpx"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	oteltrace "go.opentelemetry.io/otel/trace"
)

// RequestIDHeader echoes the request id so customers, support and logs name the same request
// (回写请求 ID，客户、客服和日志指的是同一个请求)
const RequestIDHeader = "X-Request-Id"

// RequestIDRouter assigns the request id around the router, before any go-zero built-in
// handler runs. go-zero rejects oversized bodies, timeouts and unknown routes ahead of
// every server.Use middleware, so an id set only in RequestLogMiddleware left those
// error responses without X-Request-Id
// (在路由外层分配请求 ID，先于 go-zero 的内置处理器。超大请求体、超时、未知路由在所有
// server.Use 中间件之前就被 go-zero 拒绝，只在 RequestLogMiddleware 里设置的话这些错误响应没有 X-Request-Id)
type RequestIDRouter struct {
	httpx.Router
}

// NewRequestIDRouter wraps router (包装 router)
func NewRequestIDRouter(router httpx.Router) *RequestIDRouter {
	return &RequestIDRouter{Router: router}
}

// ServeHTTP is part of the http.Handler contract (实现 http.Handler)
func (rt *RequestIDRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := request.NewID()
	w.Header().Set(RequestIDHeader, id)
	rt.Router.ServeHTTP(w, r.WithContext(request.WithID(r.Context(), id)))
}

// RequestLogMiddleware records per-request info into ctx under the id RequestIDRouter
// assigned. go-zero's trace id comes from the client-supplied traceparent header and an
// inbound X-Request-Id is equally client-controlled, so neither is reused
// (把请求信息写入 ctx，ID 沿用 RequestIDRouter 分配的那个。go-zero 的 trace id 来自客户端可填的
// traceparent，入站 X-Request-Id 同样由客户端控制，都不沿用)
type RequestLogMiddleware struct{}

// NewRequestLogMiddleware builds the per-request logging and metadata middleware
// (构造写入请求元信息与统一错误日志的中间件)
func NewRequestLogMiddleware() *RequestLogMiddleware {
	return &RequestLogMiddleware{}
}

// Handle stores request info and aligns the log trace field with the request id
// (写入请求信息，并让日志的 trace 字段与请求 ID 一致)
func (m *RequestLogMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		id := request.IDFrom(ctx)
		// Only tests reach here without the router; mint one so the chain always has an id
		// (只有测试会不经路由走到这里；补一个，保证链路上总有 ID)
		if id == "" {
			id = request.NewID()
			w.Header().Set(RequestIDHeader, id)
			ctx = request.WithID(ctx, id)
		}
		ctx = request.WithInfo(ctx, request.Info{
			ID:     id,
			IP:     request.ClientIP(r),
			Agent:  r.UserAgent(),
			Method: r.Method,
			Path:   r.URL.Path,
		})
		ctx = withTraceID(ctx, id)
		// go-zero's trace handler already echoed a traceparent built from the client's; overwrite
		// it so the response names one id only
		// (go-zero 的 trace 处理器已按客户端的值回写 traceparent，覆盖掉，响应里只出现一个 ID)
		otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(w.Header()))
		// Only /api is wrapped; static pages and streaming routes keep the raw writer
		// (只包装 /api；静态页和流式路由保持原始 writer)
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next(w, r.WithContext(ctx))
			return
		}
		sw := &statusWriter{ResponseWriter: w}
		next(sw, r.WithContext(ctx))
		if sw.status >= http.StatusBadRequest {
			logReject(ctx, r, sw.status, sw.Header().Get("Content-Encoding"), sw.body)
		}
	}
}

const (
	rejectBodyMax = 1024 // Response bytes captured for >= 400 (>= 400 时最多捕获的响应字节)
	rejectMsgMax  = 200  // Max characters of a bizerr message in the log (日志里 bizerr 文案的最大字符数)
	rejectRawMax  = 120  // Max characters of a non-bizerr body in the log (非 bizerr 响应体的最大字符数)
	rejectEncMax  = 32   // Max characters of Content-Encoding in the log (日志里 Content-Encoding 的最大字符数)
)

// logReject adds the line the access log lacks: what the error response said. It logs at Info
// because a 5xx root cause is already an Errorf in the logic layer; only the path is logged,
// never the query, headers or request body
// (补上访问日志缺的一行：错误响应里说了什么。用 Info，因为 5xx 的根因已在 logic 层 Errorf；
// 只记路径，不记 query、请求头和请求体)
func logReject(ctx context.Context, r *http.Request, status int, encoding string, body []byte) {
	// The body was captured after compression; read the header at log time because the gzip layer
	// sets it only after this wrapper is built. gzip is unpacked (bounded, best effort) so the line
	// still carries ref_code and message; any other encoding, or an unreadable stream, logs the status alone
	// (捕获到的是压缩后的字节；响应头要在记日志时读，因为 gzip 层在本包装之后才设置它。gzip 做有限、尽力的解压，
	// 这一行仍带 ref_code 和文案；其他编码或读不出的流只记状态码)
	if encoding != "" {
		plain, ok := gunzipHead(encoding, body)
		if !ok {
			logx.WithContext(ctx).Infof("reject %s %s: status %d body encoded %s", r.Method, r.URL.Path, status, truncRunes(encoding, rejectEncMax))
			return
		}
		body = plain
	}
	var e struct {
		RefCode int64  `json:"ref_code"`
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		// Not bizerr-shaped (plain-text 404, timeout, truncated JSON): keep a short flattened prefix
		// (不是 bizerr 形状：纯文本 404、超时、被截断的 JSON，只留拍平后的一小段前缀)
		e.RefCode, e.Code = 0, ""
		e.Message = truncRunes(strings.NewReplacer("\r", " ", "\n", " ").Replace(string(body)), rejectRawMax)
	} else {
		e.Message = truncRunes(e.Message, rejectMsgMax)
	}
	logx.WithContext(ctx).Infof("reject %s %s: status %d ref_code %d code %s message %q", r.Method, r.URL.Path, status, e.RefCode, e.Code, e.Message)
}

// gunzipHead unpacks the captured head of a gzip body, returning at most rejectBodyMax bytes.
// The output is capped because the input is attacker-influenced only through our own error
// text, but a decompression bomb must never cost more than the cap. A stream cut off by the
// capture limit still yields the bytes decoded so far
// (解开捕获到的 gzip 响应头部，最多返回 rejectBodyMax 字节。输出设上限，防解压炸弹；
// 被捕获上限截断的流，返回已解出的部分)
func gunzipHead(encoding string, body []byte) ([]byte, bool) {
	if !strings.EqualFold(strings.TrimSpace(encoding), "gzip") || len(body) == 0 {
		return nil, false
	}
	zr, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, false
	}
	plain, err := io.ReadAll(io.LimitReader(zr, rejectBodyMax))
	// A truncated stream ends in io.ErrUnexpectedEOF with a usable prefix (被截断的流以 ErrUnexpectedEOF 结束，前缀仍可用)
	if len(plain) == 0 || (err != nil && !errors.Is(err, io.ErrUnexpectedEOF)) {
		return nil, false
	}
	return plain, true
}

func truncRunes(s string, n int) string {
	if rs := []rune(s); len(rs) > n {
		return string(rs[:n])
	}
	return s
}

// statusWriter records the first status and, only for >= 400, the first rejectBodyMax body bytes;
// successful responses are never copied. It passes Flusher, Hijacker, Pusher and ReaderFrom
// through and exposes Unwrap, so gzip, SSE and file downloads behave as without it
// (记录第一次写出的状态码，只有 >= 400 才记响应体的前 rejectBodyMax 字节，成功响应不拷贝。
// 透传 Flusher、Hijacker、Pusher、ReaderFrom 并提供 Unwrap，gzip、SSE、文件下载与未包装时一致)
type statusWriter struct {
	http.ResponseWriter
	status int
	body   []byte
}

// WriteHeader records the first status code and forwards it (记录第一次的状态码并转发)
func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

// Write captures the head of an error body, then forwards the bytes (错误响应只截取响应体开头，然后转发)
func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if w.status >= http.StatusBadRequest && len(w.body) < rejectBodyMax {
		w.body = append(w.body, b[:min(len(b), rejectBodyMax-len(w.body))]...)
	}
	return w.ResponseWriter.Write(b)
}

// ReadFrom keeps the sendfile fast path for successful responses; an error response goes through
// Write so its body can be captured (成功响应保留 sendfile 快路径；错误响应走 Write 以便捕获响应体)
func (w *statusWriter) ReadFrom(src io.Reader) (int64, error) {
	if rf, ok := w.ResponseWriter.(io.ReaderFrom); ok && w.status != 0 && w.status < http.StatusBadRequest {
		return rf.ReadFrom(src)
	}
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return io.Copy(struct{ io.Writer }{w}, src)
}

// Flush forwards to the real writer when it can flush, so SSE keeps streaming (底层能 Flush 就转发，SSE 照常流式输出)
func (w *statusWriter) Flush() {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack forwards to the real writer; http.ErrNotSupported when it cannot hijack (转发给底层 writer，不支持时返回 http.ErrNotSupported)
func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, http.ErrNotSupported
}

// Push forwards to the real writer; http.ErrNotSupported when it cannot push (转发给底层 writer，不支持时返回 http.ErrNotSupported)
func (w *statusWriter) Push(target string, opts *http.PushOptions) error {
	if p, ok := w.ResponseWriter.(http.Pusher); ok {
		return p.Push(target, opts)
	}
	return http.ErrNotSupported
}

// Unwrap lets http.ResponseController reach the real writer (让 http.ResponseController 拿到真正的 writer)
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// withTraceID replaces the trace id go-zero logs as "trace" (taken from the client's
// traceparent) with the request id's 128 bits, so either field finds the same log lines
// (把 go-zero 日志 trace 字段的值（取自客户端 traceparent）换成请求 ID 的 128 位，两个字段查到同一批日志)
func withTraceID(ctx context.Context, id string) context.Context {
	u, err := uuid.Parse(id)
	if err != nil {
		return ctx
	}
	sc := oteltrace.SpanContextFromContext(ctx)
	spanID := sc.SpanID()
	if !spanID.IsValid() {
		_, _ = rand.Read(spanID[:])
	}
	return oteltrace.ContextWithSpanContext(ctx, oteltrace.NewSpanContext(oteltrace.SpanContextConfig{
		TraceID:    oteltrace.TraceID(u),
		SpanID:     spanID,
		TraceFlags: sc.TraceFlags(),
	}))
}
