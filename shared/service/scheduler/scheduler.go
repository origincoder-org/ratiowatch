package scheduler

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/redislock"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/origincoder-org/ratiowatch/shared/service/monitor"
	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

const (
	defaultTickInterval = 15 * time.Second
	defaultStaggerDelay = 200 * time.Millisecond
	defaultInterval     = 300 * time.Second
	defaultTimeout      = 15 * time.Second
	defaultConcurrency  = 6
	probeBufferTimeout  = 10 * time.Second
	unlockTimeout       = 3 * time.Second
)

// PassSummary reports aggregate counts of one scheduler pass (单轮调度汇总计数)
type PassSummary struct {
	Picked    int
	Succeeded int
	Failed    int
	Skipped   int
}

// Deps holds explicit dependencies for the scheduler Service (调度器的显式依赖)
type Deps struct {
	DB           *gorm.DB
	Rdb          redis.UniversalClient
	Settings     *models.Store
	Monitor      *monitor.Service
	TickInterval time.Duration
	StaggerDelay time.Duration
	Concurrency  int // Bounded worker pool size; defaults to 6 (有界并发工作协程数，默认 6)
	Now          func() time.Time
}

// Service runs background periodic probing across monitored sites with per-site Redis locks
// (后台定时轮询监控站点的调度服务，按站点加 Redis 分布式锁错峰并发探测)
type Service struct {
	db           *gorm.DB
	rdb          redis.UniversalClient
	settings     *models.Store
	monitor      *monitor.Service
	tickInterval time.Duration
	staggerDelay time.Duration
	concurrency  int
	now          func() time.Time

	ctx      context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	started  atomic.Bool
	stopOnce sync.Once
}

// New constructs a scheduler Service; call Start to launch the background loop and Stop during shutdown
// (构造调度服务；调用 Start 启动后台轮询，停机时调用 Stop 优雅退出)
func New(deps Deps) *Service {
	tick := deps.TickInterval
	if tick <= 0 {
		tick = defaultTickInterval
	}
	stagger := deps.StaggerDelay
	if stagger < 0 {
		stagger = 0
	} else if stagger == 0 {
		stagger = defaultStaggerDelay
	}
	concurrency := deps.Concurrency
	if concurrency <= 0 {
		concurrency = defaultConcurrency
	}
	nowFn := deps.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{
		db:           deps.DB,
		rdb:          deps.Rdb,
		settings:     deps.Settings,
		monitor:      deps.Monitor,
		tickInterval: tick,
		staggerDelay: stagger,
		concurrency:  concurrency,
		now:          nowFn,
		ctx:          ctx,
		cancel:       cancel,
		done:         make(chan struct{}),
	}
}

// Start launches the background scheduling goroutine; safe to call at most once (启动后台轮询协程，多次调用幂等)
func (s *Service) Start() {
	if s.started.CompareAndSwap(false, true) {
		go s.loop()
	}
}

// Stop cancels the scheduler context and waits for the background loop to exit cleanly
// (停止调度循环并等待后台协程安全退出；未启动或重复调用均安全)
func (s *Service) Stop() {
	s.stopOnce.Do(func() {
		s.cancel()
	})
	if s.started.CompareAndSwap(false, true) {
		close(s.done)
		return
	}
	<-s.done
}

func (s *Service) loop() {
	defer close(s.done)
	ticker := time.NewTicker(s.tickInterval)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.RunOnce(s.ctx)
		}
	}
}

// RunOnce executes a single scheduling pass, picking all active sites whose interval has elapsed
// and logging one aggregate summary line (执行单轮调度，仅对到期站点加锁错峰探测并输出一条汇总日志)
func (s *Service) RunOnce(ctx context.Context) PassSummary {
	var summary PassSummary
	if s.db == nil || s.monitor == nil {
		return summary
	}

	cfg := s.probeSettings()
	if !cfg.Enabled {
		return summary
	}

	passID := request.NewID()
	passCtx := request.WithID(ctx, passID)

	sites, err := models.NewMonitoredSitesModel(s.db).ListActive(passCtx)
	if err != nil {
		logx.WithContext(passCtx).Errorf("probe schedule list active sites: %v", err)
		return summary
	}

	now := s.now()
	due := make([]models.MonitoredSites, 0, len(sites))
	for _, st := range sites {
		if isSiteDue(st, now, cfg.Interval) {
			due = append(due, st)
		}
	}
	if len(due) == 0 {
		return summary
	}

	summary = runWorkerPool(passCtx, due, s.concurrency, s.staggerDelay, func(workerCtx context.Context, site models.MonitoredSites) (bool, bool) {
		return s.processSite(workerCtx, site, cfg.Timeout)
	})

	logx.WithContext(passCtx).Infof(
		"probe schedule pass picked=%d succeeded=%d failed=%d skipped=%d concurrency=%d",
		summary.Picked,
		summary.Succeeded,
		summary.Failed,
		summary.Skipped,
		s.concurrency,
	)
	return summary
}

