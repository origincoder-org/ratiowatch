package middleware

import (
	"net/http"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
)

// I18nMiddleware puts the response language into ctx for bizerr; mounted globally in main
// (把响应语言写进 ctx 供 bizerr 使用；在 main 里全局挂载)
type I18nMiddleware struct{}

// NewI18nMiddleware builds the middleware (构造中间件)
func NewI18nMiddleware() *I18nMiddleware { return &I18nMiddleware{} }

// Handle sets the language parsed from Accept-Language (按 Accept-Language 设置语言)
func (m *I18nMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		lang := bizerr.LangFromAcceptLanguage(r.Header.Get("Accept-Language"))
		next(w, r.WithContext(bizerr.SetLang(r.Context(), lang)))
	}
}
