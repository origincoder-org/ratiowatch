package webpages

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/xml"
	"html"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/shared/buildinfo"
)

type stubSiteConfig struct {
	publicURL string
	mirrorURL string
}

func (s stubSiteConfig) PublicURL() string { return s.publicURL }
func (s stubSiteConfig) MirrorURL() string { return s.mirrorURL }

type stubPublicData struct {
	enabled        bool
	defaultPublish bool
	indexMinDays   int
	featured       []PublicSiteSummary
	featuredSet    bool
	sites          map[string]*PublicSiteProfile
	blockedHosts   map[string]bool
	snapshots      map[string]*PublicSnapshotDetail
	reports        map[string]*PublicReportDetail
	sitemapData    PublicSitemapData
	profileCalls   int
	snapshotCalls  int
}

func newTestPublicData() *stubPublicData {
	now := time.Date(2026, 12, 12, 6, 35, 8, 0, time.UTC)
	yesterday := now.Add(-24 * time.Hour)

	alphaProfile := &PublicSiteProfile{
		Site: PublicSiteSummary{
			Host:              "relay-alpha.example",
			Protocol:          "sub2api",
			RatioPath:         "/api/v1/model-plaza",
			Status:            PublicSiteStatusActive,
			VerifiedBadge:     PublicBadgeOfficialVerified,
			OfficialURL:       "https://relay-alpha.example/",
			ObservedDays:      30,
			GroupCount:        4,
			MinRatioMicros:    800_000,
			MedianRatioMicros: 1_100_000,
			MaxRatioMicros:    1_500_000,
			Changes30d:        3,
			MaxHikeBps30d:     5000,
			RenameCount30d:    1,
			RemoveCount30d:    0,
			LastOKAt:          now,
			UpdatedAt:         now,
			LatestSnapshotID:  "8kP2mX9a",
		},
		Groups: []PublicGroupItem{
			{
				GroupKey:          "id:14",
				Name:              "claude-max",
				PreviousName:      "claude-pro",
				RatioMicros:       1_500_000,
				DeltaBps:          5000,
				HasDelta:          true,
				MinRatioMicros30d: 900_000,
				MaxRatioMicros30d: 1_500_000,
			},
			{
				GroupKey:          "id:12",
				Name:              "claude-sonnet",
				RatioMicros:       1_000_000,
				DeltaBps:          0,
				HasDelta:          true,
				MinRatioMicros30d: 1_000_000,
				MaxRatioMicros30d: 1_000_000,
			},
			{
				GroupKey:          "id:21",
				Name:              "gpt-4o-direct",
				RatioMicros:       850_000,
				DeltaBps:          -1500,
				HasDelta:          true,
				MinRatioMicros30d: 850_000,
				MaxRatioMicros30d: 1_000_000,
			},
			{
				GroupKey:          "id:25",
				Name:              "gemini-pro",
				RatioMicros:       800_000,
				DeltaBps:          0,
				HasDelta:          true,
				MinRatioMicros30d: 800_000,
				MaxRatioMicros30d: 800_000,
			},
		},
		DailyPoints: []PublicDailyPoint{
			{BizDate: "2026-12-09", MinRatioMicros: 800_000, MedianRatioMicros: 950_000, MaxRatioMicros: 1_000_000, GroupCount: 4, SampledAt: now.Add(-72 * time.Hour)},
			{BizDate: "2026-12-10", MinRatioMicros: 800_000, MedianRatioMicros: 1_000_000, MaxRatioMicros: 1_200_000, GroupCount: 4, MaxHikeBps: 2000, SampledAt: now.Add(-48 * time.Hour)},
			{BizDate: "2026-12-11", MinRatioMicros: 800_000, MedianRatioMicros: 1_100_000, MaxRatioMicros: 1_500_000, GroupCount: 4, MaxHikeBps: 5000, SampledAt: yesterday},
			{BizDate: "2026-12-12", MinRatioMicros: 800_000, MedianRatioMicros: 1_100_000, MaxRatioMicros: 1_500_000, GroupCount: 4, SampledAt: now},
		},
		Events: []PublicSiteEvent{
			{
				EventTime:    yesterday,
				Kind:         "hike",
				GroupKey:     "id:14",
				GroupName:    "claude-max",
				BeforeMicros: 1_000_000,
				AfterMicros:  1_500_000,
				DeltaBps:     5000,
			},
			{
				EventTime:    now.Add(-96 * time.Hour),
				Kind:         "rename",
				GroupKey:     "id:14",
				GroupName:    "claude-max",
				PreviousName: "claude-pro",
			},
		},
		Indexable: true,
	}

	thinProfile := &PublicSiteProfile{
		Site: PublicSiteSummary{
			Host:              "new-relay.example",
			Protocol:          "newapi",
			RatioPath:         "/api/pricing",
			Status:            PublicSiteStatusActive,
			VerifiedBadge:     PublicBadgeNone,
			ObservedDays:      1,
			GroupCount:        2,
			MinRatioMicros:    1_000_000,
			MedianRatioMicros: 1_000_000,
			MaxRatioMicros:    1_100_000,
			LastOKAt:          now,
			UpdatedAt:         now,
		},
		Groups: []PublicGroupItem{
			{GroupKey: "name:default", Name: "default", RatioMicros: 1_000_000},
			{GroupKey: "name:vip", Name: "vip", RatioMicros: 1_100_000},
		},
		Indexable: false,
	}

	snapOK := &PublicSnapshotDetail{
		ShortID:        "8kP2mX9a",
		Host:           "relay-alpha.example",
		Protocol:       "sub2api",
		RatioPath:      "/api/v1/model-plaza",
		Status:         PublicSnapshotStatusSuccess,
		GroupCount:     4,
		MinRatioMicros: 800_000,
		MaxRatioMicros: 1_500_000,
		Groups:         alphaProfile.Groups,
		ProbedAt:       now,
		SiteExists:     true,
	}

	snapBlocked := &PublicSnapshotDetail{
		ShortID:     "Blocked01",
		Host:        "blocked-relay.example",
		Protocol:    "newapi",
		RatioPath:   "/api/pricing",
		Status:      PublicSnapshotStatusSuccess,
		GroupCount:  1,
		ProbedAt:    now,
		SiteBlocked: true,
	}

	reportDec := &PublicReportDetail{
		Summary: PublicReportSummary{
			MonthKey:           "2026-12",
			ObservedSiteCount:  42,
			TotalSnapshotCount: 1860,
			ZeroHikeSiteCount:  29,
			HikeEventCount:     21,
			DropEventCount:     9,
			RenameEventCount:   4,
			RemoveEventCount:   3,
			MaxHikeBps:         6000,
			SummaryZH:          "2026 年 12 月公开观察池脱敏统计：近七成公开站保持零涨价。",
			SummaryEN:          "December 2026 anonymized public pool summary: 69% of observed relays recorded zero hikes.",
			PublishedAt:        now,
			UpdatedAt:          now,
		},
		Sub2APISiteCount: 24,
		NewAPISiteCount:  18,
		Distribution: PublicReportDistribution{
			Drops:          9,
			SmallHikes:     13,
			MediumHikes:    6,
			LargeHikes:     2,
			RenameOrRemove: 7,
		},
	}

	return &stubPublicData{
		enabled:        true,
		defaultPublish: true,
		indexMinDays:   3,
		sites: map[string]*PublicSiteProfile{
			"relay-alpha.example": alphaProfile,
			"new-relay.example":   thinProfile,
		},
		blockedHosts: map[string]bool{
			"blocked-relay.example": true,
		},
		snapshots: map[string]*PublicSnapshotDetail{
			"8kP2mX9a":  snapOK,
			"Blocked01": snapBlocked,
		},
		reports: map[string]*PublicReportDetail{
			"2026-12": reportDec,
		},
		sitemapData: PublicSitemapData{
			Sites: []PublicSitemapRecord{
				{Key: "relay-alpha.example", UpdatedAt: now},
			},
			Snapshots: []PublicSitemapRecord{
				{Key: "8kP2mX9a", UpdatedAt: now},
			},
			Reports: []PublicSitemapRecord{
				{Key: "2026-12", UpdatedAt: now},
			},
			StaticLastMod: now,
		},
	}
}

func (s *stubPublicData) PublicFeatureEnabled() bool   { return s.enabled }
func (s *stubPublicData) DefaultPublishSnapshot() bool { return s.defaultPublish }
func (s *stubPublicData) IndexMinDays() int            { return s.indexMinDays }

func (s *stubPublicData) ListPublicSites(_ context.Context, filter PublicSiteFilter) (PublicSiteList, error) {
	items := make([]PublicSiteSummary, 0, len(s.sites))
	for _, p := range s.sites {
		if filter.Protocol != "" && p.Site.Protocol != filter.Protocol {
			continue
		}
		if filter.Query != "" && !strings.Contains(p.Site.Host, strings.ToLower(filter.Query)) {
			continue
		}
		items = append(items, p.Site)
	}
	return PublicSiteList{
		Items:         items,
		Total:         int64(len(items)),
		TotalObserved: int64(len(s.sites)),
		ZeroHikeCount: 1,
		Page:          filter.Page,
		PageSize:      filter.PageSize,
	}, nil
}

