package publicscheduler

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/redislock"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/origincoder-org/ratiowatch/shared/service/publicpool"
	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

const (
	defaultTickInterval             = time.Minute
	defaultStaggerDelay             = 500 * time.Millisecond
	defaultPublicInterval           = 6 * time.Hour
	defaultUnreachableRetryInterval = 24 * time.Hour
	defaultProbeTimeout             = 15 * time.Second
	probeBufferTimeout              = 10 * time.Second
	unlockTimeout                   = 3 * time.Second
)

// PassSummary reports aggregate counts of one public scheduler pass (公开池单轮低频巡检汇总计数)
type PassSummary struct {
	Picked    int
	Succeeded int
	Failed    int
	Skipped   int
}

// Deps holds explicit dependencies for the public pool scheduler (公开池调度器的显式依赖)
type Deps struct {
	DB                       *gorm.DB
	Rdb                      redis.UniversalClient
	Settings                 *models.Store
	PublicPool               *publicpool.Service
	TickInterval             time.Duration
	StaggerDelay             time.Duration
	UnreachableRetryInterval time.Duration // Optional retry interval for unreachable sites; defaults to 24h (失联站低频复检周期，默认 24 小时)
	Now                      func() time.Time
}

// Service runs independent low-frequency probing across active and unreachable public_sites with per-site Redis locks
// (公开观察池独立低频巡检调度服务，按公开站 ID 加分布式锁错峰探测，并支持失联站 24 小时低频自愈复检)
type Service struct {
	db                       *gorm.DB
	rdb                      redis.UniversalClient
	settings                 *models.Store
	publicPool               *publicpool.Service
	tickInterval             time.Duration
	staggerDelay             time.Duration
	unreachableRetryInterval time.Duration
	now                      func() time.Time

	ctx      context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	started  atomic.Bool
	stopOnce sync.Once
}

// New constructs a public pool scheduler Service; call Start to launch and Stop during shutdown
// (构造公开观察池调度服务；调用 Start 启动，停机时调用 Stop 优雅退出)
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
	unreachableInterval := deps.UnreachableRetryInterval
	if unreachableInterval <= 0 {
		unreachableInterval = defaultUnreachableRetryInterval
	}
	nowFn := deps.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{
		db:                       deps.DB,
		rdb:                      deps.Rdb,
		settings:                 deps.Settings,
		publicPool:               deps.PublicPool,
		tickInterval:             tick,
		staggerDelay:             stagger,
		unreachableRetryInterval: unreachableInterval,
		now:                      nowFn,
		ctx:                      ctx,
		cancel:                   cancel,
		done:                     make(chan struct{}),
	}
}

// Start launches the background loop; idempotent across repeated calls (启动后台低频巡检协程，幂等)
func (s *Service) Start() {
	if s.started.CompareAndSwap(false, true) {
		go s.loop()
	}
}

// Stop cancels the scheduler context and waits for clean exit (停止调度循环并等待退出)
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

	// Non-blocking startup seed for the configured featured partner site (启动异步确保默认置顶合作站真实入池，不阻塞启动)
	s.ensureFeatured(s.ctx)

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

func (s *Service) ensureFeatured(ctx context.Context) {
	if s.db == nil || s.publicPool == nil || ctx.Err() != nil {
		return
	}
	pubCfg := (*models.Snapshot)(nil).Public()
	probeCfg := (*models.Snapshot)(nil).Probe()
	if s.settings != nil {
		snap := s.settings.Now()
		pubCfg = snap.Public()
		probeCfg = snap.Probe()
	}
	if !pubCfg.Enabled || pubCfg.FeaturedSiteHost() == "" {
		return
	}
	probeTimeout := probeCfg.Timeout
	if probeTimeout <= 0 {
		probeTimeout = defaultProbeTimeout
	}
	defer func() {
		if p := recover(); p != nil {
			logx.WithContext(ctx).Errorf("public schedule ensure featured panic: %v", p)
		}
	}()
	seedCtx, cancel := context.WithTimeout(ctx, probeTimeout+probeBufferTimeout)
	defer cancel()
	if err := s.publicPool.EnsureFeaturedSiteSeeded(seedCtx); err != nil {
		logx.WithContext(ctx).Errorf("public schedule ensure featured site: %v", err)
	}
}

