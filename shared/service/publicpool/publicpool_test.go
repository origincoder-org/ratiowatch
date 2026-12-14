package publicpool

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
	"github.com/origincoder-org/ratiowatch/shared/service/turnstile"
	"github.com/redis/go-redis/v9"
)

func TestComputeGroupStatsAndDailyEvents(t *testing.T) {
	prev := []probe.Group{
		{GroupKey: "id:1", Name: "Default", RatioMicros: 1_000_000},
		{GroupKey: "id:2", Name: "Claude", RatioMicros: 1_500_000},
		{GroupKey: "id:3", Name: "Legacy", RatioMicros: 2_000_000},
	}
	curr := []probe.Group{
		{GroupKey: "id:1", Name: "Default", RatioMicros: 1_200_000},    // +20% hike (+2000 bps)
		{GroupKey: "id:2", Name: "Claude Pro", RatioMicros: 1_200_000}, // renamed + -20% drop (-2000 bps)
		{GroupKey: "id:4", Name: "Gemini", RatioMicros: 800_000},       // added
	}

	minM, medM, maxM := ComputeGroupStats(curr)
	if minM != 800_000 || medM != 1_200_000 || maxM != 1_200_000 {
		t.Fatalf("ComputeGroupStats = (%d, %d, %d), want (800000, 1200000, 1200000)", minM, medM, maxM)
	}

	events, changeCount, maxHikeBps := ComputeDailyEvents("2026-12-12", prev, curr)
	if changeCount != 2 {
		t.Fatalf("changeCount = %d, want 2", changeCount)
	}
	if maxHikeBps != 2000 {
		t.Fatalf("maxHikeBps = %d, want 2000", maxHikeBps)
	}

	counts := map[string]int{}
	for _, ev := range events {
		counts[ev.Kind]++
	}
	if counts["ratio_hike"] != 1 || counts["ratio_drop"] != 1 || counts["group_renamed"] != 1 || counts["group_removed"] != 1 || counts["group_added"] != 1 {
		t.Fatalf("unexpected event breakdown: %+v", counts)
	}

	rawEvents, err := sonic.ConfigStd.MarshalToString(events)
	if err != nil {
		t.Fatalf("marshal events: %v", err)
	}
	rows := []models.PublicDailyRatios{
		{
			PublicSiteId: "site-1",
			BizDate:      "2026-12-12",
			ChangeCount:  changeCount,
			MaxHikeBps:   maxHikeBps,
			EventsJson:   rawEvents,
		},
		{
			PublicSiteId: "site-2",
			BizDate:      "2026-12-12",
			ChangeCount:  0,
			MaxHikeBps:   0,
			EventsJson:   "[]",
		},
	}

	c30, mh30, ren30, rem30 := Aggregate30dMetrics(rows)
	if c30 != 2 || mh30 != 2000 || ren30 != 1 || rem30 != 1 {
		t.Fatalf("Aggregate30dMetrics = (%d, %d, %d, %d), want (2, 2000, 1, 1)", c30, mh30, ren30, rem30)
	}

	monthly := AggregateMonthlyReport("2026-12", rows, 42, map[string]domain.SiteProtocol{
		"site-1": domain.SiteProtocolSub2API,
		"site-2": domain.SiteProtocolNewAPI,
	})
	if monthly.ObservedSiteCount != 2 || monthly.Sub2APISiteCount != 1 || monthly.NewAPISiteCount != 1 || monthly.ZeroHikeSiteCount != 1 || monthly.TotalSnapshotCount != 42 {
		t.Fatalf("unexpected monthly counts: %+v", monthly)
	}
	if monthly.HikeEventCount != 1 || monthly.DropEventCount != 1 || monthly.RenameEventCount != 1 || monthly.RemoveEventCount != 1 || monthly.MaxHikeBps != 2000 {
		t.Fatalf("unexpected monthly event stats: %+v", monthly)
	}
	wantSummaryEn := "In 2026-12, the RatioWatch public observation pool tracked 2 relays and archived 42 no-API-key ratio snapshots. 1 relay recorded zero price hikes; total objective events: 1 hike, 1 drop, 1 rename, and 1 removal (largest hike: +20%)."
	if monthly.SummaryEn != wantSummaryEn {
		t.Fatalf("SummaryEn = %q, want %q", monthly.SummaryEn, wantSummaryEn)
	}
}

