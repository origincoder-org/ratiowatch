package models

import (
	"context"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var _ PublicSnapshotsModel = (*customPublicSnapshotsModel)(nil)

type (
	// PublicSnapshotsModel defines queries on public_snapshots
	// (public_snapshots 单次免 Key 查价永久快照数据访问接口)
	PublicSnapshotsModel interface {
		publicSnapshotsModel
		InsertIgnoreConflict(ctx context.Context, data *PublicSnapshots) (bool, error)
		FindByShortID(ctx context.Context, shortID string) (*PublicSnapshots, error)
		FindRecentDuplicate(ctx context.Context, host, ratioPath, groupsHash string, since time.Time) (*PublicSnapshots, error)
		ListIndexableForSitemap(ctx context.Context, limit, offset int) ([]PublicSnapshots, error)
		CountIndexableForSitemap(ctx context.Context) (int64, error)
		CountInRange(ctx context.Context, start, end time.Time) (int64, error)
	}

	customPublicSnapshotsModel struct {
		*defaultPublicSnapshotsModel
	}
)

// NewPublicSnapshotsModel returns a model for public_snapshots (返回 public_snapshots 数据访问模型)
func NewPublicSnapshotsModel(conn *gorm.DB) PublicSnapshotsModel {
	return &customPublicSnapshotsModel{
		defaultPublicSnapshotsModel: newPublicSnapshotsModel(conn),
	}
}

// InsertIgnoreConflict inserts a snapshot while ignoring short_id conflicts so callers inside
// a PostgreSQL transaction can safely retry short code generation without triggering 25P02.
// (冲突静默忽略写入公开快照，供 PG 事务内安全重试短码生成，杜绝触发 25P02 事务中止。)
func (m *customPublicSnapshotsModel) InsertIgnoreConflict(ctx context.Context, data *PublicSnapshots) (bool, error) {
	res := m.conn.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "short_id"}},
			DoNothing: true,
		}).
		Create(data)
	return res.RowsAffected == 1, res.Error
}

// FindByShortID returns the live snapshot matching shortID, or (nil, nil)
// (按 8 位短码查询公开快照，找不到返回 nil, nil)
func (m *customPublicSnapshotsModel) FindByShortID(ctx context.Context, shortID string) (*PublicSnapshots, error) {
	return first[PublicSnapshots](m.conn.WithContext(ctx).Where("short_id = ?", shortID))
}

// FindRecentDuplicate returns the newest successful snapshot matching (host, ratioPath, groupsHash) created since `since`
// (查询 10 分钟去重窗口内同域名、同路径且分组哈希一致的成功公开快照)
func (m *customPublicSnapshotsModel) FindRecentDuplicate(ctx context.Context, host, ratioPath, groupsHash string, since time.Time) (*PublicSnapshots, error) {
	return first[PublicSnapshots](m.conn.WithContext(ctx).
		Where("host = ? AND ratio_path = ? AND groups_hash = ? AND status = ? AND created_at >= ?",
			host, ratioPath, groupsHash, domain.PublicSnapshotStatusSuccess, since).
		Order("created_at DESC"))
}

// ListIndexableForSitemap returns successful non-empty snapshots whose parent site and host are not soft-blocked
// (查询允许进入动态 sitemap 的成功非空快照，排除关联站点或同域名任一路经已软屏蔽的记录)
func (m *customPublicSnapshotsModel) ListIndexableForSitemap(ctx context.Context, limit, offset int) ([]PublicSnapshots, error) {
	rows := make([]PublicSnapshots, 0)
	q := m.conn.WithContext(ctx).
		Table("public_snapshots AS s").
		Select("s.*").
		Joins("LEFT JOIN public_sites AS ps ON ps.id = s.public_site_id AND ps.deleted_at IS NULL").
		Where("s.deleted_at IS NULL AND s.status = ? AND s.group_count >= 1 AND (ps.id IS NULL OR ps.status <> ?) AND NOT EXISTS (SELECT 1 FROM public_sites b WHERE b.host = s.host AND b.deleted_at IS NULL AND b.status = ?)",
			domain.PublicSnapshotStatusSuccess,
			domain.PublicSiteStatusBlocked,
			domain.PublicSiteStatusBlocked,
		).
		Order("s.created_at DESC, s.id ASC")
	if limit > 0 {
		q = q.Limit(limit)
	}
	if offset > 0 {
		q = q.Offset(offset)
	}
	err := q.Find(&rows).Error
	return rows, err
}

// CountIndexableForSitemap counts indexable snapshots whose parent site and host are not soft-blocked
// (统计允许进入动态 sitemap 的公开快照总数，排除同域名下任一路经已软屏蔽的记录)
func (m *customPublicSnapshotsModel) CountIndexableForSitemap(ctx context.Context) (int64, error) {
	var total int64
	err := m.conn.WithContext(ctx).
		Table("public_snapshots AS s").
		Joins("LEFT JOIN public_sites AS ps ON ps.id = s.public_site_id AND ps.deleted_at IS NULL").
		Where("s.deleted_at IS NULL AND s.status = ? AND s.group_count >= 1 AND (ps.id IS NULL OR ps.status <> ?) AND NOT EXISTS (SELECT 1 FROM public_sites b WHERE b.host = s.host AND b.deleted_at IS NULL AND b.status = ?)",
			domain.PublicSnapshotStatusSuccess,
			domain.PublicSiteStatusBlocked,
			domain.PublicSiteStatusBlocked,
		).
		Count(&total).Error
	return total, err
}

// CountInRange counts successful snapshots probed within [start, end) for monthly report aggregation
// (统计指定时间区间内成功的公开快照数，用于月报汇总)
func (m *customPublicSnapshotsModel) CountInRange(ctx context.Context, start, end time.Time) (int64, error) {
	var total int64
	err := m.conn.WithContext(ctx).
		Model(&PublicSnapshots{}).
		Where("status = ? AND probed_at >= ? AND probed_at < ?", domain.PublicSnapshotStatusSuccess, start, end).
		Count(&total).Error
	return total, err
}
