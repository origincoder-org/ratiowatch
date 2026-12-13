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
