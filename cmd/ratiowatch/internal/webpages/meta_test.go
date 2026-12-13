package webpages

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestBuildSEOMetaStaticRoutesUniquenessAndBounds(t *testing.T) {
	const baseURL = "https://ratiowatch.org"

	seenTitles := make(map[string]string, len(PublicPageRoutes))
	seenDescs := make(map[string]string, len(PublicPageRoutes))
	seenCanonicals := make(map[string]string, len(PublicPageRoutes))

	for _, route := range PublicPageRoutes {
		meta := BuildSEOMeta(route, baseURL)

		if meta.Route != route {
			t.Errorf("route %q: got meta.Route %q", route, meta.Route)
		}
		if meta.Robots != DefaultRobotsIndex {
			t.Errorf("route %q: expected robots %q, got %q", route, DefaultRobotsIndex, meta.Robots)
		}
		assertCleanMetaBounds(t, route, meta)

		// Static public pages must have complete, untruncated descriptions without trailing ellipsis
		// (全部静态公开页描述须在上限内自然收尾，禁止以省略号截断或半词切断)
		if strings.HasSuffix(meta.Description, "…") || strings.HasSuffix(meta.Description, "...") {
			t.Errorf("route %q: static description must not be truncated with ellipsis: %q", route, meta.Description)
		}
		if spec, ok := routeSEOSpecs[route]; ok && meta.Description != strings.Join(strings.Fields(strings.TrimSpace(spec.description)), " ") {
			t.Errorf("route %q: static description was unexpectedly truncated (spec=%d runes): %q", route, utf8.RuneCountInString(spec.description), meta.Description)
		}

		if prev, dup := seenTitles[meta.Title]; dup {
			t.Errorf("duplicate title between %q and %q: %q", prev, route, meta.Title)
		}
		seenTitles[meta.Title] = route

		if prev, dup := seenDescs[meta.Description]; dup {
			t.Errorf("duplicate description between %q and %q: %q", prev, route, meta.Description)
		}
		seenDescs[meta.Description] = route

		if prev, dup := seenCanonicals[meta.Canonical]; dup {
			t.Errorf("duplicate canonical between %q and %q: %q", prev, route, meta.Canonical)
		}
		seenCanonicals[meta.Canonical] = route

		// Verify bidirectional hreflang symmetry (校验中英 hreflang 双向闭环)
		zhRoute := strings.TrimPrefix(meta.HreflangZH, baseURL)
		if zhRoute == "" {
			zhRoute = "/"
		}
		enRoute := strings.TrimPrefix(meta.HreflangEN, baseURL)
		zhPeer := BuildSEOMeta(zhRoute, baseURL)
		enPeer := BuildSEOMeta(enRoute, baseURL)
		if zhPeer.HreflangEN != meta.HreflangEN || enPeer.HreflangZH != meta.HreflangZH {
			t.Errorf("route %q: hreflang not symmetric (zh=%q en=%q)", route, meta.HreflangZH, meta.HreflangEN)
		}
		if meta.HreflangDefault != meta.HreflangEN {
			t.Errorf("route %q: x-default %q should match en %q", route, meta.HreflangDefault, meta.HreflangEN)
		}
	}
}

