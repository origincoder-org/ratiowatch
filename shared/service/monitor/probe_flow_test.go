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
	"github.com/origincoder-org/ratiowatch/shared/service/notifier"
	"github.com/redis/go-redis/v9"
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