func TestAggregateMonthlyReportProtocolBreakdown(t *testing.T) {
	hikeEvents, err := sonic.ConfigStd.MarshalToString([]PublicChangeEvent{
		{
			Kind:         "ratio_hike",
			BizDate:      "2026-12-05",
			GroupKey:     "id:1",
			GroupName:    "Default",
			BeforeMicros: 1_000_000,
			AfterMicros:  1_250_000,
			DeltaBps:     2500,
		},
	})
	if err != nil {
		t.Fatalf("marshal hike events: %v", err)
	}

	cases := []struct {
		name         string
		rows         []models.PublicDailyRatios
		protocols    map[string]domain.SiteProtocol
		snapshots    int
		wantObserved int
		wantSub2API  int
		wantNewAPI   int
		wantZeroHike int
		wantSummary  string
	}{
		{
			name:         "zero observed sites",
			rows:         nil,
			protocols:    map[string]domain.SiteProtocol{},
			snapshots:    0,
			wantObserved: 0,
			wantSub2API:  0,
			wantNewAPI:   0,
			wantZeroHike: 0,
		},
		{
			name: "single protocol sub2api with multi-day rows deduplicated",
			rows: []models.PublicDailyRatios{
				{
					PublicSiteId: "s-sub-1",
					BizDate:      "2026-12-01",
					EventsJson:   "[]",
				},
				{
					PublicSiteId: "s-sub-1",
					BizDate:      "2026-12-05",
					MaxHikeBps:   2500,
					EventsJson:   hikeEvents,
				},
				{
					PublicSiteId: "s-sub-2",
					BizDate:      "2026-12-02",
					EventsJson:   "[]",
				},
			},
			protocols: map[string]domain.SiteProtocol{
				"s-sub-1": domain.SiteProtocolSub2API,
				"s-sub-2": domain.SiteProtocolSub2API,
			},
			snapshots:    12,
			wantObserved: 2,
			wantSub2API:  2,
			wantNewAPI:   0,
			wantZeroHike: 1,
		},
		{
			name: "single protocol newapi only",
			rows: []models.PublicDailyRatios{
				{
					PublicSiteId: "s-new-1",
					BizDate:      "2026-12-03",
					EventsJson:   "[]",
				},
			},
			protocols: map[string]domain.SiteProtocol{
				"s-new-1": domain.SiteProtocolNewAPI,
			},
			snapshots:    1,
			wantObserved: 1,
			wantSub2API:  0,
			wantNewAPI:   1,
			wantZeroHike: 1,
			wantSummary:  "In 2026-12, the RatioWatch public observation pool tracked 1 relay and archived 1 no-API-key ratio snapshot. 1 relay recorded zero price hikes; total objective events: 0 hikes, 0 drops, 0 renames, and 0 removals (largest hike: 0%).",
		},
		{
			name: "mixed protocols ignore unobserved map entries and invalid protocols",
			rows: []models.PublicDailyRatios{
				{
					PublicSiteId: "s-sub-1",
					BizDate:      "2026-12-01",
					EventsJson:   "[]",
				},
				{
					PublicSiteId: "s-new-1",
					BizDate:      "2026-12-01",
					MaxHikeBps:   2500,
					EventsJson:   hikeEvents,
				},
				{
					PublicSiteId: "s-new-2",
					BizDate:      "2026-12-02",
					EventsJson:   "[]",
				},
				{
					PublicSiteId: "s-invalid",
					BizDate:      "2026-12-03",
					EventsJson:   "[]",
				},
				{
					PublicSiteId: "s-missing",
					BizDate:      "2026-12-04",
					EventsJson:   "[]",
				},
			},
			protocols: map[string]domain.SiteProtocol{
				"s-sub-1":      domain.SiteProtocolSub2API,
				"s-new-1":      domain.SiteProtocolNewAPI,
				"s-new-2":      domain.SiteProtocolNewAPI,
				"s-invalid":    domain.SiteProtocol(99),
				"s-unobserved": domain.SiteProtocolSub2API,
			},
			snapshots:    30,
			wantObserved: 3,
			wantSub2API:  1,
			wantNewAPI:   2,
			wantZeroHike: 2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			agg := AggregateMonthlyReport("2026-12", tc.rows, tc.snapshots, tc.protocols)
			if agg.ObservedSiteCount != tc.wantObserved {
				t.Fatalf("ObservedSiteCount = %d, want %d", agg.ObservedSiteCount, tc.wantObserved)
			}
			if agg.Sub2APISiteCount != tc.wantSub2API {
				t.Fatalf("Sub2APISiteCount = %d, want %d", agg.Sub2APISiteCount, tc.wantSub2API)
			}
			if agg.NewAPISiteCount != tc.wantNewAPI {
				t.Fatalf("NewAPISiteCount = %d, want %d", agg.NewAPISiteCount, tc.wantNewAPI)
			}
			if agg.Sub2APISiteCount+agg.NewAPISiteCount != agg.ObservedSiteCount {
				t.Fatalf("protocol sum %d+%d != ObservedSiteCount %d", agg.Sub2APISiteCount, agg.NewAPISiteCount, agg.ObservedSiteCount)
			}
			if agg.ZeroHikeSiteCount != tc.wantZeroHike {
				t.Fatalf("ZeroHikeSiteCount = %d, want %d", agg.ZeroHikeSiteCount, tc.wantZeroHike)
			}

			rawJSON, mErr := sonic.ConfigStd.MarshalToString(agg.Metrics)
			if mErr != nil {
				t.Fatalf("marshal Metrics: %v", mErr)
			}
			var decoded struct {
				ObservedSiteCount int `json:"observed_site_count"`
				Sub2APISiteCount  int `json:"sub2api_site_count"`
				NewAPISiteCount   int `json:"newapi_site_count"`
			}
			if uErr := sonic.ConfigStd.UnmarshalFromString(rawJSON, &decoded); uErr != nil {
				t.Fatalf("unmarshal Metrics: %v", uErr)
			}
			if decoded.ObservedSiteCount != tc.wantObserved || decoded.Sub2APISiteCount != tc.wantSub2API || decoded.NewAPISiteCount != tc.wantNewAPI {
				t.Fatalf("decoded metrics_json = %+v, want observed=%d sub2api=%d newapi=%d", decoded, tc.wantObserved, tc.wantSub2API, tc.wantNewAPI)
			}
			if tc.wantSummary != "" && agg.SummaryEn != tc.wantSummary {
				t.Fatalf("SummaryEn = %q, want %q", agg.SummaryEn, tc.wantSummary)
			}
		})
	}
}

