package models

import (
	"context"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var _ AlertDeliveriesModel = (*customAlertDeliveriesModel)(nil)

type (
	// AlertDeliveriesModel exposes append-only deduplicated inserts, outcome updates, and read-only queries;
	// rows are permanently retained and never deleted (提供按 dispatch_key 去重写入、结果更新与只读查询，永久保留不提供删除方法)
	AlertDeliveriesModel interface {
		alertDeliveriesModel
		InsertDedup(ctx context.Context, data *AlertDeliveries) (bool, error)
		UpdateOutcome(ctx context.Context, id string, status domain.DeliveryStatus, attempts int, sentAt *time.Time, lastError string) error
		ListByChannel(ctx context.Context, channelID string, limit int) ([]AlertDeliveries, error)
		ListByEventID(ctx context.Context, eventID string) ([]AlertDeliveries, error)
		ListByEventIDsAndUser(ctx context.Context, eventIDs []string, userID string) ([]AlertDeliveries, error)
		FindLatestByChannelIDsAndUser(ctx context.Context, channelIDs []string, userID string) ([]AlertDeliveries, error)
	}

	customAlertDeliveriesModel struct {
		*defaultAlertDeliveriesModel
	}
)

// AlertEventDispatchKey builds the idempotent dispatch_key for an alert event delivery
// (构造告警事件投递的幂等去重键)
func AlertEventDispatchKey(eventID, channelID string) string {
	return "event:" + eventID + ":ch:" + channelID
}

// ChannelTestDispatchKey builds the idempotent dispatch_key for a manual channel test delivery
// (构造渠道测试发送的幂等去重键)
func ChannelTestDispatchKey(requestID, channelID string) string {
	return "test:" + requestID + ":ch:" + channelID
}

// NewAlertDeliveriesModel returns a model for the database table (返回 alert_deliveries 数据访问模型)
func NewAlertDeliveriesModel(conn *gorm.DB) AlertDeliveriesModel {
	return &customAlertDeliveriesModel{
		defaultAlertDeliveriesModel: newAlertDeliveriesModel(conn),
	}
}

// InsertDedup inserts a delivery row using ON CONFLICT (dispatch_key) DO NOTHING and reports whether
// a new row was created, preventing duplicate outbound alerts across retries or concurrent workers
// (按 dispatch_key 执行 ON CONFLICT DO NOTHING 去重插入并返回是否新增，防止重试或并发重复发告警)
func (m *customAlertDeliveriesModel) InsertDedup(ctx context.Context, data *AlertDeliveries) (bool, error) {
	res := m.conn.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "dispatch_key"}},
			DoNothing: true,
		}).
		Create(data)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// UpdateOutcome updates delivery status, attempt count, sent timestamp, and sanitized error summary
// (更新投递记录的状态、重试次数、成功时间与脱敏错误摘要)
func (m *customAlertDeliveriesModel) UpdateOutcome(ctx context.Context, id string, status domain.DeliveryStatus, attempts int, sentAt *time.Time, lastError string) error {
	return affected(m.conn.WithContext(ctx).
		Model(&AlertDeliveries{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":     status,
			"attempts":   attempts,
			"sent_at":    sentAt,
			"last_error": lastError,
			"updated_at": gorm.Expr("now()"),
		}))
}

// ListByChannel returns recent delivery records for channelID newest first (按时间倒序查询指定渠道的近期投递记录)
func (m *customAlertDeliveriesModel) ListByChannel(ctx context.Context, channelID string, limit int) ([]AlertDeliveries, error) {
	if limit <= 0 {
		limit = 50
	}
	rows := make([]AlertDeliveries, 0)
	err := m.conn.WithContext(ctx).
		Where("channel_id = ?", channelID).
		Order("created_at DESC, id DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

// ListByEventID returns all delivery records for alertEventID oldest first (查询某条告警事件的全部投递记录)
func (m *customAlertDeliveriesModel) ListByEventID(ctx context.Context, eventID string) ([]AlertDeliveries, error) {
	rows := make([]AlertDeliveries, 0)
	err := m.conn.WithContext(ctx).
		Where("alert_event_id = ?", eventID).
		Order("created_at ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

// ListByEventIDsAndUser fetches all delivery records belonging to userID across eventIDs in a single query
// to prevent N+1 queries when building alert history responses.
// (按事件 ID 列表与用户归属一次批量查询投递记录，彻底避免告警历史分页 N+1 查询。)
func (m *customAlertDeliveriesModel) ListByEventIDsAndUser(ctx context.Context, eventIDs []string, userID string) ([]AlertDeliveries, error) {
	rows := make([]AlertDeliveries, 0)
	if len(eventIDs) == 0 || userID == "" {
		return rows, nil
	}
	err := m.conn.WithContext(ctx).
		Where("alert_event_id IN ? AND user_id = ?", eventIDs, userID).
		Order("created_at ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

// FindLatestByChannelIDsAndUser returns the single most recent non-test delivery row per channel
// owned by userID using PostgreSQL DISTINCT ON (channel_id).
// (用 PostgreSQL DISTINCT ON (channel_id) 单次聚合查询每个渠道最近一条真实告警投递状态，用于渠道健康徽章。)
func (m *customAlertDeliveriesModel) FindLatestByChannelIDsAndUser(ctx context.Context, channelIDs []string, userID string) ([]AlertDeliveries, error) {
	rows := make([]AlertDeliveries, 0)
	if len(channelIDs) == 0 || userID == "" {
		return rows, nil
	}
	err := m.conn.WithContext(ctx).
		Select("DISTINCT ON (channel_id) *").
		Where("channel_id IN ? AND user_id = ? AND is_test = ?", channelIDs, userID, false).
		Order("channel_id ASC, created_at DESC, id DESC").
		Find(&rows).Error
	return rows, err
}
