package middleware

import (
	"net/http"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/httperr"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// PayloadLimitRouter turns go-zero's bare 413 into the localized bizerr.PayloadTooLarge.
// go-zero's MaxBytesHandler rejects on Content-Length before any server.Use middleware
// runs and writes only a status line, so the body can only be supplied from around the
// router. The per-route limit (multipart groups raise it via maxBytes) stays go-zero's
// decision: the writer is wrapped only when the body exceeds the smallest limit, and only
// a 413 written before anything else is replaced
// (把 go-zero 裸的 413 换成本地化的 bizerr.PayloadTooLarge。go-zero 的 MaxBytesHandler 在所有
// server.Use 中间件之前按 Content-Length 拒绝，只写状态行，所以只能在路由外层补错误体。每个路由的
// 上限（multipart 分组用 maxBytes 放宽）仍由 go-zero 判断：只有请求体超过最小上限时才包装 writer，
// 也只替换在任何输出之前写出的 413)
type PayloadLimitRouter struct {
	httpx.Router
	maxBytes int64
}

// NewPayloadLimitRouter wraps router; maxBytes is RestConf.MaxBytes, the smallest limit
// any route has (包装 router；maxBytes 是 RestConf.MaxBytes，也就是所有路由里最小的上限)
func NewPayloadLimitRouter(router httpx.Router, maxBytes int64) *PayloadLimitRouter {
	return &PayloadLimitRouter{
		Router:   router,
		maxBytes: maxBytes,
	}
}

// ServeHTTP is part of the http.Handler contract (实现 http.Handler)
func (p *PayloadLimitRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if p.maxBytes <= 0 || r.ContentLength <= p.maxBytes {
		p.Router.ServeHTTP(w, r)
		return
	}
	p.Router.ServeHTTP(&payloadLimitWriter{
		ResponseWriter: w,
		r:              r,
	}, r)
}

type payloadLimitWriter struct {
	http.ResponseWriter
	r       *http.Request
	wrote   bool
	replied bool
}

// WriteHeader replaces the first status only when it is 413 (只有第一次写出的状态是 413 时才替换)
func (w *payloadLimitWriter) WriteHeader(code int) {
	if w.wrote {
		return
	}
	w.wrote = true
	if code != http.StatusRequestEntityTooLarge {
		w.ResponseWriter.WriteHeader(code)
		return
	}
	w.replied = true
	// I18nMiddleware has not run yet on this path, so the language is set here
	// (这条路径上 I18nMiddleware 还没执行，所以在这里设置语言)
	ctx := bizerr.SetLang(w.r.Context(), bizerr.LangFromAcceptLanguage(w.r.Header.Get("Accept-Language")))
	logx.WithContext(ctx).Infof("payload_limit reject %s %s: payload_too_large content_length %d", w.r.Method, w.r.URL.Path, w.r.ContentLength)
	httperr.Err(w.ResponseWriter, w.r.WithContext(ctx), bizerr.PayloadTooLarge)
}

// Write drops the body after the 413 was replaced (413 已替换后丢弃后续输出)
func (w *payloadLimitWriter) Write(b []byte) (int, error) {
	if w.replied {
		return len(b), nil
	}
	w.wrote = true
	return w.ResponseWriter.Write(b)
}

// Flush keeps streaming responses working (让流式响应照常工作)
func (w *payloadLimitWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the real writer (让 http.ResponseController 拿到真正的 writer)
func (w *payloadLimitWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