func TestNormalizePublicSiteTag(t *testing.T) {
	cases := []struct {
		raw    string
		want   string
		wantOK bool
	}{
		{
			raw:    "",
			want:   "",
			wantOK: true,
		},
		{
			raw:    "all",
			want:   "",
			wantOK: true,
		},
		{
			raw:    " ALL ",
			want:   "",
			wantOK: true,
		},
		{
			raw:    "zero_hike_30d",
			want:   "zero_hike_30d",
			wantOK: true,
		},
		{
			raw:    "zero_hike",
			want:   "zero_hike_30d",
			wantOK: true,
		},
		{
			raw:    " ZERO_HIKE ",
			want:   "zero_hike_30d",
			wantOK: true,
		},
		{
			raw:    "changed_7d",
			want:   "changed_7d",
			wantOK: true,
		},
		{
			raw:    "official_verified",
			want:   "official_verified",
			wantOK: true,
		},
		{
			raw:    "verified",
			want:   "official_verified",
			wantOK: true,
		},
		{
			raw:    "unknown_tag",
			want:   "",
			wantOK: false,
		},
		{
			raw:    "zero_hike_7d",
			want:   "",
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			got, ok := normalizePublicSiteTag(tc.raw)
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("normalizePublicSiteTag(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestThinContentAndIndexGuards(t *testing.T) {
	siteCases := []struct {
		name         string
		status       domain.PublicSiteStatus
		observedDays int
		badge        domain.PublicBadgeKind
		minDays      int
		want         bool
	}{
		{
			name:         "active below min days without official badge -> noindex",
			status:       domain.PublicSiteStatusActive,
			observedDays: 2,
			badge:        domain.PublicBadgeNone,
			minDays:      3,
			want:         false,
		},
		{
			name:         "active reaches min days -> index",
			status:       domain.PublicSiteStatusActive,
			observedDays: 3,
			badge:        domain.PublicBadgeNone,
			minDays:      3,
			want:         true,
		},
		{
			name:         "official verified below min days -> index",
			status:       domain.PublicSiteStatusActive,
			observedDays: 1,
			badge:        domain.PublicBadgeOfficialVerified,
			minDays:      3,
			want:         true,
		},
		{
			name:         "community sponsor does NOT bypass min days",
			status:       domain.PublicSiteStatusActive,
			observedDays: 1,
			badge:        domain.PublicBadgeCommunitySponsor,
			minDays:      3,
			want:         false,
		},
		{
			name:         "blocked site never indexable even if verified and 30 days",
			status:       domain.PublicSiteStatusBlocked,
			observedDays: 30,
			badge:        domain.PublicBadgeOfficialVerified,
			minDays:      3,
			want:         false,
		},
		{
			name:         "dirty unknown status fails closed",
			status:       domain.PublicSiteStatus(99),
			observedDays: 30,
			badge:        domain.PublicBadgeOfficialVerified,
			minDays:      3,
			want:         false,
		},
	}

	for _, tc := range siteCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsSiteIndexable(tc.status, tc.observedDays, tc.badge, tc.minDays); got != tc.want {
				t.Fatalf("IsSiteIndexable() = %v, want %v", got, tc.want)
			}
		})
	}

	if !IsSnapshotIndexable(domain.PublicSnapshotStatusSuccess, 2, domain.PublicSiteStatusActive) {
		t.Fatalf("valid snapshot should be indexable")
	}
	if IsSnapshotIndexable(domain.PublicSnapshotStatusSuccess, 0, domain.PublicSiteStatusActive) {
		t.Fatalf("zero-group snapshot must not be indexable")
	}
	if IsSnapshotIndexable(domain.PublicSnapshotStatusFailed, 3, domain.PublicSiteStatusActive) {
		t.Fatalf("failed snapshot must not be indexable")
	}
	if IsSnapshotIndexable(domain.PublicSnapshotStatusSuccess, 3, domain.PublicSiteStatusBlocked) {
		t.Fatalf("snapshot of blocked site must not be indexable")
	}
}

