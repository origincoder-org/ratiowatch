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
		ListBySitePage(ctx context.Context, siteID string, q ProbeLogsSiteQuery) ([]ProbeLogs, int64, error)
		FindLatestBySite(ctx context.Context, siteID string) (*ProbeLogs, error)
	}

	// ProbeLogsSiteQuery carries filter and pagination options for one site's probe logs
	// (单站探测日志分页与结果筛选参数)
	ProbeLogsSiteQuery struct {
		Success  *bool
		Page     int
		PageSize int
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

// ListBySitePage returns a paginated slice of probe logs for siteID filtered optionally by success,
// ordered newest first. Callers must verify site ownership before invoking this method.
// (分页查询指定站点的探测日志，支持按成功/失败过滤，按时间倒序；调用方须先校验站点归属。)
func (m *customProbeLogsModel) ListBySitePage(ctx context.Context, siteID string, q ProbeLogsSiteQuery) ([]ProbeLogs, int64, error) {
	rows := make([]ProbeLogs, 0)
	if siteID == "" {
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

	base := m.conn.WithContext(ctx).Model(&ProbeLogs{}).Where("site_id = ?", siteID)
	if q.Success != nil {
		base = base.Where("success = ?", *q.Success)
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
		Order("created_at DESC, id DESC").
		Limit(pageSize).
		Offset(offset).
		Find(&rows).Error
	return rows, total, err
}

// FindLatestBySite returns the newest probe log for siteID, or (nil, nil) when none exists
// (查询单站最近一条探测日志，没有返回 nil, nil)
func (m *customProbeLogsModel) FindLatestBySite(ctx context.Context, siteID string) (*ProbeLogs, error) {
	return first[ProbeLogs](m.conn.WithContext(ctx).
		Where("site_id = ?", siteID).
		Order("created_at DESC, id DESC"))
}
