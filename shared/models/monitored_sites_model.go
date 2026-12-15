package models

import (
	"context"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var _ MonitoredSitesModel = (*customMonitoredSitesModel)(nil)

type (
	// MonitoredSitesModel is an interface to be customized, add more methods here,
	// and implement the added methods in customMonitoredSitesModel (MonitoredSitesModel 是可扩展的数据访问接口，新增方法需由 customMonitoredSitesModel 实现)
	MonitoredSitesModel interface {
		monitoredSitesModel
		FindOneByUser(ctx context.Context, id, userID string) (*MonitoredSites, error)
		FindOneByUserForUpdate(ctx context.Context, id, userID string) (*MonitoredSites, error)
		FindBySiteKey(ctx context.Context, siteKey string) (*MonitoredSites, error)
		FindBySiteKeyUnscoped(ctx context.Context, siteKey string) (*MonitoredSites, error)
		ReviveOrInsert(ctx context.Context, data *MonitoredSites) (*MonitoredSites, error)
		ListActive(ctx context.Context) ([]MonitoredSites, error)
		ListByUser(ctx context.Context, userID string) ([]MonitoredSites, error)
		ListByIDsAndUserUnscoped(ctx context.Context, ids []string, userID string) ([]MonitoredSites, error)
		CountByUser(ctx context.Context, userID string) (int64, error)
		UpdateConfig(ctx context.Context, id string, fields MonitoredSiteConfigUpdate) error
		RecordProbeSuccess(ctx context.Context, id string, probedAt time.Time, latestGroupsJSON string) error
		RecordProbeFailure(ctx context.Context, id string, probedAt time.Time, errMsg string, maxFailStreak int) (*MonitoredSites, error)
		SoftDelete(ctx context.Context, id string) error
		SoftDeleteByUser(ctx context.Context, id, userID string) error
	}

	customMonitoredSitesModel struct {
		*defaultMonitoredSitesModel
	}

	// MonitoredSiteConfigUpdate carries optional mutable fields for a monitored site (监控站点的可选更新字段)
	MonitoredSiteConfigUpdate struct {
		Protocol           *domain.SiteProtocol
		ProxyMode          *domain.ProxyMode
		RatioPath          *string
		SiteKey            *string
		ChannelIds         *string
		Remark             *string
		Muted              *bool
		NotifyOnlyIncrease *bool
		MinDeltaBps        *int64
		AggregateAlerts    *bool
	}
)

// BuildSiteKey builds the per-user single-column unique key combining user ID, normalized host and ratio path
// (构造用户维度单列唯一键 user_id|host|ratio_path，确保不同用户可独立监控同一站点互不干扰)
func BuildSiteKey(userID, host, ratioPath string) string {
	return userID + "|" + host + "|" + ratioPath
}

// NewMonitoredSitesModel returns a model for the database table (返回 monitored_sites 数据访问模型)
func NewMonitoredSitesModel(conn *gorm.DB) MonitoredSitesModel {
	return &customMonitoredSitesModel{
		defaultMonitoredSitesModel: newMonitoredSitesModel(conn),
	}
}

// FindOneByUser returns the live site matching (id, userID), or (nil, nil) when absent or owned by another user
// (按站点 ID 与用户 ID 查询未软删站点，跨用户或不存在一律返回 nil, nil)
func (m *customMonitoredSitesModel) FindOneByUser(ctx context.Context, id, userID string) (*MonitoredSites, error) {
	if id == "" || userID == "" {
		return nil, nil
	}
	return first[MonitoredSites](m.conn.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID))
}