func TestNormalizeBatchHostsAndCacheInvalidator(t *testing.T) {
	raw := "https://a.example.com/\n a.example.com \n,b.example.com;c.example.com\r\n"
	got := NormalizeBatchHosts(raw)
	if len(got) != 4 {
		// https://a.example.com/ and a.example.com are distinct raw inputs until NormalizeHost, while whitespace/empty are stripped
		t.Fatalf("expected 4 trimmed entries, got %v", got)
	}

	svc := New(Deps{})
	var events []CacheInvalidationEvent
	svc.RegisterCacheInvalidator(func(ev CacheInvalidationEvent) {
		events = append(events, ev)
	})
	svc.RegisterCacheInvalidator(func(_ CacheInvalidationEvent) {
		panic("boom") // Must be recovered without blocking sibling hooks (单个回调 panic 不影响后续回调)
	})
	svc.notifyCacheInvalidate(CacheInvalidationEvent{
		Host:   "relay.example.com",
		Reason: "blocked",
	})
	if len(events) != 1 || events[0].Host != "relay.example.com" {
		t.Fatalf("unexpected cache invalidation events: %+v", events)
	}
}

func TestAppealRateLimitKeyAndGuards(t *testing.T) {
	if appealRateLimitPerHour != 10 {
		t.Fatalf("appealRateLimitPerHour = %d, want 10", appealRateLimitPerHour)
	}
	if appealRateWindow != time.Hour {
		t.Fatalf("appealRateWindow = %v, want 1h", appealRateWindow)
	}

	svc := New(Deps{})
	cases := []struct {
		name     string
		prefix   string
		ipA      string
		ipB      string
		wantSame bool
	}{
		{
			name:     "trimmed IP hashes identically without raw IP exposure",
			prefix:   defaultKeyPrefix,
			ipA:      "203.0.113.10",
			ipB:      "  203.0.113.10  ",
			wantSame: true,
		},
		{
			name:     "distinct IPs map to distinct rate-limit keys",
			prefix:   defaultKeyPrefix,
			ipA:      "203.0.113.10",
			ipB:      "203.0.113.11",
			wantSame: false,
		},
		{
			name:     "empty and whitespace IPs share unknown bucket",
			prefix:   "custom:",
			ipA:      "",
			ipB:      "   ",
			wantSame: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := New(Deps{KeyPrefix: tc.prefix})
			keyA := s.appealRateLimitKey(tc.ipA)
			keyB := s.appealRateLimitKey(tc.ipB)
			wantPrefix := tc.prefix + "public:rl:appeal:"
			if !strings.HasPrefix(keyA, wantPrefix) {
				t.Fatalf("keyA = %q, want prefix %q", keyA, wantPrefix)
			}
			hashPart := strings.TrimPrefix(keyA, wantPrefix)
			if len(hashPart) != 64 {
				t.Fatalf("hash length = %d, want 64 hex chars", len(hashPart))
			}
			if rawIP := strings.TrimSpace(tc.ipA); rawIP != "" && strings.Contains(keyA, rawIP) {
				t.Fatalf("keyA %q must not contain plaintext IP %q", keyA, rawIP)
			}
			if (keyA == keyB) != tc.wantSame {
				t.Fatalf("keyA == keyB is %v, want %v (%q vs %q)", keyA == keyB, tc.wantSame, keyA, keyB)
			}
		})
	}

	// Nil Redis client passes through safely without panic (空 Redis 依赖安全放行)
	if err := svc.checkAppealRateLimit(context.Background(), "203.0.113.10"); err != nil {
		t.Fatalf("checkAppealRateLimit with nil rdb = %v, want nil", err)
	}

	// Nil DB HasBlockedHost returns false, nil safely (空 DB 依赖安全返回未屏蔽)
	blocked, err := svc.HasBlockedHost(context.Background(), "https://relay.example.com")
	if err != nil || blocked {
		t.Fatalf("HasBlockedHost with nil db = (%v, %v), want (false, nil)", blocked, err)
	}
}

