package monitor

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

const (
	manualProbeUserWindow      = time.Minute
	manualProbeUserLimitPerMin = 10
	manualProbeSiteCooldown    = 15 * time.Second
	testChannelUserWindow      = time.Minute
	testChannelUserLimitPerMin = 10
	redisOpTimeout             = 3 * time.Second
	rateLimitKeyPrefix         = "rw:rl:"
)

// slidingWindowScript atomically prunes expired hits, checks limit, and records one hit when allowed.
// (原子滑动窗口限频脚本，控制单用户手动探测与测试渠道请求频率且键空间内存有界。)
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

func manualProbeUserRateKey(userID string) string {
	return rateLimitKeyPrefix + "probe:user:" + userID
}

func manualProbeSiteCooldownKey(userID, siteID string) string {
	return rateLimitKeyPrefix + "probe:site:" + userID + ":" + siteID
}

func testChannelUserRateKey(userID string) string {
	return rateLimitKeyPrefix + "channel_test:user:" + userID
}

// quotaAdvisoryLockKey hashes (scope, userID) into a deterministic int64 key for pg_advisory_xact_lock
// so concurrent create requests for the same user cannot race past per-user resource quotas.
// (把配额作用域与用户 ID 确定性哈希为 int64 事务咨询锁键，防止同用户并发创建绕过资源上限。)
func quotaAdvisoryLockKey(scope, userID string) int64 {
	sum := sha256.Sum256([]byte("ratiowatch:quota:" + scope + ":" + userID))
	return int64(binary.BigEndian.Uint64(sum[:8]))
}

// checkManualProbeLimit enforces per-site 15s cooldown and per-user 10/min sliding-window limits
// on POST /api/follows/:id/probe. Site cooldown is checked first so rapid double-clicks do not burn
// the user's per-minute quota.
// (对手动探测实施单站 15 秒冷却与每用户 10 次/分钟双层限频；先查单站冷却再扣用户配额，避免连点浪费额度。)
func (s *Service) checkManualProbeLimit(ctx context.Context, userID, siteID string) error {
	if s.rdb == nil {
		return nil
	}
	rctx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()

	cooldownKey := manualProbeSiteCooldownKey(userID, siteID)
	ttl, ttlErr := s.rdb.TTL(rctx, cooldownKey).Result()
	if ttlErr != nil {
		logx.WithContext(ctx).Errorf("monitor manual probe cooldown ttl redis error site=%s: %v", siteID, ttlErr)
		return fmt.Errorf("monitor manual probe cooldown: %w", ttlErr)
	}
	if ttl > 0 {
		remain := ceilTTLSeconds(ttl, int64(manualProbeSiteCooldown/time.Second))
		return fmt.Errorf("%w: site=%s retry_after=%d", bizerr.SiteProbeCooldownAfter(remain), siteID, remain)
	}

	if err := s.checkUserSlidingWindow(ctx, manualProbeUserRateKey(userID), manualProbeUserWindow, manualProbeUserLimitPerMin, "manual probe rate limit"); err != nil {
		return err
	}

	acquired, setErr := s.rdb.SetNX(rctx, cooldownKey, "1", manualProbeSiteCooldown).Result()
	if setErr != nil {
		logx.WithContext(ctx).Errorf("monitor manual probe cooldown set redis error site=%s: %v", siteID, setErr)
		return fmt.Errorf("monitor manual probe cooldown set: %w", setErr)
	}
	if !acquired {
		ttl2, _ := s.rdb.TTL(rctx, cooldownKey).Result()
		remain := ceilTTLSeconds(ttl2, int64(manualProbeSiteCooldown/time.Second))
		return fmt.Errorf("%w: site=%s retry_after=%d", bizerr.SiteProbeCooldownAfter(remain), siteID, remain)
	}
	return nil
}

// checkTestChannelRateLimit enforces the per-user 10/min sliding-window limit on POST /api/channels/:id/test
// (限制每用户每分钟最多发起 10 次报警渠道测试，防止滥用机器人外发接口)
func (s *Service) checkTestChannelRateLimit(ctx context.Context, userID string) error {
	return s.checkUserSlidingWindow(ctx, testChannelUserRateKey(userID), testChannelUserWindow, testChannelUserLimitPerMin, "test channel rate limit")
}

func (s *Service) rateLimitMember(nowMs int64) string {
	prefix := s.rlInstanceID
	if prefix == "" {
		prefix = "0"
	}
	return fmt.Sprintf("%s:%d:%d", prefix, nowMs, s.rlSeq.Add(1))
}

func (s *Service) checkUserSlidingWindow(ctx context.Context, key string, window time.Duration, limit int, label string) error {
	if s.rdb == nil {
		return nil
	}
	rctx, cancel := context.WithTimeout(ctx, redisOpTimeout)
	defer cancel()

	nowMs := s.now().UnixMilli()
	member := s.rateLimitMember(nowMs)
	allowed, err := slidingWindowScript.Run(rctx, s.rdb, []string{key}, nowMs, window.Milliseconds(), limit, member).Int()
	if err != nil {
		logx.WithContext(ctx).Errorf("monitor %s redis error: %v", label, err)
		return fmt.Errorf("monitor %s: %w", label, err)
	}
	if allowed == 0 {
		return fmt.Errorf("%w: %s exceeded", bizerr.TooManyRequests, label)
	}
	return nil
}

func ceilTTLSeconds(ttl time.Duration, fallback int64) int64 {
	if ttl <= 0 {
		if fallback > 0 {
			return fallback
		}
		return 1
	}
	secs := int64(ttl / time.Second)
	if ttl%time.Second > 0 {
		secs++
	}
	if secs < 1 {
		return 1
	}
	return secs
}
