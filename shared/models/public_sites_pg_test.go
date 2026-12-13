package models_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/models/modelstest"
	"gorm.io/gorm"
)

func TestEnsurePublicSites30dColumnsLegacyRenameAndListPublic(t *testing.T) {
	db := modelstest.Open(t, os.Getenv(modelstest.DSNEnv), func(_ *gorm.DB) []modelstest.Table {
		return nil
	})

	// Simulate legacy table created with missing underscores before 30d AND inline UNIQUE constraint
	// (matching 2026-12-12/001_public_geo_tables.sql), verifying both column rename and inline UNIQUE
	// compatibility before GORM AutoMigrate runs.
	// (模拟缺少下划线 30d 列名且带内联 UNIQUE 约束的历史表，验证重命名与 GORM AutoMigrate 兼容性。)
	legacyDDL := `
CREATE TABLE public_sites (
	id text PRIMARY KEY DEFAULT uuid_generate_v4(),
	site_key text NOT NULL UNIQUE,
	host text NOT NULL,
	protocol smallint NOT NULL,
	ratio_path text NOT NULL,
	status smallint NOT NULL DEFAULT 10,
	source_kind smallint NOT NULL DEFAULT 10,
	verified_badge smallint NOT NULL DEFAULT 0,
	official_url text NOT NULL DEFAULT '',
	observed_days integer NOT NULL DEFAULT 0,
	group_count integer NOT NULL DEFAULT 0,
	min_ratio_micros bigint NOT NULL DEFAULT 0,
	median_ratio_micros bigint NOT NULL DEFAULT 0,
	max_ratio_micros bigint NOT NULL DEFAULT 0,
	changes30d integer NOT NULL DEFAULT 0,
	max_hike_bps30d bigint NOT NULL DEFAULT 0,
	rename_count30d integer NOT NULL DEFAULT 0,
	remove_count30d integer NOT NULL DEFAULT 0,
	latest_groups_json jsonb NOT NULL DEFAULT '[]'::jsonb,
	fail_streak integer NOT NULL DEFAULT 0,
	last_ok_at timestamptz,
	last_probe_at timestamptz,
	blocked_reason text NOT NULL DEFAULT '',
	blocked_by text NOT NULL DEFAULT '',
	blocked_at timestamptz,
	created_at timestamptz NOT NULL DEFAULT now(),
	updated_at timestamptz NOT NULL DEFAULT now(),
	deleted_at timestamptz
);`
	if err := db.Exec(legacyDDL).Error; err != nil {
		t.Fatalf("create legacy public_sites: %v", err)
	}

	now := time.Now().UTC()
	insertSQL := `
INSERT INTO public_sites (
	site_key, host, protocol, ratio_path, status, observed_days, group_count,
	changes30d, max_hike_bps30d, rename_count30d, remove_count30d, last_ok_at
) VALUES
	('stable.example.com|/api/v1/groups/rates', 'stable.example.com', 10, '/api/v1/groups/rates', 10, 5, 3, 0, 0, 0, 0, ?),
	('hiked.example.com|/api/pricing', 'hiked.example.com', 20, '/api/pricing', 10, 8, 4, 4, 2500, 1, 2, ?);`
	if err := db.Exec(insertSQL, now, now).Error; err != nil {
		t.Fatalf("seed legacy rows: %v", err)
	}

	sitesModel := models.NewPublicSitesModel(db)
	// Run full PrepareSchema boot path (EnsureSchemaPrerequisites -> CreateTable -> EnsureSchemaGuards) twice
	// (完整验证启动期 PrepareSchema 幂等执行，包含列名迁移、内联 UNIQUE 转唯一索引与 AutoMigrate)
	if err := models.PrepareSchema(db, sitesModel); err != nil {
		t.Fatalf("first PrepareSchema failed: %v", err)
	}
	if err := models.PrepareSchema(db, sitesModel); err != nil {
		t.Fatalf("second PrepareSchema failed: %v", err)
	}

	// Verify unique index still enforces uniqueness on site_key after replacing inline UNIQUE constraint
	// (验证内联约束转为唯一索引后，site_key 唯一性依然生效)
	if err := sitesModel.InsertOne(context.Background(), &models.PublicSites{
		SiteKey:   "stable.example.com|/api/v1/groups/rates",
		Host:      "stable.example.com",
		Protocol:  domain.SiteProtocolSub2API,
		RatioPath: "/api/v1/groups/rates",
		Status:    domain.PublicSiteStatusActive,
	}); err == nil {
		t.Fatalf("expected duplicate site_key insert to fail unique index constraint")
	}

	ctx := context.Background()
	for _, tag := range []string{"zero_hike_30d", "zero_hike"} {
		rows, total, err := sitesModel.ListPublic(ctx, models.PublicSiteListFilter{
			Tag:  tag,
			Page: 1,
			Size: 10,
		})
		if err != nil {
			t.Fatalf("ListPublic(tag=%q) failed: %v", tag, err)
		}
		if total != 1 || len(rows) != 1 || rows[0].Host != "stable.example.com" {
			t.Fatalf("ListPublic(tag=%q) = (total=%d, rows=%+v), want stable.example.com", tag, total, rows)
		}
	}

	rows, total, err := sitesModel.ListPublic(ctx, models.PublicSiteListFilter{
		Sort: "changes",
		Page: 1,
		Size: 10,
	})
	if err != nil {
		t.Fatalf("ListPublic(sort=changes) failed: %v", err)
	}
	if total != 2 || len(rows) != 2 {
		t.Fatalf("ListPublic(sort=changes) total=%d len=%d, want 2", total, len(rows))
	}
	if rows[0].Host != "hiked.example.com" || rows[0].Changes30d != 4 || rows[0].MaxHikeBps30d != 2500 || rows[0].RenameCount30d != 1 || rows[0].RemoveCount30d != 2 {
		t.Fatalf("migrated row mismatch: %+v", rows[0])
	}
}

