package models

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var _ DailyGroupRatiosModel = (*customDailyGroupRatiosModel)(nil)

type (
	// DailyGroupRatiosModel is an interface to be customized, add more methods here,
	// and implement the added methods in customDailyGroupRatiosModel (DailyGroupRatiosModel 是可扩展的数据访问接口，新增方法需由 customDailyGroupRatiosModel 实现)
	DailyGroupRatiosModel interface {
		dailyGroupRatiosModel
		UpsertTodayOverwrite(ctx context.Context, data *DailyGroupRatios) error
		UpdateLastNotifiedRatio(ctx context.Context, siteID, bizDate, groupKey string, ratioMicros int64) error
		ClearLastNotifiedRatio(ctx context.Context, siteID, bizDate, groupKey string) error
		UpdateLastThresholdAlertedRatio(ctx context.Context, siteID, bizDate, groupKey string, ratioMicros int64) error
		ClearLastThresholdAlertedRatio(ctx context.Context, siteID, bizDate, groupKey string) error
		UpdateBothNotifiedRatios(ctx context.Context, siteID, bizDate, groupKey string, ratioMicros int64) error
		ListBySiteAndDate(ctx context.Context, siteID, bizDate string) ([]DailyGroupRatios, error)
		ListByDates(ctx context.Context, bizDates []string) ([]DailyGroupRatios, error)
		ListRangeBySiteAndGroup(ctx context.Context, siteID, groupKey, startDate, endDate string) ([]DailyGroupRatios, error)
		ListRangeBySites(ctx context.Context, siteIDs []string, startDate, endDate string) ([]DailyGroupRatios, error)
		FindBySiteDateKey(ctx context.Context, siteID, bizDate, groupKey string) (*DailyGroupRatios, error)
		CarryOverYesterdayBaseline(ctx context.Context, siteID, yesterdayDate, fromKey, toKey, toDisplayName string) (bool, error)
		CarryOverHistoryBaseline(ctx context.Context, siteID, startDate, endDate, fromKey, toKey, toDisplayName string) error
	}

	customDailyGroupRatiosModel struct {
		*defaultDailyGroupRatiosModel
	}
)

// DailyRatioSnapshotKey builds the single-column unique key for a site's daily group snapshot
// (构造单列唯一键 site_id|biz_date|group_key)
func DailyRatioSnapshotKey(siteID, bizDate, groupKey string) string {
	return siteID + "|" + bizDate + "|" + groupKey
}

// NewDailyGroupRatiosModel returns a model for the database table (返回 daily_group_ratios 数据访问模型)
func NewDailyGroupRatiosModel(conn *gorm.DB) DailyGroupRatiosModel {
	return &customDailyGroupRatiosModel{
		defaultDailyGroupRatiosModel: newDailyGroupRatiosModel(conn),
	}
}

// UpsertTodayOverwrite inserts today's snapshot or overwrites group_name and ratio_micros in place.
// first_ratio_micros and last_notified_ratio_micros are intentionally excluded from DO UPDATE so
// first-day baselines and same-day alert deduplication state are never clobbered
// (覆盖写入当日最新快照，刻意不更新 first_ratio_micros 与 last_notified_ratio_micros 以保留首日基线与防刷状态)
func (m *customDailyGroupRatiosModel) UpsertTodayOverwrite(ctx context.Context, data *DailyGroupRatios) error {
	if data.SnapshotKey == "" {
		data.SnapshotKey = DailyRatioSnapshotKey(data.SiteId, data.BizDate, data.GroupKey)
	}
	return m.conn.WithContext(ctx).
		Clauses(
			clause.OnConflict{
				Columns: []clause.Column{{Name: "snapshot_key"}},
				DoUpdates: clause.Assignments(map[string]any{
					"group_name":   gorm.Expr("EXCLUDED.group_name"),
					"ratio_micros": gorm.Expr("EXCLUDED.ratio_micros"),
					"updated_at":   gorm.Expr("now()"),
					"deleted_at":   nil,
				}),
			},
			clause.Returning{},
		).
		Create(data).Error
}

// UpdateLastNotifiedRatio records the latest alerted ratio_micros for same-day deduplication
// (记录当日最近一次已触发告警的微倍率，用于同日防刷判断)
func (m *customDailyGroupRatiosModel) UpdateLastNotifiedRatio(ctx context.Context, siteID, bizDate, groupKey string, ratioMicros int64) error {
	return affected(m.conn.WithContext(ctx).
		Model(&DailyGroupRatios{}).
		Where("snapshot_key = ?", DailyRatioSnapshotKey(siteID, bizDate, groupKey)).
		Updates(map[string]any{
			"last_notified_ratio_micros": ratioMicros,
			"updated_at":                 gorm.Expr("now()"),
		}))
}

