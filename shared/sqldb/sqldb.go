// Package sqldb opens and manages PostgreSQL GORM connection pools.
// (打开并管理 PostgreSQL 的 GORM 连接池。)
package sqldb

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// DriverPostgres is the sole supported SQL driver in RatioWatch.
// (RatioWatch 唯一支持的数据库驱动名称。)
const DriverPostgres = "postgres"

const (
	defaultMaxOpen     = 50
	defaultMaxIdle     = 10
	defaultMaxLifetime = 30 * time.Minute
	defaultMaxIdleTime = 5 * time.Minute
	defaultPingTimeout = 5 * time.Second
	defaultSlowQuery   = 500 * time.Millisecond
)

// Config configures the PostgreSQL connection pool. DSN may carry a password and is never logged.
// Both short pool names (MaxOpen/MaxIdle/MaxLifetime/MaxIdleTime) and stdlib-style aliases
// (MaxOpenConns/MaxIdleConns/ConnMaxLifetime/ConnMaxIdleTime) are accepted in YAML configs.
// (配置 PostgreSQL 连接池；DSN 可能含密码，绝不进日志与错误。同时兼容短字段名与标准库风格别名。)
type Config struct {
	Driver          string        `json:",optional,default=postgres"`
	DSN             string        `json:",optional"`
	AutoMigrate     bool          `json:",optional,default=true"`
	MaxOpen         int           `json:",optional,default=50"`
	MaxIdle         int           `json:",optional,default=10"`
	MaxLifetime     time.Duration `json:",optional,default=30m"`
	MaxIdleTime     time.Duration `json:",optional,default=5m"`
	MaxOpenConns    int           `json:",optional"`
	MaxIdleConns    int           `json:",optional"`
	ConnMaxLifetime time.Duration `json:",optional"`
	ConnMaxIdleTime time.Duration `json:",optional"`
	PingTimeout     time.Duration `json:",optional,default=5s"`
	SlowThreshold   time.Duration `json:",optional,default=500ms"`
	LogLevel        string        `json:",optional,default=warn,options=silent|error|warn|info"`
	PrepareStmt     bool          `json:",optional"`
}

var logLevels = map[string]gormlogger.LogLevel{
	"silent": gormlogger.Silent,
	"error":  gormlogger.Error,
	"warn":   gormlogger.Warn,
	"info":   gormlogger.Info,
}

func (c Config) resolvedPool() (maxOpen, maxIdle int, maxLifetime, maxIdleTime time.Duration) {
	maxOpen = c.MaxOpen
	if c.MaxOpenConns > 0 {
		maxOpen = c.MaxOpenConns
	}
	if maxOpen == 0 {
		maxOpen = defaultMaxOpen
	}

	maxIdle = c.MaxIdle
	if c.MaxIdleConns > 0 {
		maxIdle = c.MaxIdleConns
	}
	if maxIdle == 0 {
		maxIdle = defaultMaxIdle
	}
	if maxIdle > maxOpen {
		maxIdle = maxOpen
	}

	maxLifetime = c.MaxLifetime
	if c.ConnMaxLifetime > 0 {
		maxLifetime = c.ConnMaxLifetime
	}
	if maxLifetime == 0 {
		maxLifetime = defaultMaxLifetime
	}

	maxIdleTime = c.MaxIdleTime
	if c.ConnMaxIdleTime > 0 {
		maxIdleTime = c.ConnMaxIdleTime
	}
	if maxIdleTime == 0 {
		maxIdleTime = defaultMaxIdleTime
	}
	return maxOpen, maxIdle, maxLifetime, maxIdleTime
}

