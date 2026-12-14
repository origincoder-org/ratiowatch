package webpages

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/bytedance/sonic"
)

const (
	// Edge-friendly cache policies for pure-public SSR HTML (zero session/cookie dependency in SSR output)
	// (纯公开 SSR HTML 的边缘缓存策略：服务端渲染不依赖登录 Cookie，可安全复用公共边缘缓存)
	cacheControlStaticDocHTML     = "public, max-age=60, s-maxage=300, stale-while-revalidate=600"
	cacheControlDynamicPublicHTML = "public, max-age=30, s-maxage=120, stale-while-revalidate=300"
	cacheControlImmutableAsset    = "public, max-age=31536000, immutable"
	cacheControlFavicon           = "public, max-age=86400"
)

var (
	siteCSSBytes = []byte(siteCSS)
	siteJSBytes  = []byte(siteJS)
	siteCSSHash  = shortSHA256Hex(siteCSSBytes)
	siteJSHash   = shortSHA256Hex(siteJSBytes)
	siteCSSPath  = "/public-assets/public." + siteCSSHash + ".css"
	siteJSPath   = "/public-assets/public." + siteJSHash + ".js"
	siteCSSETag  = `"` + siteCSSHash + `"`
	siteJSETag   = `"` + siteJSHash + `"`
)

func shortSHA256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:6])
}

// SiteConfigProvider supplies optional canonical and mirror URLs to SSR pages.
// A nil provider or empty strings are handled gracefully.
// (向 SSR 官网提供可选规范站点与镜像根地址；传 nil 或空串时自动安全回退)
type SiteConfigProvider interface {
	PublicURL() string
	MirrorURL() string
}

// Handler serves all public SSR HTML pages, dynamic archives/snapshots/reports,
// pure-Go OG PNG cards, and machine-readable SEO/GEO endpoints.
// (统一托管全部公开 SSR HTML 页面、动态公开档案/快照/月报、纯 Go OG PNG 卡片与 SEO/GEO 机器可读入口)
type Handler struct {
	cfg           SiteConfigProvider
	publicData    PublicDataProvider
	ogCache       *ogImageCache
	now           func() time.Time
	homeTmpl      *template.Template
	guideTmpl     *template.Template
	deployTmpl    *template.Template
	sitesTmpl     *template.Template
	profileTmpl   *template.Template
	snapshotTmpl  *template.Template
	compareTmpl   *template.Template
	reportsTmpl   *template.Template
	reportDetTmpl *template.Template
	goneTmpl      *template.Template
	styleTag      template.HTML
	scriptTag     template.HTML
	themeInitTag  template.HTML
}

type pageViewData struct {
	Meta         SEOMeta
	Nav          NavData
	Footer       FooterData
	AuthModal    AuthModalData
	AppealModal  AppealModalData
	ActiveNav    string
	MirrorURL    string
	StyleTag     template.HTML
	ScriptTag    template.HTML
	ThemeInitTag template.HTML
	JSONLDTags   []template.HTML
	Home         *HomeContent
	Doc          *DocContent
	Sites        *SitesPageData
	Profile      *SiteProfilePageData
	Snapshot     *SnapshotPageData
	Compare      *CompareContent
	Reports      *ReportsPageData
	ReportDetail *ReportDetailPageData
	Gone         *GonePageData
}

// Inline FOUC-prevention script applying stored light/dark theme (falling back to prefers-color-scheme)
// and optimistic auth state before first paint so SSR pages stay visually aligned with the SPA console.
// (首屏渲染前同步已保存主题并兜底跟随系统配色，同时恢复登录态标记防闪烁，确保与控制台跳转零闪切。)
const themeInitScript = `<script>(function(){try{var t=localStorage.getItem('app_theme');var mode=(t==='dark'||t==='light')?t:(window.matchMedia&&window.matchMedia('(prefers-color-scheme: dark)').matches?'dark':'light');document.documentElement.dataset.theme=mode;var m=document.querySelector('meta[name="color-scheme"]');if(m)m.content=mode;var tc=document.querySelector('meta[name="theme-color"]');if(tc)tc.content=mode==='dark'?'#0d1117':'#f6f7f9';}catch(e){}try{var tok=localStorage.getItem('app_token');if(tok&&tok.trim()){document.documentElement.dataset.authed='1';}}catch(e){}})();</script>`

var tmplFuncs = template.FuncMap{
	"formatRatio":    FormatRatioMicros,
	"formatDelta":    FormatDeltaBps,
	"formatProto":    FormatProtocolDisplay,
	"formatCSTShort": FormatCSTShort,
	"pathEscape":     url.PathEscape,
	"pluralEN":       PluralizeEN,
}

func parsePageTemplate(files ...string) *template.Template {
	return template.Must(template.New("layout").Funcs(tmplFuncs).ParseFS(templateFS, files...))
}

