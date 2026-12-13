// Package redisdb opens a go-redis UniversalClient from either a URL or host:port addresses.
// (从 redis:// URL 或地址列表创建 go-redis UniversalClient，并在启动期校验连通性。)
package redisdb

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

const (
	defaultDialTimeout  = 5 * time.Second
	defaultReadTimeout  = 3 * time.Second
	defaultWriteTimeout = 3 * time.Second
)

// Config configures the Redis client. Use either URL or Addrs, never both; secrets are never logged.
// (配置 Redis 客户端：URL 与 Addrs 二选一；密码和含凭据的 URL 绝不进日志与错误。)
type Config struct {
	URL          string        `json:",optional"`
	Addrs        []string      `json:",optional"`
	Username     string        `json:",optional"`
	Password     string        `json:",optional"`
	DB           int           `json:",optional"`
	TLS          bool          `json:",optional"`
	PoolSize     int           `json:",optional"`
	MinIdleConns int           `json:",optional"`
	DialTimeout  time.Duration `json:",optional,default=5s"`
	ReadTimeout  time.Duration `json:",optional,default=3s"`
	WriteTimeout time.Duration `json:",optional,default=3s"`
}

// Validate checks startup Redis settings without echoing passwords or URLs.
// (启动期校验 Redis 配置，错误信息不回显密码或完整 URL。)
func (c Config) Validate() error {
	switch {
	case c.URL != "" && len(c.Addrs) > 0:
		return errors.New("redis: set url or addrs, not both")
	case c.URL == "" && len(c.Addrs) == 0:
		return errors.New("redis: url or addrs is required")
	case c.URL != "" && !strings.HasPrefix(c.URL, "redis://") && !strings.HasPrefix(c.URL, "rediss://"):
		return errors.New("redis: url must start with redis:// or rediss://")
	}
	if c.DB < 0 {
		return errors.New("redis: db must be non-negative")
	}
	for _, a := range c.Addrs {
		if strings.TrimSpace(a) == "" {
			return errors.New("redis: addrs must not contain empty entry")
		}
		if strings.Contains(a, "://") {
			return errors.New("redis: addrs take host:port; use url for redis:// or rediss://")
		}
	}
	return nil
}

func (c Config) options() (*redis.UniversalOptions, error) {
	dial := c.DialTimeout
	if dial <= 0 {
		dial = defaultDialTimeout
	}
	readTimeout := c.ReadTimeout
	if readTimeout <= 0 {
		readTimeout = defaultReadTimeout
	}
	writeTimeout := c.WriteTimeout
	if writeTimeout <= 0 {
		writeTimeout = defaultWriteTimeout
	}

	opts := &redis.UniversalOptions{
		Addrs:        c.Addrs,
		Username:     c.Username,
		Password:     c.Password,
		DB:           c.DB,
		PoolSize:     c.PoolSize,
		MinIdleConns: c.MinIdleConns,
		DialTimeout:  dial,
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
	}

	if c.URL != "" {
		parsed, err := redis.ParseURL(c.URL)
		if err != nil {
			// Strip *url.Error wrapper so credentials in the raw URL never leak into error messages.
			// (剥离 *url.Error，防止原始 URL 中的密码泄漏到错误日志。)
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			return nil, fmt.Errorf("parse redis url: %w", err)
		}
		opts.Addrs = []string{parsed.Addr}
		opts.Username = parsed.Username
		opts.Password = parsed.Password
		opts.DB = parsed.DB
		opts.TLSConfig = parsed.TLSConfig
	} else if c.TLS {
		opts.TLSConfig = &tls.Config{}
	}

	if opts.TLSConfig != nil {
		opts.TLSConfig.MinVersion = tls.VersionTLS12
	}
	return opts, nil
}

// New validates cfg, opens the go-redis client and verifies connectivity with Ping.
// On ping failure the client is closed before returning.
// (校验配置、创建 go-redis 客户端并在启动期执行 Ping；失败时关闭连接池避免泄漏。)
func New(cfg Config) (redis.UniversalClient, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	opts, err := cfg.options()
	if err != nil {
		return nil, err
	}

	client := redis.NewUniversalClient(opts)
	addr := strings.Join(opts.Addrs, ",")
	secure := opts.TLSConfig != nil

	ctx, cancel := context.WithTimeout(context.Background(), opts.DialTimeout+time.Second)
	defer cancel()

	start := time.Now()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis %s (tls %v): %w", addr, secure, err)
	}
	logx.Infof("connect redis %s ok in %s, tls %v", addr, time.Since(start), secure)
	return client, nil
}
