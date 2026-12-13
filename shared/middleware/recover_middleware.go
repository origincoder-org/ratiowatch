package middleware

import (
	"net/http"
	"runtime/debug"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/httperr"
	"github.com/zeromicro/go-zero/core/logx"
)

// RecoverMiddleware turns a handler panic into the standard internal error body.
// go-zero's own recover answers an empty 500, which clients cannot parse and which
// carries no request id; this one sits inside it, logs the stack once with the request
// context, and replies with the bizerr JSON
// (把 handler 的 panic 转成标准的内部错误响应。go-zero 自带的 recover 回空体 500，
// 客户端解析不了也带不出请求 ID；这一层在它里面，带请求上下文记一次堆栈，再回 bizerr JSON)
type RecoverMiddleware struct{}

// NewRecoverMiddleware builds the recover middleware (构造 panic 兜底中间件)
func NewRecoverMiddleware() *RecoverMiddleware { return &RecoverMiddleware{} }

// Handle wraps next with panic recovery (给 next 加上 panic 兜底)
func (m *RecoverMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			p := recover()
			if p == nil {
				return
			}
			// ErrAbortHandler is the stdlib's deliberate way to drop a connection; keep it (标准库用它主动断连，原样放行)
			if p == http.ErrAbortHandler {
				panic(p)
			}
			logx.WithContext(r.Context()).Errorf("panic %s %s: %v\n%s", r.Method, r.URL.Path, p, debug.Stack())
			httperr.Err(w, r, bizerr.Internal)
		}()
		next(w, r)
	}
}
