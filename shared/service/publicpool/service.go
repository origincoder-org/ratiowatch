package publicpool

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/authx"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
	"github.com/origincoder-org/ratiowatch/shared/service/turnstile"
	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

const (
	defaultKeyPrefix       = "rw:"
	dedupWindow            = 10 * time.Minute
	snapshotRateWindow     = time.Minute
	appealRateWindow       = time.Hour
	appealRateLimitPerHour = 10
	redisOpTimeout         = 3 * time.Second
	defaultProbeTimeout    = 15 * time.Second
	defaultMaxFailStreak   = 3
	maxShortIDRetries      = 5
	maxBatchSubmitHosts    = 50
	maxAppealReasonRunes   = 2000
	maxAppealContactRunes  = 255
	maxHandleNoteRunes     = 1000
	maxBlockReasonRunes    = 500
	unknownClientIPMarker  = "unknown"
)

// slidingWindowScript atomically prunes expired entries, checks limit, and records one hit when allowed
// (原子滑窗限频脚本，确保单 IP 公开快照创建频率受控且键空间内存有界)
var slidingWindowScript = redis.NewScript(`
local now_ms = tonumber(ARGV[1])
local window_ms = tonumber(ARGV[2])
local limit = tonumber(ARGV[3])
local member = ARGV[4]
redis.call("ZREMRANGEBYSCORE", KEYS[1], "-inf", now_ms - window_ms)
local count = redis.call("ZCARD", KEYS[1])
if count >= limit then
	return 0
end
redis.call("ZADD", KEYS[1], now_ms, member)
redis.call("PEXPIRE", KEYS[1], window_ms)
return 1`)

// Deps holds explicit dependencies for the publicpool Service (publicpool 服务的显式依赖)
type Deps struct {
	DB        *gorm.DB
	Rdb       redis.UniversalClient
	Settings  *models.Store
	Probe     *probe.Service
	Turnstile *turnstile.Service
	Now       func() time.Time
	KeyPrefix string // Optional Redis key prefix; defaults to "rw:" (可选 Redis 键前缀，默认 "rw:")
}

// Service implements public observation pool workflows, snapshots, appeals, reports, and admin actions
// (公开观察池核心领域服务)
type Service struct {
	db        *gorm.DB
	rdb       redis.UniversalClient
	settings  *models.Store
	probe     *probe.Service
	turnstile *turnstile.Service
	now       func() time.Time
	keyPrefix string
	rlSeq     atomic.Uint64

	invMu        sync.RWMutex
	invalidators []CacheInvalidator
}

var _ PublicReader = (*Service)(nil)

// New constructs a publicpool Service from explicit dependencies (用显式依赖构造公开观察池服务)
func New(deps Deps) *Service {
	nowFn := deps.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	prefix := deps.KeyPrefix
	if prefix == "" {
		prefix = defaultKeyPrefix
	}
	return &Service{
		db:        deps.DB,
		rdb:       deps.Rdb,
		settings:  deps.Settings,
		probe:     deps.Probe,
		turnstile: deps.Turnstile,
		now:       nowFn,
		keyPrefix: prefix,
	}
}

// RegisterCacheInvalidator subscribes a downstream cache eviction hook (e.g. OG image / sitemap cache)
// (注册下游缓存失效回调，用于软屏蔽、复测、月报发布后立即清除 OG 图与 Sitemap 缓存)
func (s *Service) RegisterCacheInvalidator(fn CacheInvalidator) {
	if fn == nil {
		return
	}
	s.invMu.Lock()
	s.invalidators = append(s.invalidators, fn)
	s.invMu.Unlock()
}

func (s *Service) notifyCacheInvalidate(ev CacheInvalidationEvent) {
	s.invMu.RLock()
	hooks := append([]CacheInvalidator(nil), s.invalidators...)
	s.invMu.RUnlock()
	for _, fn := range hooks {
		func(cb CacheInvalidator) {
			defer func() {
				if r := recover(); r != nil {
					logx.Errorf("publicpool cache invalidator panic reason=%s: %v", ev.Reason, r)
				}
			}()
			cb(ev)
		}(fn)
	}
}

// PublicConfig returns live public observation pool settings from Settings.Now() (实时读取公开观察池运行配置)
func (s *Service) PublicConfig() models.PublicSettings {
	if s.settings == nil {
		return (*models.Snapshot)(nil).Public()
	}
	return s.settings.Now().Public()
}

