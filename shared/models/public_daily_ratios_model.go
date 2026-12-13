package models

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var _ PublicDailyRatiosModel = (*customPublicDailyRatiosModel)(nil)

type (
	// PublicDailyRatiosModel defines append-only daily snapshot queries and same-day upsert on public_daily_ratios
	// (public_daily_ratios 公开站日级留痕数据访问接口；永久只追加禁删)
	PublicDailyRatiosModel interface {
		publicDailyRatiosModel
		UpsertDay(ctx context.Context, data *PublicDailyRatios) error
		FindLatestBefore(ctx context.Context, publicSiteID, bizDate string) (*PublicDailyRatios, error)
		ListBySiteRange(ctx context.Context, publicSiteID, startDate, endDate string) ([]PublicDailyRatios, error)
		ListSummaryBySiteIDsRange(ctx context.Context, publicSiteIDs []string, startDate, endDate string) ([]PublicDailyRatios, error)
		CountDaysBySite(ctx context.Context, publicSiteID string) (int64, error)
		ListChangedSiteIDsSince(ctx context.Context, startDate string) ([]string, error)
		ListByDateRange(ctx context.Context, startDate, endDate string) ([]PublicDailyRatios, error)
	}

	customPublicDailyRatiosModel struct {
		*defaultPublicDailyRatiosModel
	}
)

// BuildPublicDailyKey builds the unique day_key public_site_id|biz_date
// (构造公开站日级唯一键 public_site_id|biz_date)
func BuildPublicDailyKey(publicSiteID, bizDate string) string {
	return publicSiteID + "|" + bizDate
}

// NewPublicDailyRatiosModel returns a model for public_daily_ratios (返回 public_daily_ratios 数据访问模型)
func NewPublicDailyRatiosModel(conn *gorm.DB) PublicDailyRatiosModel {
	return &customPublicDailyRatiosModel{
		defaultPublicDailyRatiosModel: newPublicDailyRatiosModel(conn),
	}
}

// UpsertDay inserts today's public daily snapshot or updates the same-day snapshot in place.
// Historical dates are never deleted (same-day refresh only).
// (写入或同日刷新公开站日级留痕，历史日记录永久保留禁删)
func (m *customPublicDailyRatiosModel) UpsertDay(ctx context.Context, data *PublicDailyRatios) error {
	if data.DayKey == "" {
		data.DayKey = BuildPublicDailyKey(data.PublicSiteId, data.BizDate)
	}
	if data.GroupsJson == "" {
		data.GroupsJson = "[]"
	}
	if data.EventsJson == "" {
		data.EventsJson = "[]"
	}
	return m.conn.WithContext(ctx).
		Clauses(
			clause.OnConflict{
				Columns: []clause.Column{{Name: "day_key"}},
				DoUpdates: clause.Assignments(map[string]any{
					"group_count":         gorm.Expr("EXCLUDED.group_count"),
					"min_ratio_micros":    gorm.Expr("EXCLUDED.min_ratio_micros"),
					"median_ratio_micros": gorm.Expr("EXCLUDED.median_ratio_micros"),
					"max_ratio_micros":    gorm.Expr("EXCLUDED.max_ratio_micros"),
					"groups_json":         gorm.Expr("EXCLUDED.groups_json"),
					"events_json":         gorm.Expr("EXCLUDED.events_json"),
					"change_count":        gorm.Expr("EXCLUDED.change_count"),
					"max_hike_bps":        gorm.Expr("EXCLUDED.max_hike_bps"),
					"sampled_at":          gorm.Expr("EXCLUDED.sampled_at"),
					"updated_at":          gorm.Expr("now()"),
				}),
			},
			clause.Returning{},
		).
		Create(data).Error
}

