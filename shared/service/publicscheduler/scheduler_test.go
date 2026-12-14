package publicscheduler

import (
	"context"
	"testing"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
)

func TestLockKeyAndDueCalculation(t *testing.T) {
	if got := LockKey("abc-123"); got != "rw:public:probe:abc-123" {
		t.Fatalf("LockKey = %q, want rw:public:probe:abc-123", got)
	}

	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	sixHours := 6 * time.Hour

	neverProbed := models.PublicSites{
		Status:      domain.PublicSiteStatusActive,
		LastProbeAt: nil,
	}
	if !isPublicSiteDue(neverProbed, now, sixHours) {
		t.Fatalf("never-probed site must be due")
	}

	recent := now.Add(-2 * time.Hour)
	if isPublicSiteDue(models.PublicSites{LastProbeAt: &recent}, now, sixHours) {
		t.Fatalf("recently probed site must not be due")
	}

	old := now.Add(-6 * time.Hour)
	if !isPublicSiteDue(models.PublicSites{LastProbeAt: &old}, now, sixHours) {
		t.Fatalf("site probed 6h ago must be due")
	}

	// Nil DB/PublicPool safely returns empty summary and Stop is idempotent (空依赖安全跳过，Stop 幂等)
	svc := New(Deps{})
	summary := svc.RunOnce(context.Background())
	if summary.Picked != 0 || summary.Succeeded != 0 || summary.Failed != 0 || summary.Skipped != 0 {
		t.Fatalf("expected empty summary, got %+v", summary)
	}
	svc.Stop()
	svc.Stop()
}

func TestIsPublicSiteEligibleActiveAndUnreachableRecovery(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	sixHours := 6 * time.Hour
	day := 24 * time.Hour

	t2h := now.Add(-2 * time.Hour)
	t6h := now.Add(-6 * time.Hour)
	t23h := now.Add(-23 * time.Hour)
	t24h := now.Add(-24 * time.Hour)

	cases := []struct {
		name string
		site models.PublicSites
		want bool
	}{
		{
			name: "active probed 2h ago not due",
			site: models.PublicSites{Status: domain.PublicSiteStatusActive, LastProbeAt: &t2h},
			want: false,
		},
		{
			name: "active probed 6h ago due",
			site: models.PublicSites{Status: domain.PublicSiteStatusActive, LastProbeAt: &t6h},
			want: true,
		},
		{
			name: "unreachable probed 23h ago not due for recovery",
			site: models.PublicSites{Status: domain.PublicSiteStatusUnreachable, LastProbeAt: &t23h},
			want: false,
		},
		{
			name: "unreachable probed 24h ago due for recovery",
			site: models.PublicSites{Status: domain.PublicSiteStatusUnreachable, LastProbeAt: &t24h},
			want: true,
		},
		{
			name: "unreachable with nil last_probe_at due for recovery",
			site: models.PublicSites{Status: domain.PublicSiteStatusUnreachable, LastProbeAt: nil},
			want: true,
		},
		{
			name: "blocked never eligible even if never probed",
			site: models.PublicSites{Status: domain.PublicSiteStatusBlocked, LastProbeAt: nil},
			want: false,
		},
		{
			name: "unknown status fails closed",
			site: models.PublicSites{Status: domain.PublicSiteStatus(99), LastProbeAt: nil},
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isPublicSiteEligible(tc.site, now, sixHours, day); got != tc.want {
				t.Fatalf("isPublicSiteEligible() = %v, want %v", got, tc.want)
			}
		})
	}
}