// New builds a ready-to-mount SSR Handler with pre-parsed embedded templates
// (构造可直接挂载的 SSR Handler，启动时一次性解析全部内嵌模板)
func New(cfg SiteConfigProvider) *Handler {
	return &Handler{
		cfg:           cfg,
		ogCache:       newOGImageCache(ogCacheMaxItems),
		now:           time.Now,
		homeTmpl:      parsePageTemplate("templates/layout.html", "templates/home.html"),
		guideTmpl:     parsePageTemplate("templates/layout.html", "templates/guide.html"),
		deployTmpl:    parsePageTemplate("templates/layout.html", "templates/deploy.html"),
		sitesTmpl:     parsePageTemplate("templates/layout.html", "templates/sites.html"),
		profileTmpl:   parsePageTemplate("templates/layout.html", "templates/site_profile.html"),
		snapshotTmpl:  parsePageTemplate("templates/layout.html", "templates/snapshot.html"),
		compareTmpl:   parsePageTemplate("templates/layout.html", "templates/compare.html"),
		reportsTmpl:   parsePageTemplate("templates/layout.html", "templates/reports.html"),
		reportDetTmpl: parsePageTemplate("templates/layout.html", "templates/report_detail.html"),
		goneTmpl:      parsePageTemplate("templates/layout.html", "templates/gone.html"),
		styleTag:      template.HTML(`<link rel="stylesheet" href="` + siteCSSPath + `">`),
		scriptTag:     template.HTML(`<script defer src="` + siteJSPath + `"></script>`),
		themeInitTag:  template.HTML(themeInitScript),
	}
}

// WithPublicData injects the optional PublicDataProvider for dynamic public directory,
// site transparency archives, immutable snapshots, monthly reports, and OG cards.
// (链式注入可选公开数据提供者，支持传 nil 安全回退)
func (h *Handler) WithPublicData(p PublicDataProvider) *Handler {
	h.publicData = p
	return h
}

// WithNow overrides the clock function used for deterministic SSR rendering (e.g. 30-day dot matrix alignment)
// (链式注入时间函数，便于近 30 天点阵对齐的确定性测试)
func (h *Handler) WithNow(fn func() time.Time) *Handler {
	if fn != nil {
		h.now = fn
	}
	return h
}

// InvalidateOGCache immediately evicts cached server-rendered OG PNG cards after a site
// recheck, soft-block (410), or snapshot update. Passing both empty clears all OG entries.
// (在站点复测或软屏蔽后立即失效对应动态 OG 图内存缓存；双空参时清空全部缓存)
func (h *Handler) InvalidateOGCache(host, shortID string) {
	if h == nil || h.ogCache == nil {
		return
	}
	trimmedHost := strings.ToLower(strings.TrimSpace(host))
	trimmedID := strings.TrimSpace(shortID)
	if trimmedHost == "" && trimmedID == "" {
		h.ogCache.Clear()
		return
	}
	if trimmedHost != "" {
		h.ogCache.Delete("site:" + trimmedHost)
	}
	if trimmedID != "" {
		h.ogCache.Delete("r:" + trimmedID)
	}
}

// Handles reports whether path matches any public SSR page, dynamic archive/snapshot/report,
// dynamic OG PNG endpoint, or machine-readable SEO/GEO resource.
// (判断路径是否命中公开 SSR 页面、动态公开档案/快照/月报、动态 OG 图或机器可读 SEO/GEO 入口)
func (h *Handler) Handles(path string) bool {
	switch path {
	case RouteHomeZH,
		RouteGuideZH,
		RouteDeployZH,
		RouteSitesZH,
		RouteCompareVeridropZH,
		RouteReportsZH,
		RouteHomeEN,
		RouteGuideEN,
		RouteDeployEN,
		RouteSitesEN,
		RouteCompareVeridropEN,
		RouteReportsEN,
		"/robots.txt",
		"/sitemap.xml",
		"/sitemap-static.xml",
		"/sitemap-reports.xml",
		"/llms.txt",
		"/og-cover.png",
		"/favicon.ico",
		"/favicon.svg",
		"/favicon-48x48.png",
		"/favicon-192x192.png",
		"/apple-touch-icon.png",
		siteCSSPath,
		siteJSPath:
		return true
	}
	if _, _, ok := parseSiteRoute(path); ok {
		return true
	}
	if _, _, ok := parseSnapshotRoute(path); ok {
		return true
	}
	if _, _, ok := parseReportDetailRoute(path); ok {
		return true
	}
	if _, _, ok := parseOGRoute(path); ok {
		return true
	}
	if _, _, ok := parseSitemapShardRoute(path); ok {
		return true
	}
	return false
}

