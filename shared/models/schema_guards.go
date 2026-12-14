package models

import (
	"fmt"

	"gorm.io/gorm"
)

// appendOnlyGuardedTables are permanent append-only tables guarded by a PostgreSQL BEFORE DELETE trigger
// (永久只追加表清单，由 PostgreSQL BEFORE DELETE 触发器在数据库层禁止物理删除)
var appendOnlyGuardedTables = []string{
	"probe_logs",
	"alert_events",
	"alert_deliveries",
	"public_daily_ratios",
	"audit_logs",
	"settings_logs",
}

// publicSites30dColumnMigrations maps legacy GORM-generated column names (missing underscore before 30d)
// to their canonical underscored column names in public_sites.
// (将旧版 GORM AutoMigrate 生成的缺少下划线的 30d 列名映射到规范列名。)
var publicSites30dColumnMigrations = []struct {
	legacy    string
	canonical string
}{
	{
		legacy:    "changes30d",
		canonical: "changes_30d",
	},
	{
		legacy:    "max_hike_bps30d",
		canonical: "max_hike_bps_30d",
	},
	{
		legacy:    "rename_count30d",
		canonical: "rename_count_30d",
	},
	{
		legacy:    "remove_count30d",
		canonical: "remove_count_30d",
	},
}

// EnsurePublicSites30dColumns idempotently migrates legacy public_sites 30d columns in current_schema().
// When only the legacy column exists it renames it in place; when both legacy and canonical columns exist
// it preserves non-zero legacy values into zero/null canonical rows before dropping the duplicate legacy column.
// (幂等迁移当前 schema 下 public_sites 的 30d 列名：仅旧列存在时原地重命名；新旧列并存时先合并非零值再清理重复旧列。)
func EnsurePublicSites30dColumns(db *gorm.DB) error {
	for _, col := range publicSites30dColumnMigrations {
		sql := fmt.Sprintf(`
DO $$
DECLARE
	has_old boolean;
	has_new boolean;
BEGIN
	SELECT EXISTS (
		SELECT 1
		FROM information_schema.columns
		WHERE table_schema = current_schema()
			AND table_name = 'public_sites'
			AND column_name = '%s'
	) INTO has_old;

	SELECT EXISTS (
		SELECT 1
		FROM information_schema.columns
		WHERE table_schema = current_schema()
			AND table_name = 'public_sites'
			AND column_name = '%s'
	) INTO has_new;

	IF has_old AND NOT has_new THEN
		EXECUTE format('ALTER TABLE %%I.public_sites RENAME COLUMN %%I TO %%I', current_schema(), '%s', '%s');
	ELSIF has_old AND has_new THEN
		EXECUTE format(
			'UPDATE %%I.public_sites SET %%I = %%I WHERE COALESCE(%%I, 0) = 0 AND COALESCE(%%I, 0) <> 0',
			current_schema(), '%s', '%s', '%s', '%s'
		);
		EXECUTE format('ALTER TABLE %%I.public_sites DROP COLUMN %%I', current_schema(), '%s');
	END IF;
END $$;
`, col.legacy, col.canonical, col.legacy, col.canonical, col.canonical, col.legacy, col.canonical, col.legacy, col.legacy)
		if err := db.Exec(sql).Error; err != nil {
			return fmt.Errorf("migrate public_sites column %s -> %s: %w", col.legacy, col.canonical, err)
		}
	}
	return nil
}

// publicInlineUniqueMigrations converts inline PostgreSQL UNIQUE constraints created by manual SQL
// (e.g. `site_key ... UNIQUE` -> `public_sites_site_key_key`) into GORM-compatible unique indexes.
// Without this step, GORM AutoMigrate sees a UNIQUE table constraint vs `gorm:"uniqueIndex"` and fails
// trying to drop non-existent `uni_<table>_<col>` (SQLSTATE 42704).
// (将手工 SQL 建出的内联 UNIQUE 表约束平滑转为 GORM uniqueIndex 唯一索引，避免 AutoMigrate 删除不存在的 uni_* 约束报 42704。)
var publicInlineUniqueMigrations = []struct {
	table      string
	column     string
	constraint string
	index      string
}{
	{
		table:      "public_sites",
		column:     "site_key",
		constraint: "public_sites_site_key_key",
		index:      "idx_public_sites_site_key",
	},
	{
		table:      "public_snapshots",
		column:     "short_id",
		constraint: "public_snapshots_short_id_key",
		index:      "idx_public_snapshots_short_id",
	},
	{
		table:      "public_daily_ratios",
		column:     "day_key",
		constraint: "public_daily_ratios_day_key_key",
		index:      "idx_public_daily_ratios_day_key",
	},
	{
		table:      "public_monthly_reports",
		column:     "month_key",
		constraint: "public_monthly_reports_month_key_key",
		index:      "idx_public_monthly_reports_month_key",
	},
}

