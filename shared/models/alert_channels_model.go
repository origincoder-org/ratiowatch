package models

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var _ AlertChannelsModel = (*customAlertChannelsModel)(nil)

type (
	// AlertChannelsModel is an interface to be customized, add more methods here,
	// and implement the added methods in customAlertChannelsModel (AlertChannelsModel 是可扩展的数据访问接口，新增方法需由 customAlertChannelsModel 实现)
	AlertChannelsModel interface {
		alertChannelsModel
		FindOneByUser(ctx context.Context, id, userID string) (*AlertChannels, error)
		ListActive(ctx context.Context) ([]AlertChannels, error)
		ListByUser(ctx context.Context, userID string) ([]AlertChannels, error)
		CountByUser(ctx context.Context, userID string) (int64, error)
		ListByIDs(ctx context.Context, ids []string) ([]AlertChannels, error)
		ListByIDsAndUser(ctx context.Context, ids []string, userID string) ([]AlertChannels, error)
		ListByIDsAndUserUnscoped(ctx context.Context, ids []string, userID string) ([]AlertChannels, error)
		FindEnabledByIDsAndUser(ctx context.Context, ids []string, userID string) ([]AlertChannels, error)
		FindByUserKindAndName(ctx context.Context, userID string, kind domain.ChannelKind, name string) (*AlertChannels, error)
		ReviveOrInsert(ctx context.Context, data *AlertChannels) (*AlertChannels, error)
		UpdateFields(ctx context.Context, id string, fields AlertChannelUpdate) error
		UpdateTestResult(ctx context.Context, id string, testedAt time.Time, ok bool, errMsg string) error
		SoftDelete(ctx context.Context, id string) error
		SoftDeleteByUser(ctx context.Context, id, userID string) error
	}

	customAlertChannelsModel struct {
		*defaultAlertChannelsModel
	}

	// AlertChannelUpdate carries optional mutable fields for an alert channel (报警渠道的可选更新字段)
	AlertChannelUpdate struct {
		Name         *string
		ChannelKey   *string
		ConfigCipher []byte // Non-nil replaces encrypted config bytes (非 nil 时覆盖密文)
		MaskedTarget *string
		HasSecret    *bool
		Enabled      *bool
	}
)

// BuildChannelKey builds the per-user single-column unique key combining user ID, channel kind and lowercase trimmed name
// (构造用户维度单列唯一键 user_id|kind|lower(name)，确保不同用户渠道名称相互隔离)
func BuildChannelKey(userID string, kind domain.ChannelKind, name string) string {
	return userID + "|" + strconv.Itoa(int(kind)) + "|" + strings.ToLower(strings.TrimSpace(name))
}

// NewAlertChannelsModel returns a model for the database table (返回 alert_channels 数据访问模型)
func NewAlertChannelsModel(conn *gorm.DB) AlertChannelsModel {
	return &customAlertChannelsModel{
		defaultAlertChannelsModel: newAlertChannelsModel(conn),
	}
}

// FindOneByUser returns the live channel matching (id, userID), or (nil, nil) when absent or owned by another user
// (按渠道 ID 与用户 ID 查询未软删渠道，跨用户或不存在一律返回 nil, nil)
func (m *customAlertChannelsModel) FindOneByUser(ctx context.Context, id, userID string) (*AlertChannels, error) {
	if id == "" || userID == "" {
		return nil, nil
	}
	return first[AlertChannels](m.conn.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID))
}

// ListActive returns all non-deleted alert channels ordered oldest first (返回全部未软删报警渠道)
func (m *customAlertChannelsModel) ListActive(ctx context.Context) ([]AlertChannels, error) {
	rows := make([]AlertChannels, 0)
	err := m.conn.WithContext(ctx).Order("created_at ASC, id ASC").Find(&rows).Error
	return rows, err
}