// FindOneByUserForUpdate locks and returns the live site matching (id, userID) inside an active transaction
// (在事务内加 FOR UPDATE 行锁查询未软删站点，用于安全判定状态迁移边界)
func (m *customMonitoredSitesModel) FindOneByUserForUpdate(ctx context.Context, id, userID string) (*MonitoredSites, error) {
	if id == "" || userID == "" {
		return nil, nil
	}
	return first[MonitoredSites](m.conn.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND user_id = ?", id, userID))
}

// FindBySiteKey returns the live site matching siteKey, or (nil, nil) when absent
// (按 site_key 查询未软删站点，找不到返回 nil, nil)
func (m *customMonitoredSitesModel) FindBySiteKey(ctx context.Context, siteKey string) (*MonitoredSites, error) {
	return first[MonitoredSites](m.conn.WithContext(ctx).Where("site_key = ?", siteKey))
}

// FindBySiteKeyUnscoped returns the site matching siteKey including soft-deleted rows, or (nil, nil)
// (按 site_key 查询站点，包含软删记录，找不到返回 nil, nil)
func (m *customMonitoredSitesModel) FindBySiteKeyUnscoped(ctx context.Context, siteKey string) (*MonitoredSites, error) {
	return first[MonitoredSites](m.conn.WithContext(ctx).Unscoped().Where("site_key = ?", siteKey))
}

// ReviveOrInsert inserts a new site or revives a soft-deleted row with the same site_key in one atomic statement.
// If an active row already holds site_key, it leaves that row untouched and returns ErrAlreadyExists
// (原子插入新站点或复活同 site_key 的软删旧行；若存在未软删的活跃行则不覆盖并返回 ErrAlreadyExists)
func (m *customMonitoredSitesModel) ReviveOrInsert(ctx context.Context, data *MonitoredSites) (*MonitoredSites, error) {
	if data.SiteKey == "" {
		data.SiteKey = BuildSiteKey(data.UserId, data.Host, data.RatioPath)
	}
	if data.ProxyMode == 0 {
		data.ProxyMode = domain.ProxyModeAuto
	}
	if data.ChannelIds == "" {
		data.ChannelIds = "[]"
	}
	if data.LatestGroupsJson == "" {
		data.LatestGroupsJson = "[]"
	}
	if data.Status == 0 {
		data.Status = domain.SiteStatusActive
	}

	// Use an explicit SQL upsert so GORM never substitutes gorm:"default:true" over an explicit false
	// on fields like aggregate_alerts during Create (显式 SQL upsert，避免 GORM 在 Create 时用 default:true 覆盖显式传入的 false)
	var (
		out MonitoredSites
		res *gorm.DB
	)
	if data.Id != "" {
		res = m.conn.WithContext(ctx).Raw(`
			INSERT INTO monitored_sites (
				id, user_id, site_key, host, protocol, proxy_mode, ratio_path, channel_ids,
				remark, muted, notify_only_increase, min_delta_bps, aggregate_alerts,
				status, fail_streak, last_ok_at, last_probe_at, last_error, latest_groups_json,
				created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, now(), now())
			ON CONFLICT (site_key) DO UPDATE SET
				user_id = EXCLUDED.user_id,
				host = EXCLUDED.host,
				protocol = EXCLUDED.protocol,
				proxy_mode = EXCLUDED.proxy_mode,
				ratio_path = EXCLUDED.ratio_path,
				channel_ids = EXCLUDED.channel_ids,
				remark = EXCLUDED.remark,
				muted = EXCLUDED.muted,
				notify_only_increase = EXCLUDED.notify_only_increase,
				min_delta_bps = EXCLUDED.min_delta_bps,
				aggregate_alerts = EXCLUDED.aggregate_alerts,
				status = EXCLUDED.status,
				fail_streak = 0,
				last_ok_at = EXCLUDED.last_ok_at,
				last_probe_at = EXCLUDED.last_probe_at,
				last_error = EXCLUDED.last_error,
				latest_groups_json = EXCLUDED.latest_groups_json,
				updated_at = now(),
				deleted_at = NULL
			WHERE monitored_sites.deleted_at IS NOT NULL
			RETURNING *`,
			data.Id,
			data.UserId,
			data.SiteKey,
			data.Host,
			data.Protocol,
			data.ProxyMode,
			data.RatioPath,
			data.ChannelIds,
			data.Remark,
			data.Muted,
			data.NotifyOnlyIncrease,
			data.MinDeltaBps,
			data.AggregateAlerts,
			data.Status,
			data.FailStreak,
			data.LastOkAt,
			data.LastProbeAt,
			data.LastError,
			data.LatestGroupsJson,
		).Scan(&out)
	} else {
		res = m.conn.WithContext(ctx).Raw(`
			INSERT INTO monitored_sites (
				user_id, site_key, host, protocol, proxy_mode, ratio_path, channel_ids,
				remark, muted, notify_only_increase, min_delta_bps, aggregate_alerts,
				status, fail_streak, last_ok_at, last_probe_at, last_error, latest_groups_json,
				created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?::jsonb, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, now(), now())
			ON CONFLICT (site_key) DO UPDATE SET
				user_id = EXCLUDED.user_id,
				host = EXCLUDED.host,
				protocol = EXCLUDED.protocol,
				proxy_mode = EXCLUDED.proxy_mode,
				ratio_path = EXCLUDED.ratio_path,
				channel_ids = EXCLUDED.channel_ids,
				remark = EXCLUDED.remark,
				muted = EXCLUDED.muted,
				notify_only_increase = EXCLUDED.notify_only_increase,
				min_delta_bps = EXCLUDED.min_delta_bps,
				aggregate_alerts = EXCLUDED.aggregate_alerts,
				status = EXCLUDED.status,
				fail_streak = 0,
				last_ok_at = EXCLUDED.last_ok_at,
				last_probe_at = EXCLUDED.last_probe_at,
				last_error = EXCLUDED.last_error,
				latest_groups_json = EXCLUDED.latest_groups_json,
				updated_at = now(),
				deleted_at = NULL
			WHERE monitored_sites.deleted_at IS NOT NULL
			RETURNING *`,
			data.UserId,
			data.SiteKey,
			data.Host,
			data.Protocol,
			data.ProxyMode,
			data.RatioPath,
			data.ChannelIds,
			data.Remark,
			data.Muted,
			data.NotifyOnlyIncrease,
			data.MinDeltaBps,
			data.AggregateAlerts,
			data.Status,
			data.FailStreak,
			data.LastOkAt,
			data.LastProbeAt,
			data.LastError,
			data.LatestGroupsJson,
		).Scan(&out)
	}
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrAlreadyExists
	}
	*data = out
	return data, nil
}