func (s *stubPublicData) ListFeaturedPublicSites(_ context.Context, limit int) ([]PublicSiteSummary, error) {
	if s.featuredSet {
		if limit <= 0 || len(s.featured) <= limit {
			out := make([]PublicSiteSummary, len(s.featured))
			copy(out, s.featured)
			return out, nil
		}
		out := make([]PublicSiteSummary, limit)
		copy(out, s.featured[:limit])
		return out, nil
	}
	out := make([]PublicSiteSummary, 0, limit)
	for _, p := range s.sites {
		out = append(out, p.Site)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (s *stubPublicData) GetPublicSiteProfile(_ context.Context, host string) (*PublicSiteProfile, error) {
	s.profileCalls++
	if s.blockedHosts[host] {
		return nil, ErrPublicSiteBlocked
	}
	return s.sites[host], nil
}

func (s *stubPublicData) GetPublicSnapshot(_ context.Context, shortID string) (*PublicSnapshotDetail, error) {
	s.snapshotCalls++
	snap, ok := s.snapshots[shortID]
	if !ok {
		return nil, nil
	}
	if snap.SiteBlocked || s.blockedHosts[snap.Host] {
		return nil, ErrPublicSiteBlocked
	}
	return snap, nil
}

func (s *stubPublicData) ListPublishedReports(_ context.Context) ([]PublicReportSummary, error) {
	out := make([]PublicReportSummary, 0, len(s.reports))
	for _, r := range s.reports {
		out = append(out, r.Summary)
	}
	return out, nil
}

func (s *stubPublicData) GetPublishedReport(_ context.Context, month string) (*PublicReportDetail, error) {
	return s.reports[month], nil
}

func (s *stubPublicData) ListSitemapEntries(_ context.Context) (PublicSitemapData, error) {
	return s.sitemapData, nil
}

var (
	reH1Open   = regexp.MustCompile(`<h1\b`)
	reJSONLD   = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)
	reIDAttr   = regexp.MustCompile(`\bid="([^"]+)"`)
	reHrefAttr = regexp.MustCompile(`href="([^"]+)"`)
)

func TestRenderAllPublicSSRPagesGuard(t *testing.T) {
	data := newTestPublicData()
	h := New(stubSiteConfig{publicURL: "https://ratiowatch.org"}).WithPublicData(data)

	routes := []string{
		RouteHomeZH,
		RouteHomeEN,
		RouteSitesZH,
		RouteSitesEN,
		"/site/relay-alpha.example",
		"/en/site/relay-alpha.example",
		"/r/8kP2mX9a",
		"/en/r/8kP2mX9a",
		RouteCompareVeridropZH,
		RouteCompareVeridropEN,
		RouteReportsZH,
		RouteReportsEN,
		"/reports/2026-12",
		"/en/reports/2026-12",
		RouteGuideZH,
		RouteGuideEN,
		RouteDeployZH,
		RouteDeployEN,
	}

	renderedPages := make(map[string]string, len(routes))

	for _, route := range routes {
		t.Run(route, func(t *testing.T) {
			if !h.Handles(route) {
				t.Fatalf("Handler.Handles(%q) = false, want true", route)
			}
			req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+route, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: status %d, want 200", route, rec.Code)
			}
			body := rec.Body.String()
			renderedPages[route] = body

			// Exactly one <h1> per page (每页恰好 1 个 h1)
			if h1Count := len(reH1Open.FindAllStringIndex(body, -1)); h1Count != 1 {
				t.Errorf("GET %s: found %d <h1> tags, want exactly 1", route, h1Count)
			}

			// Zero hardcoded origincoder.com and zero forbidden legacy brand name (彻底清零软广与旧称)
			if strings.Contains(strings.ToLower(body), "origincoder.com") {
				t.Errorf("GET %s: rendered HTML contains forbidden origincoder.com", route)
			}
			if strings.Contains(body, "率观") {
				t.Errorf("GET %s: rendered HTML contains forbidden legacy brand name", route)
			}

			// Keep machine endpoints out of visible HTML footers while serving them directly to crawlers
			// (公开 HTML 页面页脚不展示 /llms.txt 与 /sitemap.xml 链接，对应接口仅直接提供给 SEO/GEO 爬虫)
			for _, hiddenHref := range []string{`href="/llms.txt"`, `href="/sitemap.xml"`} {
				if strings.Contains(body, hiddenHref) {
					t.Errorf("GET %s: rendered HTML must not expose footer link %s", route, hiddenHref)
				}
			}

			// All JSON-LD blocks must be strictly valid JSON via sonic and contain zero fabricated aggregateRating
			// (全部 JSON-LD 严格经 sonic 解析通过且严禁虚构 aggregateRating)
			blocks := reJSONLD.FindAllStringSubmatch(body, -1)
			if len(blocks) == 0 {
				t.Errorf("GET %s: expected at least one JSON-LD script block", route)
			}
			for i, match := range blocks {
				rawJSON := match[1]
				if strings.Contains(strings.ToLower(rawJSON), "aggregaterating") {
					t.Errorf("GET %s: JSON-LD block %d contains forbidden aggregateRating", route, i)
				}
				var parsed map[string]any
				if err := sonic.ConfigStd.Unmarshal([]byte(rawJSON), &parsed); err != nil {
					t.Errorf("GET %s: JSON-LD block %d invalid JSON: %v", route, i, err)
					continue
				}
				if parsed["@context"] != "https://schema.org" {
					t.Errorf("GET %s: JSON-LD block %d missing schema.org @context", route, i)
				}
				if _, ok := parsed["@type"].(string); !ok {
					t.Errorf("GET %s: JSON-LD block %d missing @type", route, i)
				}
			}
		})
	}

	// Verify homepage opt-in checkbox & public radar section (校验首页公开快照勾选框与速览区块)
	for _, homeRoute := range []string{RouteHomeZH, RouteHomeEN} {
		html := renderedPages[homeRoute]
		if !strings.Contains(html, `id="quick-publish-snapshot"`) || !strings.Contains(html, `checked`) {
			t.Errorf("%s: missing default-checked #quick-publish-snapshot checkbox", homeRoute)
		}
		if !strings.Contains(html, `id="public-directory"`) {
			t.Errorf("%s: missing #public-directory radar section", homeRoute)
		}
		if !strings.Contains(html, `value=""`) {
			t.Errorf("%s: homepage #quick-url-input should default to empty value", homeRoute)
		}
	}

	// Verify every same-site #anchor in /llms.txt and rendered footers resolves to a real DOM id
	// (校验 /llms.txt 与全站链接中的所有同域 #anchor 在目标页面真实存在)
	pageIDs := make(map[string]map[string]bool, len(renderedPages))
	for route, html := range renderedPages {
		ids := make(map[string]bool)
		for _, m := range reIDAttr.FindAllStringSubmatch(html, -1) {
			ids[m[1]] = true
		}
		pageIDs[route] = ids
	}

	llmsReq := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org/llms.txt", nil)
	llmsRec := httptest.NewRecorder()
	h.ServeHTTP(llmsRec, llmsReq)
	if llmsRec.Code != http.StatusOK {
		t.Fatalf("GET /llms.txt status %d, want 200", llmsRec.Code)
	}
	llmsBody := llmsRec.Body.String()
	if !strings.Contains(llmsBody, "# 倍率监控服务 RatioWatch") || !strings.Contains(llmsBody, "https://ratiowatch.org/sitemap.xml") {
		t.Errorf("GET /llms.txt returned unexpected content")
	}
	reLLMsAnchor := regexp.MustCompile(`https://ratiowatch\.org(/[a-zA-Z0-9/_-]*)?#([a-zA-Z0-9_-]+)`)
	for _, m := range reLLMsAnchor.FindAllStringSubmatch(llmsBody, -1) {
		targetRoute := m[1]
		if targetRoute == "" {
			targetRoute = "/"
		}
		anchor := m[2]
		ids, ok := pageIDs[targetRoute]
		if !ok {
			t.Errorf("/llms.txt references anchor #%s on untested route %q", anchor, targetRoute)
			continue
		}
		if !ids[anchor] {
			t.Errorf("/llms.txt dead anchor: route %q missing id=%q", targetRoute, anchor)
		}
	}

	for sourceRoute, html := range renderedPages {
		for _, m := range reHrefAttr.FindAllStringSubmatch(html, -1) {
			href := m[1]
			if !strings.Contains(href, "#") || strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
				continue
			}
			parsed, err := url.Parse(href)
			if err != nil || parsed.Fragment == "" {
				continue
			}
			targetRoute := parsed.Path
			if targetRoute == "" {
				targetRoute = sourceRoute
			}
			ids, ok := pageIDs[targetRoute]
			if !ok {
				continue
			}
			if !ids[parsed.Fragment] {
				t.Errorf("dead internal anchor from %q to %q (missing id=%q)", sourceRoute, href, parsed.Fragment)
			}
		}
	}
}

func TestRobotsTxtAllowsAll17AICrawlers(t *testing.T) {
	if len(AICrawlers) != 17 {
		t.Fatalf("AICrawlers count = %d, want 17", len(AICrawlers))
	}
	h := New(stubSiteConfig{publicURL: "https://ratiowatch.org"})
	req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org/robots.txt", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /robots.txt status %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, bot := range AICrawlers {
		wantBlock := "User-agent: " + bot + "\nAllow: /"
		if !strings.Contains(body, wantBlock) {
			t.Errorf("/robots.txt missing explicit Allow rule for AI crawler %q", bot)
		}
	}
	for _, disallow := range []string{"Disallow: /api/", "Disallow: /app", "Disallow: /login", "Disallow: /register"} {
		if !strings.Contains(body, disallow) {
			t.Errorf("/robots.txt missing %q", disallow)
		}
	}
	if !strings.Contains(body, "Sitemap: https://ratiowatch.org/sitemap.xml") {
		t.Errorf("/robots.txt missing canonical Sitemap line")
	}
}

func TestDirectoryCanonicalAndThinContentAndSoftBlock410(t *testing.T) {
	data := newTestPublicData()
	h := New(stubSiteConfig{publicURL: "https://ratiowatch.org"}).WithPublicData(data)

	// 1. Filtered /sites canonical normalization + X-Robots-Tag: noindex, follow
	t.Run("filtered_sites_canonical_and_noindex", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org/sites?protocol=sub2api&sort=changes&utm_source=test", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status %d, want 200", rec.Code)
		}
		if got := rec.Header().Get("X-Robots-Tag"); got != RobotsNoindexFollow {
			t.Errorf("X-Robots-Tag = %q, want %q", got, RobotsNoindexFollow)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `<link rel="canonical" href="https://ratiowatch.org/sites">`) {
			t.Errorf("canonical was not normalized to clean /sites")
		}
		if !strings.Contains(body, `<meta name="robots" content="noindex, follow">`) {
			t.Errorf("missing noindex, follow meta tag on filtered /sites")
		}
	})

	// 2. Thin-content site (< 3 observed days, no badge) -> 200 + noindex, follow
	t.Run("thin_site_noindex_guard", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org/site/new-relay.example", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status %d, want 200", rec.Code)
		}
		if got := rec.Header().Get("X-Robots-Tag"); got != RobotsNoindexFollow {
			t.Errorf("X-Robots-Tag = %q, want %q", got, RobotsNoindexFollow)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `<meta name="robots" content="noindex, follow">`) {
			t.Errorf("thin site page missing meta robots noindex, follow")
		}
	})

	// 3. Soft-blocked site, snapshots & OG images -> 410 Gone + noindex, nofollow
	blockedPaths := []string{
		"/site/blocked-relay.example",
		"/en/site/blocked-relay.example",
		"/r/Blocked01",
		"/en/r/Blocked01",
		"/og/site/blocked-relay.example.png",
		"/og/r/Blocked01.png",
	}
	for _, p := range blockedPaths {
		t.Run("blocked_410_"+p, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+p, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusGone {
				t.Fatalf("GET %s: status %d, want 410 Gone", p, rec.Code)
			}
			if got := rec.Header().Get("X-Robots-Tag"); got != RobotsNoindexNofollow {
				t.Errorf("GET %s: X-Robots-Tag = %q, want %q", p, got, RobotsNoindexNofollow)
			}
			if !strings.HasSuffix(p, ".png") {
				body := rec.Body.String()
				if h1Count := len(reH1Open.FindAllStringIndex(body, -1)); h1Count != 1 {
					t.Errorf("GET %s: 410 page has %d <h1> tags, want 1", p, h1Count)
				}
			}
		})
	}
}

