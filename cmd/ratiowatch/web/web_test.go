package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/webpages"
)

type stubSiteConfig struct{}

func (stubSiteConfig) PublicURL() string { return "https://rw.example.test" }
func (stubSiteConfig) MirrorURL() string { return "" }

type stubPublicProvider struct {
	blockedHost string
}

func (s *stubPublicProvider) PublicFeatureEnabled() bool   { return true }
func (s *stubPublicProvider) DefaultPublishSnapshot() bool { return true }
func (s *stubPublicProvider) IndexMinDays() int            { return 3 }
func (s *stubPublicProvider) ListPublicSites(_ context.Context, filter webpages.PublicSiteFilter) (webpages.PublicSiteList, error) {
	return webpages.PublicSiteList{
		Total:         1,
		TotalObserved: 1,
		ZeroHikeCount: 1,
		Page:          filter.Page,
		PageSize:      filter.PageSize,
		Items: []webpages.PublicSiteSummary{
			{
				Host:              "alpha.example",
				Protocol:          "sub2api",
				RatioPath:         "/api/v1/model-plaza",
				Status:            webpages.PublicSiteStatusActive,
				ObservedDays:      10,
				GroupCount:        2,
				MinRatioMicros:    1_000_000,
				MedianRatioMicros: 1_000_000,
				MaxRatioMicros:    1_200_000,
				LastOKAt:          time.Now().UTC(),
				UpdatedAt:         time.Now().UTC(),
			},
		},
	}, nil
}
func (s *stubPublicProvider) ListFeaturedPublicSites(_ context.Context, _ int) ([]webpages.PublicSiteSummary, error) {
	return nil, nil
}
func (s *stubPublicProvider) GetPublicSiteProfile(_ context.Context, host string) (*webpages.PublicSiteProfile, error) {
	if host == s.blockedHost {
		return nil, webpages.ErrPublicSiteBlocked
	}
	if host != "alpha.example" {
		return nil, nil
	}
	now := time.Now().UTC()
	return &webpages.PublicSiteProfile{
		Site: webpages.PublicSiteSummary{
			Host:              "alpha.example",
			Protocol:          "sub2api",
			RatioPath:         "/api/v1/model-plaza",
			Status:            webpages.PublicSiteStatusActive,
			ObservedDays:      10,
			GroupCount:        1,
			MinRatioMicros:    1_000_000,
			MedianRatioMicros: 1_000_000,
			MaxRatioMicros:    1_000_000,
			LastOKAt:          now,
			UpdatedAt:         now,
		},
		Groups: []webpages.PublicGroupItem{
			{
				GroupKey:    "id:1",
				Name:        "default",
				RatioMicros: 1_000_000,
			},
		},
		Indexable: true,
	}, nil
}
func (s *stubPublicProvider) GetPublicSnapshot(_ context.Context, shortID string) (*webpages.PublicSnapshotDetail, error) {
	if shortID != "AbCd1234" {
		return nil, nil
	}
	return &webpages.PublicSnapshotDetail{
		ShortID:        "AbCd1234",
		Host:           "alpha.example",
		Protocol:       "sub2api",
		RatioPath:      "/api/v1/model-plaza",
		Status:         webpages.PublicSnapshotStatusSuccess,
		GroupCount:     1,
		MinRatioMicros: 1_000_000,
		MaxRatioMicros: 1_000_000,
		Groups: []webpages.PublicGroupItem{
			{GroupKey: "id:1", Name: "default", RatioMicros: 1_000_000},
		},
		ProbedAt:   time.Now().UTC(),
		SiteExists: true,
	}, nil
}
func (s *stubPublicProvider) ListPublishedReports(_ context.Context) ([]webpages.PublicReportSummary, error) {
	return nil, nil
}
func (s *stubPublicProvider) GetPublishedReport(_ context.Context, month string) (*webpages.PublicReportDetail, error) {
	if month != "2026-12" {
		return nil, nil
	}
	now := time.Now().UTC()
	return &webpages.PublicReportDetail{
		Summary: webpages.PublicReportSummary{
			MonthKey:          "2026-12",
			ObservedSiteCount: 1,
			PublishedAt:       now,
			UpdatedAt:         now,
		},
	}, nil
}
func (s *stubPublicProvider) ListSitemapEntries(_ context.Context) (webpages.PublicSitemapData, error) {
	return webpages.PublicSitemapData{}, nil
}

