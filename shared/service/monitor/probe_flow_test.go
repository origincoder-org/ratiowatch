package monitor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/service/notifier"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

func TestSendAlertWithRetry(t *testing.T) {
	retryableErr := &notifier.DeliveryError{
		Message:   "wecom http 503",
		Retryable: true,
	}
	nonRetryableErr := &notifier.DeliveryError{
		Message:   "wecom http 400",
		Retryable: false,
	}
	fastBackoffs := []time.Duration{5 * time.Millisecond, 10 * time.Millisecond}

	cases := []struct {
		name         string
		results      []error
		wantAttempts int
		wantErr      bool
	}{
		{
			name:         "succeeds on first attempt",
			results:      []error{nil},
			wantAttempts: 1,
			wantErr:      false,
		},
		{
			name:         "retries transient errors and succeeds on third attempt",
			results:      []error{retryableErr, retryableErr, nil},
			wantAttempts: 3,
			wantErr:      false,
		},
		{
			name:         "exhausts all 3 attempts on persistent transient failure",
			results:      []error{retryableErr, retryableErr, retryableErr},
			wantAttempts: 3,
			wantErr:      true,
		},
		{
			name:         "stops immediately on non-retryable 4xx failure",
			results:      []error{nonRetryableErr, nil},
			wantAttempts: 1,
			wantErr:      true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			idx := 0
			attempts, err := sendAlertWithRetry(context.Background(), fastBackoffs, time.Second, func(_ context.Context) error {
				res := tc.results[idx]
				idx++
				return res
			})
			if attempts != tc.wantAttempts {
				t.Fatalf("attempts = %d, want %d", attempts, tc.wantAttempts)
			}
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}

	t.Run("stops promptly on ctx cancel during backoff", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		start := time.Now()
		attempts, err := sendAlertWithRetry(ctx, []time.Duration{2 * time.Second, 2 * time.Second}, time.Second, func(_ context.Context) error {
			go func() {
				time.Sleep(15 * time.Millisecond)
				cancel()
			}()
			return retryableErr
		})
		elapsed := time.Since(start)
		if attempts != 1 {
			t.Fatalf("attempts = %d, want 1", attempts)
		}
		if err == nil {
			t.Fatalf("expected error after ctx cancel during backoff")
		}
		if elapsed > 500*time.Millisecond {
			t.Fatalf("backoff did not exit promptly on ctx cancel: elapsed=%s", elapsed)
		}
	})
}

func TestShouldEmitSiteErrorAlert(t *testing.T) {
	cases := []struct {
		name string
		prev domain.SiteStatus
		next domain.SiteStatus
		want bool
	}{
		{
			name: "active to error triggers once",
			prev: domain.SiteStatusActive,
			next: domain.SiteStatusError,
			want: true,
		},
		{
			name: "error to error stays deduplicated",
			prev: domain.SiteStatusError,
			next: domain.SiteStatusError,
			want: false,
		},
		{
			name: "active to active does not trigger",
			prev: domain.SiteStatusActive,
			next: domain.SiteStatusActive,
			want: false,
		},
		{
			name: "error to active recovery does not trigger",
			prev: domain.SiteStatusError,
			next: domain.SiteStatusActive,
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldEmitSiteErrorAlert(tc.prev, tc.next); got != tc.want {
				t.Fatalf("shouldEmitSiteErrorAlert(%v, %v) = %v, want %v", tc.prev, tc.next, got, tc.want)
			}
		})
	}
}