func TestAppealRateLimitRedisWindow(t *testing.T) {
	rawURL := strings.TrimSpace(os.Getenv("RATIOWATCH_TEST_REDIS_URL"))
	if rawURL == "" {
		t.Skip("RATIOWATCH_TEST_REDIS_URL not set")
	}

	opt, err := redis.ParseURL(rawURL)
	if err != nil {
		t.Fatalf("parse RATIOWATCH_TEST_REDIS_URL: %v", err)
	}
	rdb := redis.NewClient(opt)
	t.Cleanup(func() { _ = rdb.Close() })

	ctx := context.Background()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Fatalf("ping test redis: %v", err)
	}

	now := time.Date(2026, 12, 12, 16, 0, 0, 0, time.UTC)
	prefix := fmt.Sprintf("rw:test:%d:", time.Now().UnixNano())
	svc := New(Deps{
		Rdb:       rdb,
		KeyPrefix: prefix,
		Now:       func() time.Time { return now },
	})

	ipA := "198.51.100.42"
	ipB := "198.51.100.43"
	t.Cleanup(func() {
		_ = rdb.Del(context.Background(), svc.appealRateLimitKey(ipA), svc.appealRateLimitKey(ipB)).Err()
	})

	for i := 0; i < appealRateLimitPerHour; i++ {
		if err := svc.checkAppealRateLimit(ctx, ipA); err != nil {
			t.Fatalf("attempt %d/%d should pass, got %v", i+1, appealRateLimitPerHour, err)
		}
	}
	if err := svc.checkAppealRateLimit(ctx, ipA); !errors.Is(err, bizerr.TooManyRequests) {
		t.Fatalf("attempt %d should fail with TooManyRequests, got %v", appealRateLimitPerHour+1, err)
	}
	if err := svc.checkAppealRateLimit(ctx, ipB); err != nil {
		t.Fatalf("distinct IP should not share quota, got %v", err)
	}
}