func TestBuildDynamicSEOMetaBoundsAndRobots(t *testing.T) {
	const baseURL = "https://ratiowatch.org"
	longHost := "very-long-enterprise-relay-subdomain-gateway-node.example.com"
	now := time.Date(2026, 12, 12, 6, 35, 8, 0, time.UTC)

	profile := &PublicSiteProfile{
		Site: PublicSiteSummary{
			Host:              longHost,
			Protocol:          "sub2api",
			RatioPath:         "/api/v1/model-plaza",
			Status:            PublicSiteStatusActive,
			ObservedDays:      12,
			GroupCount:        9,
			MinRatioMicros:    800_000,
			MedianRatioMicros: 1_000_000,
			MaxRatioMicros:    1_500_000,
			Changes30d:        2,
			LastOKAt:          now,
			UpdatedAt:         now,
		},
	}

	snap := &PublicSnapshotDetail{
		ShortID:        "8kP2mX9a",
		Host:           longHost,
		Protocol:       "newapi",
		RatioPath:      "/api/pricing",
		Status:         PublicSnapshotStatusSuccess,
		GroupCount:     6,
		MinRatioMicros: 850_000,
		MaxRatioMicros: 1_300_000,
		ProbedAt:       now,
	}

	report := &PublicReportDetail{
		Summary: PublicReportSummary{
			MonthKey:          "2026-12",
			ObservedSiteCount: 42,
			ZeroHikeSiteCount: 29,
			HikeEventCount:    21,
			DropEventCount:    9,
			RenameEventCount:  4,
			RemoveEventCount:  3,
			PublishedAt:       now,
		},
	}

	cases := []struct {
		name           string
		meta           SEOMeta
		expectedRobots string
		expectedOGPart string
	}{
		{
			name:           "site_zh_indexable",
			meta:           BuildSiteSEOMeta(longHost, baseURL, profile, false, true),
			expectedRobots: DefaultRobotsIndex,
			expectedOGPart: "/og/site/" + longHost + ".png",
		},
		{
			name:           "site_en_thin_noindex",
			meta:           BuildSiteSEOMeta(longHost, baseURL, profile, true, false),
			expectedRobots: RobotsNoindexFollow,
			expectedOGPart: "/og/site/" + longHost + ".png",
		},
		{
			name:           "snapshot_zh_indexable",
			meta:           BuildSnapshotSEOMeta("8kP2mX9a", baseURL, snap, false, true),
			expectedRobots: DefaultRobotsIndex,
			expectedOGPart: "/og/r/8kP2mX9a.png",
		},
		{
			name:           "snapshot_en_empty_noindex",
			meta:           BuildSnapshotSEOMeta("8kP2mX9a", baseURL, snap, true, false),
			expectedRobots: RobotsNoindexFollow,
			expectedOGPart: "/og/r/8kP2mX9a.png",
		},
		{
			name:           "report_zh",
			meta:           BuildReportSEOMeta("2026-12", baseURL, report, false),
			expectedRobots: DefaultRobotsIndex,
			expectedOGPart: "/og-cover.png",
		},
		{
			name:           "report_en",
			meta:           BuildReportSEOMeta("2026-12", baseURL, report, true),
			expectedRobots: DefaultRobotsIndex,
			expectedOGPart: "/og-cover.png",
		},
		{
			name:           "gone_zh",
			meta:           BuildGoneSEOMeta("/site/blocked.example", "blocked.example", baseURL, false),
			expectedRobots: RobotsNoindexNofollow,
			expectedOGPart: "/og-cover.png",
		},
		{
			name:           "gone_en",
			meta:           BuildGoneSEOMeta("/en/site/blocked.example", "blocked.example", baseURL, true),
			expectedRobots: RobotsNoindexNofollow,
			expectedOGPart: "/og-cover.png",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertCleanMetaBounds(t, tc.name, tc.meta)
			if tc.meta.Robots != tc.expectedRobots {
				t.Errorf("expected robots %q, got %q", tc.expectedRobots, tc.meta.Robots)
			}
			if !strings.HasSuffix(tc.meta.OGImage, tc.expectedOGPart) {
				t.Errorf("expected og:image ending with %q, got %q", tc.expectedOGPart, tc.meta.OGImage)
			}
		})
	}
}