// ListActive returns all non-deleted monitored sites ordered oldest first (返回全部未软删监控站点，供后台调度器使用)
func (m *customMonitoredSitesModel) ListActive(ctx context.Context) ([]MonitoredSites, error) {
	rows := make([]MonitoredSites, 0)
	err := m.conn.WithContext(ctx).Order("created_at ASC, id ASC").Find(&rows).Error
	return rows, err
}

// ListByUser returns all non-deleted monitored sites belonging to userID ordered oldest first
// (按用户维度返回未软删监控站点，严防跨租户泄露)
func (m *customMonitoredSitesModel) ListByUser(ctx context.Context, userID string) ([]MonitoredSites, error) {
	rows := make([]MonitoredSites, 0)
	if userID == "" {
		return rows, nil
	}
	err := m.conn.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("created_at ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

// ListByIDsAndUserUnscoped returns sites owned by userID matching ids including soft-deleted rows
// so historical alert events can still display site host and remark
// (按 ID 列表与用户归属批量查询站点，包含已软删记录，用于告警历史回显站点域名与备注)
func (m *customMonitoredSitesModel) ListByIDsAndUserUnscoped(ctx context.Context, ids []string, userID string) ([]MonitoredSites, error) {
	rows := make([]MonitoredSites, 0)
	if len(ids) == 0 || userID == "" {
		return rows, nil
	}
	err := m.conn.WithContext(ctx).
		Unscoped().
		Where("id IN ? AND user_id = ?", ids, userID).
		Find(&rows).Error
	return rows, err
}

// CountByUser counts non-deleted monitored sites owned by userID for quota checks
// (统计用户当前未软删的监控站点数，用于创建站点配额校验)
func (m *customMonitoredSitesModel) CountByUser(ctx context.Context, userID string) (int64, error) {
	if userID == "" {
		return 0, nil
	}
	var count int64
	err := m.conn.WithContext(ctx).
		Model(&MonitoredSites{}).
		Where("user_id = ?", userID).
		Count(&count).Error
	return count, err
}

// UpdateConfig updates the specified configuration fields on a live site.
// If site_key changes and a previously soft-deleted tombstone row still holds the target site_key,
// that tombstone's key is archived with a suffix instead of hard-deleting it so history stays intact
// (按需更新活跃站点的配置字段；若修改 site_key 且目标键被软删旧行占用，则改写旧行墓碑键归档，严禁硬删)
func (m *customMonitoredSitesModel) UpdateConfig(ctx context.Context, id string, fields MonitoredSiteConfigUpdate) error {
	updates := map[string]any{
		"updated_at": gorm.Expr("now()"),
	}
	if fields.Protocol != nil {
		updates["protocol"] = *fields.Protocol
	}
	if fields.ProxyMode != nil {
		updates["proxy_mode"] = *fields.ProxyMode
	}
	if fields.RatioPath != nil {
		updates["ratio_path"] = *fields.RatioPath
	}
	if fields.SiteKey != nil {
		updates["site_key"] = *fields.SiteKey
	}
	if fields.ChannelIds != nil {
		updates["channel_ids"] = *fields.ChannelIds
	}
	if fields.Remark != nil {
		updates["remark"] = *fields.Remark
	}
	if fields.Muted != nil {
		updates["muted"] = *fields.Muted
	}
	if fields.NotifyOnlyIncrease != nil {
		updates["notify_only_increase"] = *fields.NotifyOnlyIncrease
	}
	if fields.MinDeltaBps != nil {
		updates["min_delta_bps"] = *fields.MinDeltaBps
	}
	if fields.AggregateAlerts != nil {
		updates["aggregate_alerts"] = *fields.AggregateAlerts
	}
	if len(updates) == 1 {
		return nil
	}
	if fields.SiteKey == nil || *fields.SiteKey == "" {
		return affected(m.conn.WithContext(ctx).Model(&MonitoredSites{}).Where("id = ?", id).Updates(updates))
	}
	return m.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().
			Model(&MonitoredSites{}).
			Where("site_key = ? AND id <> ? AND deleted_at IS NOT NULL", *fields.SiteKey, id).
			Updates(map[string]any{
				"site_key":   gorm.Expr("site_key || '|archived:' || id"),
				"updated_at": gorm.Expr("now()"),
			}).Error; err != nil {
			return err
		}
		return affected(tx.Model(&MonitoredSites{}).Where("id = ?", id).Updates(updates))
	})
}