// FindLatestBefore returns the most recent daily record strictly before bizDate for publicSiteID
// (查询指定公开站在 bizDate 之前最近一个观测日的日级快照，用于计算客观调价/改名/下架事件)
func (m *customPublicDailyRatiosModel) FindLatestBefore(ctx context.Context, publicSiteID, bizDate string) (*PublicDailyRatios, error) {
	return first[PublicDailyRatios](m.conn.WithContext(ctx).
		Where("public_site_id = ? AND biz_date < ?", publicSiteID, bizDate).
		Order("biz_date DESC"))
}

// ListBySiteRange returns ascending daily snapshots for publicSiteID within [startDate, endDate]
// (按业务日升序返回指定公开站在区间内的日级快照)
func (m *customPublicDailyRatiosModel) ListBySiteRange(ctx context.Context, publicSiteID, startDate, endDate string) ([]PublicDailyRatios, error) {
	rows := make([]PublicDailyRatios, 0)
	err := m.conn.WithContext(ctx).
		Where("public_site_id = ? AND biz_date >= ? AND biz_date <= ?", publicSiteID, startDate, endDate).
		Order("biz_date ASC").
		Find(&rows).Error
	return rows, err
}

// ListSummaryBySiteIDsRange batch-loads lightweight daily summaries for multiple sites within [startDate, endDate],
// omitting heavy groups_json/events_json blobs to avoid N+1 and excess payload on homepage radar renders.
// (按站点 ID 集合批量读取近 30 天轻量日级摘要，跳过大体积 JSONB 字段，避免首页速览 N+1 查询与冗余载荷)
func (m *customPublicDailyRatiosModel) ListSummaryBySiteIDsRange(ctx context.Context, publicSiteIDs []string, startDate, endDate string) ([]PublicDailyRatios, error) {
	if len(publicSiteIDs) == 0 {
		return []PublicDailyRatios{}, nil
	}
	rows := make([]PublicDailyRatios, 0)
	err := m.conn.WithContext(ctx).
		Select(
			"id",
			"public_site_id",
			"biz_date",
			"day_key",
			"group_count",
			"min_ratio_micros",
			"median_ratio_micros",
			"max_ratio_micros",
			"change_count",
			"max_hike_bps",
			"sampled_at",
		).
		Where("public_site_id IN ? AND biz_date >= ? AND biz_date <= ?", publicSiteIDs, startDate, endDate).
		Order("public_site_id ASC, biz_date ASC").
		Find(&rows).Error
	return rows, err
}

// CountDaysBySite counts total distinct observed days for publicSiteID
// (统计指定公开站累计公开观测天数)
func (m *customPublicDailyRatiosModel) CountDaysBySite(ctx context.Context, publicSiteID string) (int64, error) {
	var total int64
	err := m.conn.WithContext(ctx).
		Model(&PublicDailyRatios{}).
		Where("public_site_id = ?", publicSiteID).
		Count(&total).Error
	return total, err
}

// ListChangedSiteIDsSince returns distinct public_site_id values that recorded at least one change since startDate
// (查询自 startDate 以来有调价或变动事件的公开站 ID 集合，供公开榜「近 7 天有调价」筛选使用)
func (m *customPublicDailyRatiosModel) ListChangedSiteIDsSince(ctx context.Context, startDate string) ([]string, error) {
	ids := make([]string, 0)
	err := m.conn.WithContext(ctx).
		Model(&PublicDailyRatios{}).
		Distinct("public_site_id").
		Where("biz_date >= ? AND change_count > 0", startDate).
		Pluck("public_site_id", &ids).Error
	return ids, err
}

// ListByDateRange returns all daily records within [startDate, endDate] for monthly report aggregation
// (返回区间内所有公开站的日级留痕记录，用于月度观察报告统计)
func (m *customPublicDailyRatiosModel) ListByDateRange(ctx context.Context, startDate, endDate string) ([]PublicDailyRatios, error) {
	rows := make([]PublicDailyRatios, 0)
	err := m.conn.WithContext(ctx).
		Where("biz_date >= ? AND biz_date <= ?", startDate, endDate).
		Order("biz_date ASC, public_site_id ASC").
		Find(&rows).Error
	return rows, err
}
