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
	Now          func() time.Time
}

// Service runs background periodic probing across monitored sites with per-site Redis locks
// (后台定时轮询监控站点的调度服务，按站点加 Redis 分布式锁错峰探测)
type Service struct {
	db           *gorm.DB
	rdb          redis.UniversalClient
	settings     *models.Store
	monitor      *monitor.Service
	tickInterval time.Duration
	staggerDelay time.Duration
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

	for idx, site := range due {
		if passCtx.Err() != nil {
			summary.Skipped += len(due) - idx
			break
		}
		if idx > 0 && s.staggerDelay > 0 {
			timer := time.NewTimer(s.staggerDelay)
			select {
			case <-passCtx.Done():
				timer.Stop()
				summary.Skipped += len(due) - idx
				goto report
			case <-timer.C:
			}
		}

		if site.UserId == "" {
			logx.WithContext(passCtx).Errorf("probe schedule skip site=%s: empty user_id", site.Id)
			summary.Skipped++
			continue
		}

		if s.isBackedOff(passCtx, site.Id) {
			summary.Skipped++
			continue
		}

		dl := redislock.New(s.rdb, LockKey(site.Id), cfg.Timeout+probeBufferTimeout+10*time.Second)
		acquired, lockErr := dl.TryLock(passCtx)
		if lockErr != nil {
			logx.WithContext(passCtx).Errorf("probe schedule acquire lock site=%s: %v", site.Id, lockErr)
			summary.Skipped++
			continue
		}
		if !acquired {
			summary.Skipped++
			continue
		}

		summary.Picked++
		ok := s.probeOne(passCtx, site.UserId, site.Id, cfg.Timeout)
		if ok {
			summary.Succeeded++
		} else {
			summary.Failed++
		}

		unlockCtx, cancelUnlock := context.WithTimeout(context.Background(), unlockTimeout)
		if uErr := dl.Unlock(unlockCtx); uErr != nil {
			logx.WithContext(passCtx).Errorf("probe schedule release lock site=%s: %v", site.Id, uErr)
		}
		cancelUnlock()
	}

report:
	logx.WithContext(passCtx).Infof(
		"probe schedule pass picked=%d succeeded=%d failed=%d skipped=%d",
		summary.Picked,
		summary.Succeeded,
		summary.Failed,
		summary.Skipped,
	)
	return summary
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
