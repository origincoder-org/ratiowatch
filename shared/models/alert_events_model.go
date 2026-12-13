package models

import (
	"context"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"gorm.io/gorm"
)

var _ AlertEventsModel = (*customAlertEventsModel)(nil)

type (
	// AlertEventsModel exposes append-only inserts and read-only queries; rows are permanently retained
	// (提供只追加写入与只读查询，告警事件永久保留、不提供删除方法)
	AlertEventsModel interface {
		alertEventsModel
		ListBySiteAndDate(ctx context.Context, siteID, bizDate string, limit int) ([]AlertEvents, error)
		ListRecentBySite(ctx context.Context, siteID string, limit int) ([]AlertEvents, error)
		FindLatestMissingBySiteAndGroup(ctx context.Context, siteID, groupKey string) (*AlertEvents, error)
	}

	customAlertEventsModel struct {
		*defaultAlertEventsModel
	}
)

// NewAlertEventsModel returns a model for the database table (返回 alert_events 数据访问模型)
func NewAlertEventsModel(conn *gorm.DB) AlertEventsModel {
	return &customAlertEventsModel{
		defaultAlertEventsModel: newAlertEventsModel(conn),
	}
}

// ListBySiteAndDate returns alert events for one site on bizDate newest first (按触发时间倒序查询单站当日告警事件)
func (m *customAlertEventsModel) ListBySiteAndDate(ctx context.Context, siteID, bizDate string, limit int) ([]AlertEvents, error) {
	if limit <= 0 {
		limit = 50
	}
	rows := make([]AlertEvents, 0)
	err := m.conn.WithContext(ctx).
		Where("site_id = ? AND biz_date = ?", siteID, bizDate).
		Order("triggered_at DESC, id DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

// ListRecentBySite returns recent alert events for siteID newest first (按触发时间倒序查询单站近期告警事件)
func (m *customAlertEventsModel) ListRecentBySite(ctx context.Context, siteID string, limit int) ([]AlertEvents, error) {
	if limit <= 0 {
		limit = 50
	}
	rows := make([]AlertEvents, 0)
	err := m.conn.WithContext(ctx).
		Where("site_id = ?", siteID).
		Order("triggered_at DESC, id DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

// FindLatestMissingBySiteAndGroup returns the latest group_missing event carrying rebind candidates, or (nil, nil)
// (查询指定分组最近一次消失告警事件以取出候选分组，找不到返回 nil, nil)
func (m *customAlertEventsModel) FindLatestMissingBySiteAndGroup(ctx context.Context, siteID, groupKey string) (*AlertEvents, error) {
	return first[AlertEvents](m.conn.WithContext(ctx).
		Where("site_id = ? AND group_key = ? AND kind = ?", siteID, groupKey, domain.AlertKindGroupMissing).
		Order("triggered_at DESC, id DESC"))
}