func TestHandlerDispatchOrderAndCacheInvalidator(t *testing.T) {
	spaFS := fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("<!doctype html><html><body>SPA_SHELL</body></html>")},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log('ok');")},
	}
	prov := &stubPublicProvider{}
	var invalidateFn func(host, shortID string)
	ssr := webpages.New(stubSiteConfig{}).WithPublicData(prov)
	invalidateFn = ssr.InvalidateOGCache
	h := handlerFor(spaFS, ssr, true)

	ssrRoutes := []struct {
		path       string
		wantStatus int
		wantType   string
	}{
		{"/", http.StatusOK, "text/html"},
		{"/sites", http.StatusOK, "text/html"},
		{"/en/sites", http.StatusOK, "text/html"},
		{"/site/alpha.example", http.StatusOK, "text/html"},
		{"/r/AbCd1234", http.StatusOK, "text/html"},
		{"/compare/veridrop-vs-ratiowatch", http.StatusOK, "text/html"},
		{"/en/compare/veridrop-vs-ratiowatch", http.StatusOK, "text/html"},
		{"/reports", http.StatusOK, "text/html"},
		{"/reports/2026-12", http.StatusOK, "text/html"},
		{"/og/site/alpha.example.png", http.StatusOK, "image/png"},
		{"/sitemap.xml", http.StatusOK, "application/xml"},
		{"/sitemap-static.xml", http.StatusOK, "application/xml"},
	}

	for _, tc := range ssrRoutes {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != tc.wantStatus {
			t.Errorf("GET %s: status = %d, want %d", tc.path, rec.Code, tc.wantStatus)
		}
		if !strings.Contains(rec.Header().Get("Content-Type"), tc.wantType) {
			t.Errorf("GET %s: Content-Type = %q, want %q", tc.path, rec.Header().Get("Content-Type"), tc.wantType)
		}
		if strings.Contains(rec.Body.String(), "SPA_SHELL") {
			t.Errorf("GET %s: hijacked by SPA fallback", tc.path)
		}
	}

	// Verify OG cache invalidation works when host is soft-blocked (验证软屏蔽后失效 OG 缓存立即返 410)
	prov.blockedHost = "alpha.example"
	invalidateFn("alpha.example", "")
	recGone := httptest.NewRecorder()
	h.ServeHTTP(recGone, httptest.NewRequest(http.MethodGet, "/og/site/alpha.example.png", nil))
	if recGone.Code != http.StatusGone {
		t.Fatalf("GET /og/site/alpha.example.png after block: status = %d, want 410", recGone.Code)
	}
	if got := recGone.Header().Get("X-Robots-Tag"); got != "noindex, nofollow" {
		t.Fatalf("X-Robots-Tag = %q, want noindex, nofollow", got)
	}

	// Verify SPA routes carry X-Robots-Tag: noindex, nofollow (验证控制台与登录路由由 SPA 兜底且禁止收录)
	for _, spaPath := range []string{"/app", "/app/admin", "/login", "/register"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, spaPath, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s: status = %d, want 200", spaPath, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "SPA_SHELL") {
			t.Errorf("GET %s: expected SPA shell", spaPath)
		}
		if got := rec.Header().Get("X-Robots-Tag"); got != "noindex, nofollow" {
			t.Errorf("GET %s: X-Robots-Tag = %q, want noindex, nofollow", spaPath, got)
		}
	}

	// Verify unmatched /api returns JSON 404 (验证未命中 /api 返回 JSON 404)
	recAPI := httptest.NewRecorder()
	h.ServeHTTP(recAPI, httptest.NewRequest(http.MethodGet, "/api/unknown-route", nil))
	if recAPI.Code != http.StatusNotFound {
		t.Fatalf("GET /api/unknown-route: status = %d, want 404", recAPI.Code)
	}
	if !strings.Contains(recAPI.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("GET /api/unknown-route: Content-Type = %q, want application/json", recAPI.Header().Get("Content-Type"))
	}

	// Verify static asset serves directly (验证 dist/assets 静态资源直出)
	recAsset := httptest.NewRecorder()
	h.ServeHTTP(recAsset, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if recAsset.Code != http.StatusOK {
		t.Fatalf("GET /assets/app.js: status = %d, want 200", recAsset.Code)
	}
	if !strings.Contains(recAsset.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("GET /assets/app.js: Cache-Control = %q, want immutable", recAsset.Header().Get("Cache-Control"))
	}
}