// ServeHTTP dispatches public SSR HTML pages, dynamic archives, OG images, and machine-readable endpoints
// (分发处理全部公开 SSR HTML 页面、动态公开档案、OG 卡片与 SEO/GEO 端点)
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}

	path := r.URL.Path
	if !h.Handles(path) {
		writeSSRNotFound(w, r)
		return
	}

	w.Header().Set("X-Content-Type-Options", "nosniff")
	baseURL := h.resolveBaseURL(r)

	switch path {
	case "/robots.txt":
		writePayload(w, r, http.StatusOK, "text/plain; charset=utf-8", "public, max-age=300", []byte(BuildRobotsTxt(baseURL)))
		return
	case "/sitemap.xml":
		h.serveSitemapIndexOrFull(w, r, baseURL)
		return
	case "/sitemap-static.xml":
		var mod PublicSitemapData
		if h.publicData != nil && h.publicEnabled() {
			mod, _ = h.publicData.ListSitemapEntries(r.Context())
		}
		writePayload(w, r, http.StatusOK, "application/xml; charset=utf-8", "public, max-age=300", []byte(BuildStaticSitemapShardXML(baseURL, mod.StaticLastMod)))
		return
	case "/sitemap-reports.xml":
		var data PublicSitemapData
		if h.publicData != nil && h.publicEnabled() {
			data, _ = h.publicData.ListSitemapEntries(r.Context())
		}
		writePayload(w, r, http.StatusOK, "application/xml; charset=utf-8", "public, max-age=300", []byte(BuildReportsSitemapShardXML(baseURL, data)))
		return
	case "/llms.txt":
		writePayload(w, r, http.StatusOK, "text/plain; charset=utf-8", "public, max-age=300", []byte(BuildLLMsTxt(baseURL)))
		return
	case "/og-cover.png":
		writePayload(w, r, http.StatusOK, "image/png", "public, max-age=86400", ogCoverPNG)
		return
	case "/favicon.ico":
		writePayload(w, r, http.StatusOK, "image/x-icon", cacheControlFavicon, faviconICO)
		return
	case "/favicon.svg":
		writePayload(w, r, http.StatusOK, "image/svg+xml", cacheControlFavicon, faviconSVG)
		return
	case "/favicon-48x48.png":
		writePayload(w, r, http.StatusOK, "image/png", cacheControlFavicon, favicon48PNG)
		return
	case "/favicon-192x192.png":
		writePayload(w, r, http.StatusOK, "image/png", cacheControlFavicon, favicon192PNG)
		return
	case "/apple-touch-icon.png":
		writePayload(w, r, http.StatusOK, "image/png", cacheControlFavicon, appleTouchIconPNG)
		return
	case siteCSSPath:
		writeStaticAssetResponse(w, r, "text/css; charset=utf-8", cacheControlImmutableAsset, siteCSSETag, siteCSSBytes)
		return
	case siteJSPath:
		writeStaticAssetResponse(w, r, "application/javascript; charset=utf-8", cacheControlImmutableAsset, siteJSETag, siteJSBytes)
		return
	case RouteHomeZH:
		h.serveHome(w, r, RouteHomeZH, RouteHomeEN, baseURL, homeContentZH, false)
		return
	case RouteHomeEN:
		h.serveHome(w, r, RouteHomeEN, RouteHomeZH, baseURL, homeContentEN, true)
		return
	case RouteGuideZH:
		h.serveDoc(w, r, RouteGuideZH, RouteGuideEN, baseURL, guideContentZH, "guide", false, h.guideTmpl)
		return
	case RouteGuideEN:
		h.serveDoc(w, r, RouteGuideEN, RouteGuideZH, baseURL, guideContentEN, "guide", true, h.guideTmpl)
		return
	case RouteDeployZH:
		h.serveDoc(w, r, RouteDeployZH, RouteDeployEN, baseURL, deployContentZH, "deploy", false, h.deployTmpl)
		return
	case RouteDeployEN:
		h.serveDoc(w, r, RouteDeployEN, RouteDeployZH, baseURL, deployContentEN, "deploy", true, h.deployTmpl)
		return
	case RouteCompareVeridropZH:
		h.serveCompare(w, r, RouteCompareVeridropZH, RouteCompareVeridropEN, baseURL, compareContentZH, false)
		return
	case RouteCompareVeridropEN:
		h.serveCompare(w, r, RouteCompareVeridropEN, RouteCompareVeridropZH, baseURL, compareContentEN, true)
		return
	case RouteSitesZH:
		h.serveSites(w, r, RouteSitesZH, RouteSitesEN, baseURL, false)
		return
	case RouteSitesEN:
		h.serveSites(w, r, RouteSitesEN, RouteSitesZH, baseURL, true)
		return
	case RouteReportsZH:
		h.serveReportsIndex(w, r, RouteReportsZH, RouteReportsEN, baseURL, false)
		return
	case RouteReportsEN:
		h.serveReportsIndex(w, r, RouteReportsEN, RouteReportsZH, baseURL, true)
		return
	}

	if shardKind, shardNum, ok := parseSitemapShardRoute(path); ok {
		h.serveSitemapShard(w, r, baseURL, shardKind, shardNum)
		return
	}
	if ogKind, ogKey, ok := parseOGRoute(path); ok {
		h.serveOGImage(w, r, baseURL, ogKind, ogKey)
		return
	}
	if host, isEN, ok := parseSiteRoute(path); ok {
		h.serveSiteProfile(w, r, baseURL, host, isEN)
		return
	}
	if shortID, isEN, ok := parseSnapshotRoute(path); ok {
		h.serveSnapshot(w, r, baseURL, shortID, isEN)
		return
	}
	if month, isEN, ok := parseReportDetailRoute(path); ok {
		h.serveReportDetail(w, r, baseURL, month, isEN)
		return
	}

	writeSSRNotFound(w, r)
}

func (h *Handler) publicEnabled() bool {
	if h.publicData == nil {
		return true
	}
	return h.publicData.PublicFeatureEnabled()
}

func (h *Handler) defaultPublishSnapshot() bool {
	if h.publicData == nil {
		return true
	}
	return h.publicData.DefaultPublishSnapshot()
}

func (h *Handler) indexMinDays() int {
	if h.publicData == nil {
		return DefaultIndexMinDays
	}
	if days := h.publicData.IndexMinDays(); days > 0 {
		return days
	}
	return DefaultIndexMinDays
}