func TestDynamicOGImagesDimensionsETagAndInvalidation(t *testing.T) {
	data := newTestPublicData()
	h := New(stubSiteConfig{publicURL: "https://ratiowatch.org"}).WithPublicData(data)

	cases := []struct {
		path          string
		wantCacheCtrl string
	}{
		{"/og/r/8kP2mX9a.png", "public, max-age=86400"},
		{"/og/site/relay-alpha.example.png", "public, max-age=3600"},
	}

	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+tc.path, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: status %d, want 200", tc.path, rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
				t.Errorf("Content-Type = %q, want image/png", ct)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != tc.wantCacheCtrl {
				t.Errorf("Cache-Control = %q, want %q", cc, tc.wantCacheCtrl)
			}
			etag := rec.Header().Get("ETag")
			if etag == "" {
				t.Fatalf("missing ETag header")
			}

			cfg, err := png.DecodeConfig(bytes.NewReader(rec.Body.Bytes()))
			if err != nil {
				t.Fatalf("invalid PNG output: %v", err)
			}
			if cfg.Width != 1200 || cfg.Height != 630 {
				t.Errorf("PNG dimensions = %dx%d, want 1200x630", cfg.Width, cfg.Height)
			}

			// Conditional If-None-Match -> 304 Not Modified (ETag 命中返回 304)
			req304 := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+tc.path, nil)
			req304.Header.Set("If-None-Match", etag)
			rec304 := httptest.NewRecorder()
			h.ServeHTTP(rec304, req304)
			if rec304.Code != http.StatusNotModified {
				t.Errorf("conditional GET %s: status %d, want 304", tc.path, rec304.Code)
			}
		})
	}

	// Verify InvalidateOGCache forces fresh re-render and soft-block returns 410 immediately
	// (校验缓存失效与软屏蔽后立返 410 Gone)
	h.InvalidateOGCache("relay-alpha.example", "8kP2mX9a")
	data.blockedHosts["relay-alpha.example"] = true

	req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org/og/site/relay-alpha.example.png", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusGone {
		t.Fatalf("after blocking + InvalidateOGCache, status = %d, want 410 Gone", rec.Code)
	}
}

func TestDynamicSitemapAndAutoSharding(t *testing.T) {
	data := newTestPublicData()
	customDate := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	data.sitemapData = PublicSitemapData{
		Sites: []PublicSitemapRecord{
			{Key: "relay-alpha.example", UpdatedAt: customDate},
			{Key: "relay-beta.example", UpdatedAt: customDate},
			{Key: "relay-gamma.example", UpdatedAt: customDate},
		},
		Snapshots: []PublicSitemapRecord{
			{Key: "8kP2mX9a", UpdatedAt: customDate},
			{Key: "9mQ3nY7b", UpdatedAt: customDate},
		},
		Reports: []PublicSitemapRecord{
			{Key: "2026-12", UpdatedAt: customDate},
		},
		StaticLastMod: customDate,
	}

	h := New(stubSiteConfig{publicURL: "https://ratiowatch.org"}).WithPublicData(data)

	// Under default 50,000 threshold -> single <urlset> with dynamic lastmod
	t.Run("single_urlset_under_threshold", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org/sitemap.xml", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "<urlset ") {
			t.Fatalf("expected <urlset>, got: %s", body)
		}
		if !strings.Contains(body, "<lastmod>2026-12-15</lastmod>") {
			t.Errorf("expected dynamic lastmod 2026-12-15 in sitemap")
		}
		if !strings.Contains(body, "https://ratiowatch.org/site/relay-alpha.example") {
			t.Errorf("missing dynamic site URL in sitemap")
		}
		if strings.Contains(body, "/new-relay.example") || strings.Contains(body, "/blocked-relay.example") {
			t.Errorf("thin or blocked sites must not appear in sitemap")
		}
		if strings.Contains(body, "/app") || strings.Contains(body, "/login") {
			t.Errorf("private routes must never appear in sitemap")
		}
		var doc any
		if err := xml.Unmarshal([]byte(body), &doc); err != nil {
			t.Fatalf("sitemap XML malformed: %v", err)
		}
	})

	// Over threshold -> automatically switches to <sitemapindex> and serves child shards
	t.Run("sharded_sitemapindex_over_threshold", func(t *testing.T) {
		origThreshold := sitemapShardThreshold
		sitemapShardThreshold = 4
		defer func() { sitemapShardThreshold = origThreshold }()

		req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org/sitemap.xml", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "<sitemapindex ") {
			t.Fatalf("expected <sitemapindex> when total URLs exceed threshold, got: %s", body)
		}
		for _, wantShard := range []string{
			"/sitemap-static.xml",
			"/sitemap-sites-1.xml",
			"/sitemap-sites-2.xml",
			"/sitemap-snapshots-1.xml",
			"/sitemap-reports.xml",
		} {
			if !strings.Contains(body, "https://ratiowatch.org"+wantShard) {
				t.Errorf("sitemapindex missing expected shard %s", wantShard)
			}
			shardReq := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+wantShard, nil)
			shardRec := httptest.NewRecorder()
			h.ServeHTTP(shardRec, shardReq)
			if shardRec.Code != http.StatusOK {
				t.Errorf("GET %s: status %d, want 200", wantShard, shardRec.Code)
			}
			if !strings.Contains(shardRec.Body.String(), "<urlset ") {
				t.Errorf("GET %s: expected <urlset>", wantShard)
			}
		}

		// Out-of-bounds shard returns 404 (越界分片返回 404)
		oobReq := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org/sitemap-sites-99.xml", nil)
		oobRec := httptest.NewRecorder()
		h.ServeHTTP(oobRec, oobReq)
		if oobRec.Code != http.StatusNotFound {
			t.Errorf("out-of-bounds shard status = %d, want 404", oobRec.Code)
		}
	})
}

func TestNilProviderAndFeatureDisabledFallback(t *testing.T) {
	// nil PublicDataProvider should safely render static pages and return 404 for dynamic records
	hNil := New(nil)
	for _, p := range []string{RouteHomeZH, RouteSitesZH, RouteCompareVeridropZH, RouteReportsZH} {
		req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+p, nil)
		rec := httptest.NewRecorder()
		hNil.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("nil provider GET %s: status %d, want 200", p, rec.Code)
		}
	}
	req404 := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org/site/missing.example", nil)
	rec404 := httptest.NewRecorder()
	hNil.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Errorf("nil provider GET /site/missing.example: status %d, want 404", rec404.Code)
	}

	// Disabled feature flag hides public directory/archives and opt-in checkbox on home
	disabledData := newTestPublicData()
	disabledData.enabled = false
	hDisabled := New(stubSiteConfig{publicURL: "https://ratiowatch.org"}).WithPublicData(disabledData)

	homeReq := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org/", nil)
	homeRec := httptest.NewRecorder()
	hDisabled.ServeHTTP(homeRec, homeReq)
	if homeRec.Code != http.StatusOK {
		t.Fatalf("disabled feature GET /: status %d, want 200", homeRec.Code)
	}
	if strings.Contains(homeRec.Body.String(), `id="quick-publish-snapshot"`) {
		t.Errorf("disabled feature should hide #quick-publish-snapshot on home")
	}

	sitesReq := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org/sites", nil)
	sitesRec := httptest.NewRecorder()
	hDisabled.ServeHTTP(sitesRec, sitesReq)
	if sitesRec.Code != http.StatusNotFound {
		t.Errorf("disabled feature GET /sites: status %d, want 404", sitesRec.Code)
	}
}

func TestResolveBaseURLIgnoresForwardingHeaders(t *testing.T) {
	cases := []struct {
		name      string
		publicURL string
		reqHost   string
		reqScheme string
		withTLS   bool
		fwdProto  string
		fwdHost   string
		want      string
	}{
		{
			name:      "configured_public_url_wins",
			publicURL: "https://monitor.example.org/",
			reqHost:   "127.0.0.1:8800",
			fwdProto:  "http",
			fwdHost:   "evil.example",
			want:      "https://monitor.example.org",
		},
		{
			name:      "direct_http_ignores_forwarded_headers",
			reqHost:   "127.0.0.1:8800",
			reqScheme: "http",
			fwdProto:  "https",
			fwdHost:   "spoofed.example",
			want:      "http://127.0.0.1:8800",
		},
		{
			name:     "direct_tls_uses_https_and_ignores_forwarded_headers",
			reqHost:  "SelfHost.Example",
			withTLS:  true,
			fwdProto: "http",
			fwdHost:  "spoofed.example",
			want:     "https://selfhost.example",
		},
		{
			name:    "poisoned_host_falls_back_to_default",
			reqHost: "evil.example/path",
			want:    DefaultPublicURL,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var cfg SiteConfigProvider
			if tc.publicURL != "" {
				cfg = stubSiteConfig{publicURL: tc.publicURL}
			}
			h := New(cfg)
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Host = tc.reqHost
			req.URL.Scheme = tc.reqScheme
			req.URL.Host = ""
			if tc.withTLS {
				req.TLS = &tls.ConnectionState{}
			}
			if tc.fwdProto != "" {
				req.Header.Set("X-Forwarded-Proto", tc.fwdProto)
			}
			if tc.fwdHost != "" {
				req.Header.Set("X-Forwarded-Host", tc.fwdHost)
			}
			if got := h.resolveBaseURL(req); got != tc.want {
				t.Fatalf("resolveBaseURL() = %q, want %q", got, tc.want)
			}
		})
	}

	if got := New(nil).resolveBaseURL(nil); got != DefaultPublicURL {
		t.Fatalf("resolveBaseURL(nil) = %q, want %q", got, DefaultPublicURL)
	}
}