// ListByUser returns all non-deleted alert channels owned by userID ordered oldest first
// (按用户维度返回全部未软删报警渠道)
func (m *customAlertChannelsModel) ListByUser(ctx context.Context, userID string) ([]AlertChannels, error) {
	rows := make([]AlertChannels, 0)
	if userID == "" {
		return rows, nil
	}
	err := m.conn.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("created_at ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

// CountByUser counts non-deleted alert channels owned by userID for quota checks
// (统计用户当前未软删的报警渠道数，用于创建渠道配额校验)
func (m *customAlertChannelsModel) CountByUser(ctx context.Context, userID string) (int64, error) {
	if userID == "" {
		return 0, nil
	}
	var count int64
	err := m.conn.WithContext(ctx).
		Model(&AlertChannels{}).
		Where("user_id = ?", userID).
		Count(&count).Error
	return count, err
}

// ListByIDs returns live alert channels matching ids (按 ID 列表查询未软删报警渠道)
func (m *customAlertChannelsModel) ListByIDs(ctx context.Context, ids []string) ([]AlertChannels, error) {
	rows := make([]AlertChannels, 0)
	if len(ids) == 0 {
		return rows, nil
	}
	err := m.conn.WithContext(ctx).Where("id IN ?", ids).Order("created_at ASC, id ASC").Find(&rows).Error
	return rows, err
}

// ListByIDsAndUser returns live alert channels matching ids and owned by userID
// (按 ID 列表与用户归属查询未软删渠道，用于站点绑定渠道时防越权借用他人渠道)
func (m *customAlertChannelsModel) ListByIDsAndUser(ctx context.Context, ids []string, userID string) ([]AlertChannels, error) {
	rows := make([]AlertChannels, 0)
	if len(ids) == 0 || userID == "" {
		return rows, nil
	}
	err := m.conn.WithContext(ctx).
		Where("id IN ? AND user_id = ?", ids, userID).
		Order("created_at ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

// ListByIDsAndUserUnscoped returns alert channels matching ids and owned by userID including soft-deleted rows,
// so alert history responses can still display the channel name, kind, and masked target after deletion.
// (按 ID 列表与用户归属批量查询渠道，包含已软删记录，确保告警历史正常回显已删渠道的名称、类型与脱敏目标。)
func (m *customAlertChannelsModel) ListByIDsAndUserUnscoped(ctx context.Context, ids []string, userID string) ([]AlertChannels, error) {
	rows := make([]AlertChannels, 0)
	if len(ids) == 0 || userID == "" {
		return rows, nil
	}
	err := m.conn.WithContext(ctx).
		Unscoped().
		Where("id IN ? AND user_id = ?", ids, userID).
		Order("created_at ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

// FindEnabledByIDsAndUser returns live, enabled alert channels matching ids and owned by userID
// (按 ID 列表与用户归属查询已启用的报警渠道，供后台探测告警投递保证零串台)
func (m *customAlertChannelsModel) FindEnabledByIDsAndUser(ctx context.Context, ids []string, userID string) ([]AlertChannels, error) {
	rows := make([]AlertChannels, 0)
	if len(ids) == 0 || userID == "" {
		return rows, nil
	}
	err := m.conn.WithContext(ctx).
		Where("id IN ? AND user_id = ? AND enabled = ?", ids, userID, true).
		Order("created_at ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

// FindByUserKindAndName returns the live channel for (userID, kind, name), or (nil, nil) when absent
// (按用户、类型与名称查询未软删渠道，找不到返回 nil, nil)
func (m *customAlertChannelsModel) FindByUserKindAndName(ctx context.Context, userID string, kind domain.ChannelKind, name string) (*AlertChannels, error) {
	return first[AlertChannels](m.conn.WithContext(ctx).Where("channel_key = ?", BuildChannelKey(userID, kind, name)))
}

// ReviveOrInsert inserts a new alert channel or revives a soft-deleted row with the same channel_key.
// If a live channel already holds channel_key, returns ErrAlreadyExists without overwriting it
// (原子插入新渠道或复活同唯一键的软删旧行；若活跃渠道已存在则返回 ErrAlreadyExists 且不覆盖)
func (m *customAlertChannelsModel) ReviveOrInsert(ctx context.Context, data *AlertChannels) (*AlertChannels, error) {
	if data.ChannelKey == "" {
		data.ChannelKey = BuildChannelKey(data.UserId, data.Kind, data.Name)
	}
	if data.ConfigCipher == nil {
		data.ConfigCipher = []byte{}
	}

	res := m.conn.WithContext(ctx).
		Clauses(
			clause.OnConflict{
				Columns: []clause.Column{{Name: "channel_key"}},
				DoUpdates: clause.Assignments(map[string]any{
					"user_id":         gorm.Expr("EXCLUDED.user_id"),
					"kind":            gorm.Expr("EXCLUDED.kind"),
					"name":            gorm.Expr("EXCLUDED.name"),
					"config_cipher":   gorm.Expr("EXCLUDED.config_cipher"),
					"masked_target":   gorm.Expr("EXCLUDED.masked_target"),
					"has_secret":      gorm.Expr("EXCLUDED.has_secret"),
					"enabled":         gorm.Expr("EXCLUDED.enabled"),
					"last_test_at":    nil,
					"last_test_ok":    nil,
					"last_test_error": "",
					"updated_at":      gorm.Expr("now()"),
					"deleted_at":      nil,
				}),
				Where: clause.Where{
					Exprs: []clause.Expression{
						clause.Expr{SQL: "alert_channels.deleted_at IS NOT NULL"},
					},
				},
			},
			clause.Returning{},
		).
		Create(data)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrAlreadyExists
	}
	return data, nil
}

// UpdateFields updates the specified fields on a live alert channel.
// If channel_key changes and a previously soft-deleted tombstone row still holds the target channel_key,
// that tombstone's key is archived with a suffix instead of hard-deleting it so history stays intact
// (按需更新活跃渠道字段；若改名目标键被软删旧行占用，则改写旧行墓碑键归档，严禁硬删)
func (m *customAlertChannelsModel) UpdateFields(ctx context.Context, id string, fields AlertChannelUpdate) error {
	updates := map[string]any{
		"updated_at": gorm.Expr("now()"),
	}
	if fields.Name != nil {
		updates["name"] = *fields.Name
	}
	if fields.ChannelKey != nil {
		updates["channel_key"] = *fields.ChannelKey
	}
	if fields.ConfigCipher != nil {
		updates["config_cipher"] = fields.ConfigCipher
	}
	if fields.MaskedTarget != nil {
		updates["masked_target"] = *fields.MaskedTarget
	}
	if fields.HasSecret != nil {
		updates["has_secret"] = *fields.HasSecret
	}
	if fields.Enabled != nil {
		updates["enabled"] = *fields.Enabled
	}
	if len(updates) == 1 {
		return nil
	}
	if fields.ChannelKey == nil || *fields.ChannelKey == "" {
		return affected(m.conn.WithContext(ctx).Model(&AlertChannels{}).Where("id = ?", id).Updates(updates))
	}
	return m.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().
			Model(&AlertChannels{}).
			Where("channel_key = ? AND id <> ? AND deleted_at IS NOT NULL", *fields.ChannelKey, id).
			Updates(map[string]any{
				"channel_key": gorm.Expr("channel_key || '|archived:' || id"),
				"updated_at":  gorm.Expr("now()"),
			}).Error; err != nil {
			return err
		}
		return affected(tx.Model(&AlertChannels{}).Where("id = ?", id).Updates(updates))
	})
}

// UpdateTestResult records the latest test-alert delivery outcome on the channel (记录最近一次渠道测试发送结果)
func (m *customAlertChannelsModel) UpdateTestResult(ctx context.Context, id string, testedAt time.Time, ok bool, errMsg string) error {
	return affected(m.conn.WithContext(ctx).
		Model(&AlertChannels{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"last_test_at":    testedAt,
			"last_test_ok":    ok,
			"last_test_error": errMsg,
			"updated_at":      gorm.Expr("now()"),
		}))
}

// SoftDelete marks the alert channel as deleted via deleted_at; physical deletion is forbidden
// (通过 deleted_at 软删报警渠道，严禁物理硬删)
func (m *customAlertChannelsModel) SoftDelete(ctx context.Context, id string) error {
	return affected(m.conn.WithContext(ctx).Where("id = ?", id).Delete(&AlertChannels{}))
}

// SoftDeleteByUser soft-deletes the alert channel only if owned by userID; returns ErrConflict otherwise
// (按用户归属软删报警渠道，归属不符或已删除返回 ErrConflict)
func (m *customAlertChannelsModel) SoftDeleteByUser(ctx context.Context, id, userID string) error {
	if id == "" || userID == "" {
		return ErrConflict
	}
	return affected(m.conn.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&AlertChannels{}))
}