func TestUnknownPathsReturnReal404AndKnownSPARoutesReturn200(t *testing.T) {
	spaFS := fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("<!doctype html><html><body>SPA_SHELL</body></html>")},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log('ok');")},
	}
	ssr := webpages.New(stubSiteConfig{}).WithPublicData(&stubPublicProvider{})
	h := handlerFor(spaFS, ssr, true)

	// Known SPA routes must return 200 SPA shell with noindex, nofollow (合法 SPA 路由返 200 壳页并禁收录)
	spaCases := []string{
		"/app",
		"/app/",
		"/app/admin",
		"/app/monitors",
		"/login",
		"/login/",
		"/register",
		"/register/",
	}
	for _, p := range spaCases {
		t.Run("spa_200_"+p, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: status = %d, want 200", p, rec.Code)
			}
			if !strings.Contains(rec.Body.String(), "SPA_SHELL") {
				t.Errorf("GET %s: expected SPA shell body", p)
			}
			if got := rec.Header().Get("X-Robots-Tag"); got != "noindex, nofollow" {
				t.Errorf("GET %s: X-Robots-Tag = %q, want noindex, nofollow", p, got)
			}
		})
	}

	// Favicon routes must serve real icon payloads directly (图标路由直出真实图标，绝不落入 SPA)
	iconCases := []struct {
		path     string
		wantType string
	}{
		{"/favicon.ico", "image/x-icon"},
		{"/favicon.svg", "image/svg+xml"},
		{"/favicon-48x48.png", "image/png"},
		{"/favicon-192x192.png", "image/png"},
		{"/apple-touch-icon.png", "image/png"},
	}
	for _, tc := range iconCases {
		t.Run("icon_200_"+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: status = %d, want 200", tc.path, rec.Code)
			}
			if got := rec.Header().Get("Content-Type"); got != tc.wantType {
				t.Errorf("GET %s: Content-Type = %q, want %q", tc.path, got, tc.wantType)
			}
			if strings.Contains(rec.Body.String(), "SPA_SHELL") {
				t.Errorf("GET %s: hijacked by SPA fallback", tc.path)
			}
		})
	}

	// Unknown paths must return real HTTP 404 with noindex, nofollow (未知路径返回真实 404 消除 Soft 404)
	unknownCases := []string{
		"/nonexistent-seo-test-404",
		"/llms-full.txt",
		"/today",
		"/application",
		"/admin",
		"/random.txt",
		"/missing.xml",
		"/assets/nonexistent.js",
		"/en/nonexistent-page",
		"/app/../evil",
	}
	for _, p := range unknownCases {
		t.Run("unknown_404_"+p, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("GET %s: status = %d, want 404", p, rec.Code)
			}
			if got := rec.Header().Get("X-Robots-Tag"); got != "noindex, nofollow" {
				t.Errorf("GET %s: X-Robots-Tag = %q, want noindex, nofollow", p, got)
			}
			body := rec.Body.String()
			if strings.Contains(body, "SPA_SHELL") {
				t.Errorf("GET %s: unknown path must not return SPA shell", p)
			}
			if !strings.Contains(body, `href="/"`) {
				t.Errorf("GET %s: 404 page should include link back to /", p)
			}
		})
	}

	// HEAD to unknown path returns 404 with empty body (HEAD 未知路径返回 404 且无响应体)
	recHead := httptest.NewRecorder()
	h.ServeHTTP(recHead, httptest.NewRequest(http.MethodHead, "/nonexistent-seo-test-404", nil))
	if recHead.Code != http.StatusNotFound {
		t.Fatalf("HEAD /nonexistent-seo-test-404: status = %d, want 404", recHead.Code)
	}
	if recHead.Body.Len() != 0 {
		t.Errorf("HEAD /nonexistent-seo-test-404: expected empty body, got %d bytes", recHead.Body.Len())
	}
}
