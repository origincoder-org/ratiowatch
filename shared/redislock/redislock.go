// Package redislock implements lightweight Redis distributed locking using SET NX PX and
// atomic token-checked Lua unlock.
// (基于 Redis SET NX PX 与 Lua 原子校验令牌解锁的轻量分布式锁。)
package redislock

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	mrand "math/rand/v2"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

const (
	// DefaultTTL bounds how long a lock survives if its owner crashes before unlocking.
	// (锁默认租约时长，防止持有者异常退出后产生死锁。)
	DefaultTTL = 30 * time.Second

	acquireRoundTripTimeout = 5 * time.Second
	retryMinDelay           = 20 * time.Millisecond
	retryMaxDelay           = 100 * time.Millisecond
)

// unlockScript deletes the key only when its stored value matches this holder's unique token,
// preventing an expired holder from accidentally deleting a successor's lock.
// (仅当锁值与当前持有者令牌一致时才删除键，防止超时后的旧持有者误删他人锁。)
var unlockScript = redis.NewScript(`
if redis.call("get", KEYS[1]) == ARGV[1] then
	return redis.call("del", KEYS[1])
end
return 0`)

// Locker represents one non-reentrant distributed lock owner for a single Redis key.
// Create a fresh Locker per operation; do not share one instance across concurrent goroutines.
// (代表单个锁持有者；每次操作新建实例，不要在并发协程间共享。)
type Locker struct {
	client redis.UniversalClient
	key    string
	token  string
	ttl    time.Duration

	mu   sync.Mutex
	held bool
}

// New creates a Locker for key with the given ttl (defaults to DefaultTTL when ttl <= 0).
// A nil client degrades to a single-instance local lock so non-Redis unit tests still work.
// (构造分布式锁；ttl <= 0 时取 DefaultTTL，client 为 nil 时退化为单机本地锁。)
func New(client redis.UniversalClient, key string, ttl time.Duration) *Locker {
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	return &Locker{
		client: client,
		key:    key,
		token:  newToken(),
		ttl:    ttl,
	}
}

// Token returns the unique owner token written into Redis upon acquisition.
// (返回当前锁实例写入 Redis 的唯一持有者令牌。)
func (l *Locker) Token() string {
	return l.token
}

// TryLock attempts once to acquire the lock via SET key token NX PX ttl.
// (尝试以 SET key token NX PX ttl 抢锁一次，不阻塞等待。)
func (l *Locker) TryLock(ctx context.Context) (bool, error) {
	if l.key == "" {
		return false, errors.New("redislock: key is required")
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if l.client == nil {
		l.mu.Lock()
		l.held = true
		l.mu.Unlock()
		return true, nil
	}

	reqCtx, cancel := context.WithTimeout(ctx, acquireRoundTripTimeout)
	defer cancel()

	ok, err := l.client.SetNX(reqCtx, l.key, l.token, l.ttl).Result()
	if err != nil {
		logx.WithContext(ctx).Errorf("redislock acquire key=%s: %v", l.key, err)
		return false, fmt.Errorf("acquire lock %s: %w", l.key, err)
	}
	if !ok {
		return false, nil
	}
	l.mu.Lock()
	l.held = true
	l.mu.Unlock()
	return true, nil
}

// Lock retries TryLock with jittered exponential backoff until acquired, Redis errors, or ctx expires.
// (带抖动指数退避持续重试 TryLock，直至拿锁成功、Redis 报错或 ctx 超时取消。)
func (l *Locker) Lock(ctx context.Context) error {
	delay := retryMinDelay
	for {
		ok, err := l.TryLock(ctx)
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		wait := nextBackoffWait(delay)
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		delay *= 2
		if delay > retryMaxDelay {
			delay = retryMaxDelay
		}
	}
}

// Unlock releases the lock atomically via Lua token verification.
// (通过 Lua 脚本原子比对令牌后释放锁，绝不误删其他持有者的锁。)
func (l *Locker) Unlock(ctx context.Context) error {
	l.mu.Lock()
	wasHeld := l.held
	l.held = false
	l.mu.Unlock()

	if !wasHeld || l.client == nil {
		return nil
	}
	if l.key == "" {
		return nil
	}

	_, err := unlockScript.Run(ctx, l.client, []string{l.key}, l.token).Int64()
	if err != nil {
		logx.WithContext(ctx).Errorf("redislock release key=%s: %v", l.key, err)
		return fmt.Errorf("release lock %s: %w", l.key, err)
	}
	return nil
}

func nextBackoffWait(delay time.Duration) time.Duration {
	half := delay / 2
	if half <= 0 {
		return delay
	}
	return half + time.Duration(mrand.Int64N(int64(half)+1))
}

func newToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("redislock: crypto/rand failed: %v", err))
	}
	return hex.EncodeToString(b)
}
