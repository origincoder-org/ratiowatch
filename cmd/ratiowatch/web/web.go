// Package web serves the Go SSR public website (internal/webpages) and the embedded console SPA
// (Vue + Vite, sources live in this directory). dist/ is not tracked (only .gitkeep) and embed.go
// bakes it into the binary on every build.
// (统一托管 Go SSR 公开官网与内嵌控制台前端 SPA；dist 不入库，仅留 .gitkeep，构建时由 embed.go 打进二进制)
package web

import (
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/webpages"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/httperr"
)

// Unmatched paths under these prefixes must be 404, never the SPA page: the callers are SDKs,
// and parsing an HTML page as JSON gives no clue. Add new public API prefixes here
// (这些前缀下没命中的路径必须是 404，不能回落成页面：调用方是 SDK 不是浏览器；新增对外 API 前缀时同步加进来)
var apiPrefixes = []string{"/api/"}

// RegisterOptions configures runtime dependencies for Go SSR public pages and OG cache invalidation
// (配置 Go SSR 公开页面数据源与缓存失效回调接线)
type RegisterOptions struct {
	SiteConfig      webpages.SiteConfigProvider
	PublicData      webpages.PublicDataProvider
	BindInvalidator func(invalidate func(host, shortID string))
}

// Register returns the root fallback handler mounting Go SSR public routes first, API JSON 404 second,
// embedded static assets third, known Vue SPA routes (/app, /app/*, /login, /register) fourth with
// X-Robots-Tag: noindex, nofollow, and real HTTP 404 Not Found for every other unknown path.
// (构造根级兜底处理器：优先级严格为 Go SSR 公开页与 SEO/GEO 端点 → /api JSON 404 → dist 静态文件 → 已知 SPA 白名单路由 → 真实 HTTP 404)
func Register(cfg webpages.SiteConfigProvider) http.Handler {
	return RegisterWithOptions(RegisterOptions{
		SiteConfig: cfg,
	})
}

// RegisterWithOptions constructs the root fallback handler with dynamic public observation data
// and binds cache invalidation hooks into the SSR handler.
// (构造接入公开观察池数据源的根级兜底处理器，并绑定 SSR 动态 OG 图缓存失效回调)
func RegisterWithOptions(opts RegisterOptions) http.Handler {
	ssr := webpages.New(opts.SiteConfig).
		WithPublicData(opts.PublicData)
	if opts.BindInvalidator != nil {
		opts.BindInvalidator(ssr.InvalidateOGCache)
	}
	sub, hasSPA := embeddedDist()
	return handlerFor(sub, ssr, hasSPA)
}

// handlerFor is mounted on rest.WithNotFoundHandler: go-zero API routes run first, only misses land here.
// The file system and SSR handler are parameters so tests can feed fstest.MapFS.
// (挂在 rest.WithNotFoundHandler 上，先走 API 路由，未命中时按严格优先级依次分发；参数化入参方便单元测试)
func handlerFor(sub fs.FS, ssr *webpages.Handler, hasSPA bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 1. Go SSR public pages & SEO/GEO endpoints MUST come first so "/" is never hijacked by dist/index.html
		// (最高优先级：公开 SSR 页面及 /robots.txt、/sitemap.xml、/llms.txt、/og-cover.png，绝不被 dist/index.html 劫持)
		if ssr != nil && ssr.Handles(r.URL.Path) {
			ssr.ServeHTTP(w, r)
			return
		}
		// 2. Unmatched API paths always return structured JSON 404 (未命中 API 路径一律返回统一 JSON 404)
		if isAPIPath(r.URL.Path) {
			httperr.Err(w, r, bizerr.NotFound)
			return
		}
		// 3. Embedded static assets under dist/ (e.g. /assets/...); never serve root or index.html directly here
		// (命中 dist/ 静态资源，如 /assets/...；根路径与 index.html 不走静态直出)
		if hasSPA && sub != nil {
			name := path.Clean("/" + r.URL.Path)[1:]
			if name != "" && name != "index.html" {
				if info, err := fs.Stat(sub, name); err == nil && !info.IsDir() {
					setCacheHeaders(w, name)
					http.ServeFileFS(w, r, sub, name)
					return
				}
			}
		}
		// 4. Only whitelisted Vue SPA routes fall back to index.html with X-Robots-Tag: noindex, nofollow
		// (仅已知合法前端 SPA 路由回退返回 index.html，并设置 X-Robots-Tag: noindex, nofollow)
		if isSPARoute(r.URL.Path) {
			if !hasSPA || sub == nil {
				http.Error(w, "frontend not built: run pnpm build in cmd/ratiowatch/web, then restart", http.StatusNotFound)
				return
			}
			serveSPAIndex(w, r, sub)
			return
		}
		// 5. All other unknown paths return real HTTP 404 Not Found to prevent Soft 404 indexing issues
		// (其余全部未知路径一律返回真实 HTTP 404，彻底消除 Soft 404)
		serveNotFoundHTML(w, r)
	})
}

