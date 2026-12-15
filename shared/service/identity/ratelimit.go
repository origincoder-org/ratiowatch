package identity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

const (
	registerIPLimit          = 5
	registerIPWindow         = 10 * time.Minute
	loginIPLimit             = 20
	loginIPWindow            = 15 * time.Minute
	loginIPEmailLimit        = 10
	loginIPEmailWindow       = 15 * time.Minute
	previewIPLimit           = 20
	previewIPWindow          = time.Minute
	changePasswordUserLimit  = 5
	changePasswordUserWindow = 15 * time.Minute
	rateLimitTimeout         = 3 * time.Second
	defaultKeyPrefix         = "rw:"
	unknownClientIPMark      = "unknown"
)

// slidingWindowScript atomically prunes expired entries, checks the limit, and records one hit when allowed.
// Rejected hits are not inserted so key memory stays bounded by the limit.
// (原子滑窗限频脚本：清理过期记录、判限、放行时写入本次时间戳并刷新过期时间；拒绝时不写入，内存严格有界。)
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

var globalRateLimitSeq atomic.Uint64

// CheckPreviewRateLimit enforces the 20 requests / 1 minute per-IP sliding window limit for POST /api/sites/preview
// (校验公开试测接口 POST /api/sites/preview 的单 IP 20 次/分钟滑窗限频，超限返回 bizerr.TooManyRequests)
func (s *Service) CheckPreviewRateLimit(ctx context.Context, clientIP string) error {
	return s.allowSlidingWindow(ctx, s.previewRateKey(clientIP), previewIPLimit, previewIPWindow, "preview")
}

// CheckPreviewRateLimit is a standalone helper enforcing the 20 requests / 1 minute per-IP limit using default Redis key prefix
// (独立的公开试测限频辅助函数，供未持有 identity.Service 的调用方直接复用)
func CheckPreviewRateLimit(ctx context.Context, rdb redis.UniversalClient, clientIP string) error {
	key := defaultKeyPrefix + "rl:preview:ip:" + normalizeRateIP(clientIP)
	return allowSlidingWindowWith(ctx, rdb, key, previewIPLimit, previewIPWindow, time.Now(), &globalRateLimitSeq, "preview")
}

func (s *Service) checkRegisterRateLimit(ctx context.Context, clientIP string) error {
	return s.allowSlidingWindow(ctx, s.registerRateKey(clientIP), registerIPLimit, registerIPWindow, "register")
}

func (s *Service) checkLoginRateLimit(ctx context.Context, clientIP, normEmail string) error {
	// Check IP+email first so brute-forcing a single email cannot burn the broader IP bucket on rejected retries
	// (先校验 IP+邮箱 维度，避免暴力试探单一账号在被拒后继续消耗整个 IP 的额度)
	if err := s.allowSlidingWindow(ctx, s.loginIPEmailRateKey(clientIP, normEmail), loginIPEmailLimit, loginIPEmailWindow, "login_ip_email"); err != nil {
		return err
	}
	return s.allowSlidingWindow(ctx, s.loginIPRateKey(clientIP), loginIPLimit, loginIPWindow, "login_ip")
}

func (s *Service) checkChangePasswordRateLimit(ctx context.Context, userID string) error {
	return s.allowSlidingWindow(ctx, s.changePasswordRateKey(userID), changePasswordUserLimit, changePasswordUserWindow, "change_password")
}

func (s *Service) allowSlidingWindow(ctx context.Context, key string, limit int, window time.Duration, scope string) error {
	return allowSlidingWindowWith(ctx, s.rdb, key, limit, window, s.now(), &s.rlSeq, scope)
}

func allowSlidingWindowWith(
	ctx context.Context,
	rdb redis.UniversalClient,
	key string,
	limit int,
	window time.Duration,
	now time.Time,
	seq *atomic.Uint64,
	scope string,
) error {
	if rdb == nil {
		return nil
	}
	rctx, cancel := context.WithTimeout(ctx, rateLimitTimeout)
	defer cancel()

	nowMs := now.UnixMilli()
	member := fmt.Sprintf("%d:%d", nowMs, seq.Add(1))
	allowed, err := slidingWindowScript.Run(rctx, rdb, []string{key}, nowMs, window.Milliseconds(), limit, member).Int()
	if err != nil {
		logx.WithContext(ctx).Errorf("identity rate limit redis error scope=%s: %v", scope, err)
		return fmt.Errorf("identity rate limit %s: %w", scope, err)
	}
	if allowed == 0 {
		return fmt.Errorf("%w: rate limit exceeded for %s", bizerr.TooManyRequests, scope)
	}
	return nil
}

func (s *Service) registerRateKey(clientIP string) string {
	return s.keyPrefix + "rl:register:ip:" + normalizeRateIP(clientIP)
}

func (s *Service) loginIPRateKey(clientIP string) string {
	return s.keyPrefix + "rl:login:ip:" + normalizeRateIP(clientIP)
}

func (s *Service) loginIPEmailRateKey(clientIP, normEmail string) string {
	// Hash normalized email in the Redis key so plaintext user emails never appear in keyspace dumps
	// (对规范化邮箱做哈希再拼进 Redis 键，避免明文邮箱暴露在键空间)
	sum := sha256.Sum256([]byte(normEmail))
	return s.keyPrefix + "rl:login:ipe:" + normalizeRateIP(clientIP) + ":" + hex.EncodeToString(sum[:8])
}

func (s *Service) previewRateKey(clientIP string) string {
	return s.keyPrefix + "rl:preview:ip:" + normalizeRateIP(clientIP)
}

func (s *Service) changePasswordRateKey(userID string) string {
	return s.keyPrefix + "rl:chpwd:u:" + strings.TrimSpace(userID)
}

func normalizeRateIP(ip string) string {
	trimmed := strings.TrimSpace(ip)
	if trimmed == "" {
		return unknownClientIPMark
	}
	return trimmed
}