func TestEnglishPluralizationAndFilterNormalization(t *testing.T) {
	t.Run("pluralize_helper_table", func(t *testing.T) {
		cases := []struct {
			n        int
			singular string
			plural   string
			want     string
		}{
			{0, "change", "changes", "0 changes"},
			{1, "change", "changes", "1 change"},
			{2, "change", "changes", "2 changes"},
			{1, "rename", "renames", "1 rename"},
			{1, "relay", "relays", "1 relay"},
			{1, "group", "groups", "1 group"},
			{1, "day", "days", "1 day"},
		}
		for _, tc := range cases {
			if got := PluralizeEN(tc.n, tc.singular, tc.plural); got != tc.want {
				t.Errorf("PluralizeEN(%d, %q, %q) = %q, want %q", tc.n, tc.singular, tc.plural, got, tc.want)
			}
			if got := PluralizeInt64EN(int64(tc.n), tc.singular, tc.plural); got != tc.want {
				t.Errorf("PluralizeInt64EN(%d, %q, %q) = %q, want %q", tc.n, tc.singular, tc.plural, got, tc.want)
			}
		}
	})

	t.Run("rendered_en_pages_singular_counts", func(t *testing.T) {
		now := time.Date(2026, 12, 12, 6, 35, 8, 0, time.UTC)
		singleSite := PublicSiteSummary{
			Host:              "single-relay.example",
			Protocol:          "sub2api",
			RatioPath:         "/api/v1/model-plaza",
			Status:            PublicSiteStatusActive,
			VerifiedBadge:     PublicBadgeOfficialVerified,
			ObservedDays:      1,
			GroupCount:        1,
			MinRatioMicros:    1_000_000,
			MedianRatioMicros: 1_000_000,
			MaxRatioMicros:    1_000_000,
			Changes30d:        1,
			MaxHikeBps30d:     1500,
			RenameCount30d:    1,
			RemoveCount30d:    1,
			LastOKAt:          now,
			UpdatedAt:         now,
			LatestSnapshotID:  "OneSnap1",
		}
		singleData := &stubPublicData{
			enabled:        true,
			defaultPublish: true,
			indexMinDays:   1,
			sites: map[string]*PublicSiteProfile{
				"single-relay.example": {
					Site: singleSite,
					Groups: []PublicGroupItem{
						{GroupKey: "id:1", Name: "default", RatioMicros: 1_000_000},
					},
					Indexable: true,
				},
			},
			snapshots: map[string]*PublicSnapshotDetail{
				"OneSnap1": {
					ShortID:        "OneSnap1",
					Host:           "single-relay.example",
					Protocol:       "sub2api",
					RatioPath:      "/api/v1/model-plaza",
					Status:         PublicSnapshotStatusSuccess,
					GroupCount:     1,
					MinRatioMicros: 1_000_000,
					MaxRatioMicros: 1_000_000,
					Groups:         []PublicGroupItem{{GroupKey: "id:1", Name: "default", RatioMicros: 1_000_000}},
					ProbedAt:       now,
					SiteExists:     true,
				},
			},
			reports: map[string]*PublicReportDetail{
				"2026-11": {
					Summary: PublicReportSummary{
						MonthKey:           "2026-11",
						ObservedSiteCount:  1,
						TotalSnapshotCount: 1,
						ZeroHikeSiteCount:  1,
						HikeEventCount:     1,
						DropEventCount:     1,
						RenameEventCount:   1,
						RemoveEventCount:   1,
						MaxHikeBps:         1500,
						PublishedAt:        now,
					},
				},
			},
		}

		h := New(stubSiteConfig{publicURL: "https://ratiowatch.org"}).WithPublicData(singleData)
		routes := []struct {
			path      string
			mustHave  []string
			forbidAll []string
		}{
			{
				path:      RouteHomeEN,
				mustHave:  []string{"1 group"},
				forbidAll: []string{"1 groups"},
			},
			{
				path:      RouteSitesEN,
				mustHave:  []string{"1 Public Site", "1 group", "1 change · +15.0%"},
				forbidAll: []string{"1 Public Sites", "1 groups", "1 changes", "1 sites"},
			},
			{
				path:      "/en/site/single-relay.example",
				mustHave:  []string{"1 Observed Day", "1 day", "1 rename · 1 removal", "1 public group", "1 recorded change"},
				forbidAll: []string{"1 Observed Days", "1 days", "1 renames", "1 removals", "1 public groups", "1 recorded changes", "1 changes"},
			},
			{
				path:      "/en/r/OneSnap1",
				mustHave:  []string{"Verified · 1 Group", "1 public group"},
				forbidAll: []string{"1 Groups", "1 public groups", "1 groups"},
			},
			{
				path:      RouteReportsEN,
				mustHave:  []string{"1 public relay", "1 zero-hike site"},
				forbidAll: []string{"1 public relays", "1 relays", "1 zero-hike sites"},
			},
			{
				path:      "/en/reports/2026-11",
				mustHave:  []string{"1 hike · 1 drop", "1 / 1 site had zero hikes", "1 upward adjustment", "1 downward reduction", "1 group rename", "1 group removal"},
				forbidAll: []string{"1 hikes", "1 drops", "1 sites", "1 relays", "1 upward adjustments", "1 downward reductions", "1 group renames", "1 group removals"},
			},
		}

		for _, tc := range routes {
			t.Run(tc.path, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+tc.path, nil)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code != http.StatusOK {
					t.Fatalf("GET %s: status %d, want 200", tc.path, rec.Code)
				}
				body := html.UnescapeString(rec.Body.String())
				for _, want := range tc.mustHave {
					if !strings.Contains(body, want) {
						t.Errorf("GET %s: missing expected singular phrase %q", tc.path, want)
					}
				}
				for _, bad := range tc.forbidAll {
					if strings.Contains(body, bad) {
						t.Errorf("GET %s: contains ungrammatical plural phrase %q", tc.path, bad)
					}
				}
			})
		}
	})

	t.Run("parse_public_site_filter_aliases", func(t *testing.T) {
		cases := []struct {
			rawQuery string
			wantTag  string
			wantSort string
		}{
			{"tag=zero_hike&sort=changes", "zero_hike", "changes"},
			{"tag=zero_hike_30d&sort=observed_days", "zero_hike", "observed"},
			{"tag=verified&sort=recent", "verified", "latest"},
			{"tag=official_verified&sort=observed", "verified", "observed"},
			{"tag=changed_7d", "changed_7d", "latest"},
			{"tag=unknown&sort=unknown", "", "latest"},
		}
		for _, tc := range cases {
			q, err := url.ParseQuery(tc.rawQuery)
			if err != nil {
				t.Fatalf("parse query %q: %v", tc.rawQuery, err)
			}
			got := parsePublicSiteFilter(q)
			if got.Tag != tc.wantTag || got.Sort != tc.wantSort {
				t.Errorf("parsePublicSiteFilter(%q) = {Tag:%q Sort:%q}, want {Tag:%q Sort:%q}", tc.rawQuery, got.Tag, got.Sort, tc.wantTag, tc.wantSort)
			}
		}
	})

	t.Run("radar_drop_only_site_renders_zero_hike_and_change_subtext", func(t *testing.T) {
		now := time.Date(2026, 12, 12, 6, 35, 8, 0, time.UTC)
		noBadgeData := &stubPublicData{
			enabled:        true,
			defaultPublish: true,
			indexMinDays:   3,
			sites: map[string]*PublicSiteProfile{
				"drop-only.example": {
					Site: PublicSiteSummary{
						Host:              "drop-only.example",
						Protocol:          "newapi",
						RatioPath:         "/api/pricing",
						Status:            PublicSiteStatusActive,
						VerifiedBadge:     PublicBadgeNone,
						ObservedDays:      10,
						GroupCount:        2,
						MinRatioMicros:    900_000,
						MedianRatioMicros: 950_000,
						MaxRatioMicros:    1_000_000,
						Changes30d:        1,
						MaxHikeBps30d:     0,
						LastOKAt:          now,
						UpdatedAt:         now,
					},
				},
			},
		}
		h := New(stubSiteConfig{publicURL: "https://ratiowatch.org"}).
			WithPublicData(noBadgeData).
			WithNow(func() time.Time { return now })
		for _, tc := range []struct {
			route     string
			wantBadge string
			wantSub   string
		}{
			{RouteHomeZH, "30 天零涨价", "30 天变动 1 次"},
			{RouteHomeEN, "30d zero hike", "1 change (30d)"},
		} {
			req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+tc.route, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: status %d, want 200", tc.route, rec.Code)
			}
			body := rec.Body.String()
			if strings.Contains(body, `class="radar-badges"`) || strings.Contains(body, `class="radar-grid"`) || strings.Contains(body, `class="radar-card"`) {
				t.Errorf("GET %s: legacy radar card/grid classes must not be rendered", tc.route)
			}
			if !strings.Contains(body, tc.wantBadge) || !strings.Contains(body, tc.wantSub) {
				t.Errorf("GET %s: missing expected change status %q / %q", tc.route, tc.wantBadge, tc.wantSub)
			}
		}
	})
}