// RunOnce executes one scheduling pass over active (6h) and unreachable (24h recovery) public_sites
// using independent rw:public:probe:<id> locks.
// (执行单轮公开观察池巡检，扫描到期活跃站及超过 24 小时未探测的失联站进行自愈复检，使用独立分布式锁。)
func (s *Service) RunOnce(ctx context.Context) PassSummary {
	var summary PassSummary
	if s.db == nil || s.publicPool == nil {
		return summary
	}

	pubCfg := (*models.Snapshot)(nil).Public()
	probeCfg := (*models.Snapshot)(nil).Probe()
	if s.settings != nil {
		snap := s.settings.Now()
		pubCfg = snap.Public()
		probeCfg = snap.Probe()
	}
	if !pubCfg.Enabled {
		return summary
	}
	probeTimeout := probeCfg.Timeout
	if probeTimeout <= 0 {
		probeTimeout = defaultProbeTimeout
	}
	probeInterval := pubCfg.ProbeInterval
	if probeInterval <= 0 {
		probeInterval = defaultPublicInterval
	}

	passID := request.NewID()
	passCtx := request.WithID(ctx, passID)

	// Ensure newly configured featured partner site is seeded before polling (若后台新配置了合作站则先确保真实入池)
	if pubCfg.FeaturedSiteHost() != "" {
		s.ensureFeatured(passCtx)
	}

	sites, err := models.NewPublicSitesModel(s.db).ListForScheduler(passCtx)
	if err != nil {
		logx.WithContext(passCtx).Errorf("public schedule list sites: %v", err)
		return summary
	}

	now := s.now()
	due := make([]models.PublicSites, 0, len(sites))
	for _, st := range sites {
		if isPublicSiteEligible(st, now, probeInterval, s.unreachableRetryInterval) {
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

		dl := redislock.New(s.rdb, LockKey(site.Id), probeTimeout+probeBufferTimeout+10*time.Second)
		acquired, lockErr := dl.TryLock(passCtx)
		if lockErr != nil {
			logx.WithContext(passCtx).Errorf("public schedule acquire lock site=%s: %v", site.Id, lockErr)
			summary.Skipped++
			continue
		}
		if !acquired {
			summary.Skipped++
			continue
		}

		summary.Picked++
		if s.probeOne(passCtx, site, probeTimeout) {
			summary.Succeeded++
		} else {
			summary.Failed++
		}

		unlockCtx, cancelUnlock := context.WithTimeout(context.Background(), unlockTimeout)
		if uErr := dl.Unlock(unlockCtx); uErr != nil {
			logx.WithContext(passCtx).Errorf("public schedule release lock site=%s: %v", site.Id, uErr)
		}
		cancelUnlock()
	}

report:
	logx.WithContext(passCtx).Infof(
		"public schedule pass picked=%d succeeded=%d failed=%d skipped=%d",
		summary.Picked,
		summary.Succeeded,
		summary.Failed,
		summary.Skipped,
	)
	return summary
}

func (s *Service) probeOne(ctx context.Context, site models.PublicSites, timeout time.Duration) (ok bool) {
	defer func() {
		if p := recover(); p != nil {
			logx.WithContext(ctx).Errorf("public schedule panic site=%s: %v", site.Id, p)
			ok = false
		}
	}()
	probeCtx, cancel := context.WithTimeout(ctx, timeout+probeBufferTimeout)
	defer cancel()
	if err := s.publicPool.ScheduledProbeSite(probeCtx, site); err != nil {
		logx.WithContext(ctx).Errorf("public schedule site=%s host=%s failed: %v", site.Id, site.Host, err)
		return false
	}
	return true
}

// LockKey returns the independent Redis distributed lock key rw:public:probe:<id>
// (返回公开观察池巡检专用的分布式锁键 rw:public:probe:<id>)
func LockKey(siteID string) string {
	return publicpool.PublicProbeLockKey(siteID)
}

func isPublicSiteEligible(site models.PublicSites, now time.Time, activeInterval, unreachableInterval time.Duration) bool {
	switch site.Status {
	case domain.PublicSiteStatusActive:
		return isPublicSiteDue(site, now, activeInterval)
	case domain.PublicSiteStatusUnreachable:
		if unreachableInterval <= 0 {
			unreachableInterval = defaultUnreachableRetryInterval
		}
		return isPublicSiteDue(site, now, unreachableInterval)
	default:
		// Blocked and unrecognized statuses fail closed (已屏蔽及未知脏状态一律不入巡检)
		return false
	}
}

func isPublicSiteDue(site models.PublicSites, now time.Time, interval time.Duration) bool {
	if site.LastProbeAt == nil {
		return true
	}
	return now.Sub(*site.LastProbeAt) >= interval
}