func TestFeaturedDailyDateRangeAndGrouping(t *testing.T) {
	t.Run("beijing_30_day_window_across_utc_midnight", func(t *testing.T) {
		cases := []struct {
			name      string
			now       time.Time
			wantStart string
			wantEnd   string
		}{
			{
				name:      "utc afternoon is already next day in Beijing",
				now:       time.Date(2026, 12, 12, 17, 30, 0, 0, time.UTC), // 2026-12-13 01:30 CST
				wantStart: "2026-11-14",
				wantEnd:   "2026-12-13",
			},
			{
				name:      "utc morning stays same Beijing date",
				now:       time.Date(2026, 12, 13, 2, 0, 0, 0, time.UTC), // 2026-12-13 10:00 CST
				wantStart: "2026-11-14",
				wantEnd:   "2026-12-13",
			},
			{
				name:      "non-leap february boundary",
				now:       time.Date(2026, 3, 1, 12, 0, 0, 0, domain.CST),
				wantStart: "2026-01-31",
				wantEnd:   "2026-03-01",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				gotStart, gotEnd := featuredDailyDateRange(tc.now)
				if gotStart != tc.wantStart || gotEnd != tc.wantEnd {
					t.Fatalf("featuredDailyDateRange(%s) = (%q, %q), want (%q, %q)", tc.now, gotStart, gotEnd, tc.wantStart, tc.wantEnd)
				}
			})
		}
	})

	t.Run("group_daily_points_by_site", func(t *testing.T) {
		sampled := time.Date(2026, 12, 13, 2, 6, 0, 0, time.UTC)
		if got := groupDailyPointsBySite(nil); got != nil {
			t.Fatalf("empty input should return nil map, got %+v", got)
		}

		rows := []models.PublicDailyRatios{
			{
				PublicSiteId:      "site-a",
				BizDate:           "2026-12-12",
				GroupCount:        17,
				MinRatioMicros:    20_000,
				MedianRatioMicros: 1_000_000,
				MaxRatioMicros:    2_000_000,
				ChangeCount:       0,
				MaxHikeBps:        0,
				SampledAt:         sampled,
			},
			{
				PublicSiteId:      "site-a",
				BizDate:           "2026-12-13",
				GroupCount:        17,
				MinRatioMicros:    20_000,
				MedianRatioMicros: 1_000_000,
				MaxRatioMicros:    2_200_000,
				ChangeCount:       2,
				MaxHikeBps:        2500,
				SampledAt:         sampled,
			},
			{
				PublicSiteId:      "site-b",
				BizDate:           "2026-12-13",
				GroupCount:        9,
				MinRatioMicros:    200_000,
				MedianRatioMicros: 1_000_000,
				MaxRatioMicros:    1_800_000,
				ChangeCount:       0,
				MaxHikeBps:        0,
				SampledAt:         sampled,
			},
			{
				PublicSiteId: "",
				BizDate:      "2026-12-13",
			},
			{
				PublicSiteId: "site-c",
				BizDate:      "",
			},
		}

		grouped := groupDailyPointsBySite(rows)
		if len(grouped) != 2 {
			t.Fatalf("grouped sites = %d, want 2", len(grouped))
		}
		if len(grouped["site-a"]) != 2 {
			t.Fatalf("site-a points = %d, want 2", len(grouped["site-a"]))
		}
		if grouped["site-a"][0].BizDate != "2026-12-12" || grouped["site-a"][0].ChangeCount != 0 {
			t.Fatalf("unexpected site-a[0]: %+v", grouped["site-a"][0])
		}
		if grouped["site-a"][1].BizDate != "2026-12-13" || grouped["site-a"][1].ChangeCount != 2 || grouped["site-a"][1].MaxHikeBps != 2500 {
			t.Fatalf("unexpected site-a[1]: %+v", grouped["site-a"][1])
		}
		if len(grouped["site-b"]) != 1 || grouped["site-b"][0].GroupCount != 9 {
			t.Fatalf("unexpected site-b: %+v", grouped["site-b"])
		}
		if _, exists := grouped["site-c"]; exists {
			t.Fatalf("blank biz_date row must be skipped")
		}
	})
}