func TestQuotaAdvisoryLockKeyAndRateLimitHelpers(t *testing.T) {
	kSitesA := quotaAdvisoryLockKey("sites", "user-1")
	kSitesA2 := quotaAdvisoryLockKey("sites", "user-1")
	kChannelsA := quotaAdvisoryLockKey("channels", "user-1")
	kSitesB := quotaAdvisoryLockKey("sites", "user-2")

	if kSitesA != kSitesA2 {
		t.Fatalf("quotaAdvisoryLockKey must be deterministic")
	}
	if kSitesA == kChannelsA || kSitesA == kSitesB {
		t.Fatalf("distinct scopes or users should map to distinct advisory lock keys")
	}

	if got := ceilTTLSeconds(14100*time.Millisecond, 15); got != 15 {
		t.Fatalf("ceilTTLSeconds(14.1s) = %d, want 15", got)
	}
	if got := ceilTTLSeconds(0, 15); got != 15 {
		t.Fatalf("ceilTTLSeconds(0) = %d, want 15", got)
	}

	// Nil Redis client passes safely without panic (空 Redis 依赖安全放行)
	svc := New(Deps{})
	svc2 := New(Deps{})
	t.Cleanup(func() {
		svc.Close()
		svc2.Close()
	})
	if m1, m2 := svc.rateLimitMember(1700000000000), svc2.rateLimitMember(1700000000000); m1 == m2 {
		t.Fatalf("distinct service instances must not collide on rateLimitMember at same ms/seq: %q", m1)
	}
	if err := svc.checkManualProbeLimit(context.Background(), "user-1", "site-1"); err != nil {
		t.Fatalf("checkManualProbeLimit with nil rdb = %v, want nil", err)
	}
	if err := svc.checkTestChannelRateLimit(context.Background(), "user-1"); err != nil {
		t.Fatalf("checkTestChannelRateLimit with nil rdb = %v, want nil", err)
	}
}

func TestRateLimitRedisEnforcement(t *testing.T) {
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

	userID := fmt.Sprintf("test-u-%d", time.Now().UnixNano())
	siteA := "site-a"
	svc := New(Deps{Rdb: rdb})
	t.Cleanup(func() {
		svc.Close()
		_ = rdb.Del(context.Background(),
			manualProbeUserRateKey(userID),
			manualProbeSiteCooldownKey(userID, siteA),
			testChannelUserRateKey(userID),
		).Err()
	})

	if err := svc.checkManualProbeLimit(ctx, userID, siteA); err != nil {
		t.Fatalf("first manual probe should pass, got %v", err)
	}
	if err := svc.checkManualProbeLimit(ctx, userID, siteA); !errors.Is(err, bizerr.SiteProbeCooldown) {
		t.Fatalf("second manual probe on same site should hit SiteProbeCooldown, got %v", err)
	}

	for i := 0; i < testChannelUserLimitPerMin; i++ {
		if err := svc.checkTestChannelRateLimit(ctx, userID); err != nil {
			t.Fatalf("channel test %d/%d should pass, got %v", i+1, testChannelUserLimitPerMin, err)
		}
	}
	if err := svc.checkTestChannelRateLimit(ctx, userID); !errors.Is(err, bizerr.TooManyRequests) {
		t.Fatalf("channel test %d should hit TooManyRequests, got %v", testChannelUserLimitPerMin+1, err)
	}
}