func TestEnsurePublicSites30dColumnsDualColumnMerge(t *testing.T) {
	db := modelstest.Open(t, os.Getenv(modelstest.DSNEnv), func(db *gorm.DB) []modelstest.Table {
		return []modelstest.Table{models.NewPublicSitesModel(db)}
	})

	// Add legacy duplicate columns alongside canonical columns (构造新旧列并存场景)
	addLegacySQL := `
ALTER TABLE public_sites
	ADD COLUMN changes30d integer NOT NULL DEFAULT 0,
	ADD COLUMN max_hike_bps30d bigint NOT NULL DEFAULT 0,
	ADD COLUMN rename_count30d integer NOT NULL DEFAULT 0,
	ADD COLUMN remove_count30d integer NOT NULL DEFAULT 0;`
	if err := db.Exec(addLegacySQL).Error; err != nil {
		t.Fatalf("add legacy duplicate columns: %v", err)
	}

	seedSQL := `
INSERT INTO public_sites (
	site_key, host, protocol, ratio_path, status, observed_days,
	changes30d, max_hike_bps30d, rename_count30d, remove_count30d,
	changes_30d, max_hike_bps_30d, rename_count_30d, remove_count_30d
) VALUES
	('backfill.example.com|/api/v1/groups/rates', 'backfill.example.com', 10, '/api/v1/groups/rates', 10, 4, 3, 1500, 1, 2, 0, 0, 0, 0),
	('keep.example.com|/api/pricing', 'keep.example.com', 20, '/api/pricing', 10, 6, 9, 9000, 5, 4, 2, 1200, 1, 1);`
	if err := db.Exec(seedSQL).Error; err != nil {
		t.Fatalf("seed dual-column rows: %v", err)
	}

	if err := models.EnsurePublicSites30dColumns(db); err != nil {
		t.Fatalf("EnsurePublicSites30dColumns failed: %v", err)
	}

	var legacyColCount int64
	if err := db.Raw(`
SELECT COUNT(*)
FROM information_schema.columns
WHERE table_schema = current_schema()
	AND table_name = 'public_sites'
	AND column_name IN ('changes30d', 'max_hike_bps30d', 'rename_count30d', 'remove_count30d')`).Scan(&legacyColCount).Error; err != nil {
		t.Fatalf("check legacy columns dropped: %v", err)
	}
	if legacyColCount != 0 {
		t.Fatalf("expected 0 legacy columns remaining, got %d", legacyColCount)
	}

	sitesModel := models.NewPublicSitesModel(db)
	ctx := context.Background()
	backfilled, err := sitesModel.FindByHost(ctx, "backfill.example.com")
	if err != nil || backfilled == nil {
		t.Fatalf("find backfilled site: %v, %v", backfilled, err)
	}
	if backfilled.Changes30d != 3 || backfilled.MaxHikeBps30d != 1500 || backfilled.RenameCount30d != 1 || backfilled.RemoveCount30d != 2 {
		t.Fatalf("backfilled values mismatch: %+v", backfilled)
	}

	kept, err := sitesModel.FindByHost(ctx, "keep.example.com")
	if err != nil || kept == nil {
		t.Fatalf("find kept site: %v, %v", kept, err)
	}
	if kept.Changes30d != 2 || kept.MaxHikeBps30d != 1200 || kept.RenameCount30d != 1 || kept.RemoveCount30d != 1 {
		t.Fatalf("canonical non-zero values must be preserved: %+v", kept)
	}
}

