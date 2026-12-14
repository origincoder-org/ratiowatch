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
		ListByUserPage(ctx context.Context, userID string, q AlertEventsUserQuery) ([]AlertEvents, int64, error)
		FindLatestMissingBySiteAndGroup(ctx context.Context, siteID, groupKey string) (*AlertEvents, error)
	}

	// AlertEventsUserQuery carries tenant-scoped filter and pagination parameters for alert history
	// (用户维度告警历史分页筛选参数)
	AlertEventsUserQuery struct {
		SiteID         string
		Kind           *domain.AlertKind
		DeliveryStatus *domain.DeliveryStatus
		Page           int
		PageSize       int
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

// ListByUserPage returns a paginated slice of alert events owned by userID filtered by optional
// site_id, alert kind, and matching delivery status, ordered newest first.
// (按用户维度分页筛选告警历史事件，支持站点、告警类型与是否存在对应投递状态过滤，按触发时间倒序排列。)
func (m *customAlertEventsModel) ListByUserPage(ctx context.Context, userID string, q AlertEventsUserQuery) ([]AlertEvents, int64, error) {
	rows := make([]AlertEvents, 0)
	if userID == "" {
		return rows, 0, nil
	}
	page := q.Page
	if page < 1 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	base := m.conn.WithContext(ctx).Model(&AlertEvents{}).Where("alert_events.user_id = ?", userID)
	if q.SiteID != "" {
		base = base.Where("alert_events.site_id = ?", q.SiteID)
	}
	if q.Kind != nil {
		base = base.Where("alert_events.kind = ?", *q.Kind)
	}
	if q.DeliveryStatus != nil {
		base = base.Where(
			`EXISTS (
				SELECT 1
				FROM alert_deliveries d
				WHERE d.alert_event_id = alert_events.id
					AND d.user_id = alert_events.user_id
					AND d.deleted_at IS NULL
					AND d.status = ?
			)`,
			*q.DeliveryStatus,
		)
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return rows, 0, err
	}
	if total == 0 {
		return rows, 0, nil
	}

	offset := (page - 1) * pageSize
	err := base.
		Order("alert_events.triggered_at DESC, alert_events.id DESC").
		Limit(pageSize).
		Offset(offset).
		Find(&rows).Error
	return rows, total, err
}

// FindLatestMissingBySiteAndGroup returns the latest group_missing event carrying rebind candidates, or (nil, nil)
// (查询指定分组最近一次消失告警事件以取出候选分组，找不到返回 nil, nil)
func (m *customAlertEventsModel) FindLatestMissingBySiteAndGroup(ctx context.Context, siteID, groupKey string) (*AlertEvents, error) {
	return first[AlertEvents](m.conn.WithContext(ctx).
		Where("site_id = ? AND group_key = ? AND kind = ?", siteID, groupKey, domain.AlertKindGroupMissing).
		Order("triggered_at DESC, id DESC"))
}