// runWorkerPool executes due site probes concurrently with a bounded worker count, stagger pacing,
// ctx cancellation draining, and per-job panic recovery so one slow site never stalls the pass.
// (有界并发工作池：控制最大并发与发车错峰，受 ctx 取消控制且对单个站点 panic 做隔离恢复，避免慢站阻塞整轮巡检。)
func runWorkerPool(
	ctx context.Context,
	sites []models.MonitoredSites,
	concurrency int,
	stagger time.Duration,
	work func(context.Context, models.MonitoredSites) (picked bool, ok bool),
) PassSummary {
	if len(sites) == 0 {
		return PassSummary{}
	}
	workers := concurrency
	if workers <= 0 {
		workers = defaultConcurrency
	}
	if workers > len(sites) {
		workers = len(sites)
	}

	var (
		pickedCnt    atomic.Int64
		succeededCnt atomic.Int64
		failedCnt    atomic.Int64
		skippedCnt   atomic.Int64
		wg           sync.WaitGroup
	)
	jobs := make(chan models.MonitoredSites, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for site := range jobs {
				if ctx.Err() != nil {
					skippedCnt.Add(1)
					continue
				}
				picked, ok := runSiteSafe(ctx, site, work)
				if !picked {
					skippedCnt.Add(1)
					continue
				}
				pickedCnt.Add(1)
				if ok {
					succeededCnt.Add(1)
				} else {
					failedCnt.Add(1)
				}
			}
		}()
	}

	for idx, site := range sites {
		if ctx.Err() != nil {
			skippedCnt.Add(int64(len(sites) - idx))
			break
		}
		if idx > 0 && stagger > 0 {
			timer := time.NewTimer(stagger)
			select {
			case <-ctx.Done():
				timer.Stop()
				skippedCnt.Add(int64(len(sites) - idx))
				goto doneDispatch
			case <-timer.C:
			}
		}
		select {
		case <-ctx.Done():
			skippedCnt.Add(int64(len(sites) - idx))
			goto doneDispatch
		case jobs <- site:
		}
	}

doneDispatch:
	close(jobs)
	wg.Wait()

	return PassSummary{
		Picked:    int(pickedCnt.Load()),
		Succeeded: int(succeededCnt.Load()),
		Failed:    int(failedCnt.Load()),
		Skipped:   int(skippedCnt.Load()),
	}
}

func runSiteSafe(
	ctx context.Context,
	site models.MonitoredSites,
	work func(context.Context, models.MonitoredSites) (picked bool, ok bool),
) (picked bool, ok bool) {
	defer func() {
		if p := recover(); p != nil {
			logx.WithContext(ctx).Errorf("probe schedule worker panic site=%s: %v", site.Id, p)
			picked = true
			ok = false
		}
	}()
	return work(ctx, site)
}

func (s *Service) processSite(passCtx context.Context, site models.MonitoredSites, timeout time.Duration) (picked bool, ok bool) {
	if site.UserId == "" {
		logx.WithContext(passCtx).Errorf("probe schedule skip site=%s: empty user_id", site.Id)
		return false, false
	}

	if s.isBackedOff(passCtx, site.Id) {
		return false, false
	}

	dl := redislock.New(s.rdb, LockKey(site.Id), timeout+probeBufferTimeout+10*time.Second)
	acquired, lockErr := dl.TryLock(passCtx)
	if lockErr != nil {
		logx.WithContext(passCtx).Errorf("probe schedule acquire lock site=%s: %v", site.Id, lockErr)
		return false, false
	}
	if !acquired {
		return false, false
	}
	defer func() {
		unlockCtx, cancelUnlock := context.WithTimeout(context.Background(), unlockTimeout)
		if uErr := dl.Unlock(unlockCtx); uErr != nil {
			logx.WithContext(passCtx).Errorf("probe schedule release lock site=%s: %v", site.Id, uErr)
		}
		cancelUnlock()
	}()

	return true, s.probeOne(passCtx, site.UserId, site.Id, timeout)
}

func (s *Service) probeOne(ctx context.Context, userID, siteID string, timeout time.Duration) (ok bool) {
	defer func() {
		if p := recover(); p != nil {
			logx.WithContext(ctx).Errorf("probe schedule panic site=%s: %v", siteID, p)
			ok = false
		}
	}()
	probeCtx, cancel := context.WithTimeout(ctx, timeout+probeBufferTimeout)
	defer cancel()
	_, err := s.monitor.ProbeSite(probeCtx, userID, siteID, domain.ProbeTriggerSchedule)
	if err != nil {
		logx.WithContext(ctx).Errorf("probe schedule site=%s failed: %v", siteID, err)
		return false
	}
	return true
}

func (s *Service) probeSettings() models.Probe {
	if s.settings == nil {
		return models.Probe{
			Enabled:  true,
			Interval: defaultInterval,
			Timeout:  defaultTimeout,
		}
	}
	return s.settings.Now().Probe()
}

// LockKey returns the per-site Redis distributed lock key (返回单站探测的 Redis 分布式锁键)
func LockKey(siteID string) string {
	return monitor.ProbeLockKey(siteID)
}

func (s *Service) isBackedOff(ctx context.Context, siteID string) bool {
	if s.rdb == nil {
		return false
	}
	n, err := s.rdb.Exists(ctx, monitor.ProbeBackoffKey(siteID)).Result()
	if err != nil {
		logx.WithContext(ctx).Errorf("probe schedule check backoff site=%s: %v", siteID, err)
		return false
	}
	return n > 0
}

func isSiteDue(site models.MonitoredSites, now time.Time, interval time.Duration) bool {
	if site.LastProbeAt == nil {
		return true
	}
	return now.Sub(*site.LastProbeAt) >= interval
}