func TestSanitizeOfficialURL(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "empty", raw: "", want: ""},
		{name: "spaces_only", raw: "   ", want: ""},
		{name: "valid_https", raw: "https://relay.example.com/", want: "https://relay.example.com/"},
		{name: "valid_http_trimmed", raw: "  http://relay.example.com/pricing?tab=1  ", want: "http://relay.example.com/pricing?tab=1"},
		{name: "uppercase_https", raw: "HTTPS://Relay.Example.com", want: "HTTPS://Relay.Example.com"},
		{name: "reject_javascript", raw: "javascript:alert(1)", want: ""},
		{name: "reject_javascript_mixed_case", raw: "JaVaScRiPt:alert(1)", want: ""},
		{name: "reject_data", raw: "data:text/html,<script>alert(1)</script>", want: ""},
		{name: "reject_ftp", raw: "ftp://relay.example.com/file", want: ""},
		{name: "reject_protocol_relative", raw: "//evil.example.com/path", want: ""},
		{name: "reject_relative_path", raw: "/pricing", want: ""},
		{name: "reject_bare_domain", raw: "relay.example.com", want: ""},
		{name: "reject_empty_host", raw: "https:///path", want: ""},
		{name: "reject_embedded_userinfo", raw: "https://trusted.com@evil.example.com/", want: ""},
		{name: "reject_embedded_space", raw: "https://relay.example.com/foo bar", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := SanitizeOfficialURL(tc.raw); got != tc.want {
				t.Errorf("SanitizeOfficialURL(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestFormatCSTShortDash(t *testing.T) {
	cases := []struct {
		name string
		in   time.Time
		want string
	}{
		{name: "zero_time_degrades_to_em_dash", in: time.Time{}, want: "—"},
		{name: "utc_converts_to_beijing", in: time.Date(2026, 12, 13, 2, 6, 0, 0, time.UTC), want: "12-13 10:06"},
		{name: "utc_evening_rolls_to_next_beijing_day", in: time.Date(2026, 12, 12, 17, 5, 0, 0, time.UTC), want: "12-13 01:05"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := FormatCSTShortDash(tc.in); got != tc.want {
				t.Errorf("FormatCSTShortDash(%v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestBuildRadarDailyDots(t *testing.T) {
	// 2026-12-12 17:30 UTC == 2026-12-13 01:30 CST (Asia/Shanghai)
	nowUTC := time.Date(2026, 12, 12, 17, 30, 0, 0, time.UTC)

	cases := []struct {
		name         string
		points       []PublicDailyPoint
		isEN         bool
		wantFirstDay string
		wantLastDay  string
		wantOK       int
		wantWarn     int
		wantEmpty    int
		wantLastStat string
		wantLastRing bool
		wantAria     string
	}{
		{
			name:         "no_records_never_fabricates_dots_zh",
			points:       nil,
			isEN:         false,
			wantFirstDay: "2026-11-14",
			wantLastDay:  "2026-12-13",
			wantOK:       0,
			wantWarn:     0,
			wantEmpty:    30,
			wantLastStat: "empty",
			wantLastRing: false,
			wantAria:     "近 30 天巡检留痕：暂无日级观测记录",
		},
		{
			name: "single_day_today_leaves_29_empty_pre_onboarding_zh",
			points: []PublicDailyPoint{
				{BizDate: "2026-12-13", ChangeCount: 0, MaxHikeBps: 0},
			},
			isEN:         false,
			wantFirstDay: "2026-11-14",
			wantLastDay:  "2026-12-13",
			wantOK:       1,
			wantWarn:     0,
			wantEmpty:    29,
			wantLastStat: "ok",
			wantLastRing: true,
			wantAria:     "近 30 天巡检留痕：已观测 1 天，无涨价",
		},
		{
			name: "single_day_today_singular_en",
			points: []PublicDailyPoint{
				{BizDate: "2026-12-13", ChangeCount: 0, MaxHikeBps: 0},
			},
			isEN:         true,
			wantFirstDay: "2026-11-14",
			wantLastDay:  "2026-12-13",
			wantOK:       1,
			wantWarn:     0,
			wantEmpty:    29,
			wantLastStat: "ok",
			wantLastRing: true,
			wantAria:     "30-day inspection trace: 1 day observed, no hikes",
		},
		{
			name: "yesterday_only_has_no_latest_ring_on_empty_today",
			points: []PublicDailyPoint{
				{BizDate: "2026-12-12", ChangeCount: 1, MaxHikeBps: 1500},
			},
			isEN:         true,
			wantFirstDay: "2026-11-14",
			wantLastDay:  "2026-12-13",
			wantOK:       0,
			wantWarn:     1,
			wantEmpty:    29,
			wantLastStat: "empty",
			wantLastRing: false,
			wantAria:     "30-day inspection trace: 1 day observed, 1 day with ratio changes",
		},
		{
			name: "mixed_ok_warn_out_of_range_ignored_and_duplicate_merged",
			points: []PublicDailyPoint{
				{BizDate: "2026-11-13", ChangeCount: 0, MaxHikeBps: 0}, // older than 30d window
				{BizDate: "2026-11-14", ChangeCount: 0, MaxHikeBps: 0}, // first day in window
				{BizDate: "2026-12-01", ChangeCount: 0, MaxHikeBps: 0},
				{BizDate: "2026-12-01", ChangeCount: 2, MaxHikeBps: 0},    // duplicate date with change -> warn
				{BizDate: "2026-12-13", ChangeCount: 0, MaxHikeBps: 1200}, // hike -> warn + latest
				{BizDate: "2026-12-14", ChangeCount: 0, MaxHikeBps: 0},    // future date ignored
			},
			isEN:         false,
			wantFirstDay: "2026-11-14",
			wantLastDay:  "2026-12-13",
			wantOK:       1,
			wantWarn:     2,
			wantEmpty:    27,
			wantLastStat: "warn",
			wantLastRing: true,
			wantAria:     "近 30 天巡检留痕：已观测 3 天，其中 2 天发生调价",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dots, aria := BuildRadarDailyDots(tc.points, nowUTC, tc.isEN)
			if len(dots) != 30 {
				t.Fatalf("len(dots) = %d, want 30", len(dots))
			}
			if dots[0].BizDate != tc.wantFirstDay || dots[29].BizDate != tc.wantLastDay {
				t.Fatalf("window = [%s .. %s], want [%s .. %s]", dots[0].BizDate, dots[29].BizDate, tc.wantFirstDay, tc.wantLastDay)
			}
			counts := map[string]int{}
			for i, d := range dots {
				counts[d.Status]++
				if i < 29 && d.IsLatest {
					t.Errorf("dot[%d] (%s) unexpectedly marked IsLatest", i, d.BizDate)
				}
				if !strings.Contains(d.Title, d.BizDate) {
					t.Errorf("dot[%d] title %q missing date %s", i, d.Title, d.BizDate)
				}
			}
			if counts["ok"] != tc.wantOK || counts["warn"] != tc.wantWarn || counts["empty"] != tc.wantEmpty {
				t.Errorf("status counts = %+v, want ok=%d warn=%d empty=%d", counts, tc.wantOK, tc.wantWarn, tc.wantEmpty)
			}
			if dots[29].Status != tc.wantLastStat || dots[29].IsLatest != tc.wantLastRing {
				t.Errorf("last dot = {Status:%q IsLatest:%v}, want {Status:%q IsLatest:%v}", dots[29].Status, dots[29].IsLatest, tc.wantLastStat, tc.wantLastRing)
			}
			if aria != tc.wantAria {
				t.Errorf("aria = %q, want %q", aria, tc.wantAria)
			}
		})
	}
}

func TestHomeRadarBoardSSR(t *testing.T) {
	now := time.Date(2026, 12, 13, 2, 6, 0, 0, time.UTC) // 2026-12-13 10:06 CST

	reSection := regexp.MustCompile(`(?s)<section id="public-directory".*?</section>`)
	extractPublicDir := func(t *testing.T, body string) string {
		t.Helper()
		sec := reSection.FindString(body)
		if sec == "" {
			t.Fatalf("missing #public-directory section in rendered HTML")
		}
		return sec
	}

	t.Run("zero_sites_keeps_callout_empty_state", func(t *testing.T) {
		data := &stubPublicData{
			enabled:        true,
			defaultPublish: true,
			indexMinDays:   3,
			featuredSet:    true,
			featured:       nil,
		}
		h := New(stubSiteConfig{publicURL: "https://ratiowatch.org"}).
			WithPublicData(data).
			WithNow(func() time.Time { return now })

		for _, tc := range []struct {
			route     string
			wantEmpty string
		}{
			{RouteHomeZH, homeContentZH.PublicRadarEmpty},
			{RouteHomeEN, homeContentEN.PublicRadarEmpty},
		} {
			req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+tc.route, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: status %d, want 200", tc.route, rec.Code)
			}
			sec := extractPublicDir(t, rec.Body.String())
			if strings.Contains(sec, `class="radar-board"`) {
				t.Errorf("GET %s: 0 sites must not render .radar-board", tc.route)
			}
			if !strings.Contains(sec, `class="callout"`) || !strings.Contains(sec, tc.wantEmpty) {
				t.Errorf("GET %s: 0 sites missing expected .callout empty copy", tc.route)
			}
		}
	})

	t.Run("single_site_renders_full_width_row_and_29_empty_1_ok_latest_dots", func(t *testing.T) {
		data := &stubPublicData{
			enabled:        true,
			defaultPublish: true,
			indexMinDays:   3,
			featuredSet:    true,
			featured: []PublicSiteSummary{
				{
					Host:              "one-day.example",
					Protocol:          "sub2api",
					Status:            PublicSiteStatusActive,
					VerifiedBadge:     PublicBadgeOfficialVerified,
					OfficialURL:       "https://one-day.example/",
					ObservedDays:      1,
					GroupCount:        17,
					MinRatioMicros:    20_000,
					MedianRatioMicros: 1_000_000,
					MaxRatioMicros:    2_000_000,
					Changes30d:        0,
					MaxHikeBps30d:     0,
					LastOKAt:          now,
					DailyPoints: []PublicDailyPoint{
						{BizDate: "2026-12-13", ChangeCount: 0, MaxHikeBps: 0, SampledAt: now},
					},
				},
			},
		}
		h := New(stubSiteConfig{publicURL: "https://ratiowatch.org"}).
			WithPublicData(data).
			WithNow(func() time.Time { return now })

		for _, tc := range []struct {
			route        string
			wantProfile  string
			wantGroups   string
			wantObserved string
			wantOfficial string
			wantZeroHike string
		}{
			{RouteHomeZH, `/site/one-day.example`, "17 个分组", "1 天观测", "直达官网", "30 天零涨价"},
			{RouteHomeEN, `/en/site/one-day.example`, "17 groups", "1d observed", "Visit site", "30d zero hike"},
		} {
			req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+tc.route, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: status %d, want 200", tc.route, rec.Code)
			}
			sec := extractPublicDir(t, rec.Body.String())
			if !strings.Contains(sec, `class="radar-board"`) {
				t.Errorf("GET %s: missing .radar-board", tc.route)
			}
			if got := strings.Count(sec, `<li class="radar-row">`); got != 1 {
				t.Errorf("GET %s: radar rows = %d, want 1", tc.route, got)
			}
			if got := strings.Count(sec, `class="dot dot-empty" title="`); got != 29 {
				t.Errorf("GET %s: empty dot count = %d, want 29", tc.route, got)
			}
			if got := strings.Count(sec, `class="dot dot-ok dot-latest" title="2026-12-13`); got != 1 {
				t.Errorf("GET %s: latest ok dot count = %d, want 1", tc.route, got)
			}
			if strings.Contains(sec, "#1") {
				t.Errorf("GET %s: radar board must never show #1 ranking index", tc.route)
			}
			for _, want := range []string{
				tc.wantProfile,
				tc.wantGroups,
				tc.wantObserved,
				tc.wantOfficial,
				tc.wantZeroHike,
				"0.02× – 2.00×",
				"12-13 10:06",
				`href="https://one-day.example/" target="_blank" rel="nofollow noopener noreferrer"`,
			} {
				if !strings.Contains(sec, want) {
					t.Errorf("GET %s: missing %q in #public-directory", tc.route, want)
				}
			}
		}
	})

	t.Run("multi_sites_url_sanitization_zero_time_and_bilingual_alignment", func(t *testing.T) {
		data := &stubPublicData{
			enabled:        true,
			defaultPublish: true,
			indexMinDays:   3,
			featuredSet:    true,
			featured: []PublicSiteSummary{
				{
					Host:           "hike.example",
					Protocol:       "sub2api",
					Status:         PublicSiteStatusActive,
					VerifiedBadge:  PublicBadgeNone,
					OfficialURL:    "http://hike.example/pricing",
					ObservedDays:   21,
					GroupCount:     12,
					MinRatioMicros: 500_000,
					MaxRatioMicros: 3_000_000,
					Changes30d:     2,
					MaxHikeBps30d:  2500,
					LastOKAt:       now,
					DailyPoints: []PublicDailyPoint{
						{BizDate: "2026-12-10", ChangeCount: 0, MaxHikeBps: 0},
						{BizDate: "2026-12-12", ChangeCount: 1, MaxHikeBps: 2500},
						{BizDate: "2026-12-13", ChangeCount: 1, MaxHikeBps: 1000},
					},
				},
				{
					Host:           "unsafe-url.example",
					Protocol:       "newapi",
					Status:         PublicSiteStatusActive,
					VerifiedBadge:  PublicBadgeNone,
					OfficialURL:    "javascript:alert(1)",
					ObservedDays:   5,
					GroupCount:     1,
					MinRatioMicros: 200_000,
					MaxRatioMicros: 1_800_000,
					Changes30d:     0,
					MaxHikeBps30d:  0,
					LastOKAt:       time.Time{}, // zero time -> "—"
				},
				{
					Host:           "no-url.example",
					Protocol:       "newapi",
					Status:         PublicSiteStatusActive,
					VerifiedBadge:  PublicBadgeOfficialVerified,
					OfficialURL:    "",
					ObservedDays:   11,
					GroupCount:     9,
					MinRatioMicros: 300_000,
					MaxRatioMicros: 1_500_000,
					Changes30d:     0,
					MaxHikeBps30d:  0,
					LastOKAt:       now,
				},
			},
		}
		h := New(stubSiteConfig{publicURL: "https://ratiowatch.org"}).
			WithPublicData(data).
			WithNow(func() time.Time { return now })

		for _, tc := range []struct {
			route       string
			mustContain []string
			mustForbid  []string
		}{
			{
				route: RouteHomeZH,
				mustContain: []string{
					"最新公开观察样本",
					"最高 +25.0%",
					"30 天变动 2 次",
					"21 天观测",
					"1 个分组",
					`<span class="radar-sub mono">—</span>`,
					`href="http://hike.example/pricing" target="_blank" rel="nofollow noopener noreferrer">直达官网</a>`,
					`class="dot dot-warn dot-latest" title="2026-12-13：当日检测到倍率调价"`,
				},
				mustForbid: []string{"javascript:", "#1", "#2", "#3"},
			},
			{
				route: RouteHomeEN,
				mustContain: []string{
					"Latest public observation samples",
					"Max +25.0%",
					"2 changes (30d)",
					"21d observed",
					"1 group",
					`<span class="radar-sub mono">—</span>`,
					`href="http://hike.example/pricing" target="_blank" rel="nofollow noopener noreferrer">Visit site</a>`,
					`class="dot dot-warn dot-latest" title="2026-12-13: Ratio change detected"`,
				},
				mustForbid: []string{"javascript:", "1 groups", "#1", "#2", "#3"},
			},
		} {
			req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+tc.route, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: status %d, want 200", tc.route, rec.Code)
			}
			sec := extractPublicDir(t, rec.Body.String())
			unescaped := html.UnescapeString(sec)
			if got := strings.Count(sec, `<li class="radar-row">`); got != 3 {
				t.Errorf("GET %s: radar rows = %d, want 3", tc.route, got)
			}
			// Only 1 of the 3 sites has a valid http/https OfficialURL (unsafe-url.example and no-url.example omitted)
			if got := strings.Count(sec, `class="radar-action-ext"`); got != 1 {
				t.Errorf("GET %s: external official links = %d, want 1", tc.route, got)
			}
			for _, want := range tc.mustContain {
				if !strings.Contains(sec, want) && !strings.Contains(unescaped, want) {
					t.Errorf("GET %s: missing %q in #public-directory", tc.route, want)
				}
			}
			for _, bad := range tc.mustForbid {
				if strings.Contains(sec, bad) || strings.Contains(unescaped, bad) {
					t.Errorf("GET %s: forbidden substring %q present in #public-directory", tc.route, bad)
				}
			}
		}
	})

	t.Run("featured_partner_pinned_first_on_home_and_sites_with_sponsored_rel", func(t *testing.T) {
		partnerSite := PublicSiteSummary{
			Host:              "partner-first.example",
			Protocol:          "sub2api",
			RatioPath:         "/api/v1/model-plaza",
			Status:            PublicSiteStatusActive,
			VerifiedBadge:     PublicBadgeCommunitySponsor,
			IsFeaturedPartner: true,
			OfficialURL:       "https://partner-first.example",
			ObservedDays:      15,
			GroupCount:        10,
			MinRatioMicros:    500_000,
			MedianRatioMicros: 1_000_000,
			MaxRatioMicros:    1_500_000,
			Changes30d:        0,
			MaxHikeBps30d:     0,
			LastOKAt:          now.Add(-2 * time.Hour),
			UpdatedAt:         now.Add(-2 * time.Hour),
			DailyPoints: []PublicDailyPoint{
				{BizDate: "2026-12-13", ChangeCount: 0, MaxHikeBps: 0, SampledAt: now},
			},
		}
		regularSite := PublicSiteSummary{
			Host:              "regular-newer.example",
			Protocol:          "newapi",
			RatioPath:         "/api/pricing",
			Status:            PublicSiteStatusActive,
			VerifiedBadge:     PublicBadgeOfficialVerified,
			IsFeaturedPartner: false,
			OfficialURL:       "https://regular-newer.example",
			ObservedDays:      8,
			GroupCount:        4,
			MinRatioMicros:    800_000,
			MedianRatioMicros: 1_000_000,
			MaxRatioMicros:    1_200_000,
			Changes30d:        0,
			MaxHikeBps30d:     0,
			LastOKAt:          now,
			UpdatedAt:         now,
		}
		data := &stubPublicData{
			enabled:        true,
			defaultPublish: true,
			indexMinDays:   3,
			featuredSet:    true,
			featured:       []PublicSiteSummary{partnerSite, regularSite},
			sites: map[string]*PublicSiteProfile{
				partnerSite.Host: {Site: partnerSite, Indexable: true},
				regularSite.Host: {Site: regularSite, Indexable: true},
			},
		}
		// Override ListPublicSites order deterministically via a tiny wrapper returning partner first
		h := New(stubSiteConfig{publicURL: "https://ratiowatch.org"}).
			WithPublicData(&orderedSitesProvider{stubPublicData: data, ordered: []PublicSiteSummary{partnerSite, regularSite}}).
			WithNow(func() time.Time { return now })

		// Verify homepage (/ and /en): partner row is #1, shows 官方推荐 / Featured Partner, rel=sponsored
		// Regular row keeps rel=nofollow and no static origincoder.com leak
		for _, tc := range []struct {
			route       string
			wantPartner string
			wantVisit   string
		}{
			{RouteHomeZH, "官方推荐", "直达官网"},
			{RouteHomeEN, "Featured Partner", "Visit site"},
		} {
			req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+tc.route, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: status %d, want 200", tc.route, rec.Code)
			}
			sec := extractPublicDir(t, rec.Body.String())
			idxPartner := strings.Index(sec, "partner-first.example")
			idxRegular := strings.Index(sec, "regular-newer.example")
			if idxPartner < 0 || idxRegular < 0 || idxPartner >= idxRegular {
				t.Fatalf("GET %s: expected partner-first.example before regular-newer.example (indices %d, %d)", tc.route, idxPartner, idxRegular)
			}
			if !strings.Contains(sec, `<span class="radar-pill radar-pill-partner">`+tc.wantPartner+`</span>`) {
				t.Errorf("GET %s: missing partner pill %q", tc.route, tc.wantPartner)
			}
			if !strings.Contains(sec, `href="https://partner-first.example" target="_blank" rel="sponsored noopener noreferrer">`+tc.wantVisit+`</a>`) {
				t.Errorf("GET %s: partner official link missing rel=sponsored", tc.route)
			}
			if !strings.Contains(sec, `href="https://regular-newer.example" target="_blank" rel="nofollow noopener noreferrer">`+tc.wantVisit+`</a>`) {
				t.Errorf("GET %s: ordinary site official link missing rel=nofollow", tc.route)
			}
			if strings.Contains(strings.ToLower(rec.Body.String()), "origincoder.com") {
				t.Errorf("GET %s: static SSR HTML must not hardcode origincoder.com when provider supplies other hosts", tc.route)
			}
		}

		// Verify /sites and /en/sites: partner row is #1, shows 官方推荐 / Featured Partner, rel=sponsored
		for _, tc := range []struct {
			route       string
			wantPartner string
			wantVisit   string
		}{
			{RouteSitesZH, "官方推荐", "直达官网"},
			{RouteSitesEN, "Featured Partner", "Visit site"},
		} {
			req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+tc.route, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: status %d, want 200", tc.route, rec.Code)
			}
			body := rec.Body.String()
			idxPartner := strings.Index(body, "partner-first.example")
			idxRegular := strings.Index(body, "regular-newer.example")
			if idxPartner < 0 || idxRegular < 0 || idxPartner >= idxRegular {
				t.Fatalf("GET %s: expected partner-first.example before regular-newer.example (indices %d, %d)", tc.route, idxPartner, idxRegular)
			}
			if !strings.Contains(body, `<span class="badge badge-partner">`+tc.wantPartner+`</span>`) {
				t.Errorf("GET %s: missing partner badge %q", tc.route, tc.wantPartner)
			}
			if !strings.Contains(body, `href="https://partner-first.example" target="_blank" rel="sponsored noopener noreferrer">`+tc.wantVisit+`</a>`) {
				t.Errorf("GET %s: partner link missing rel=sponsored", tc.route)
			}
			if !strings.Contains(body, `href="https://regular-newer.example" target="_blank" rel="nofollow noopener noreferrer">`+tc.wantVisit+`</a>`) {
				t.Errorf("GET %s: regular link missing rel=nofollow", tc.route)
			}
		}
	})
}