func (s *Service) ensurePublicEnabled() error {
	if !s.PublicConfig().Enabled {
		return bizerr.PublicFeatureDisabled
	}
	return nil
}

func (s *Service) probeTimeout() time.Duration {
	if s.settings == nil {
		return defaultProbeTimeout
	}
	if d := s.settings.Now().Probe().Timeout; d > 0 {
		return d
	}
	return defaultProbeTimeout
}

func (s *Service) maxFailStreak() int {
	if s.settings == nil {
		return defaultMaxFailStreak
	}
	if n := s.settings.Now().Probe().MaxFailStreak; n > 0 {
		return n
	}
	return defaultMaxFailStreak
}

// HasBlockedHost reports whether rawHost matches any currently soft-blocked public site.
// Unparseable hosts return (false, nil) so callers' normal host validation reports the exact host error.
// (轻量检查目标域名是否已在公开观察池软屏蔽；非法域名交由上游主校验返回精准域名错误。)
func (s *Service) HasBlockedHost(ctx context.Context, rawHost string) (bool, error) {
	if s.db == nil {
		return false, nil
	}
	normHost, err := domain.NormalizeHost(rawHost)
	if err != nil {
		return false, nil
	}
	return models.NewPublicSitesModel(s.db).HasBlockedHost(ctx, normHost)
}

// CheckPublishAllowed enforces public.enabled and the per-IP snapshot creation sliding-window limit
// (校验公开功能总开关与单 IP 每分钟公开快照创建上限)
func (s *Service) CheckPublishAllowed(ctx context.Context, clientIP string) error {
	if err := s.ensurePublicEnabled(); err != nil {
		return err
	}
	cfg := s.PublicConfig()
	ip := strings.TrimSpace(clientIP)
	if ip == "" {
		ip = unknownClientIPMarker
	}
	key := s.keyPrefix + "rl:pubsnap:ip:" + ip
	return s.checkSlidingWindow(ctx, key, snapshotRateWindow, cfg.SnapshotRateLimit, "public snapshot rate limit")
}

// checkAppealRateLimit enforces the per-IP hourly sliding-window limit on POST /api/public/appeals
// (限制公开申诉接口单 IP 每小时提交频次，防止恶意刷爆申诉队列与审计表)
func (s *Service) checkAppealRateLimit(ctx context.Context, clientIP string) error {
	key := s.appealRateLimitKey(clientIP)
	return s.checkSlidingWindow(ctx, key, appealRateWindow, appealRateLimitPerHour, "public appeal rate limit")
}

// verifyAppealTurnstile enforces Cloudflare Turnstile on public appeals when enabled in settings (fail-closed).
// (当系统设置启用 Turnstile 时对公开申诉强制校验人机验证令牌，配置异常或缺少验签依赖一律走拒绝侧。)
func (s *Service) verifyAppealTurnstile(ctx context.Context, token, clientIP string) error {
	if s.turnstile != nil {
		return s.turnstile.Verify(ctx, token, clientIP, "appeal")
	}
	if s.settings != nil && s.settings.Now().Turnstile().Enabled {
		logx.WithContext(ctx).Errorf("publicpool appeal turnstile enabled but verifier dependency is nil")
		return bizerr.CaptchaFailed
	}
	return nil
}

// appealRateLimitKey builds the Redis sliding-window key using HMAC-SHA256 (or SHA-256 fallback)
// so plaintext client IPs are never stored in Redis keys.
// (构造申诉限频 Redis 键，优先使用 auth.pepper 的 HMAC 哈希，降级使用 SHA-256，绝不存明文 IP。)
func (s *Service) appealRateLimitKey(clientIP string) string {
	ip := strings.TrimSpace(clientIP)
	if ip == "" {
		ip = unknownClientIPMarker
	}
	ipHash := s.hashCreatorIP(ip)
	if ipHash == "" {
		sum := sha256.Sum256([]byte(ip))
		ipHash = hex.EncodeToString(sum[:])
	}
	return s.keyPrefix + "public:rl:appeal:" + ipHash
}

func (s *Service) checkSlidingWindow(ctx context.Context, key string, window time.Duration, limit int, label string) error {
	if s.rdb == nil {
		return nil
	}
	rctx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()

	nowMs := s.now().UnixMilli()
	member := fmt.Sprintf("%d:%d", nowMs, s.rlSeq.Add(1))
	allowed, err := slidingWindowScript.Run(rctx, s.rdb, []string{key}, nowMs, window.Milliseconds(), limit, member).Int()
	if err != nil {
		logx.WithContext(ctx).Errorf("publicpool %s redis error: %v", label, err)
		return fmt.Errorf("publicpool %s: %w", label, err)
	}
	if allowed == 0 {
		return fmt.Errorf("%w: %s exceeded", bizerr.TooManyRequests, label)
	}
	return nil
}