func TestApplyFeaturedPartnerMeta(t *testing.T) {
	cases := []struct {
		name            string
		view            PublicSiteSummaryView
		featuredHost    string
		featuredURL     string
		wantPartner     bool
		wantOfficialURL string
	}{
		{
			name:            "matching_host_marks_partner_and_fills_missing_url",
			view:            PublicSiteSummaryView{Host: "origincoder.com", VerifiedBadge: domain.PublicBadgeNone},
			featuredHost:    "origincoder.com",
			featuredURL:     "https://origincoder.com",
			wantPartner:     true,
			wantOfficialURL: "https://origincoder.com",
		},
		{
			name:            "matching_host_preserves_existing_custom_official_url",
			view:            PublicSiteSummaryView{Host: "origincoder.com", OfficialURL: "https://origincoder.com/pricing"},
			featuredHost:    "origincoder.com",
			featuredURL:     "https://origincoder.com",
			wantPartner:     true,
			wantOfficialURL: "https://origincoder.com/pricing",
		},
		{
			name:            "community_sponsor_badge_stays_partner_even_when_featured_cleared",
			view:            PublicSiteSummaryView{Host: "sponsor.example", VerifiedBadge: domain.PublicBadgeCommunitySponsor, OfficialURL: "https://sponsor.example"},
			featuredHost:    "",
			featuredURL:     "",
			wantPartner:     true,
			wantOfficialURL: "https://sponsor.example",
		},
		{
			name:            "ordinary_site_unaffected_when_not_matching",
			view:            PublicSiteSummaryView{Host: "other.example", VerifiedBadge: domain.PublicBadgeOfficialVerified, OfficialURL: "https://other.example"},
			featuredHost:    "origincoder.com",
			featuredURL:     "https://origincoder.com",
			wantPartner:     false,
			wantOfficialURL: "https://other.example",
		},
		{
			name:            "ordinary_site_not_partner_when_featured_disabled",
			view:            PublicSiteSummaryView{Host: "origincoder.com", VerifiedBadge: domain.PublicBadgeNone},
			featuredHost:    "",
			featuredURL:     "",
			wantPartner:     false,
			wantOfficialURL: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.view
			applyFeaturedPartnerMeta(&got, tc.featuredHost, tc.featuredURL)
			if got.IsFeaturedPartner != tc.wantPartner {
				t.Errorf("IsFeaturedPartner = %v, want %v", got.IsFeaturedPartner, tc.wantPartner)
			}
			if got.OfficialURL != tc.wantOfficialURL {
				t.Errorf("OfficialURL = %q, want %q", got.OfficialURL, tc.wantOfficialURL)
			}
		})
	}
}