type orderedSitesProvider struct {
	*stubPublicData
	ordered []PublicSiteSummary
}

func (o *orderedSitesProvider) ListPublicSites(_ context.Context, filter PublicSiteFilter) (PublicSiteList, error) {
	return PublicSiteList{
		Items:         o.ordered,
		Total:         int64(len(o.ordered)),
		TotalObserved: int64(len(o.ordered)),
		ZeroHikeCount: int64(len(o.ordered)),
		Page:          filter.Page,
		PageSize:      filter.PageSize,
	}, nil
}

func TestFaviconEndpointsAndHeadLinks(t *testing.T) {
	h := New(stubSiteConfig{publicURL: "https://ratiowatch.org"})

	cases := []struct {
		path       string
		wantType   string
		wantWidth  int
		wantHeight int
		isICO      bool
		isSVG      bool
	}{
		{path: "/favicon.ico", wantType: "image/x-icon", isICO: true},
		{path: "/favicon.svg", wantType: "image/svg+xml", isSVG: true},
		{path: "/favicon-48x48.png", wantType: "image/png", wantWidth: 48, wantHeight: 48},
		{path: "/favicon-192x192.png", wantType: "image/png", wantWidth: 192, wantHeight: 192},
		{path: "/apple-touch-icon.png", wantType: "image/png", wantWidth: 180, wantHeight: 180},
	}

	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			if !h.Handles(tc.path) {
				t.Fatalf("Handler.Handles(%q) = false, want true", tc.path)
			}
			req := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+tc.path, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: status = %d, want 200", tc.path, rec.Code)
			}
			if got := rec.Header().Get("Content-Type"); got != tc.wantType {
				t.Errorf("GET %s: Content-Type = %q, want %q", tc.path, got, tc.wantType)
			}
			if got := rec.Header().Get("Cache-Control"); got != "public, max-age=86400" {
				t.Errorf("GET %s: Cache-Control = %q, want public, max-age=86400", tc.path, got)
			}
			payload := rec.Body.Bytes()
			if len(payload) == 0 {
				t.Fatalf("GET %s: empty body", tc.path)
			}

			if tc.wantWidth > 0 {
				cfg, err := png.DecodeConfig(bytes.NewReader(payload))
				if err != nil {
					t.Fatalf("GET %s: invalid PNG: %v", tc.path, err)
				}
				if cfg.Width != tc.wantWidth || cfg.Height != tc.wantHeight {
					t.Errorf("GET %s: dimensions = %dx%d, want %dx%d", tc.path, cfg.Width, cfg.Height, tc.wantWidth, tc.wantHeight)
				}
				// Guard against accidental metadata/text chunks leaking local paths (校验 PNG 不含文本/EXIF 元数据块)
				for _, chunk := range []string{"tEXt", "iTXt", "zTXt", "eXIf"} {
					if bytes.Contains(payload, []byte(chunk)) {
						t.Errorf("GET %s: PNG contains unexpected metadata chunk %q", tc.path, chunk)
					}
				}
			}

			if tc.isICO {
				if len(payload) < 6+16*3 {
					t.Fatalf("GET %s: ICO payload too short (%d bytes)", tc.path, len(payload))
				}
				reserved := binary.LittleEndian.Uint16(payload[0:2])
				icoType := binary.LittleEndian.Uint16(payload[2:4])
				count := binary.LittleEndian.Uint16(payload[4:6])
				if reserved != 0 || icoType != 1 || count != 3 {
					t.Fatalf("GET %s: ICO header = (reserved=%d, type=%d, count=%d), want (0, 1, 3)", tc.path, reserved, icoType, count)
				}
				wantSizes := []byte{16, 32, 48}
				for i, wantDim := range wantSizes {
					off := 6 + i*16
					if payload[off] != wantDim || payload[off+1] != wantDim {
						t.Errorf("ICO entry %d dimensions = %dx%d, want %dx%d", i, payload[off], payload[off+1], wantDim, wantDim)
					}
				}
			}

			if tc.isSVG {
				svgStr := string(payload)
				if !strings.Contains(svgStr, "<svg ") || !strings.Contains(svgStr, `viewBox="0 0 36 36"`) {
					t.Errorf("GET %s: invalid SVG payload: %q", tc.path, svgStr)
				}
			}
		})
	}

	// Verify SSR <head> links real favicon URLs without data:image/svg+xml (校验 SSR 页面使用真实图标路径)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://ratiowatch.org/", nil))
	body := rec.Body.String()
	if strings.Contains(body, `rel="icon" href="data:`) || strings.Contains(body, `rel="icon" type="image/svg+xml" href="data:`) {
		t.Errorf("GET /: <head> must not use data: URI for favicon link")
	}
	for _, wantLink := range []string{
		`<link rel="icon" href="/favicon.ico" sizes="any">`,
		`<link rel="icon" type="image/svg+xml" href="/favicon.svg">`,
		`<link rel="icon" type="image/png" sizes="48x48" href="/favicon-48x48.png">`,
		`<link rel="icon" type="image/png" sizes="192x192" href="/favicon-192x192.png">`,
		`<link rel="apple-touch-icon" sizes="180x180" href="/apple-touch-icon.png">`,
	} {
		if !strings.Contains(body, wantLink) {
			t.Errorf("GET /: missing expected favicon link %s", wantLink)
		}
	}
}