// Validate checks startup database settings without echoing the DSN.
// (启动期校验数据库配置，错误信息不回显 DSN。)
func (c Config) Validate() error {
	driver := strings.TrimSpace(c.Driver)
	if driver != "" && driver != DriverPostgres {
		return fmt.Errorf("unsupported driver %q, want %s", c.Driver, DriverPostgres)
	}
	if strings.TrimSpace(c.DSN) == "" {
		return errors.New("dsn is required")
	}
	if c.MaxOpen < 0 || c.MaxIdle < 0 || c.MaxOpenConns < 0 || c.MaxIdleConns < 0 {
		return errors.New("pool connection limits must be non-negative")
	}
	effOpen := c.MaxOpen
	if c.MaxOpenConns > 0 {
		effOpen = c.MaxOpenConns
	}
	effIdle := c.MaxIdle
	if c.MaxIdleConns > 0 {
		effIdle = c.MaxIdleConns
	}
	if effOpen > 0 && effIdle > effOpen {
		return fmt.Errorf("invalid pool size: max open %d, max idle %d", effOpen, effIdle)
	}
	if c.MaxLifetime < 0 || c.MaxIdleTime < 0 || c.ConnMaxLifetime < 0 || c.ConnMaxIdleTime < 0 {
		return errors.New("pool lifetimes must be non-negative")
	}
	if c.LogLevel != "" {
		if _, ok := logLevels[strings.ToLower(c.LogLevel)]; !ok {
			return fmt.Errorf("unsupported log level %q, want silent, error, warn or info", c.LogLevel)
		}
	}
	return nil
}

// Open validates cfg, opens the PostgreSQL pool, configures limits and verifies connectivity with Ping.
// (校验配置、打开 PostgreSQL 连接池、配置上限并在启动期执行 Ping 校验。)
func Open(cfg Config) (*gorm.DB, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	slow := cfg.SlowThreshold
	if slow <= 0 {
		slow = defaultSlowQuery
	}
	level := gormlogger.Warn
	if lv, ok := logLevels[strings.ToLower(cfg.LogLevel)]; ok {
		level = lv
	}

	db, err := gorm.Open(postgres.Open(cfg.DSN), &gorm.Config{
		Logger:               newLogxLogger(slow, level),
		PrepareStmt:          cfg.PrepareStmt,
		DisableAutomaticPing: true,
	})
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get postgres pool: %w", err)
	}

	maxOpen, maxIdle, maxLifetime, maxIdleTime := cfg.resolvedPool()
	sqlDB.SetMaxOpenConns(maxOpen)
	sqlDB.SetMaxIdleConns(maxIdle)
	sqlDB.SetConnMaxLifetime(maxLifetime)
	sqlDB.SetConnMaxIdleTime(maxIdleTime)

	timeout := cfg.PingTimeout
	if timeout <= 0 {
		timeout = defaultPingTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	start := time.Now()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	logx.Infof("connect postgres ok in %s, max open %d", time.Since(start), maxOpen)
	return db, nil
}

// Close closes the underlying *sql.DB pool cleanly.
// (关闭底层数据库连接池。)
func Close(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

type logxGormLogger struct {
	slowThreshold time.Duration
	level         gormlogger.LogLevel
}

func newLogxLogger(slowThreshold time.Duration, level gormlogger.LogLevel) gormlogger.Interface {
	return &logxGormLogger{
		slowThreshold: slowThreshold,
		level:         level,
	}
}

func (l *logxGormLogger) LogMode(level gormlogger.LogLevel) gormlogger.Interface {
	cp := *l
	cp.level = level
	return &cp
}

func (l *logxGormLogger) Info(ctx context.Context, msg string, data ...any) {
	if l.level >= gormlogger.Info {
		logx.WithContext(ctx).Infof(msg, data...)
	}
}

func (l *logxGormLogger) Warn(ctx context.Context, msg string, data ...any) {
	if l.level >= gormlogger.Warn {
		logx.WithContext(ctx).Infof("gorm warn: "+msg, data...)
	}
}

func (l *logxGormLogger) Error(ctx context.Context, msg string, data ...any) {
	if l.level >= gormlogger.Error {
		logx.WithContext(ctx).Errorf("gorm error: "+msg, data...)
	}
}

func (l *logxGormLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	if l.level <= gormlogger.Silent {
		return
	}
	elapsed := time.Since(begin)
	switch {
	case err != nil && l.level >= gormlogger.Error && !errors.Is(err, gorm.ErrRecordNotFound):
		sql, rows := fc()
		logx.WithContext(ctx).Errorf("sql error elapsed=%s rows=%d err=%v sql=%s", elapsed, rows, err, sql)
	case l.slowThreshold > 0 && elapsed > l.slowThreshold && l.level >= gormlogger.Warn:
		sql, rows := fc()
		logx.WithContext(ctx).Infof("sql slow elapsed=%s rows=%d sql=%s", elapsed, rows, sql)
	case l.level >= gormlogger.Info:
		sql, rows := fc()
		logx.WithContext(ctx).Infof("sql elapsed=%s rows=%d sql=%s", elapsed, rows, sql)
	}
}