func TestEnsureFeaturedSiteSeededNoopWhenNilDeps(t *testing.T) {
	svc := New(Deps{})
	if err := svc.EnsureFeaturedSiteSeeded(context.Background()); err != nil {
		t.Fatalf("EnsureFeaturedSiteSeeded with nil deps = %v, want nil", err)
	}
}

func TestVerifyAppealTurnstile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Secret   string `json:"secret"`
			Response string `json:"response"`
		}
		if err := sonic.ConfigStd.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch body.Response {
		case "valid-appeal-token":
			_, _ = w.Write([]byte(`{"success":true,"action":"appeal"}`))
		case "wrong-action-token":
			_, _ = w.Write([]byte(`{"success":true,"action":"login"}`))
		default:
			_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-response"]}`))
		}
	}))
	t.Cleanup(srv.Close)

	enabledSnap := models.NewSnapshot(map[string]string{
		"turnstile.enabled":    "true",
		"turnstile.site_key":   "site-key-123",
		"turnstile.secret_key": "secret-key-123",
	})
	disabledSnap := models.NewSnapshot(map[string]string{
		"turnstile.enabled": "false",
	})
	misconfiguredSnap := models.NewSnapshot(map[string]string{
		"turnstile.enabled":  "true",
		"turnstile.site_key": "site-key-only",
	})

	cases := []struct {
		name    string
		snap    *models.Snapshot
		token   string
		wantErr error
	}{
		{
			name:    "disabled passes without token",
			snap:    disabledSnap,
			token:   "",
			wantErr: nil,
		},
		{
			name:    "enabled missing token fails with CaptchaRequired",
			snap:    enabledSnap,
			token:   "",
			wantErr: bizerr.CaptchaRequired,
		},
		{
			name:    "enabled valid appeal token passes",
			snap:    enabledSnap,
			token:   "valid-appeal-token",
			wantErr: nil,
		},
		{
			name:    "enabled wrong action fails closed",
			snap:    enabledSnap,
			token:   "wrong-action-token",
			wantErr: bizerr.CaptchaFailed,
		},
		{
			name:    "enabled invalid token fails with CaptchaFailed",
			snap:    enabledSnap,
			token:   "bad-token",
			wantErr: bizerr.CaptchaFailed,
		},
		{
			name:    "misconfigured fails closed",
			snap:    misconfiguredSnap,
			token:   "valid-appeal-token",
			wantErr: bizerr.CaptchaFailed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ts := turnstile.New(turnstile.Deps{
				Snapshot:   func() *models.Snapshot { return tc.snap },
				Endpoint:   srv.URL,
				HTTPClient: srv.Client(),
			})
			svc := New(Deps{Turnstile: ts})
			err := svc.verifyAppealTurnstile(context.Background(), tc.token, "203.0.113.10")
			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("verifyAppealTurnstile() error = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("verifyAppealTurnstile() error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestIsScheduledProbeEligibleStatus(t *testing.T) {
	cases := []struct {
		name   string
		status domain.PublicSiteStatus
		want   bool
	}{
		{name: "active eligible", status: domain.PublicSiteStatusActive, want: true},
		{name: "unreachable eligible for recovery", status: domain.PublicSiteStatusUnreachable, want: true},
		{name: "blocked never eligible", status: domain.PublicSiteStatusBlocked, want: false},
		{name: "zero dirty status fails closed", status: domain.PublicSiteStatus(0), want: false},
		{name: "unknown status fails closed", status: domain.PublicSiteStatus(99), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isScheduledProbeEligibleStatus(tc.status); got != tc.want {
				t.Fatalf("isScheduledProbeEligibleStatus(%v) = %v, want %v", tc.status, got, tc.want)
			}
		})
	}
}
