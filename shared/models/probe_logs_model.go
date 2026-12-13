package models

import (
	"context"

	"gorm.io/gorm"
)

var _ ProbeLogsModel = (*customProbeLogsModel)(nil)

type (
	// ProbeLogsModel exposes append-only inserts and read-only queries; probe logs are permanently retained
	// (提供只追加写入与只读查询，探测排查日志永久保留、不提供删除方法)
	ProbeLogsModel interface {
		probeLogsModel
		ListBySite(ctx context.Context, siteID string, limit int) ([]ProbeLogs, error)
		FindLatestBySite(ctx context.Context, siteID string) (*ProbeLogs, error)
	}

	customProbeLogsModel struct {
		*defaultProbeLogsModel
	}
)

// NewProbeLogsModel returns a model for the database table (返回 probe_logs 数据访问模型)
func NewProbeLogsModel(conn *gorm.DB) ProbeLogsModel {
	return &customProbeLogsModel{
		defaultProbeLogsModel: newProbeLogsModel(conn),
	}
}

// ListBySite returns recent probe logs for siteID newest first (按时间倒序查询单站近期探测日志)
func (m *customProbeLogsModel) ListBySite(ctx context.Context, siteID string, limit int) ([]ProbeLogs, error) {
	if limit <= 0 {
		limit = 50
	}
	rows := make([]ProbeLogs, 0)
	err := m.conn.WithContext(ctx).
		Where("site_id = ?", siteID).
		Order("created_at DESC, id DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

// FindLatestBySite returns the newest probe log for siteID, or (nil, nil) when none exists
// (查询单站最近一条探测日志，没有返回 nil, nil)
func (m *customProbeLogsModel) FindLatestBySite(ctx context.Context, siteID string) (*ProbeLogs, error) {
	return first[ProbeLogs](m.conn.WithContext(ctx).
		Where("site_id = ?", siteID).
		Order("created_at DESC, id DESC"))
}