func TestShouldEmitRatioChangedAlertNoiseRules(t *testing.T) {
	cases := []struct {
		name               string
		notifyOnlyIncrease bool
		minDeltaBps        int64
		baselineMicros     int64
		todayMicros        int64
		want               bool
	}{
		{
			name:               "flat ratio never emits",
			notifyOnlyIncrease: false,
			minDeltaBps:        0,
			baselineMicros:     1_000_000,
			todayMicros:        1_000_000,
			want:               false,
		},
		{
			name:               "notify_only_increase suppresses downward drop",
			notifyOnlyIncrease: true,
			minDeltaBps:        0,
			baselineMicros:     1_000_000,
			todayMicros:        800_000,
			want:               false,
		},
		{
			name:               "notify_only_increase allows upward hike",
			notifyOnlyIncrease: true,
			minDeltaBps:        0,
			baselineMicros:     1_000_000,
			todayMicros:        1_100_000,
			want:               true,
		},
		{
			name:               "min_delta_bps suppresses small hike below threshold",
			notifyOnlyIncrease: false,
			minDeltaBps:        500, // 5%
			baselineMicros:     1_000_000,
			todayMicros:        1_049_900, // +499 bps
			want:               false,
		},
		{
			name:               "min_delta_bps allows hike at exact threshold",
			notifyOnlyIncrease: false,
			minDeltaBps:        500,
			baselineMicros:     1_000_000,
			todayMicros:        1_050_000, // +500 bps
			want:               true,
		},
		{
			name:               "min_delta_bps suppresses small drop below threshold",
			notifyOnlyIncrease: false,
			minDeltaBps:        500,
			baselineMicros:     1_000_000,
			todayMicros:        960_000, // -400 bps
			want:               false,
		},
		{
			name:               "min_delta_bps allows drop at or above threshold",
			notifyOnlyIncrease: false,
			minDeltaBps:        500,
			baselineMicros:     1_000_000,
			todayMicros:        950_000, // -500 bps
			want:               true,
		},
		{
			name:               "0x to non-0x is never suppressed by min_delta_bps or notify_only_increase",
			notifyOnlyIncrease: true,
			minDeltaBps:        5000,
			baselineMicros:     0,
			todayMicros:        100_000,
			want:               true,
		},
		{
			name:               "combined filters suppress large drop when notify_only_increase is on",
			notifyOnlyIncrease: true,
			minDeltaBps:        500,
			baselineMicros:     1_000_000,
			todayMicros:        500_000, // -5000 bps
			want:               false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			deltaBps := domain.CalcDeltaBps(tc.baselineMicros, tc.todayMicros)
			got := shouldEmitRatioChangedAlert(tc.notifyOnlyIncrease, tc.minDeltaBps, tc.baselineMicros, tc.todayMicros, deltaBps)
			if got != tc.want {
				t.Fatalf("shouldEmitRatioChangedAlert(onlyInc=%v, minBps=%d, %d->%d, delta=%d) = %v, want %v",
					tc.notifyOnlyIncrease, tc.minDeltaBps, tc.baselineMicros, tc.todayMicros, deltaBps, got, tc.want)
			}
		})
	}
}

func TestAlertSkipReasonAndAggregationGates(t *testing.T) {
	if got := resolveAlertSkipReason(true, true); got != "site muted" {
		t.Fatalf("muted + notifyEnabled = %q, want 'site muted'", got)
	}
	if got := resolveAlertSkipReason(true, false); got != "site muted" {
		t.Fatalf("muted + !notifyEnabled = %q, want 'site muted'", got)
	}
	if got := resolveAlertSkipReason(false, false); got != "notify disabled" {
		t.Fatalf("unmuted + !notifyEnabled = %q, want 'notify disabled'", got)
	}
	if got := resolveAlertSkipReason(false, true); got != "" {
		t.Fatalf("unmuted + notifyEnabled = %q, want empty", got)
	}

	if shouldAggregateAlerts(true, 1) {
		t.Fatalf("single alert should not aggregate")
	}
	if !shouldAggregateAlerts(true, 2) {
		t.Fatalf("two alerts with aggregate_alerts=true must aggregate")
	}
	if shouldAggregateAlerts(false, 5) {
		t.Fatalf("aggregate_alerts=false must never aggregate")
	}
}