func TestExternalPublicAssetsAndEdgeCacheControl(t *testing.T) {
	data := newTestPublicData()
	h := New(stubSiteConfig{publicURL: "https://ratiowatch.org"}).WithPublicData(data)

	// 1. Fingerprinted external CSS and JS return 200, immutable cache, and 304 on ETag match
	// (校验带指纹的外链公共 CSS/JS 正常返回 200、immutable 强缓存与 ETag 304)
	assetCases := []struct {
		path     string
		wantType string
		minBytes int
	}{
		{siteCSSPath, "text/css; charset=utf-8", 20000},
		{siteJSPath, "application/javascript; charset=utf-8", 20000},
	}
	for _, tc := range assetCases {
		t.Run("asset_"+tc.path, func(t *testing.T) {
			if !strings.HasPrefix(tc.path, "/public-assets/public.") {
				t.Fatalf("unexpected asset path %q", tc.path)
			}
			if !h.Handles(tc.path) {
				t.Fatalf("Handler.Handles(%q) = false, want true", tc.path)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+tc.path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: status = %d, want 200", tc.path, rec.Code)
			}
			if got := rec.Header().Get("Content-Type"); got != tc.wantType {
				t.Errorf("GET %s: Content-Type = %q, want %q", tc.path, got, tc.wantType)
			}
			if got := rec.Header().Get("Cache-Control"); got != cacheControlImmutableAsset {
				t.Errorf("GET %s: Cache-Control = %q, want %q", tc.path, got, cacheControlImmutableAsset)
			}
			etag := rec.Header().Get("ETag")
			if etag == "" {
				t.Fatalf("GET %s: missing ETag", tc.path)
			}
			if rec.Body.Len() < tc.minBytes {
				t.Errorf("GET %s: payload %d bytes unexpectedly small", tc.path, rec.Body.Len())
			}

			req304 := httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+tc.path, nil)
			req304.Header.Set("If-None-Match", etag)
			rec304 := httptest.NewRecorder()
			h.ServeHTTP(rec304, req304)
			if rec304.Code != http.StatusNotModified {
				t.Errorf("conditional GET %s: status = %d, want 304", tc.path, rec304.Code)
			}
		})
	}

	// 2. Homepage HTML must stay slim (< 100 KB) and link fingerprinted CSS/JS instead of inlining
	// (校验首页 HTML 瘦身至 100 KB 以内，改为外链带指纹 CSS/JS)
	for _, route := range []string{RouteHomeZH, RouteHomeEN} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+route, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: status = %d, want 200", route, rec.Code)
		}
		body := rec.Body.String()
		if len(body) >= 100*1024 {
			t.Errorf("GET %s: HTML size = %d bytes, want < 102400 bytes after asset externalization", route, len(body))
		}
		if strings.Contains(body, "<style>") {
			t.Errorf("GET %s: HTML must not inline <style> block", route)
		}
		wantCSSLink := `<link rel="stylesheet" href="` + siteCSSPath + `">`
		wantJSTag := `<script defer src="` + siteJSPath + `"></script>`
		if !strings.Contains(body, wantCSSLink) {
			t.Errorf("GET %s: missing external stylesheet link %s", route, wantCSSLink)
		}
		if !strings.Contains(body, wantJSTag) {
			t.Errorf("GET %s: missing external script tag %s", route, wantJSTag)
		}
	}

	// 3. Verify layered Cache-Control headers on static docs vs semi-dynamic public pages vs 410 Gone
	// (校验文档页、半动态公开页与 410 下架页的分层 Cache-Control 策略)
	cacheCases := []struct {
		path      string
		wantCache string
	}{
		{RouteGuideZH, cacheControlStaticDocHTML},
		{RouteGuideEN, cacheControlStaticDocHTML},
		{RouteDeployZH, cacheControlStaticDocHTML},
		{RouteDeployEN, cacheControlStaticDocHTML},
		{RouteCompareVeridropZH, cacheControlStaticDocHTML},
		{RouteCompareVeridropEN, cacheControlStaticDocHTML},
		{RouteHomeZH, cacheControlDynamicPublicHTML},
		{RouteHomeEN, cacheControlDynamicPublicHTML},
		{RouteSitesZH, cacheControlDynamicPublicHTML},
		{RouteSitesEN, cacheControlDynamicPublicHTML},
		{RouteReportsZH, cacheControlDynamicPublicHTML},
		{RouteReportsEN, cacheControlDynamicPublicHTML},
		{"/site/relay-alpha.example", cacheControlDynamicPublicHTML},
		{"/en/site/relay-alpha.example", cacheControlDynamicPublicHTML},
		{"/r/8kP2mX9a", cacheControlDynamicPublicHTML},
		{"/reports/2026-12", cacheControlDynamicPublicHTML},
		{"/site/blocked-relay.example", "no-cache"},
	}
	for _, tc := range cacheCases {
		t.Run("cache_"+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+tc.path, nil))
			if got := rec.Header().Get("Cache-Control"); got != tc.wantCache {
				t.Errorf("GET %s: Cache-Control = %q, want %q", tc.path, got, tc.wantCache)
			}
		})
	}
}

func TestJSONLDEnrichmentAndBrandDisambiguation(t *testing.T) {
	origBuild := buildinfo.Get()
	defer buildinfo.Set(origBuild.Version, origBuild.Commit, origBuild.Date)

	data := newTestPublicData()
	h := New(stubSiteConfig{publicURL: "https://ratiowatch.org"}).WithPublicData(data)

	// Verify softwareVersion fallback when buildinfo is dev/empty, and live version when injected
	// (校验 buildinfo 为空或 dev 时回退 1.0.0，注入正式版本时如实输出)
	versionCases := []struct {
		setVersion string
		wantVer    string
	}{
		{"", "1.0.0"},
		{"dev", "1.0.0"},
		{"v1.4.2", "v1.4.2"},
	}
	for _, vc := range versionCases {
		buildinfo.Set(vc.setVersion, "abc1234", "2026-12-13")
		for _, homeRoute := range []string{RouteHomeZH, RouteHomeEN} {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+homeRoute, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: status = %d, want 200", homeRoute, rec.Code)
			}
			body := rec.Body.String()
			blocks := reJSONLD.FindAllStringSubmatch(body, -1)
			var foundApp bool
			for _, m := range blocks {
				rawJSON := m[1]
				var obj map[string]any
				if err := sonic.ConfigStd.Unmarshal([]byte(rawJSON), &obj); err != nil {
					t.Fatalf("GET %s: invalid JSON-LD: %v", homeRoute, err)
				}
				assertCanonicalJSONLDURLs(t, homeRoute, obj)
				if obj["@type"] == "SoftwareApplication" {
					foundApp = true
					if obj["image"] != "https://ratiowatch.org/og-cover.png" {
						t.Errorf("GET %s: SoftwareApplication.image = %v, want https://ratiowatch.org/og-cover.png", homeRoute, obj["image"])
					}
					if obj["softwareVersion"] != vc.wantVer {
						t.Errorf("GET %s: SoftwareApplication.softwareVersion = %v, want %q", homeRoute, obj["softwareVersion"], vc.wantVer)
					}
					sameAs, _ := obj["sameAs"].([]any)
					if len(sameAs) != 1 || sameAs[0] != RepoURL {
						t.Errorf("GET %s: SoftwareApplication.sameAs = %v, want [%s]", homeRoute, obj["sameAs"], RepoURL)
					}
				}
				if pub, ok := obj["publisher"].(map[string]any); ok {
					assertOrgLogo(t, homeRoute, pub)
				}
			}
			if !foundApp {
				t.Errorf("GET %s: missing SoftwareApplication JSON-LD block", homeRoute)
			}
		}
	}

	// Verify all publisher/creator Organization blocks across public pages include ImageObject logo
	// (校验全站公开页 JSON-LD 的 Organization publisher 均包含 192x192 ImageObject logo)
	for _, route := range []string{
		RouteSitesZH, RouteSitesEN,
		RouteCompareVeridropZH, RouteCompareVeridropEN,
		RouteReportsZH, RouteReportsEN,
		RouteGuideZH, RouteGuideEN,
		RouteDeployZH, RouteDeployEN,
		"/site/relay-alpha.example",
		"/reports/2026-12",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+route, nil))
		blocks := reJSONLD.FindAllStringSubmatch(rec.Body.String(), -1)
		for _, m := range blocks {
			var obj map[string]any
			if err := sonic.ConfigStd.Unmarshal([]byte(m[1]), &obj); err != nil {
				t.Fatalf("GET %s: invalid JSON-LD: %v", route, err)
			}
			assertCanonicalJSONLDURLs(t, route, obj)
			if pub, ok := obj["publisher"].(map[string]any); ok {
				assertOrgLogo(t, route, pub)
			}
		}
	}

	// Verify brand disambiguation on /en and /llms.txt (校验英文首页与 llms.txt 同名品牌消歧声明)
	recEN := httptest.NewRecorder()
	h.ServeHTTP(recEN, httptest.NewRequest(http.MethodGet, "https://ratiowatch.org/en", nil))
	if !strings.Contains(recEN.Body.String(), "RatioWatch (AI API Relay Ratio Monitor, origincoder-org/ratiowatch)") {
		t.Errorf("GET /en: missing reinforced brand disambiguation phrase in hero capsule")
	}

	recLLMs := httptest.NewRecorder()
	h.ServeHTTP(recLLMs, httptest.NewRequest(http.MethodGet, "https://ratiowatch.org/llms.txt", nil))
	llmsBody := recLLMs.Body.String()
	for _, want := range []string{
		"RatioWatch (AI API Relay Ratio Monitor, origincoder-org/ratiowatch)",
		"Ratio Watches (ratiowatches.com)",
	} {
		if !strings.Contains(llmsBody, want) {
			t.Errorf("GET /llms.txt: missing disambiguation phrase %q", want)
		}
	}
}