const notFoundHTML = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <meta name="robots" content="noindex, nofollow">
  <link rel="icon" href="/favicon.ico" sizes="any">
  <title>404 Not Found | 倍率监控服务 RatioWatch</title>
  <style>
    body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;padding:24px;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;background:#f6f7f9;color:#111827}
    main{max-width:460px;width:100%;background:#fff;border:1px solid #e5e7eb;border-radius:16px;padding:32px;text-align:center;box-shadow:0 8px 24px rgba(15,23,42,.06)}
    .code{display:inline-block;padding:4px 10px;border-radius:999px;background:#e0f2fe;color:#0369a1;font-weight:700;font-size:13px;font-family:ui-monospace,SFMono-Regular,Menlo,monospace}
    h1{margin:14px 0 8px;font-size:24px;line-height:1.3}
    p{margin:0 0 22px;color:#4b5563;font-size:15px;line-height:1.6}
    .actions{display:flex;gap:10px;justify-content:center;flex-wrap:wrap}
    a{display:inline-block;padding:9px 16px;border-radius:10px;text-decoration:none;font-size:14px;font-weight:600}
    .pri{background:#0088cc;color:#fff}
    .sec{background:#f3f4f6;color:#1f2937}
  </style>
</head>
<body>
  <main>
    <span class="code">HTTP 404</span>
    <h1>页面不存在 · Page Not Found</h1>
    <p>您访问的路径不存在或已失效。请返回首页或前往公开观察榜继续浏览。</p>
    <div class="actions">
      <a class="pri" href="/">返回首页 · Home</a>
      <a class="sec" href="/sites">公开观察榜 · Directory</a>
    </div>
  </main>
</body>
</html>`

func serveNotFoundHTML(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusNotFound)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write([]byte(notFoundHTML))
}

// isSPARoute whitelists known Vue Router console and auth routes so unknown paths return real 404.
// (白名单放行已知 Vue 控制台与认证路由，避免未知路径误走 SPA 壳页导致 Soft 404)
func isSPARoute(rawPath string) bool {
	cleaned := path.Clean("/" + rawPath)
	switch {
	case cleaned == "/app", strings.HasPrefix(cleaned, "/app/"):
		return true
	case cleaned == "/login", cleaned == "/register":
		return true
	default:
		return false
	}
}

func serveSPAIndex(w http.ResponseWriter, r *http.Request, sub fs.FS) {
	data, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		http.Error(w, "frontend not built: run pnpm build in cmd/ratiowatch/web, then restart", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	setCacheHeaders(w, "index.html")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(data)
}

// setCacheHeaders declares the cache policy explicitly: embed.FS has a zero ModTime, so
// ServeContent sends no Last-Modified / ETag and negotiation cannot work
// (显式声明缓存策略：embed.FS 的 ModTime 是零值，发不出 Last-Modified / ETag)
func setCacheHeaders(w http.ResponseWriter, name string) {
	switch {
	// Vite output under assets/ is content-hashed, safe to cache forever (assets/ 下文件名带内容哈希，可长缓存)
	case strings.HasPrefix(name, "assets/"):
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	// Pages revalidate every time, or a release would serve an index.html pointing at chunks that no longer exist
	// (页面每次回源：发版后不能还吐旧 index.html，否则引用的旧 chunk 已不存在)
	case strings.HasSuffix(name, ".html"):
		w.Header().Set("Cache-Control", "no-cache")
	default:
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
}

func isAPIPath(p string) bool {
	for _, prefix := range apiPrefixes {
		if p == strings.TrimSuffix(prefix, "/") || strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}
