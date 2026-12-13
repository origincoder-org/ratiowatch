package models

import (
	"context"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var _ FollowedGroupsModel = (*customFollowedGroupsModel)(nil)

type (
	// FollowedGroupsModel is an interface to be customized, add more methods here,
	// and implement the added methods in customFollowedGroupsModel (FollowedGroupsModel 是可扩展的数据访问接口，新增方法需由 customFollowedGroupsModel 实现)
	FollowedGroupsModel interface {
		followedGroupsModel
		ListBySiteID(ctx context.Context, siteID string) ([]FollowedGroups, error)
		ListBySiteAndUser(ctx context.Context, siteID, userID string) ([]FollowedGroups, error)
		ListByUser(ctx context.Context, userID string) ([]FollowedGroups, error)
		ListAllActive(ctx context.Context) ([]FollowedGroups, error)
		FindBySiteAndKey(ctx context.Context, siteID, groupKey string) (*FollowedGroups, error)
		FindBySiteUserAndKey(ctx context.Context, siteID, userID, groupKey string) (*FollowedGroups, error)
		UpsertRevive(ctx context.Context, rows []*FollowedGroups) error
		UpdateDisplayName(ctx context.Context, id, displayName, previousName string) error
		UpdateThreshold(ctx context.Context, id, siteID, userID string, thresholdMicros *int64) error
		MarkMissing(ctx context.Context, id string) (bool, error)
		MarkActive(ctx context.Context, id string) (bool, error)
		RebindKey(ctx context.Context, id, siteID, newGroupKey, newDisplayName, previousName string) error
		SoftDeleteByIDs(ctx context.Context, siteID string, ids []string) error
		SoftDeleteBySiteID(ctx context.Context, siteID string) error
	}

	customFollowedGroupsModel struct {
		*defaultFollowedGroupsModel
	}
)

// FollowedGroupUniqueKey builds the single-column unique key combining site ID and group key
// (构造单列唯一键 site_id|group_key)
func FollowedGroupUniqueKey(siteID, groupKey string) string {
	return siteID + "|" + groupKey
}

// NewFollowedGroupsModel returns a model for the database table (返回 followed_groups 数据访问模型)
func NewFollowedGroupsModel(conn *gorm.DB) FollowedGroupsModel {
	return &customFollowedGroupsModel{
		defaultFollowedGroupsModel: newFollowedGroupsModel(conn),
	}
}

// ListBySiteID returns all non-deleted followed groups of siteID (返回指定站点下全部未软删关注分组)
func (m *customFollowedGroupsModel) ListBySiteID(ctx context.Context, siteID string) ([]FollowedGroups, error) {
	rows := make([]FollowedGroups, 0)
	err := m.conn.WithContext(ctx).
		Where("site_id = ?", siteID).
		Order("created_at ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

// ListBySiteAndUser returns all non-deleted followed groups for (siteID, userID)
// (按站点与用户维度查询未软删关注分组)
func (m *customFollowedGroupsModel) ListBySiteAndUser(ctx context.Context, siteID, userID string) ([]FollowedGroups, error) {
	rows := make([]FollowedGroups, 0)
	if siteID == "" || userID == "" {
		return rows, nil
	}
	err := m.conn.WithContext(ctx).
		Where("site_id = ? AND user_id = ?", siteID, userID).
		Order("created_at ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

// ListByUser returns all non-deleted followed groups owned by userID across all sites
// (按用户维度返回全部未软删关注分组，含已消失状态)
func (m *customFollowedGroupsModel) ListByUser(ctx context.Context, userID string) ([]FollowedGroups, error) {
	rows := make([]FollowedGroups, 0)
	if userID == "" {
		return rows, nil
	}
	err := m.conn.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("site_id ASC, created_at ASC, id ASC").
		Find(&rows).Error
	return rows, err
}

// ListAllActive returns all non-deleted followed groups across all sites, including missing ones for UI rebind
// (返回全部未软删关注分组，含已消失状态供页面展示与一键改绑)
func (m *customFollowedGroupsModel) ListAllActive(ctx context.Context) ([]FollowedGroups, error) {
	rows := make([]FollowedGroups, 0)
	err := m.conn.WithContext(ctx).Order("site_id ASC, created_at ASC, id ASC").Find(&rows).Error
	return rows, err
}

// FindBySiteAndKey returns the live followed group for (siteID, groupKey), or (nil, nil) when absent
// (按站点与分组键查询未软删关注分组，找不到返回 nil, nil)
func (m *customFollowedGroupsModel) FindBySiteAndKey(ctx context.Context, siteID, groupKey string) (*FollowedGroups, error) {
	return first[FollowedGroups](m.conn.WithContext(ctx).Where("group_unique_key = ?", FollowedGroupUniqueKey(siteID, groupKey)))
}

// FindBySiteUserAndKey returns the live followed group for (siteID, userID, groupKey), or (nil, nil)
// (按站点、用户与分组键查询未软删关注分组，跨用户或不存在返回 nil, nil)
func (m *customFollowedGroupsModel) FindBySiteUserAndKey(ctx context.Context, siteID, userID, groupKey string) (*FollowedGroups, error) {
	if siteID == "" || userID == "" || groupKey == "" {
		return nil, nil
	}
	return first[FollowedGroups](m.conn.WithContext(ctx).Where("group_unique_key = ? AND user_id = ?", FollowedGroupUniqueKey(siteID, groupKey), userID))
}

// UpsertRevive inserts followed groups or revives soft-deleted rows with the same unique key to Active status
// (插入关注分组或复活同唯一键的软删旧行并置为正常状态，同时更新用户归属与上限阈值)
func (m *customFollowedGroupsModel) UpsertRevive(ctx context.Context, rows []*FollowedGroups) error {
	if len(rows) == 0 {
		return nil
	}
	for _, r := range rows {
		if r.GroupUniqueKey == "" {
			r.GroupUniqueKey = FollowedGroupUniqueKey(r.SiteId, r.GroupKey)
		}
		if r.Status == 0 {
			r.Status = domain.GroupStatusActive
		}
	}
	return m.conn.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "group_unique_key"}},
			DoUpdates: clause.Assignments(map[string]any{
				"user_id":                gorm.Expr("EXCLUDED.user_id"),
				"upstream_group_id":      gorm.Expr("EXCLUDED.upstream_group_id"),
				"display_name":           gorm.Expr("EXCLUDED.display_name"),
				"previous_name":          gorm.Expr("CASE WHEN followed_groups.deleted_at IS NOT NULL THEN EXCLUDED.previous_name ELSE followed_groups.previous_name END"),
				"status":                 domain.GroupStatusActive,
				"alert_threshold_micros": gorm.Expr("EXCLUDED.alert_threshold_micros"),
				"updated_at":             gorm.Expr("now()"),
				"deleted_at":             nil,
			}),
		}).
		Create(rows).Error
}

// UpdateThreshold updates alert_threshold_micros (nil clears it) on a live followed group owned by userID
// (更新指定用户关注分组的上限阈值，传 nil 清空)
func (m *customFollowedGroupsModel) UpdateThreshold(ctx context.Context, id, siteID, userID string, thresholdMicros *int64) error {
	if id == "" || siteID == "" || userID == "" {
		return ErrConflict
	}
	return affected(m.conn.WithContext(ctx).
		Model(&FollowedGroups{}).
		Where("id = ? AND site_id = ? AND user_id = ?", id, siteID, userID).
		Updates(map[string]any{
			"alert_threshold_micros": thresholdMicros,
			"updated_at":             gorm.Expr("now()"),
		}))
}

// UpdateDisplayName updates the current display name and records the previous name after a sub2api rename
// (更新展示名称并记录改名前的原名，用于 sub2api 改名跟踪)
func (m *customFollowedGroupsModel) UpdateDisplayName(ctx context.Context, id, displayName, previousName string) error {
	return affected(m.conn.WithContext(ctx).
		Model(&FollowedGroups{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"display_name":  displayName,
			"previous_name": previousName,
			"updated_at":    gorm.Expr("now()"),
		}))
}

// MarkMissing conditionally transitions a group from Active to Missing and returns true only to the winning caller
// (条件更新将分组从正常迁至已消失，仅抢到 1 行的调用返回 true，天然防重复告警)
func (m *customFollowedGroupsModel) MarkMissing(ctx context.Context, id string) (bool, error) {
	res := m.conn.WithContext(ctx).
		Model(&FollowedGroups{}).
		Where("id = ? AND status = ? AND deleted_at IS NULL", id, domain.GroupStatusActive).
		Updates(map[string]any{
			"status":     domain.GroupStatusMissing,
			"updated_at": gorm.Expr("now()"),
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// MarkActive conditionally transitions a group from Missing back to Active
// (条件更新将已消失分组恢复为正常状态)
func (m *customFollowedGroupsModel) MarkActive(ctx context.Context, id string) (bool, error) {
	res := m.conn.WithContext(ctx).
		Model(&FollowedGroups{}).
		Where("id = ? AND status = ? AND deleted_at IS NULL", id, domain.GroupStatusMissing).
		Updates(map[string]any{
			"status":     domain.GroupStatusActive,
			"updated_at": gorm.Expr("now()"),
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// RebindKey atomically rebinds a Missing newapi group to a new group_key inside a transaction.
// If a previously soft-deleted row still occupies the target unique key, its unique key is suffixed with
// a tombstone marker instead of hard-deleting it so history stays intact and the unique index does not collide
// (在事务内将已消失分组改绑到新键；若目标唯一键曾被软删旧行占用，则改写旧行墓碑键以保留历史并避免唯一冲突，严禁物理硬删)
func (m *customFollowedGroupsModel) RebindKey(ctx context.Context, id, siteID, newGroupKey, newDisplayName, previousName string) error {
	targetUniqueKey := FollowedGroupUniqueKey(siteID, newGroupKey)
	return m.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().
			Model(&FollowedGroups{}).
			Where("group_unique_key = ? AND deleted_at IS NOT NULL", targetUniqueKey).
			Updates(map[string]any{
				"group_unique_key": gorm.Expr("group_unique_key || '|rebound:' || id"),
				"updated_at":       gorm.Expr("now()"),
			}).Error; err != nil {
			return err
		}
		return affected(tx.Model(&FollowedGroups{}).
			Where("id = ? AND site_id = ? AND status = ? AND deleted_at IS NULL", id, siteID, domain.GroupStatusMissing).
			Updates(map[string]any{
				"group_key":        newGroupKey,
				"group_unique_key": targetUniqueKey,
				"display_name":     newDisplayName,
				"previous_name":    previousName,
				"status":           domain.GroupStatusActive,
				"updated_at":       gorm.Expr("now()"),
			}))
	})
}

// SoftDeleteByIDs soft-deletes the specified followed groups belonging to siteID
// (按站点与 ID 列表软删关注分组)
func (m *customFollowedGroupsModel) SoftDeleteByIDs(ctx context.Context, siteID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	return m.conn.WithContext(ctx).
		Where("site_id = ? AND id IN ?", siteID, ids).
		Delete(&FollowedGroups{}).Error
}

// SoftDeleteBySiteID soft-deletes all followed groups belonging to siteID when a site is unfollowed
// (取消关注站点时同步软删旗下全部关注分组)
func (m *customFollowedGroupsModel) SoftDeleteBySiteID(ctx context.Context, siteID string) error {
	return m.conn.WithContext(ctx).
		Where("site_id = ?", siteID).
		Delete(&FollowedGroups{}).Error
}