func assertOrgLogo(t *testing.T, route string, org map[string]any) {
	t.Helper()
	logo, ok := org["logo"].(map[string]any)
	if !ok {
		t.Errorf("GET %s: publisher missing logo object", route)
		return
	}
	if logo["@type"] != "ImageObject" {
		t.Errorf("GET %s: publisher.logo.@type = %v, want ImageObject", route, logo["@type"])
	}
	if logo["url"] != "https://ratiowatch.org/favicon-192x192.png" {
		t.Errorf("GET %s: publisher.logo.url = %v, want https://ratiowatch.org/favicon-192x192.png", route, logo["url"])
	}
	if logo["width"] != float64(192) || logo["height"] != float64(192) {
		t.Errorf("GET %s: publisher.logo dimensions = %vx%v, want 192x192", route, logo["width"], logo["height"])
	}
}

func assertCanonicalJSONLDURLs(t *testing.T, route string, node any) {
	t.Helper()
	switch v := node.(type) {
	case map[string]any:
		for k, val := range v {
			switch k {
			case "url", "image", "item", "isPartOf", "codeRepository", "license":
				if s, ok := val.(string); ok && !strings.HasPrefix(s, "https://") {
					t.Errorf("GET %s: JSON-LD field %q must be canonical https URL, got %q", route, k, s)
				}
			case "sameAs":
				if arr, ok := val.([]any); ok {
					for _, elem := range arr {
						if s, ok := elem.(string); ok && !strings.HasPrefix(s, "https://") {
							t.Errorf("GET %s: JSON-LD sameAs entry must be https URL, got %q", route, s)
						}
					}
				}
			}
			assertCanonicalJSONLDURLs(t, route, val)
		}
	case []any:
		for _, elem := range v {
			assertCanonicalJSONLDURLs(t, route, elem)
		}
	}
}

func TestHeadingOutlineMonotonicAndEmptyReportsMethodology(t *testing.T) {
	reHeading := regexp.MustCompile(`(?i)<h([1-6])\b`)
	reFooter := regexp.MustCompile(`(?is)<footer\b.*?</footer>`)
	reDialog := regexp.MustCompile(`(?is)<dialog\b.*?</dialog>`)

	assertCleanOutline := func(t *testing.T, label, body string) {
		t.Helper()
		// Footer and hidden <dialog> modals must not inject heading tags into the page outline
		// (页脚栏目与隐藏弹框不得使用 h1-h6 污染页面语义大纲)
		for _, footer := range reFooter.FindAllString(body, -1) {
			if m := reHeading.FindString(footer); m != "" {
				t.Errorf("%s: <footer> must not contain heading tag %q", label, m)
			}
		}
		for _, dlg := range reDialog.FindAllString(body, -1) {
			if m := reHeading.FindString(dlg); m != "" {
				t.Errorf("%s: <dialog> must not contain heading tag %q", label, m)
			}
		}

		matches := reHeading.FindAllStringSubmatch(body, -1)
		if len(matches) == 0 {
			t.Fatalf("%s: no headings found", label)
		}
		h1Count := 0
		prevLevel := 0
		for idx, m := range matches {
			level := int(m[1][0] - '0')
			if level == 1 {
				h1Count++
			}
			if idx == 0 && level != 1 {
				t.Errorf("%s: first heading is <h%d>, want <h1>", label, level)
			}
			if prevLevel > 0 && level > prevLevel+1 {
				t.Errorf("%s: heading level skipped from <h%d> to <h%d> at index %d", label, prevLevel, level, idx)
			}
			prevLevel = level
		}
		if h1Count != 1 {
			t.Errorf("%s: found %d <h1> tags, want exactly 1", label, h1Count)
		}
	}

	// 1. Check all 12 static routes + dynamic routes (populated pool)
	data := newTestPublicData()
	h := New(stubSiteConfig{publicURL: "https://ratiowatch.org"}).WithPublicData(data)
	populatedRoutes := append([]string{}, PublicPageRoutes...)
	populatedRoutes = append(populatedRoutes,
		"/site/relay-alpha.example",
		"/en/site/relay-alpha.example",
		"/r/8kP2mX9a",
		"/en/r/8kP2mX9a",
		"/reports/2026-12",
		"/en/reports/2026-12",
		"/site/blocked-relay.example",
		"/en/site/blocked-relay.example",
	)
	for _, route := range populatedRoutes {
		t.Run("outline_populated_"+route, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+route, nil))
			if rec.Code != http.StatusOK && rec.Code != http.StatusGone {
				t.Fatalf("GET %s: status = %d", route, rec.Code)
			}
			assertCleanOutline(t, route, rec.Body.String())
		})
	}

	// 2. Check empty /sites and empty /reports (verifying anti-thin-page methodology block on /reports & /en/reports)
	emptyData := &stubPublicData{
		enabled:        true,
		defaultPublish: true,
		indexMinDays:   3,
	}
	hEmpty := New(stubSiteConfig{publicURL: "https://ratiowatch.org"}).WithPublicData(emptyData)
	for _, tc := range []struct {
		route        string
		mustContain  []string
		minBodyBytes int
	}{
		{
			route: RouteSitesZH,
		},
		{
			route: RouteSitesEN,
		},
		{
			route: RouteReportsZH,
			mustContain: []string{
				`id="methodology"`,
				"月度观察报告统计口径与指标说明",
				"完整自然月与北京时间切日口径",
				"涨跌幅、分组改名与下架判定口径",
				"公开池满 3 天准入与去噪过滤",
				"不可篡改每日快照与零凭据留痕",
			},
			minBodyBytes: 8000,
		},
		{
			route: RouteReportsEN,
			mustContain: []string{
				`id="methodology"`,
				"Monthly Observation Methodology & Metric Definitions",
				"Calendar Month & Asia/Shanghai Cutover",
				"Hikes, Drops, Renames & Group Removals",
				"Public Pool Inclusion & Noise Filtering",
				"Immutable Daily Snapshots & Keyless Audit",
			},
			minBodyBytes: 8000,
		},
	} {
		t.Run("empty_"+tc.route, func(t *testing.T) {
			rec := httptest.NewRecorder()
			hEmpty.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+tc.route, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: status = %d, want 200", tc.route, rec.Code)
			}
			body := html.UnescapeString(rec.Body.String())
			assertCleanOutline(t, "empty "+tc.route, body)
			if tc.minBodyBytes > 0 && len(body) < tc.minBodyBytes {
				t.Errorf("GET %s: body %d bytes < %d bytes (page too thin)", tc.route, len(body), tc.minBodyBytes)
			}
			for _, want := range tc.mustContain {
				if !strings.Contains(body, want) {
					t.Errorf("GET %s: missing expected methodology content %q", tc.route, want)
				}
			}
		})
	}
}

func TestP0SSRParityAppealTurnstileAndMedianSort(t *testing.T) {
	// 1. parsePublicSiteFilter supports median_asc
	f := parsePublicSiteFilter(url.Values{"sort": []string{"median_asc"}})
	if f.Sort != "median_asc" {
		t.Fatalf("parsePublicSiteFilter(sort=median_asc) = %q, want median_asc", f.Sort)
	}

	// 2. Theme init script falls back to prefers-color-scheme: dark
	if !strings.Contains(themeInitScript, "prefers-color-scheme: dark") {
		t.Fatalf("themeInitScript missing prefers-color-scheme fallback")
	}

	data := newTestPublicData()
	h := New(stubSiteConfig{publicURL: "https://ratiowatch.org"}).WithPublicData(data)

	// 3. Layout nav includes /reports, logout button, string appeal_type enum values, and appeal Turnstile slot
	recSites := httptest.NewRecorder()
	h.ServeHTTP(recSites, httptest.NewRequest(http.MethodGet, "https://ratiowatch.org/sites?sort=median_asc", nil))
	if recSites.Code != http.StatusOK {
		t.Fatalf("GET /sites?sort=median_asc status = %d, want 200", recSites.Code)
	}
	sitesHTML := recSites.Body.String()
	for _, want := range []string{
		`href="/reports"`,
		`id="header-logout-btn"`,
		`id="mobile-logout-btn"`,
		`data-logout-trigger`,
		`auth-authed-mobile`,
		`data-lang-switch="en"`,
		`data-register-only`,
		`id="auth-footer-switch"`,
		`<option value="data_dispute">`,
		`<option value="takedown_request">`,
		`<option value="official_claim">`,
		`id="appeal-turnstile-slot"`,
		`<option value="median_asc" selected>`,
	} {
		if !strings.Contains(sitesHTML, want) {
			t.Errorf("GET /sites missing expected markup %q", want)
		}
	}
	if !strings.Contains(siteCSS, ".header-logout-btn") || !strings.Contains(siteCSS, ":root[data-authed='1'] .auth-authed-mobile") {
		t.Errorf("site.css missing responsive logout rules for mobile header overflow prevention")
	}
	if !strings.Contains(siteJS, `querySelectorAll('[data-logout-trigger]')`) {
		t.Errorf("site.js missing unified [data-logout-trigger] logout binding")
	}
	for _, forbidden := range []string{`<option value="10">`, `<option value="20">`, `<option value="30">`} {
		if strings.Contains(sitesHTML, forbidden) {
			t.Errorf("GET /sites still contains legacy numeric appeal_type option %q", forbidden)
		}
	}

	// 4. EN /en/sites includes /en/reports and median_asc option
	recSitesEN := httptest.NewRecorder()
	h.ServeHTTP(recSitesEN, httptest.NewRequest(http.MethodGet, "https://ratiowatch.org/en/sites?sort=median_asc", nil))
	if recSitesEN.Code != http.StatusOK {
		t.Fatalf("GET /en/sites status = %d, want 200", recSitesEN.Code)
	}
	sitesENHTML := recSitesEN.Body.String()
	if !strings.Contains(sitesENHTML, `href="/en/reports"`) || !strings.Contains(sitesENHTML, `Sort by Median Ratio`) {
		t.Errorf("GET /en/sites missing EN reports nav or median_asc label")
	}

	// 5. /site/:host and /r/:id Watch CTAs expose data-auth-cta with /app?prefill_host=... for logged-in direct jump
	for _, route := range []string{"/site/relay-alpha.example", "/r/8kP2mX9a"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://ratiowatch.org"+route, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", route, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `data-auth-cta`) || !strings.Contains(body, `data-authed-href="/app?`) || !strings.Contains(body, `prefill_host=relay-alpha.example`) {
			t.Errorf("GET %s Watch CTA missing logged-in /app prefill attributes", route)
		}
	}
}