func assertCleanMetaBounds(t *testing.T, label string, meta SEOMeta) {
	t.Helper()
	if strings.TrimSpace(meta.Title) == "" {
		t.Errorf("%s: empty title", label)
	}
	if strings.TrimSpace(meta.Description) == "" {
		t.Errorf("%s: empty description", label)
	}
	if n := utf8.RuneCountInString(meta.Title); n > maxSEOTitleRunes {
		t.Errorf("%s: title rune count %d exceeds %d: %q", label, n, maxSEOTitleRunes, meta.Title)
	}
	if n := utf8.RuneCountInString(meta.Description); n > maxSEODescRunes {
		t.Errorf("%s: description rune count %d exceeds %d: %q", label, n, maxSEODescRunes, meta.Description)
	}
	for fieldName, val := range map[string]string{
		"title":       meta.Title,
		"description": meta.Description,
	} {
		if strings.Contains(val, "  ") {
			t.Errorf("%s %s contains double space: %q", label, fieldName, val)
		}
		if strings.Contains(val, "| |") || strings.Contains(val, "--") {
			t.Errorf("%s %s contains dirty separator: %q", label, fieldName, val)
		}
		if strings.Contains(strings.ToLower(val), "origincoder.com") {
			t.Errorf("%s %s leaks origincoder.com: %q", label, fieldName, val)
		}
		if strings.Contains(val, "率观") {
			t.Errorf("%s %s contains forbidden legacy brand name: %q", label, fieldName, val)
		}
	}
	if !strings.HasPrefix(meta.Canonical, "https://") {
		t.Errorf("%s: canonical must be absolute https URL, got %q", label, meta.Canonical)
	}
}

func TestIntegerFormatHelpers(t *testing.T) {
	ratioCases := []struct {
		in   int64
		want string
	}{
		{0, "0.00×"},
		{850_000, "0.85×"},
		{1_000_000, "1.00×"},
		{1_500_000, "1.50×"},
		{1_234_500, "1.2345×"},
	}
	for _, tc := range ratioCases {
		if got := FormatRatioMicros(tc.in); got != tc.want {
			t.Errorf("FormatRatioMicros(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}

	deltaCases := []struct {
		in   int64
		want string
	}{
		{0, "0.0%"},
		{5000, "+50.0%"},
		{-1500, "-15.0%"},
		{1111, "+11.1%"},
		{1116, "+11.2%"},
	}
	for _, tc := range deltaCases {
		if got := FormatDeltaBps(tc.in); got != tc.want {
			t.Errorf("FormatDeltaBps(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}

	if got := FormatInt64Grouped(1_500_000); got != "1,500,000" {
		t.Errorf("FormatInt64Grouped(1500000) = %q, want 1,500,000", got)
	}
	if got := FormatPercentRatio(29, 42); got != "69.0%" {
		t.Errorf("FormatPercentRatio(29, 42) = %q, want 69.0%%", got)
	}
}

func TestTruncateRunesWordBoundaryGuard(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		maxRunes int
		want     string
	}{
		{
			name:     "fits_without_truncation",
			input:    "Short complete sentence.",
			maxRunes: 50,
			want:     "Short complete sentence.",
		},
		{
			name:     "english_breaks_at_word_boundary",
			input:    "Browse verifiable Sub2API public group multipliers or official verification.",
			maxRunes: 70,
			want:     "Browse verifiable Sub2API public group multipliers or official…",
		},
		{
			name:     "english_exact_word_end_keeps_whole_word",
			input:    "RatioWatch monitors public relay ratios cleanly.",
			maxRunes: 20,
			want:     "RatioWatch monitors…",
		},
		{
			name:     "cjk_cuts_cleanly_without_spaces",
			input:    "倍率监控服务持续追踪公开中转站分组倍率涨跌记录",
			maxRunes: 12,
			want:     "倍率监控服务持续追踪公…",
		},
		{
			name:     "single_long_token_falls_back_gracefully",
			input:    "superlongunbrokenidentifierwithoutanyseparatorsatall",
			maxRunes: 20,
			want:     "superlongunbrokenid…",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := truncateRunes(tc.input, tc.maxRunes)
			if utf8.RuneCountInString(got) > tc.maxRunes {
				t.Errorf("truncateRunes(%q, %d) rune count %d exceeds %d: %q", tc.input, tc.maxRunes, utf8.RuneCountInString(got), tc.maxRunes, got)
			}
			if got != tc.want {
				t.Errorf("truncateRunes(%q, %d) = %q, want %q", tc.input, tc.maxRunes, got, tc.want)
			}
		})
	}
}