// acquireRecheckCooldown atomically claims the per-site recheck cooldown key or returns remaining seconds
// (原子抢占单站公开复测冷却键；若已在冷却期内则返回剩余秒数与 429001 业务错误)
func (s *Service) acquireRecheckCooldown(ctx context.Context, siteKey string) (int64, error) {
	cooldown := s.PublicConfig().RecheckCooldown
	cooldownSecs := int64(cooldown / time.Second)
	if cooldownSecs <= 0 {
		cooldownSecs = 600
	}
	if s.rdb == nil {
		return cooldownSecs, nil
	}
	rctx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()

	key := s.recheckCooldownKey(siteKey)
	acquired, err := s.rdb.SetNX(rctx, key, "1", cooldown).Result()
	if err != nil {
		logx.WithContext(ctx).Errorf("publicpool recheck cooldown redis error site_key=%s: %v", siteKey, err)
		return 0, fmt.Errorf("publicpool recheck cooldown: %w", err)
	}
	if !acquired {
		ttl, ttlErr := s.rdb.TTL(rctx, key).Result()
		remain := cooldownSecs
		if ttlErr == nil && ttl > 0 {
			remain = int64(ttl.Seconds())
			if ttl%time.Second > 0 {
				remain++
			}
		}
		if remain < 1 {
			remain = 1
		}
		return 0, fmt.Errorf("%w: recheck cooldown site_key=%s retry_after=%d", bizerr.PublicRecheckCooldownAfter(remain), siteKey, remain)
	}
	return cooldownSecs, nil
}

func (s *Service) recheckCooldownKey(siteKey string) string {
	return s.keyPrefix + "public:recheck:" + siteKey
}

// hashCreatorIP computes HMAC-SHA256(auth.pepper, clientIP) hex string so plaintext IPs never hit the database
// (使用 auth.pepper 计算创建者 IP 的 HMAC-SHA256 哈希，绝不落库明文 IP)
func (s *Service) hashCreatorIP(clientIP string) string {
	ip := strings.TrimSpace(clientIP)
	if ip == "" || s.settings == nil {
		return ""
	}
	authCfg, _ := s.settings.Now().Auth()
	if len(authCfg.Pepper) < 32 {
		return ""
	}
	hasher, err := authx.NewHasher(authCfg.Pepper)
	if err != nil {
		return ""
	}
	return hex.EncodeToString(hasher.Hash(authx.PurposePublicIP, ip))
}

// PublicProbeLockKey returns the independent Redis distributed lock key for publicscheduler
// (返回公开观察池低频巡检专用的 Redis 分布式锁键，与私域锁彻底隔离)
func PublicProbeLockKey(siteID string) string {
	return defaultKeyPrefix + "public:probe:" + siteID
}

// IsSiteIndexable enforces the thin-content and soft-block guard for /site/{host} indexing
// (判定单站档案页是否满足索引条件：未软屏蔽且满足最低观测天数或官方自证徽章)
func IsSiteIndexable(status domain.PublicSiteStatus, observedDays int, badge domain.PublicBadgeKind, minDays int) bool {
	if !status.AllowsPublicView() {
		return false
	}
	if minDays < 1 {
		minDays = 3
	}
	return observedDays >= minDays || badge == domain.PublicBadgeOfficialVerified
}

// IsSnapshotIndexable enforces the quality and soft-block guard for /r/{id} indexing
// (判定单次查价快照页是否满足索引条件：探测成功、分组数 >= 1 且关联站未被软屏蔽)
func IsSnapshotIndexable(snapStatus domain.PublicSnapshotStatus, groupCount int, siteStatus domain.PublicSiteStatus) bool {
	if snapStatus != domain.PublicSnapshotStatusSuccess || groupCount < 1 {
		return false
	}
	if siteStatus.IsBlocked() {
		return false
	}
	return true
}

// requireDB guards service methods against nil database dependencies (检查数据库依赖)
func (s *Service) requireDB() error {
	if s.db == nil {
		return errors.New("publicpool: db dependency is nil")
	}
	return nil
}