func (h *Handler) serveSitemapIndexOrFull(w http.ResponseWriter, r *http.Request, baseURL string) {
	var data PublicSitemapData
	if h.publicData != nil && h.publicEnabled() {
		if fetched, err := h.publicData.ListSitemapEntries(r.Context()); err == nil {
			data = fetched
		}
	}
	xmlBody := BuildDynamicSitemapXML(baseURL, data)
	writePayload(w, r, http.StatusOK, "application/xml; charset=utf-8", "public, max-age=300", []byte(xmlBody))
}

func (h *Handler) serveSitemapShard(w http.ResponseWriter, r *http.Request, baseURL, kind string, shardNum int) {
	if !h.publicEnabled() || h.publicData == nil {
		writeSSRNotFound(w, r)
		return
	}
	data, err := h.publicData.ListSitemapEntries(r.Context())
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	var (
		xmlBody string
		ok      bool
	)
	switch kind {
	case "sites":
		xmlBody, ok = BuildSitesSitemapShardXML(baseURL, data, shardNum)
	case "snapshots":
		xmlBody, ok = BuildSnapshotsSitemapShardXML(baseURL, data, shardNum)
	}
	if !ok {
		writeSSRNotFound(w, r)
		return
	}
	writePayload(w, r, http.StatusOK, "application/xml; charset=utf-8", "public, max-age=300", []byte(xmlBody))
}

func (h *Handler) serveOGImage(w http.ResponseWriter, r *http.Request, baseURL, kind, key string) {
	if !h.publicEnabled() || h.publicData == nil {
		writeSSRNotFound(w, r)
		return
	}

	switch kind {
	case "r":
		snap, err := h.publicData.GetPublicSnapshot(r.Context(), key)
		if errors.Is(err, ErrPublicSiteBlocked) || (snap != nil && snap.SiteBlocked) {
			h.InvalidateOGCache("", key)
			w.Header().Set("X-Robots-Tag", RobotsNoindexNofollow)
			http.Error(w, http.StatusText(http.StatusGone), http.StatusGone)
			return
		}
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		if snap == nil {
			writeSSRNotFound(w, r)
			return
		}
		cacheKey := "r:" + key
		pngBytes, etag, ok := h.ogCache.Get(cacheKey)
		if !ok {
			pngBytes, err = RenderSnapshotOGPNG(snap, baseURL)
			if err != nil {
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}
			etag = computeOGETag(pngBytes)
			h.ogCache.Put(cacheKey, pngBytes, etag)
		}
		writeOGPNGResponse(w, r, pngBytes, etag, "public, max-age=86400")
		return

	case "site":
		normHost := strings.ToLower(strings.TrimSpace(key))
		profile, err := h.publicData.GetPublicSiteProfile(r.Context(), normHost)
		if errors.Is(err, ErrPublicSiteBlocked) || (profile != nil && profile.Site.Status == PublicSiteStatusBlocked) {
			h.InvalidateOGCache(normHost, "")
			w.Header().Set("X-Robots-Tag", RobotsNoindexNofollow)
			http.Error(w, http.StatusText(http.StatusGone), http.StatusGone)
			return
		}
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		if profile == nil {
			writeSSRNotFound(w, r)
			return
		}
		cacheKey := "site:" + normHost
		pngBytes, etag, ok := h.ogCache.Get(cacheKey)
		if !ok {
			pngBytes, err = RenderSiteOGPNG(profile, baseURL)
			if err != nil {
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}
			etag = computeOGETag(pngBytes)
			h.ogCache.Put(cacheKey, pngBytes, etag)
		}
		writeOGPNGResponse(w, r, pngBytes, etag, "public, max-age=3600")
		return
	}

	writeSSRNotFound(w, r)
}

func writeOGPNGResponse(w http.ResponseWriter, r *http.Request, payload []byte, etag, cacheControl string) {
	writeStaticAssetResponse(w, r, "image/png", cacheControl, etag, payload)
}

func writeStaticAssetResponse(w http.ResponseWriter, r *http.Request, contentType, cacheControl, etag string, payload []byte) {
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", cacheControl)
	if match := strings.TrimSpace(r.Header.Get("If-None-Match")); match != "" && match == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	writePayload(w, r, http.StatusOK, contentType, cacheControl, payload)
}

func (h *Handler) serveHome(
	w http.ResponseWriter,
	r *http.Request,
	route string,
	switchHref string,
	baseURL string,
	content HomeContent,
	isEN bool,
) {
	meta := BuildSEOMeta(route, baseURL)
	content.ShowPublishOption = h.publicEnabled()
	content.DefaultPublishSnapshot = h.defaultPublishSnapshot()
	if h.publicData != nil && h.publicEnabled() {
		if featured, err := h.publicData.ListFeaturedPublicSites(r.Context(), 6); err == nil {
			content.FeaturedSites = featured
			now := time.Now()
			if h.now != nil {
				now = h.now()
			}
			content.RadarRows = BuildRadarRows(featured, now, isEN)
		}
	}

	ldTags, err := buildHomeJSONLD(meta, baseURL, content)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	data := pageViewData{
		Meta:         meta,
		Nav:          buildNav(isEN, switchHref),
		Footer:       buildFooter(isEN),
		AuthModal:    buildAuthModal(isEN),
		AppealModal:  buildAppealModal(isEN),
		ActiveNav:    "home",
		MirrorURL:    h.resolveMirrorURL(),
		StyleTag:     h.styleTag,
		ScriptTag:    h.scriptTag,
		ThemeInitTag: h.themeInitTag,
		JSONLDTags:   ldTags,
		Home:         &content,
	}
	renderHTML(w, r, http.StatusOK, cacheControlDynamicPublicHTML, h.homeTmpl, data)
}

