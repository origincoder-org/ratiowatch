package models

import (
	"fmt"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

// EnsureSchemaPrerequisites creates what the generated tables rely on: the extension behind
// uuid_generate_v4(), plus backfilling legacy nullable auth_users.role before AutoMigrate sets NOT NULL.
// (建生成的表依赖的前置条件：uuid_generate_v4() 扩展，以及在 AutoMigrate 前回填老库中为空的 auth_users.role。)
func EnsureSchemaPrerequisites(db *gorm.DB) error {
	if err := db.Exec(`CREATE EXTENSION IF NOT EXISTS "uuid-ossp"`).Error; err != nil {
		return err
	}
	backfillRoleSQL := `
DO $$
BEGIN
	IF EXISTS (
		SELECT 1
		FROM information_schema.columns
		WHERE table_schema = current_schema()
			AND table_name = 'auth_users'
			AND column_name = 'role'
	) THEN
		EXECUTE format('UPDATE %I.auth_users SET role = 10 WHERE role IS NULL OR role = 0', current_schema());
	END IF;
END $$;
`
	if err := db.Exec(backfillRoleSQL).Error; err != nil {
		return err
	}
	if err := EnsurePublicSites30dColumns(db); err != nil {
		return err
	}
	return EnsurePublicUniqueIndexes(db)
}

// PrepareSchema is the whole boot-time schema stage: prerequisites, then CreateTable per table.
// It runs on every start (AutoMigrate stays on); the hand-written migration scripts are only for a DBA
// to run when AutoMigrate is off or fails. Errors are returned unlogged, the caller logs once
// (启动期建表的全部流程：前置条件，再逐表 CreateTable。每次启动都执行（AutoMigrate 常开）；
// 手工迁移脚本只供 AutoMigrate 关闭或失败时 DBA 手工执行。错误不在这里记日志，由调用方记一次)
func PrepareSchema(db *gorm.DB, tables ...interface{ CreateTable() error }) error {
	if err := EnsureSchemaPrerequisites(db); err != nil {
		return fmt.Errorf("schema prerequisites: %w", err)
	}
	for _, t := range tables {
		if err := t.CreateTable(); err != nil {
			return fmt.Errorf("create table %T: %w", t, err)
		}
	}
	if err := EnsureSchemaGuards(db); err != nil {
		return fmt.Errorf("schema guards: %w", err)
	}
	logx.Infof("schema prepared: %d tables", len(tables))
	return nil
}