// ClearLastNotifiedRatio resets last_notified_ratio_micros to NULL when today's ratio returns to baseline,
// so a subsequent deviation back to the previously alerted ratio can alert again
// (当日倍率回落至基线时将 last_notified_ratio_micros 清为 NULL，确保再次偏离时可重新告警)
func (m *customDailyGroupRatiosModel) ClearLastNotifiedRatio(ctx context.Context, siteID, bizDate, groupKey string) error {
	return affected(m.conn.WithContext(ctx).
		Model(&DailyGroupRatios{}).
		Where("snapshot_key = ?", DailyRatioSnapshotKey(siteID, bizDate, groupKey)).
		Updates(map[string]any{
			"last_notified_ratio_micros": nil,
			"updated_at":                 gorm.Expr("now()"),
		}))
}

// UpdateLastThresholdAlertedRatio records the latest threshold-exceeded ratio for same-day anti-spam
// (记录当日最近一次已发超限告警的微倍率，用于同倍率防刷)
func (m *customDailyGroupRatiosModel) UpdateLastThresholdAlertedRatio(ctx context.Context, siteID, bizDate, groupKey string, ratioMicros int64) error {
	return affected(m.conn.WithContext(ctx).
		Model(&DailyGroupRatios{}).
		Where("snapshot_key = ?", DailyRatioSnapshotKey(siteID, bizDate, groupKey)).
		Updates(map[string]any{
			"last_threshold_alerted_ratio_micros": ratioMicros,
			"updated_at":                          gorm.Expr("now()"),
		}))
}

// ClearLastThresholdAlertedRatio resets last_threshold_alerted_ratio_micros to NULL once the ratio
// drops back to or below the configured upper threshold so a later breach alerts again
// (倍率回落至阈值及以下时重置超限防刷状态，确保再次冲破上限时可重新告警)
func (m *customDailyGroupRatiosModel) ClearLastThresholdAlertedRatio(ctx context.Context, siteID, bizDate, groupKey string) error {
	return affected(m.conn.WithContext(ctx).
		Model(&DailyGroupRatios{}).
		Where("snapshot_key = ?", DailyRatioSnapshotKey(siteID, bizDate, groupKey)).
		Updates(map[string]any{
			"last_threshold_alerted_ratio_micros": nil,
			"updated_at":                          gorm.Expr("now()"),
		}))
}

// UpdateBothNotifiedRatios atomically marks both ratio-change and threshold-exceeded dedup markers to
// ratioMicros so a merged threshold alert never triggers a duplicate ratio_changed alert in the same pass
// (超限告警合并同轮涨跌时同步更新两项防刷标记，避免连发两条刷屏)
func (m *customDailyGroupRatiosModel) UpdateBothNotifiedRatios(ctx context.Context, siteID, bizDate, groupKey string, ratioMicros int64) error {
	return affected(m.conn.WithContext(ctx).
		Model(&DailyGroupRatios{}).
		Where("snapshot_key = ?", DailyRatioSnapshotKey(siteID, bizDate, groupKey)).
		Updates(map[string]any{
			"last_notified_ratio_micros":          ratioMicros,
			"last_threshold_alerted_ratio_micros": ratioMicros,
			"updated_at":                          gorm.Expr("now()"),
		}))
}

// ListBySiteAndDate returns all live snapshots for one site on bizDate (查询单站指定业务日的全部快照)
func (m *customDailyGroupRatiosModel) ListBySiteAndDate(ctx context.Context, siteID, bizDate string) ([]DailyGroupRatios, error) {
	rows := make([]DailyGroupRatios, 0)
	err := m.conn.WithContext(ctx).
		Where("site_id = ? AND biz_date = ?", siteID, bizDate).
		Order("group_key ASC").
		Find(&rows).Error
	return rows, err
}

// ListByDates returns all live snapshots matching any date in bizDates (批量查询多个业务日的全部快照)
func (m *customDailyGroupRatiosModel) ListByDates(ctx context.Context, bizDates []string) ([]DailyGroupRatios, error) {
	rows := make([]DailyGroupRatios, 0)
	if len(bizDates) == 0 {
		return rows, nil
	}
	err := m.conn.WithContext(ctx).
		Where("biz_date IN ?", bizDates).
		Order("biz_date DESC, site_id ASC, group_key ASC").
		Find(&rows).Error
	return rows, err
}