func (h *Handler) serveDoc(
	w http.ResponseWriter,
	r *http.Request,
	route string,
	switchHref string,
	baseURL string,
	content DocContent,
	activeNav string,
	isEN bool,
	tmpl *template.Template,
) {
	meta := BuildSEOMeta(route, baseURL)
	ldTags, err := buildDocJSONLD(meta, baseURL, content)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	data := pageViewData{
		Meta:         meta,
		Nav:          buildNav(isEN, switchHref),
		Footer:       buildFooter(isEN),
		AuthModal:    buildAuthModal(isEN),
		AppealModal:  buildAppealModal(isEN),
		ActiveNav:    activeNav,
		MirrorURL:    h.resolveMirrorURL(),
		StyleTag:     h.styleTag,
		ScriptTag:    h.scriptTag,
		ThemeInitTag: h.themeInitTag,
		JSONLDTags:   ldTags,
		Doc:          &content,
	}
	renderHTML(w, r, http.StatusOK, cacheControlStaticDocHTML, tmpl, data)
}

func (h *Handler) serveCompare(
	w http.ResponseWriter,
	r *http.Request,
	route string,
	switchHref string,
	baseURL string,
	content CompareContent,
	isEN bool,
) {
	meta := BuildSEOMeta(route, baseURL)
	ldTags, err := buildCompareJSONLD(meta, baseURL, content, isEN)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	data := pageViewData{
		Meta:         meta,
		Nav:          buildNav(isEN, switchHref),
		Footer:       buildFooter(isEN),
		AuthModal:    buildAuthModal(isEN),
		AppealModal:  buildAppealModal(isEN),
		ActiveNav:    "compare",
		MirrorURL:    h.resolveMirrorURL(),
		StyleTag:     h.styleTag,
		ScriptTag:    h.scriptTag,
		ThemeInitTag: h.themeInitTag,
		JSONLDTags:   ldTags,
		Compare:      &content,
	}
	renderHTML(w, r, http.StatusOK, cacheControlStaticDocHTML, h.compareTmpl, data)
}

