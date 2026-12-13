package identity

import (
	"context"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

const (
	authCacheTTL          = 60 * time.Second
	sessionRevokeGuardTTL = authCacheTTL + 30*time.Second // Strictly outlives any in-flight session cache entry so stale writes cannot resurrect a revoked session (长于会话缓存 TTL，确保并发旧快照无法复活已登出会话)
	userVersionCacheTTL   = 24 * time.Hour                // Strictly exceeds authCacheTTL so bumped versions outlive every session entry (远大于会话缓存 TTL，保证版本号永不早于会话条目过期)
	cacheOpTimeout        = 2 * time.Second
)

// bumpUserVersionScript atomically increments the user's auth version and refreshes its TTL
// (原子递增用户认证缓存版本号并刷新过期时间，使该用户全部既有缓存会话立即失效)
var bumpUserVersionScript = redis.NewScript(`
local v = redis.call("INCR", KEYS[1])
redis.call("PEXPIRE", KEYS[1], tonumber(ARGV[1]))
return v`)

// invalidateSessionScript atomically deletes the cached session and writes a short-lived revocation
// tombstone so concurrent stale Authenticate calls cannot resurrect the logged-out session.
// (原子删除会话缓存并写入短期吊销墓碑，防止并发旧快照写回复活已登出会话。)
var invalidateSessionScript = redis.NewScript(`
redis.call("DEL", KEYS[1])
redis.call("SET", KEYS[2], "1", "PX", tonumber(ARGV[1]))
return 1`)

// writeCachedSessionScript atomically writes the session cache ONLY when no revocation tombstone
// exists for the token hash AND the user's auth version still matches the snapshot's version.
// (原子校验吊销墓碑不存在且用户缓存版本未变时才写入会话缓存，否则拒绝写入并清理残留。)
var writeCachedSessionScript = redis.NewScript(`
if redis.call("EXISTS", KEYS[2]) == 1 then
	redis.call("DEL", KEYS[1])
	return 0
end
local cur = redis.call("GET", KEYS[3])
if not cur then
	cur = "0"
end
if cur ~= ARGV[3] then
	return 0
end
redis.call("SET", KEYS[1], ARGV[1], "PX", tonumber(ARGV[2]))
return 1`)

type cachedSession struct {
	SessionID     string          `json:"session_id"`
	UserID        string          `json:"user_id"`
	Role          domain.UserRole `json:"role"`
	UserVer       int64           `json:"user_ver"`
	ExpiresAtNano int64           `json:"expires_at_nano"`
	LastSeenUnix  int64           `json:"last_seen_unix"`
}

func (s *Service) sessionCacheKey(tokenHash []byte) string {
	return s.keyPrefix + "auth:sess:" + hex.EncodeToString(tokenHash)
}

func (s *Service) sessionRevokedKey(tokenHash []byte) string {
	return s.keyPrefix + "auth:srev:" + hex.EncodeToString(tokenHash)
}

func (s *Service) userVersionKey(userID string) string {
	return s.keyPrefix + "auth:uver:" + userID
}

// InvalidateSession atomically evicts a single session entry and records a short-lived revocation tombstone
// (e.g. after Logout commits or TouchLastSeen detects a revoked session).
// (原子清除单条会话认证缓存并写入短期吊销墓碑，防止并发在途请求回写复活已登出会话。)
func (s *Service) InvalidateSession(ctx context.Context, tokenHash []byte) error {
	if s.rdb == nil || len(tokenHash) == 0 {
		return nil
	}
	cctx, cancel := context.WithTimeout(ctx, cacheOpTimeout)
	defer cancel()
	keys := []string{
		s.sessionCacheKey(tokenHash),
		s.sessionRevokedKey(tokenHash),
	}
	if err := invalidateSessionScript.Run(cctx, s.rdb, keys, sessionRevokeGuardTTL.Milliseconds()).Err(); err != nil {
		logx.WithContext(ctx).Errorf("identity invalidate session cache: %v", err)
		return err
	}
	return nil
}

// InvalidateUser bumps the per-user auth version so every cached session for userID immediately misses and re-reads
// auth_users on the next Authenticate call (required after disabling an account)
// (递增单用户认证缓存版本号，使该用户所有已缓存会话在下一次鉴权时立即失效回库，供停用账号后调用)
func (s *Service) InvalidateUser(ctx context.Context, userID string) error {
	if s.rdb == nil || userID == "" {
		return nil
	}
	cctx, cancel := context.WithTimeout(ctx, cacheOpTimeout)
	defer cancel()
	if err := bumpUserVersionScript.Run(cctx, s.rdb, []string{s.userVersionKey(userID)}, userVersionCacheTTL.Milliseconds()).Err(); err != nil {
		logx.WithContext(ctx).Errorf("identity invalidate user cache user_id=%s: %v", userID, err)
		return err
	}
	return nil
}

func (s *Service) currentUserVersion(ctx context.Context, userID string) (int64, bool) {
	if s.rdb == nil || userID == "" {
		return 0, true
	}
	cctx, cancel := context.WithTimeout(ctx, cacheOpTimeout)
	defer cancel()
	raw, err := s.rdb.Get(cctx, s.userVersionKey(userID)).Result()
	if errors.Is(err, redis.Nil) {
		return 0, true
	}
	if err != nil {
		logx.WithContext(ctx).Errorf("identity read user cache version user_id=%s: %v", userID, err)
		return 0, false
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func (s *Service) readCachedSession(ctx context.Context, tokenHash []byte, now time.Time) (cached *cachedSession, hit bool, revoked bool) {
	if s.rdb == nil || len(tokenHash) == 0 {
		return nil, false, false
	}
	cctx, cancel := context.WithTimeout(ctx, cacheOpTimeout)
	defer cancel()

	vals, err := s.rdb.MGet(cctx, s.sessionRevokedKey(tokenHash), s.sessionCacheKey(tokenHash)).Result()
	if err != nil {
		logx.WithContext(ctx).Errorf("identity read session cache: %v", err)
		return nil, false, false
	}
	// Revocation tombstone takes absolute precedence over any cached entry so logged-out sessions never pass
	// (吊销墓碑拥有最高优先级，命中时立即判定为已吊销拒绝放行)
	if len(vals) >= 1 && vals[0] != nil {
		return nil, false, true
	}
	if len(vals) < 2 || vals[1] == nil {
		return nil, false, false
	}
	rawStr, ok := vals[1].(string)
	if !ok || rawStr == "" {
		return nil, false, false
	}
	var entry cachedSession
	if err := sonic.ConfigStd.Unmarshal([]byte(rawStr), &entry); err != nil {
		return nil, false, false
	}
	// Fail closed on corrupted or expired entries so stale or malformed data never grants access
	// (缓存条目损坏、角色非法或已过期一律按未命中处理，回查数据库)
	if entry.UserID == "" || entry.SessionID == "" || !entry.Role.Valid() || entry.ExpiresAtNano <= now.UnixNano() {
		return nil, false, false
	}
	curVer, ok := s.currentUserVersion(ctx, entry.UserID)
	if !ok || curVer != entry.UserVer {
		return nil, false, false
	}
	return &entry, true, false
}

func (s *Service) writeCachedSession(ctx context.Context, tokenHash []byte, entry cachedSession, now time.Time) {
	if s.rdb == nil || len(tokenHash) == 0 || entry.UserID == "" {
		return
	}
	remaining := time.Unix(0, entry.ExpiresAtNano).Sub(now)
	if remaining < time.Millisecond {
		return
	}
	ttl := authCacheTTL
	if remaining < ttl {
		ttl = remaining
	}
	raw, err := sonic.ConfigStd.Marshal(entry)
	if err != nil {
		logx.WithContext(ctx).Errorf("identity marshal session cache: %v", err)
		return
	}
	cctx, cancel := context.WithTimeout(ctx, cacheOpTimeout)
	defer cancel()
	keys := []string{
		s.sessionCacheKey(tokenHash),
		s.sessionRevokedKey(tokenHash),
		s.userVersionKey(entry.UserID),
	}
	if err := writeCachedSessionScript.Run(
		cctx,
		s.rdb,
		keys,
		raw,
		ttl.Milliseconds(),
		strconv.FormatInt(entry.UserVer, 10),
	).Err(); err != nil {
		logx.WithContext(ctx).Errorf("identity write session cache: %v", err)
	}
}
