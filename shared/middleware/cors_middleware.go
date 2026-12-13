package middleware

import (
	"net/http"
)

// CorsMiddleware applies the browser CORS policy. Auth uses the Bearer header, not cookies,
// so Credentials stays off; once it is on, Origin can no longer be * and needs an allowlist echo
// (应用浏览器跨域策略。鉴权走 Bearer header，不依赖 cookie，所以不开 Credentials；
// 一旦开了 Credentials，Origin 就不能再是 *，需要换白名单回填)
func CorsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS, PATCH")
		w.Header().Set("Access-Control-Allow-Headers", "*")
		w.Header().Set("Access-Control-Max-Age", "86400")
		// Browsers hide non-safelisted response headers cross-origin; the console reads the
		// request id from errors so users can quote it to support
		// (跨域时浏览器隐藏非白名单响应头；控制台要从错误响应读请求 ID 给用户报给客服)
		w.Header().Set("Access-Control-Expose-Headers", RequestIDHeader)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
