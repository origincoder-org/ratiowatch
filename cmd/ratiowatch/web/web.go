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
// embedded static assets third, and the Vue SPA (/app, /login, /register) last with X-Robots-Tag: noindex, nofollow.
// (构造根级兜底处理器：优先级严格为 Go SSR 公开页与 SEO/GEO 端点 → /api JSON 404 → dist 静态文件 → SPA noindex 兜底)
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
		if !hasSPA || sub == nil {
			http.Error(w, "frontend not built: run pnpm build in cmd/ratiowatch/web, then restart", http.StatusNotFound)
			return
		}
		// 3. Embedded static assets under dist/ (e.g. /assets/...); never serve root or index.html directly here
		// (命中 dist/ 静态资源，如 /assets/...；根路径与 index.html 不走静态直出)
		name := path.Clean("/" + r.URL.Path)[1:]
		if name != "" && name != "index.html" {
			if info, err := fs.Stat(sub, name); err == nil && !info.IsDir() {
				setCacheHeaders(w, name)
				http.ServeFileFS(w, r, sub, name)
				return
			}
		}
		// 4. Everything else falls back to the Vue SPA (/app, /login, /register) marked noindex, nofollow
		// (其余路径交给 Vue SPA 兜底，并强制设置 X-Robots-Tag: noindex, nofollow 隔离搜索引擎索引)
		serveSPAIndex(w, r, sub)
	})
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