func TestFindProtocolsByIDsIncludesBlockedAndSoftDeleted(t *testing.T) {
	db := modelstest.Open(t, os.Getenv(modelstest.DSNEnv), func(db *gorm.DB) []modelstest.Table {
		return []modelstest.Table{models.NewPublicSitesModel(db)}
	})

	ctx := context.Background()
	sitesModel := models.NewPublicSitesModel(db)

	activeSite := &models.PublicSites{
		SiteKey:   "active.example.com|/api/v1/groups/rates",
		Host:      "active.example.com",
		Protocol:  domain.SiteProtocolSub2API,
		RatioPath: "/api/v1/groups/rates",
		Status:    domain.PublicSiteStatusActive,
	}
	blockedSite := &models.PublicSites{
		SiteKey:   "blocked.example.com|/api/pricing",
		Host:      "blocked.example.com",
		Protocol:  domain.SiteProtocolNewAPI,
		RatioPath: "/api/pricing",
		Status:    domain.PublicSiteStatusBlocked,
	}
	deletedSite := &models.PublicSites{
		SiteKey:   "deleted.example.com|/api/v1/groups/rates",
		Host:      "deleted.example.com",
		Protocol:  domain.SiteProtocolSub2API,
		RatioPath: "/api/v1/groups/rates",
		Status:    domain.PublicSiteStatusActive,
	}
	for _, s := range []*models.PublicSites{activeSite, blockedSite, deletedSite} {
		if err := sitesModel.InsertOne(ctx, s); err != nil {
			t.Fatalf("insert site %s: %v", s.Host, err)
		}
	}
	if err := db.WithContext(ctx).Delete(deletedSite).Error; err != nil {
		t.Fatalf("soft-delete site: %v", err)
	}

	empty, err := sitesModel.FindProtocolsByIDs(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("FindProtocolsByIDs(nil) = (%+v, %v), want empty map", empty, err)
	}

	got, err := sitesModel.FindProtocolsByIDs(ctx, []string{activeSite.Id, blockedSite.Id, deletedSite.Id, activeSite.Id, ""})
	if err != nil {
		t.Fatalf("FindProtocolsByIDs failed: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("len(got) = %d, want 3 (%+v)", len(got), got)
	}
	if got[activeSite.Id] != domain.SiteProtocolSub2API || got[blockedSite.Id] != domain.SiteProtocolNewAPI || got[deletedSite.Id] != domain.SiteProtocolSub2API {
		t.Fatalf("unexpected protocol map: %+v", got)
	}
}
