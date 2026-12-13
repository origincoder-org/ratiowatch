package middleware

import (
	"net/http"

	"github.com/origincoder-org/ratiowatch/shared/buildinfo"
)

// VersionMiddleware exposes build info in response headers so an incident can be tied to the
// exact build. main injects the info at startup via buildinfo.Set (ldflags)
// (在响应头暴露构建信息，线上定位问题时能确认打的是哪个版本；构建信息由 main 启动时经 buildinfo.Set 注入（ldflags 传入）)
type VersionMiddleware struct {
	env string // Deploy env from rest.RestConf.Mode: dev/test/rt/pre/pro (部署环境，取 rest.RestConf.Mode)
}

// NewVersionMiddleware tags responses with the given deploy env (按部署环境构造版本中间件)
func NewVersionMiddleware(env string) *VersionMiddleware {
	return &VersionMiddleware{env: env}
}

// Handle stamps build env, version and commit on every response, so an incident can be
// tied to the exact build. If a third-party-facing API group is added later, it must skip this
// middleware: customers should not see the commit or the environment
// (给每个响应带上环境、版本和提交号，排障时能确认线上跑的是哪个构建。
// 将来有面向第三方的 API 分组，要给它跳过构建信息头：客户不该看到提交号和环境)
func (m *VersionMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		info := buildinfo.Get()
		w.Header().Set("X-Build-Env", m.env)
		w.Header().Set("X-Build-Version", info.Version)
		w.Header().Set("X-Build-Commit", info.Commit)
		next(w, r)
	}
}
