package monitor

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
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

// defaultDeliveryBackoffs defines retry backoff intervals after attempt 1 and attempt 2 (max 3 total attempts)
// (告警外发瞬时失败时的退避等待序列：第 1 次失败等 1s，第 2 次失败等 3s，最多共尝试 3 次)
var defaultDeliveryBackoffs = []time.Duration{
	1 * time.Second,
	3 * time.Second,
}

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
	db               *gorm.DB
	rdb              redis.UniversalClient
	settings         *models.Store
	probe            *probe.Service
	notifier         *notifier.Service
	now              func() time.Time
	deliveryBackoffs []time.Duration
	rlInstanceID     string
	rlSeq            atomic.Uint64

	bgCtx    context.Context
	bgCancel context.CancelFunc
	wg       sync.WaitGroup
}

func newRateLimitInstanceID() string {
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err == nil {
		return hex.EncodeToString(buf[:])
	}
	return uuid.NewString()[:8]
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
	bgCtx, bgCancel := context.WithCancel(context.Background())
	return &Service{
		db:               deps.DB,
		rdb:              deps.Rdb,
		settings:         deps.Settings,
		probe:            probeSvc,
		notifier:         deps.Notifier,
		now:              nowFn,
		deliveryBackoffs: append([]time.Duration(nil), defaultDeliveryBackoffs...),
		rlInstanceID:     newRateLimitInstanceID(),
		bgCtx:            bgCtx,
		bgCancel:         bgCancel,
	}
}

// WaitDeliveries blocks until all in-flight post-commit alert delivery goroutines finish
// (等待所有在途的提交后异步告警投递协程完成)
func (s *Service) WaitDeliveries() {
	s.wg.Wait()
}

// Close cancels pending retry backoffs and waits for in-flight post-commit alert deliveries
// before database handles close
// (停机前取消等待中的重试退避并等待提交后的异步告警投递结束，避免写入已关闭的数据库连接)
func (s *Service) Close() {
	if s.bgCancel != nil {
		s.bgCancel()
	}
	s.wg.Wait()
}

func (s *Service) probeSettings() models.Probe {
	if s.settings == nil {
		return (*models.Snapshot)(nil).Probe()
	}
	return s.settings.Now().Probe()
}

func (s *Service) notifySettings() models.Notify {
	if s.settings == nil {
		return (*models.Snapshot)(nil).Notify()
	}
	return s.settings.Now().Notify()
}

func (s *Service) proxyConfigured() bool {
	if s.settings == nil {
		return false
	}
	return s.settings.Now().Proxy().Configured()
}
