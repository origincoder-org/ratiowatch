package middleware

import (
	"compress/gzip"
	"net/http"
	"strings"
)

// GzipMiddleware compresses responses for clients that accept gzip; it flushes through
// the gzip stream so SSE still streams incrementally
// (为支持 gzip 的客户端压缩响应；Flush 会穿透 gzip 流，SSE 仍能增量下发)
type GzipMiddleware struct{}

// NewGzipMiddleware builds a GzipMiddleware (构造 GzipMiddleware)
func NewGzipMiddleware() *GzipMiddleware {
	return &GzipMiddleware{}
}

// Handle compresses the response only when the client advertises gzip, and adds Vary so
// shared caches do not serve the compressed body to clients that cannot decode it
// (只在客户端声明支持 gzip 时压缩，并加 Vary，避免共享缓存把压缩体发给不支持的客户端)
func (m *GzipMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next(w, r)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		gz := gzip.NewWriter(w)
		defer gz.Close()
		next(&gzipResponseWriter{
			ResponseWriter: w,
			gz:             gz,
		}, r)
	}
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gz *gzip.Writer
}

// Write sends the body through the gzip stream (正文写进 gzip 流)
func (w *gzipResponseWriter) Write(b []byte) (int, error) {
	// A handler may set Content-Length and write without calling WriteHeader; the length describes the
	// uncompressed body, so the browser would fail with ERR_CONTENT_LENGTH_MISMATCH
	// (handler 可能设了 Content-Length 又不调 WriteHeader 直接写；该长度是压缩前的，浏览器会报 ERR_CONTENT_LENGTH_MISMATCH)
	w.Header().Del("Content-Length")
	return w.gz.Write(b)
}

// WriteHeader drops Content-Length because it describes the uncompressed body
// (去掉 Content-Length：它是压缩前的长度，压缩后不再准确)
func (w *gzipResponseWriter) WriteHeader(status int) {
	w.Header().Del("Content-Length")
	w.ResponseWriter.WriteHeader(status)
}

// Flush lets streaming responses such as SSE pass through gzip incrementally: it flushes the gzip
// buffer to the writer, then the underlying connection. Otherwise events pile up until the handler
// ends (gz.Close) and real-time delivery is lost
// (让 SSE 等流式响应能透过 gzip 增量下发：先冲刷 gzip 缓冲到底层，再冲刷底层连接；
// 否则事件会全部缓冲到 handler 结束（gz.Close）才一次性吐出，失去实时性)
func (w *gzipResponseWriter) Flush() {
	_ = w.gz.Flush()
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