// ListRangeBySiteAndGroup returns daily snapshots for one (site, group) within [startDate, endDate] ascending by biz_date
// (查询单个站点指定分组在日期区间内的全部日快照，按业务日升序排列)
func (m *customDailyGroupRatiosModel) ListRangeBySiteAndGroup(ctx context.Context, siteID, groupKey, startDate, endDate string) ([]DailyGroupRatios, error) {
	rows := make([]DailyGroupRatios, 0)
	err := m.conn.WithContext(ctx).
		Where("site_id = ? AND group_key = ? AND biz_date >= ? AND biz_date <= ?", siteID, groupKey, startDate, endDate).
		Order("biz_date ASC").
		Find(&rows).Error
	return rows, err
}

// ListRangeBySites fetches daily snapshots for all given sites within [startDate, endDate] in a single query
// to avoid N+1 lookups when assembling 30-day sparkline points
// (单次范围查询多个站点在日期区间内的全部日快照，按业务日升序排列，避免 N+1)
func (m *customDailyGroupRatiosModel) ListRangeBySites(ctx context.Context, siteIDs []string, startDate, endDate string) ([]DailyGroupRatios, error) {
	rows := make([]DailyGroupRatios, 0)
	if len(siteIDs) == 0 {
		return rows, nil
	}
	err := m.conn.WithContext(ctx).
		Where("site_id IN ? AND biz_date >= ? AND biz_date <= ?", siteIDs, startDate, endDate).
		Order("biz_date ASC, site_id ASC, group_key ASC").
		Find(&rows).Error
	return rows, err
}

// FindBySiteDateKey returns the live snapshot for (siteID, bizDate, groupKey), or (nil, nil)
// (按站点、业务日与分组键查询单条快照，找不到返回 nil, nil)
func (m *customDailyGroupRatiosModel) FindBySiteDateKey(ctx context.Context, siteID, bizDate, groupKey string) (*DailyGroupRatios, error) {
	return first[DailyGroupRatios](m.conn.WithContext(ctx).Where("snapshot_key = ?", DailyRatioSnapshotKey(siteID, bizDate, groupKey)))
}

// CarryOverYesterdayBaseline copies yesterday's snapshot from fromKey to toKey during a newapi rebind
// if and only if fromKey existed yesterday and toKey does not yet have a yesterday row
// (供 newapi 一键改绑承接昨日基线：仅当昨日源分组存在且目标分组无昨日行时插入承接记录)
func (m *customDailyGroupRatiosModel) CarryOverYesterdayBaseline(ctx context.Context, siteID, yesterdayDate, fromKey, toKey, toDisplayName string) (bool, error) {
	src, err := m.FindBySiteDateKey(ctx, siteID, yesterdayDate, fromKey)
	if err != nil || src == nil {
		return false, err
	}
	carried := &DailyGroupRatios{
		SnapshotKey:      DailyRatioSnapshotKey(siteID, yesterdayDate, toKey),
		SiteId:           siteID,
		BizDate:          yesterdayDate,
		GroupKey:         toKey,
		GroupName:        toDisplayName,
		FirstRatioMicros: src.FirstRatioMicros,
		RatioMicros:      src.RatioMicros,
	}
	res := m.conn.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "snapshot_key"}},
			DoNothing: true,
		}).
		Create(carried)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// CarryOverHistoryBaseline copies daily snapshots from fromKey to toKey over [startDate, endDate]
// for every date where toKey does not already have a row, keeping the 30-day trend curve continuous after rebind
// (在 newapi 一键改绑时将过去历史区间内源分组的日快照批量承接至目标分组尚无记录的日期，保证波动曲线不断裂)
func (m *customDailyGroupRatiosModel) CarryOverHistoryBaseline(ctx context.Context, siteID, startDate, endDate, fromKey, toKey, toDisplayName string) error {
	srcRows, err := m.ListRangeBySiteAndGroup(ctx, siteID, fromKey, startDate, endDate)
	if err != nil || len(srcRows) == 0 {
		return err
	}
	carried := make([]*DailyGroupRatios, 0, len(srcRows))
	for _, src := range srcRows {
		name := toDisplayName
		if name == "" {
			name = src.GroupName
		}
		carried = append(carried, &DailyGroupRatios{
			SnapshotKey:      DailyRatioSnapshotKey(siteID, src.BizDate, toKey),
			SiteId:           siteID,
			BizDate:          src.BizDate,
			GroupKey:         toKey,
			GroupName:        name,
			FirstRatioMicros: src.FirstRatioMicros,
			RatioMicros:      src.RatioMicros,
		})
	}
	return m.conn.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "snapshot_key"}},
			DoNothing: true,
		}).
		Create(carried).Error
}