// EnsurePublicUniqueIndexes idempotently replaces legacy inline UNIQUE constraints on public_* tables
// with canonical unique indexes (creating the index before dropping the constraint so uniqueness is
// never interrupted) before GORM AutoMigrate inspects column constraints.
// (在 GORM AutoMigrate 前幂等将 public_* 表的内联 UNIQUE 约束替换为规范唯一索引，先建索引再删约束以保证唯一性不中断。)
func EnsurePublicUniqueIndexes(db *gorm.DB) error {
	for _, item := range publicInlineUniqueMigrations {
		sql := fmt.Sprintf(`
DO $$
BEGIN
	IF EXISTS (
		SELECT 1
		FROM pg_constraint con
		JOIN pg_class rel ON rel.oid = con.conrelid
		JOIN pg_namespace nsp ON nsp.oid = rel.relnamespace
		WHERE nsp.nspname = current_schema()
			AND rel.relname = '%s'
			AND con.conname = '%s'
			AND con.contype = 'u'
	) THEN
		EXECUTE format('CREATE UNIQUE INDEX IF NOT EXISTS %%I ON %%I.%%I (%%I)', '%s', current_schema(), '%s', '%s');
		EXECUTE format('ALTER TABLE %%I.%%I DROP CONSTRAINT %%I', current_schema(), '%s', '%s');
	END IF;
END $$;
`, item.table, item.constraint, item.index, item.table, item.column, item.table, item.constraint)
		if err := db.Exec(sql).Error; err != nil {
			return fmt.Errorf("replace inline unique constraint %s on %s: %w", item.constraint, item.table, err)
		}
	}
	return nil
}

// EnsureSchemaGuards idempotently installs the PostgreSQL trigger function and BEFORE DELETE triggers
// that forbid physical deletes on permanent append-only tables in the active schema.
// Tables not yet created in current_schema() are skipped so partial-table schema setup in tests remains valid
// (幂等安装禁止物理删除的 PostgreSQL 触发器函数与 BEFORE DELETE 触发器，守护当前 schema 中已存在的永久只追加表)
func EnsureSchemaGuards(db *gorm.DB) error {
	createFnSQL := `
CREATE OR REPLACE FUNCTION ratiowatch_forbid_delete_append_only()
RETURNS trigger AS $$
BEGIN
	RAISE EXCEPTION 'physical delete is forbidden on append-only table %.%', TG_TABLE_SCHEMA, TG_TABLE_NAME
		USING ERRCODE = '55000';
END;
$$ LANGUAGE plpgsql;
`
	if err := db.Exec(createFnSQL).Error; err != nil {
		return fmt.Errorf("create append-only delete guard function: %w", err)
	}

	for _, table := range appendOnlyGuardedTables {
		trigName := "trg_" + table + "_forbid_delete"
		// Check table and trigger existence strictly inside current_schema() so isolated test schemas
		// never collide with public (严格限定在 current_schema() 内检查，避免隔离测试 schema 与 public 串线)
		sql := fmt.Sprintf(`
DO $$
BEGIN
	IF to_regclass(format('%%I.%%I', current_schema(), '%s')) IS NOT NULL THEN
		IF NOT EXISTS (
			SELECT 1
			FROM pg_trigger t
			JOIN pg_class c ON c.oid = t.tgrelid
			JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = current_schema()
				AND c.relname = '%s'
				AND t.tgname = '%s'
				AND NOT t.tgisinternal
		) THEN
			EXECUTE format(
				'CREATE TRIGGER %s BEFORE DELETE ON %%I.%%I FOR EACH STATEMENT EXECUTE FUNCTION %%I.ratiowatch_forbid_delete_append_only()',
				current_schema(), '%s', current_schema()
			);
		END IF;
	END IF;
END $$;
`, table, table, trigName, trigName, table)
		if err := db.Exec(sql).Error; err != nil {
			return fmt.Errorf("install delete guard trigger on %s: %w", table, err)
		}
	}

	// Install composite indexes that GORM shorthand tags cannot express directly (幂等补齐复合排序索引)
	compositeIndexes := []struct {
		table string
		name  string
		cols  string
	}{
		{
			table: "public_sites",
			name:  "idx_public_sites_status_last_ok",
			cols:  "(status, last_ok_at DESC)",
		},
		{
			table: "public_sites",
			name:  "idx_public_sites_status_observed_days",
			cols:  "(status, observed_days DESC)",
		},
		{
			table: "public_snapshots",
			name:  "idx_public_snapshots_dedup",
			cols:  "(host, ratio_path, created_at DESC)",
		},
		{
			table: "public_appeals",
			name:  "idx_public_appeals_status_created_at",
			cols:  "(status, created_at DESC)",
		},
		{
			table: "alert_events",
			name:  "idx_alert_events_user_triggered_at",
			cols:  "(user_id, triggered_at DESC, id DESC)",
		},
		{
			table: "alert_events",
			name:  "idx_alert_events_user_site_triggered_at",
			cols:  "(user_id, site_id, triggered_at DESC, id DESC)",
		},
		{
			table: "alert_deliveries",
			name:  "idx_alert_deliveries_channel_real_latest",
			cols:  "(user_id, channel_id, is_test, created_at DESC, id DESC)",
		},
		{
			table: "alert_deliveries",
			name:  "idx_alert_deliveries_event_user_status",
			cols:  "(alert_event_id, user_id, status)",
		},
		{
			table: "probe_logs",
			name:  "idx_probe_logs_site_created_at",
			cols:  "(site_id, created_at DESC, id DESC)",
		},
		{
			table: "auth_sessions",
			name:  "idx_auth_sessions_user_active",
			cols:  "(user_id, revoked_at, expires_at DESC)",
		},
	}
	for _, idx := range compositeIndexes {
		sql := fmt.Sprintf(`
DO $$
BEGIN
	IF to_regclass(format('%%I.%%I', current_schema(), '%s')) IS NOT NULL THEN
		EXECUTE format('CREATE INDEX IF NOT EXISTS %s ON %%I.%%I %s', current_schema(), '%s');
	END IF;
END $$;
`, idx.table, idx.name, idx.cols, idx.table)
		if err := db.Exec(sql).Error; err != nil {
			return fmt.Errorf("create composite index %s on %s: %w", idx.name, idx.table, err)
		}
	}
	return nil
}