func TestAssembleAlertEventViewsAndChannelHealth(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, domain.CST)
	evID1 := "ev-1"
	evID2 := "ev-2"
	thresh := int64(2_000_000)

	events := []models.AlertEvents{
		{
			Id:                   evID1,
			SiteId:               "site-1",
			BizDate:              "2026-12-15",
			GroupKey:             "id:1",
			Kind:                 domain.AlertKindThresholdExceeded,
			GroupName:            "claude-max",
			BaselineRatioMicros:  1_000_000,
			TodayRatioMicros:     2_500_000,
			ThresholdRatioMicros: &thresh,
			DeltaBps:             15000,
			HasYesterdayBaseline: true,
			TriggeredAt:          now,
		},
		{
			Id:          evID2,
			SiteId:      "site-1",
			BizDate:     "2026-12-15",
			GroupKey:    "id:2",
			Kind:        domain.AlertKindRatioChanged,
			GroupName:   "gpt-4o",
			TriggeredAt: now.Add(-time.Minute),
		},
	}
	deliveries := []models.AlertDeliveries{
		{
			Id:           "del-1",
			AlertEventId: &evID1,
			ChannelId:    "ch-deleted",
			ChannelKind:  domain.ChannelKindFeishu,
			Status:       domain.DeliveryStatusSent,
			Attempts:     1,
			SentAt:       &now,
			CreatedAt:    now,
		},
	}
	sites := []models.MonitoredSites{
		{
			Id:       "site-1",
			Host:     "relay.example.com",
			Remark:   "主力站",
			Protocol: domain.SiteProtocolSub2API,
		},
	}
	channels := []models.AlertChannels{
		{
			Id:           "ch-deleted",
			Kind:         domain.ChannelKindFeishu,
			Name:         "已删飞书群",
			MaskedTarget: "open.feishu.cn/...abcd",
			DeletedAt:    gorm.DeletedAt{Time: now, Valid: true},
		},
	}

	views := assembleAlertEventViews(events, deliveries, sites, channels)
	if len(views) != 2 {
		t.Fatalf("len(views) = %d, want 2", len(views))
	}
	if views[0].SiteHost != "relay.example.com" || views[0].SiteRemark != "主力站" || views[0].ThresholdRatioMicros != thresh {
		t.Fatalf("unexpected views[0]: %+v", views[0])
	}
	if len(views[0].Deliveries) != 1 || views[0].Deliveries[0].ChannelName != "已删飞书群" || !views[0].Deliveries[0].ChannelDeleted {
		t.Fatalf("deleted channel metadata not preserved: %+v", views[0].Deliveries)
	}
	if views[1].Deliveries == nil || len(views[1].Deliveries) != 0 {
		t.Fatalf("expected non-nil empty deliveries slice on views[1], got %#v", views[1].Deliveries)
	}

	// Verify channel health enrichment (校验渠道近期投递健康态装配)
	chRows := []models.AlertChannels{
		{Id: "ch-1", Kind: domain.ChannelKindWecom, Name: "WeCom"},
		{Id: "ch-2", Kind: domain.ChannelKindWebhook, Name: "Hook"},
	}
	latest := []models.AlertDeliveries{
		{
			Id:        "d-latest",
			ChannelId: "ch-1",
			Status:    domain.DeliveryStatusFailed,
			LastError: "wecom http 503",
			CreatedAt: now,
			UpdatedAt: now.Add(5 * time.Second),
		},
	}
	chViews := buildChannelViews(chRows, latest)
	if len(chViews) != 2 {
		t.Fatalf("len(chViews) = %d, want 2", len(chViews))
	}
	if chViews[0].LastDeliveryStatus != "failed" || chViews[0].LastDeliveryError != "wecom http 503" || chViews[0].LastDeliveryAt == nil {
		t.Fatalf("unexpected chViews[0] health: %+v", chViews[0])
	}
	if chViews[1].LastDeliveryStatus != "" || chViews[1].LastDeliveryAt != nil {
		t.Fatalf("expected empty health on chViews[1], got %+v", chViews[1])
	}

	// Verify site remark validation (校验站点备注 64 字符上限)
	if got, err := normalizeSiteRemark("  主力站点  "); err != nil || got != "主力站点" {
		t.Fatalf("normalizeSiteRemark valid = (%q, %v)", got, err)
	}
	if _, err := normalizeSiteRemark(strings.Repeat("备", 65)); !errors.Is(err, bizerr.FieldTooLong) {
		t.Fatalf("normalizeSiteRemark 65 runes = %v, want FieldTooLong", err)
	}
}
