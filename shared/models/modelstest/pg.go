// Package modelstest opens a throwaway PostgreSQL schema for database tests
// (连库测试用的一次性 PostgreSQL schema)
package modelstest

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// DSNEnv is the variable that switches database tests on; unset means skip, never a hard-coded DSN
// (打开连库测试的环境变量；没设就跳过，不写死 DSN)
const DSNEnv = "STARTER_TEST_PG_DSN"

// Table is any generated model; CreateTable builds its table from the struct tags
// (任意生成的模型；CreateTable 按结构体标签建表)
type Table interface {
	CreateTable() error
}

// Open connects to dsn, creates a fresh schema, builds the given tables with their
// CreateTable (the same path production uses) and drops the schema on cleanup. Tests skip
// when dsn is empty, so pass os.Getenv(DSNEnv); never point it at a shared database
// (连 dsn、新建一个 schema，用生产同款 CreateTable 建表，结束删掉 schema。dsn 为空就跳过，
// 传 os.Getenv(DSNEnv)；绝不指向共享库)
func Open(t *testing.T, dsn string, tables func(db *gorm.DB) []Table) *gorm.DB {
	t.Helper()
	if dsn == "" {
		t.Skip(DSNEnv + " not set")
	}
	schema := "t_" + strings.ReplaceAll(uuid.NewString()[:13], "-", "")
	admin, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := ensurePrerequisites(admin); err != nil {
		t.Fatal(err)
	}
	if err := admin.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = admin.Exec("DROP SCHEMA " + schema + " CASCADE").Error
		if sqlDB, err := admin.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	// public stays on the path for the extension's uuid_generate_v4() (保留 public，扩展函数在那里)
	cfg.RuntimeParams["search_path"] = schema + ",public"
	sqlDB := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range tables(db) {
		if err := m.CreateTable(); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

// prerequisitesLockKey is the advisory lock that serializes creating the shared extension
// across test binaries (跨测试进程串行化建扩展的咨询锁)
const prerequisitesLockKey = 7305120442

// ensurePrerequisites runs models.EnsureSchemaPrerequisites under a session advisory lock.
// Packages are tested in parallel against one database, and two CREATE EXTENSION calls racing
// on a fresh database fail; the lock and the unlock must share one connection
// (在会话级咨询锁下建扩展。多个包并行测同一个库，全新库上两个 CREATE EXTENSION 同时跑会失败；
// 加锁和解锁必须在同一条连接上)
func ensurePrerequisites(db *gorm.DB) error {
	return db.Connection(func(conn *gorm.DB) error {
		if err := conn.Exec("SELECT pg_advisory_lock(?)", prerequisitesLockKey).Error; err != nil {
			return err
		}
		defer conn.Exec("SELECT pg_advisory_unlock(?)", prerequisitesLockKey)
		return models.EnsureSchemaPrerequisites(conn)
	})
}
