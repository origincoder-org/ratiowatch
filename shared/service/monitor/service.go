package monitor

import (
	"sync"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/service/notifier"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

const (
	defaultProbeTimeout  = 15 * time.Second
	defaultMaxFailStreak = 3
	perDeliveryTimeout   = 15 * time.Second
	postHTTPWriteTimeout = 5 * time.Second
	maxBackoffCap        = time.Hour
	manualLockWait       = 5 * time.Second
	unlockTimeout        = 3 * time.Second
	probeLockKeyPrefix   = "ratiowatch:lock:probe:"
	probeBackoffPrefix   = "ratiowatch:backoff:probe:"
)

// ProbeLockKey returns the per-site Redis distributed lock key shared by scheduler and manual probes
// (返回定时轮询与手动探测共用的单站 Redis 分布式锁键)
func ProbeLockKey(siteID string) string {
	return probeLockKeyPrefix + siteID
}

// ProbeBackoffKey returns the per-site Redis Retry-After backoff key checked by the scheduler
// (返回单站 Retry-After 退避窗口的 Redis 键)
func ProbeBackoffKey(siteID string) string {
	return probeBackoffPrefix + siteID
}

// Deps holds explicit dependencies for the monitor Service (monitor 服务的显式依赖)
type Deps struct {
	DB       *gorm.DB
	Rdb      redis.UniversalClient
	Settings *models.Store
	Probe    *probe.Service
	Notifier *notifier.Service
	Now      func() time.Time
}

// Service implements all RatioWatch monitoring and alerting business workflows
// (实现倍率监控服务核心站点巡检、倍率对比、改绑与报警渠道业务流程)
type Service struct {
	db       *gorm.DB
	rdb      redis.UniversalClient
	settings *models.Store
	probe    *probe.Service
	notifier *notifier.Service
	now      func() time.Time

	wg sync.WaitGroup
}

// New constructs a monitor Service from explicit dependencies (用显式依赖构造 monitor 服务)
func New(deps Deps) *Service {
	nowFn := deps.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	probeSvc := deps.Probe
	if probeSvc == nil {
		probeSvc = probe.New()
	}
	return &Service{
		db:       deps.DB,
		rdb:      deps.Rdb,
		settings: deps.Settings,
		probe:    probeSvc,
		notifier: deps.Notifier,
		now:      nowFn,
	}
}

// WaitDeliveries blocks until all in-flight post-commit alert delivery goroutines finish
// (等待所有在途的提交后异步告警投递协程完成)
func (s *Service) WaitDeliveries() {
	s.wg.Wait()
}

// Close waits for in-flight post-commit alert deliveries before database handles close
// (停机前等待提交后的异步告警投递结束，避免写入已关闭的数据库连接)
func (s *Service) Close() {
	s.wg.Wait()
}

func (s *Service) probeSettings() models.Probe {
	if s.settings == nil {
		return models.Probe{
			Enabled:       true,
			Timeout:       defaultProbeTimeout,
			MaxFailStreak: defaultMaxFailStreak,
		}
	}
	return s.settings.Now().Probe()
}

func (s *Service) notifySettings() models.Notify {
	if s.settings == nil {
		return models.Notify{Enabled: true}
	}
	return s.settings.Now().Notify()
}

func (s *Service) proxyConfigured() bool {
	if s.settings == nil {
		return false
	}
	return s.settings.Now().Proxy().Configured()
}