// RecordProbeSuccess resets failure counters, restores active status, and stores the latest group snapshot
// (探测成功时清零连续失败次数、恢复正常状态并更新最新分组快照)
func (m *customMonitoredSitesModel) RecordProbeSuccess(ctx context.Context, id string, probedAt time.Time, latestGroupsJSON string) error {
	if latestGroupsJSON == "" {
		latestGroupsJSON = "[]"
	}
	return affected(m.conn.WithContext(ctx).
		Model(&MonitoredSites{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":             domain.SiteStatusActive,
			"fail_streak":        0,
			"last_ok_at":         probedAt,
			"last_probe_at":      probedAt,
			"last_error":         "",
			"latest_groups_json": latestGroupsJSON,
			"updated_at":         gorm.Expr("now()"),
		}))
}

// RecordProbeFailure atomically increments fail_streak and transitions status to Error once maxFailStreak is reached
// (原子递增连续失败次数，达到阈值时同步迁至异常状态并返回最新行)
func (m *customMonitoredSitesModel) RecordProbeFailure(ctx context.Context, id string, probedAt time.Time, errMsg string, maxFailStreak int) (*MonitoredSites, error) {
	if maxFailStreak <= 0 {
		maxFailStreak = 1
	}
	var updated MonitoredSites
	res := m.conn.WithContext(ctx).
		Model(&updated).
		Clauses(clause.Returning{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"fail_streak":   gorm.Expr("fail_streak + 1"),
			"status":        gorm.Expr("CASE WHEN fail_streak + 1 >= ? THEN ? ELSE status END", maxFailStreak, domain.SiteStatusError),
			"last_probe_at": probedAt,
			"last_error":    errMsg,
			"updated_at":    gorm.Expr("now()"),
		})
	if err := affected(res); err != nil {
		return nil, err
	}
	return &updated, nil
}

// SoftDelete marks the monitored site as deleted via deleted_at; physical deletion is forbidden
// (通过 deleted_at 软删监控站点，严禁物理硬删)
func (m *customMonitoredSitesModel) SoftDelete(ctx context.Context, id string) error {
	return affected(m.conn.WithContext(ctx).Where("id = ?", id).Delete(&MonitoredSites{}))
}

// SoftDeleteByUser soft-deletes the monitored site only if owned by userID; returns ErrConflict otherwise
// (按用户归属软删监控站点，归属不符或已删除返回 ErrConflict)
func (m *customMonitoredSitesModel) SoftDeleteByUser(ctx context.Context, id, userID string) error {
	if id == "" || userID == "" {
		return ErrConflict
	}
	return affected(m.conn.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&MonitoredSites{}))
}