func (h *Handler) serveSites(
	w http.ResponseWriter,
	r *http.Request,
	route string,
	switchHref string,
	baseURL string,
	isEN bool,
) {
	if !h.publicEnabled() {
		writeSSRNotFound(w, r)
		return
	}

	q := r.URL.Query()
	filter := parsePublicSiteFilter(q)
	hasFilterOrSearch := hasDirectoryFilterParams(q)

	var list PublicSiteList
	if h.publicData != nil {
		fetched, err := h.publicData.ListPublicSites(r.Context(), filter)
		if errors.Is(err, ErrPublicFeatureDisabled) {
			writeSSRNotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		list = fetched
	}

	// Always normalize canonical to clean /sites or /en/sites; add X-Robots-Tag: noindex, follow on filtered views
	// (参数页规范 canonical 一律归一到干净主路径；携带筛选/排序/搜索参数时响应头附加 noindex, follow)
	meta := BuildSEOMeta(route, baseURL)
	if hasFilterOrSearch {
		meta.Robots = RobotsNoindexFollow
		w.Header().Set("X-Robots-Tag", RobotsNoindexFollow)
	}

	ldTags, err := buildSitesJSONLD(meta, baseURL, list.Items, isEN)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	sitesView := buildSitesPageData(list, filter, h.indexMinDays(), isEN)
	data := pageViewData{
		Meta:         meta,
		Nav:          buildNav(isEN, switchHref),
		Footer:       buildFooter(isEN),
		AuthModal:    buildAuthModal(isEN),
		AppealModal:  buildAppealModal(isEN),
		ActiveNav:    "sites",
		MirrorURL:    h.resolveMirrorURL(),
		StyleTag:     h.styleTag,
		ScriptTag:    h.scriptTag,
		ThemeInitTag: h.themeInitTag,
		JSONLDTags:   ldTags,
		Sites:        sitesView,
	}
	renderHTML(w, r, http.StatusOK, cacheControlDynamicPublicHTML, h.sitesTmpl, data)
}

func (h *Handler) serveSiteProfile(
	w http.ResponseWriter,
	r *http.Request,
	baseURL string,
	host string,
	isEN bool,
) {
	if !h.publicEnabled() || h.publicData == nil {
		writeSSRNotFound(w, r)
		return
	}

	normHost := strings.ToLower(strings.TrimSpace(host))
	profile, err := h.publicData.GetPublicSiteProfile(r.Context(), normHost)
	if errors.Is(err, ErrPublicSiteBlocked) || (profile != nil && profile.Site.Status == PublicSiteStatusBlocked) {
		h.serveGone(w, r, r.URL.Path, normHost, baseURL, isEN)
		return
	}
	if errors.Is(err, ErrPublicFeatureDisabled) {
		writeSSRNotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	if profile == nil {
		writeSSRNotFound(w, r)
		return
	}

	// Thin-content guard: enforce index_min_days unless OfficialVerified (薄内容守卫)
	minDays := h.indexMinDays()
	indexable := (profile.Site.ObservedDays >= minDays || profile.Site.VerifiedBadge == PublicBadgeOfficialVerified) &&
		profile.Site.Status != PublicSiteStatusBlocked
	if !indexable {
		w.Header().Set("X-Robots-Tag", RobotsNoindexFollow)
	}

	meta := BuildSiteSEOMeta(profile.Site.Host, baseURL, profile, isEN, indexable)
	ldTags, err := buildSiteProfileJSONLD(meta, baseURL, profile, isEN)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	escaped := url.PathEscape(profile.Site.Host)
	switchHref := "/en/site/" + escaped
	if isEN {
		switchHref = "/site/" + escaped
	}
	view := buildSiteProfilePageData(profile, meta, indexable, minDays, isEN)
	data := pageViewData{
		Meta:         meta,
		Nav:          buildNav(isEN, switchHref),
		Footer:       buildFooter(isEN),
		AuthModal:    buildAuthModal(isEN),
		AppealModal:  buildAppealModal(isEN),
		ActiveNav:    "sites",
		MirrorURL:    h.resolveMirrorURL(),
		StyleTag:     h.styleTag,
		ScriptTag:    h.scriptTag,
		ThemeInitTag: h.themeInitTag,
		JSONLDTags:   ldTags,
		Profile:      view,
	}
	renderHTML(w, r, http.StatusOK, cacheControlDynamicPublicHTML, h.profileTmpl, data)
}

func (h *Handler) serveSnapshot(
	w http.ResponseWriter,
	r *http.Request,
	baseURL string,
	shortID string,
	isEN bool,
) {
	if !h.publicEnabled() || h.publicData == nil {
		writeSSRNotFound(w, r)
		return
	}

	snap, err := h.publicData.GetPublicSnapshot(r.Context(), shortID)
	if errors.Is(err, ErrPublicSiteBlocked) || (snap != nil && snap.SiteBlocked) {
		blockedHost := shortID
		if snap != nil && snap.Host != "" {
			blockedHost = snap.Host
		}
		h.serveGone(w, r, r.URL.Path, blockedHost, baseURL, isEN)
		return
	}
	if errors.Is(err, ErrPublicFeatureDisabled) {
		writeSSRNotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	if snap == nil {
		writeSSRNotFound(w, r)
		return
	}

	indexable := snap.Status == PublicSnapshotStatusSuccess && snap.GroupCount >= 1 && !snap.SiteBlocked
	if !indexable {
		w.Header().Set("X-Robots-Tag", RobotsNoindexFollow)
	}

	meta := BuildSnapshotSEOMeta(snap.ShortID, baseURL, snap, isEN, indexable)
	ldTags, err := buildSnapshotJSONLD(meta, baseURL, snap, isEN)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	escaped := url.PathEscape(snap.ShortID)
	switchHref := "/en/r/" + escaped
	if isEN {
		switchHref = "/r/" + escaped
	}
	view := buildSnapshotPageData(snap, meta, isEN)
	data := pageViewData{
		Meta:         meta,
		Nav:          buildNav(isEN, switchHref),
		Footer:       buildFooter(isEN),
		AuthModal:    buildAuthModal(isEN),
		AppealModal:  buildAppealModal(isEN),
		ActiveNav:    "sites",
		MirrorURL:    h.resolveMirrorURL(),
		StyleTag:     h.styleTag,
		ScriptTag:    h.scriptTag,
		ThemeInitTag: h.themeInitTag,
		JSONLDTags:   ldTags,
		Snapshot:     view,
	}
	renderHTML(w, r, http.StatusOK, cacheControlDynamicPublicHTML, h.snapshotTmpl, data)
}

func (h *Handler) serveReportsIndex(
	w http.ResponseWriter,
	r *http.Request,
	route string,
	switchHref string,
	baseURL string,
	isEN bool,
) {
	if !h.publicEnabled() {
		writeSSRNotFound(w, r)
		return
	}

	var reports []PublicReportSummary
	if h.publicData != nil {
		fetched, err := h.publicData.ListPublishedReports(r.Context())
		if errors.Is(err, ErrPublicFeatureDisabled) {
			writeSSRNotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		reports = fetched
	}

	meta := BuildSEOMeta(route, baseURL)
	ldTags, err := buildReportsIndexJSONLD(meta, baseURL, reports, isEN)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	data := pageViewData{
		Meta:         meta,
		Nav:          buildNav(isEN, switchHref),
		Footer:       buildFooter(isEN),
		AuthModal:    buildAuthModal(isEN),
		AppealModal:  buildAppealModal(isEN),
		ActiveNav:    "reports",
		MirrorURL:    h.resolveMirrorURL(),
		StyleTag:     h.styleTag,
		ScriptTag:    h.scriptTag,
		ThemeInitTag: h.themeInitTag,
		JSONLDTags:   ldTags,
		Reports:      buildReportsPageData(reports, isEN),
	}
	renderHTML(w, r, http.StatusOK, cacheControlDynamicPublicHTML, h.reportsTmpl, data)
}

func (h *Handler) serveReportDetail(
	w http.ResponseWriter,
	r *http.Request,
	baseURL string,
	month string,
	isEN bool,
) {
	if !h.publicEnabled() || h.publicData == nil {
		writeSSRNotFound(w, r)
		return
	}

	report, err := h.publicData.GetPublishedReport(r.Context(), month)
	if errors.Is(err, ErrPublicFeatureDisabled) {
		writeSSRNotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	if report == nil {
		writeSSRNotFound(w, r)
		return
	}

	meta := BuildReportSEOMeta(month, baseURL, report, isEN)
	ldTags, err := buildReportDetailJSONLD(meta, baseURL, report, isEN)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	switchHref := "/en/reports/" + month
	if isEN {
		switchHref = "/reports/" + month
	}
	data := pageViewData{
		Meta:         meta,
		Nav:          buildNav(isEN, switchHref),
		Footer:       buildFooter(isEN),
		AuthModal:    buildAuthModal(isEN),
		AppealModal:  buildAppealModal(isEN),
		ActiveNav:    "reports",
		MirrorURL:    h.resolveMirrorURL(),
		StyleTag:     h.styleTag,
		ScriptTag:    h.scriptTag,
		ThemeInitTag: h.themeInitTag,
		JSONLDTags:   ldTags,
		ReportDetail: buildReportDetailPageData(report, isEN),
	}
	renderHTML(w, r, http.StatusOK, cacheControlDynamicPublicHTML, h.reportDetTmpl, data)
}

func (h *Handler) serveGone(
	w http.ResponseWriter,
	r *http.Request,
	route string,
	host string,
	baseURL string,
	isEN bool,
) {
	w.Header().Set("X-Robots-Tag", RobotsNoindexNofollow)
	meta := BuildGoneSEOMeta(route, host, baseURL, isEN)
	switchHref := RouteSitesEN
	if isEN {
		switchHref = RouteSitesZH
	}
	data := pageViewData{
		Meta:         meta,
		Nav:          buildNav(isEN, switchHref),
		Footer:       buildFooter(isEN),
		AuthModal:    buildAuthModal(isEN),
		AppealModal:  buildAppealModal(isEN),
		ActiveNav:    "sites",
		MirrorURL:    h.resolveMirrorURL(),
		StyleTag:     h.styleTag,
		ScriptTag:    h.scriptTag,
		ThemeInitTag: h.themeInitTag,
		Gone:         buildGonePageData(host, isEN),
	}
	renderHTML(w, r, http.StatusGone, "no-cache", h.goneTmpl, data)
}

func renderHTML(w http.ResponseWriter, r *http.Request, status int, cacheControl string, tmpl *template.Template, data pageViewData) {
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "layout", data); err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	writePayload(w, r, status, "text/html; charset=utf-8", cacheControl, buf.Bytes())
}

func writePayload(w http.ResponseWriter, r *http.Request, status int, contentType, cacheControl string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", cacheControl)
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(body)
}

func writeSSRNotFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Robots-Tag", RobotsNoindexNofollow)
	w.Header().Set("Cache-Control", "no-cache")
	http.NotFound(w, r)
}

func parsePublicSiteFilter(q url.Values) PublicSiteFilter {
	proto := strings.ToLower(strings.TrimSpace(q.Get("protocol")))
	if proto != "sub2api" && proto != "newapi" {
		proto = ""
	}
	// Normalize both short SSR query names and publicpool canonical names so external links never silently drop filters
	// (同时兼容页面短参数名与 publicpool 规范参数名，避免直链筛选失效)
	tag := strings.ToLower(strings.TrimSpace(q.Get("tag")))
	switch tag {
	case "zero_hike", "zero_hike_30d":
		tag = "zero_hike"
	case "changed_7d":
		tag = "changed_7d"
	case "verified", "official_verified":
		tag = "verified"
	default:
		tag = ""
	}
	sortBy := strings.ToLower(strings.TrimSpace(q.Get("sort")))
	switch sortBy {
	case "observed", "observed_days":
		sortBy = "observed"
	case "changes":
		sortBy = "changes"
	case "median_asc":
		sortBy = "median_asc"
	case "latest", "recent":
		sortBy = "latest"
	default:
		sortBy = "latest"
	}
	search := strings.TrimSpace(q.Get("q"))
	if len(search) > 120 {
		search = search[:120]
	}
	page := 1
	if p, err := strconv.Atoi(strings.TrimSpace(q.Get("page"))); err == nil && p > 0 && p <= 1000 {
		page = p
	}
	return PublicSiteFilter{
		Protocol: proto,
		Tag:      tag,
		Sort:     sortBy,
		Query:    search,
		Page:     page,
		PageSize: 20,
	}
}

func hasDirectoryFilterParams(q url.Values) bool {
	for _, key := range []string{"protocol", "tag", "sort", "q", "page"} {
		if strings.TrimSpace(q.Get(key)) != "" {
			return true
		}
	}
	return false
}

func parseSiteRoute(path string) (host string, isEN bool, ok bool) {
	switch {
	case strings.HasPrefix(path, "/site/"):
		host = strings.TrimPrefix(path, "/site/")
	case strings.HasPrefix(path, "/en/site/"):
		host = strings.TrimPrefix(path, "/en/site/")
		isEN = true
	default:
		return "", false, false
	}
	if !isValidPublicHostParam(host) {
		return "", false, false
	}
	return host, isEN, true
}

func parseSnapshotRoute(path string) (shortID string, isEN bool, ok bool) {
	switch {
	case strings.HasPrefix(path, "/r/"):
		shortID = strings.TrimPrefix(path, "/r/")
	case strings.HasPrefix(path, "/en/r/"):
		shortID = strings.TrimPrefix(path, "/en/r/")
		isEN = true
	default:
		return "", false, false
	}
	if !isValidShortIDParam(shortID) {
		return "", false, false
	}
	return shortID, isEN, true
}

func parseReportDetailRoute(path string) (month string, isEN bool, ok bool) {
	switch {
	case strings.HasPrefix(path, "/reports/"):
		month = strings.TrimPrefix(path, "/reports/")
	case strings.HasPrefix(path, "/en/reports/"):
		month = strings.TrimPrefix(path, "/en/reports/")
		isEN = true
	default:
		return "", false, false
	}
	if !isValidMonthParam(month) {
		return "", false, false
	}
	return month, isEN, true
}

func parseOGRoute(path string) (kind, key string, ok bool) {
	switch {
	case strings.HasPrefix(path, "/og/r/") && strings.HasSuffix(path, ".png"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/og/r/"), ".png")
		if !isValidShortIDParam(id) {
			return "", "", false
		}
		return "r", id, true
	case strings.HasPrefix(path, "/og/site/") && strings.HasSuffix(path, ".png"):
		host := strings.TrimSuffix(strings.TrimPrefix(path, "/og/site/"), ".png")
		if !isValidPublicHostParam(host) {
			return "", "", false
		}
		return "site", host, true
	default:
		return "", "", false
	}
}

func parseSitemapShardRoute(path string) (kind string, num int, ok bool) {
	var rawNum string
	switch {
	case strings.HasPrefix(path, "/sitemap-sites-") && strings.HasSuffix(path, ".xml"):
		kind = "sites"
		rawNum = strings.TrimSuffix(strings.TrimPrefix(path, "/sitemap-sites-"), ".xml")
	case strings.HasPrefix(path, "/sitemap-snapshots-") && strings.HasSuffix(path, ".xml"):
		kind = "snapshots"
		rawNum = strings.TrimSuffix(strings.TrimPrefix(path, "/sitemap-snapshots-"), ".xml")
	default:
		return "", 0, false
	}
	n, err := strconv.Atoi(rawNum)
	if err != nil || n < 1 || n > 10000 {
		return "", 0, false
	}
	return kind, n, true
}

func isValidPublicHostParam(raw string) bool {
	if raw == "" || len(raw) > 255 || strings.Contains(raw, "/") || strings.Contains(raw, "..") {
		return false
	}
	return sanitizeHost(raw) != ""
}

func isValidShortIDParam(raw string) bool {
	if len(raw) < 4 || len(raw) > 32 {
		return false
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func isValidMonthParam(raw string) bool {
	if len(raw) != 7 || raw[4] != '-' {
		return false
	}
	year, errY := strconv.Atoi(raw[:4])
	mon, errM := strconv.Atoi(raw[5:])
	return errY == nil && errM == nil && year >= 2020 && year <= 2100 && mon >= 1 && mon <= 12
}

func sonicMarshalNoEscape(v any) (string, error) {
	raw, err := sonic.ConfigStd.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// resolveBaseURL computes a canonical http(s)://host origin: configured site.public_url wins;
// otherwise falls back directly to r.TLS / r.URL.Scheme and sanitized r.Host (ignoring spoofable
// X-Forwarded-* headers), and finally DefaultPublicURL if neither is valid.
// (解析规范源站地址：优先使用 site.public_url；未配时仅按直连请求的 r.TLS 与净化后的 r.Host 推算，绝不采信转发头，最后回退默认域名)
func (h *Handler) resolveBaseURL(r *http.Request) string {
	if h.cfg != nil {
		if configured := sanitizeAbsoluteOrigin(h.cfg.PublicURL()); configured != "" {
			return configured
		}
	}
	if r == nil {
		return DefaultPublicURL
	}

	host := sanitizeHost(r.Host)
	if host == "" && r.URL != nil {
		host = sanitizeHost(r.URL.Host)
	}
	if host == "" {
		return DefaultPublicURL
	}

	scheme := "http"
	switch {
	case r.TLS != nil:
		scheme = "https"
	case r.URL != nil && (r.URL.Scheme == "http" || r.URL.Scheme == "https"):
		scheme = r.URL.Scheme
	}
	return scheme + "://" + host
}

func (h *Handler) resolveMirrorURL() string {
	if h.cfg == nil {
		return ""
	}
	return sanitizeAbsoluteOrigin(h.cfg.MirrorURL())
}

func sanitizeAbsoluteOrigin(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	if u.User != nil {
		return ""
	}
	host := sanitizeHost(u.Host)
	if host == "" {
		return ""
	}
	return scheme + "://" + host
}

func sanitizeHost(raw string) string {
	host := strings.TrimSpace(raw)
	if host == "" || len(host) > 255 {
		return ""
	}
	// Reject path, query, credentials, whitespace, or control bytes to prevent Host Header injection
	// (拒绝路径、凭据、空白与控制字符，防范 Host 头注入)
	for i := 0; i < len(host); i++ {
		c := host[i]
		if c <= 0x20 || c >= 0x7f || c == '/' || c == '\\' || c == '@' || c == '?' || c == '#' || c == '"' || c == '\'' {
			return ""
		}
	}
	u, err := url.Parse("http://" + host)
	if err != nil || u.Host != host || u.Hostname() == "" {
		return ""
	}
	return strings.ToLower(host)
}
