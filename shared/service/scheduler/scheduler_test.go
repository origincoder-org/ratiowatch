package scheduler

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/models"
)

func TestRunWorkerPoolBoundedConcurrencyAndPanicRecovery(t *testing.T) {
	sites := make([]models.MonitoredSites, 12)
	for i := range sites {
		sites[i] = models.MonitoredSites{
			Id:     fmt.Sprintf("site-%d", i),
			UserId: "user-1",
		}
	}

	const maxWorkers = 3
	var (
		active    atomic.Int64
		maxActive atomic.Int64
	)

	summary := runWorkerPool(context.Background(), sites, maxWorkers, 0, func(_ context.Context, site models.MonitoredSites) (bool, bool) {
		cur := active.Add(1)
		defer active.Add(-1)
		for {
			prev := maxActive.Load()
			if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
				break
			}
		}

		time.Sleep(15 * time.Millisecond)
		switch site.Id {
		case "site-2":
			panic("simulated worker panic")
		case "site-5":
			return false, false // skipped (e.g. lock busy)
		case "site-8":
			return true, false // probe failed
		default:
			return true, true
		}
	})

	if maxActive.Load() > maxWorkers {
		t.Fatalf("max concurrent workers = %d, exceeded bound %d", maxActive.Load(), maxWorkers)
	}
	if maxActive.Load() < 2 {
		t.Fatalf("expected concurrent execution across workers, got maxActive=%d", maxActive.Load())
	}
	if summary.Picked != 11 || summary.Succeeded != 9 || summary.Failed != 2 || summary.Skipped != 1 {
		t.Fatalf("unexpected summary: %+v, want picked=11 succeeded=9 failed=2 skipped=1", summary)
	}
}

func TestRunWorkerPoolSlowSiteDoesNotBlockFastSites(t *testing.T) {
	sites := []models.MonitoredSites{
		{Id: "slow-site", UserId: "user-1"},
		{Id: "fast-1", UserId: "user-1"},
		{Id: "fast-2", UserId: "user-1"},
		{Id: "fast-3", UserId: "user-1"},
	}

	fastDone := make(chan struct{})
	var fastCount atomic.Int32
	slowGate := make(chan struct{})

	done := make(chan PassSummary, 1)
	go func() {
		done <- runWorkerPool(context.Background(), sites, 4, 0, func(_ context.Context, site models.MonitoredSites) (bool, bool) {
			if site.Id == "slow-site" {
				<-slowGate
				return true, true
			}
			if fastCount.Add(1) == 3 {
				close(fastDone)
			}
			return true, true
		})
	}()

	select {
	case <-fastDone:
	case <-time.After(time.Second):
		close(slowGate)
		t.Fatalf("fast sites were blocked by slow site")
	}

	close(slowGate)
	summary := <-done
	if summary.Picked != 4 || summary.Succeeded != 4 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
}

func TestRunWorkerPoolContextCancellation(t *testing.T) {
	sites := make([]models.MonitoredSites, 8)
	for i := range sites {
		sites[i] = models.MonitoredSites{
			Id:     fmt.Sprintf("site-%d", i),
			UserId: "user-1",
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	var started atomic.Int32

	summary := runWorkerPool(ctx, sites, 2, 20*time.Millisecond, func(wctx context.Context, _ models.MonitoredSites) (bool, bool) {
		if started.Add(1) == 1 {
			cancel()
		}
		<-wctx.Done()
		return true, false
	})

	if summary.Picked+summary.Skipped != len(sites) {
		t.Fatalf("picked(%d) + skipped(%d) != total(%d)", summary.Picked, summary.Skipped, len(sites))
	}
	if summary.Skipped == 0 {
		t.Fatalf("expected remaining jobs to be skipped after ctx cancellation, got %+v", summary)
	}
}
