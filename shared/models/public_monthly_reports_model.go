package models

import (
	"context"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var _ PublicMonthlyReportsModel = (*customPublicMonthlyReportsModel)(nil)

type (
	// PublicMonthlyReportsModel defines queries and status transitions on public_monthly_reports
	// (public_monthly_reports 月度观察报告数据访问接口)
	PublicMonthlyReportsModel interface {
		publicMonthlyReportsModel
		FindByMonthKey(ctx context.Context, monthKey string) (*PublicMonthlyReports, error)
		FindPublishedByMonthKey(ctx context.Context, monthKey string) (*PublicMonthlyReports, error)
		UpsertDraft(ctx context.Context, data *PublicMonthlyReports) (*PublicMonthlyReports, error)
		UpdateStatus(ctx context.Context, monthKey string, from, to domain.PublicReportStatus, publishedAt *time.Time) (*PublicMonthlyReports, error)
		ListPublished(ctx context.Context) ([]PublicMonthlyReports, error)
		ListAll(ctx context.Context) ([]PublicMonthlyReports, error)
	}

	customPublicMonthlyReportsModel struct {
		*defaultPublicMonthlyReportsModel
	}
)

// NewPublicMonthlyReportsModel returns a model for public_monthly_reports
// (返回 public_monthly_reports 数据访问模型)
func NewPublicMonthlyReportsModel(conn *gorm.DB) PublicMonthlyReportsModel {
	return &customPublicMonthlyReportsModel{
		defaultPublicMonthlyReportsModel: newPublicMonthlyReportsModel(conn),
	}
}

// FindByMonthKey returns the live monthly report for monthKey, or (nil, nil)
// (按月份键查询未软删月报，找不到返回 nil, nil)
func (m *customPublicMonthlyReportsModel) FindByMonthKey(ctx context.Context, monthKey string) (*PublicMonthlyReports, error) {
	return first[PublicMonthlyReports](m.conn.WithContext(ctx).Where("month_key = ?", monthKey))
}

// FindPublishedByMonthKey returns the published (status = 20) monthly report for monthKey, or (nil, nil)
// (按月份键查询已发布月报，草稿或不存在均返回 nil, nil)
func (m *customPublicMonthlyReportsModel) FindPublishedByMonthKey(ctx context.Context, monthKey string) (*PublicMonthlyReports, error) {
	return first[PublicMonthlyReports](m.conn.WithContext(ctx).
		Where("month_key = ? AND status = ?", monthKey, domain.PublicReportStatusPublished))
}

// UpsertDraft inserts a new monthly report or refreshes its metrics while preserving its existing publish status
// unless reviving a soft-deleted row (which resets to draft)
// (生成或刷新指定月份的月报统计指标；已发布行刷新指标不降回草稿，软删旧行复活为草稿)
func (m *customPublicMonthlyReportsModel) UpsertDraft(ctx context.Context, data *PublicMonthlyReports) (*PublicMonthlyReports, error) {
	if data.Status == 0 {
		data.Status = domain.PublicReportStatusDraft
	}
	if data.MetricsJson == "" {
		data.MetricsJson = "{}"
	}
	res := m.conn.WithContext(ctx).
		Clauses(
			clause.OnConflict{
				Columns: []clause.Column{{Name: "month_key"}},
				DoUpdates: clause.Assignments(map[string]any{
					"status":               gorm.Expr("CASE WHEN public_monthly_reports.deleted_at IS NOT NULL THEN ? ELSE public_monthly_reports.status END", domain.PublicReportStatusDraft),
					"observed_site_count":  gorm.Expr("EXCLUDED.observed_site_count"),
					"total_snapshot_count": gorm.Expr("EXCLUDED.total_snapshot_count"),
					"zero_hike_site_count": gorm.Expr("EXCLUDED.zero_hike_site_count"),
					"hike_event_count":     gorm.Expr("EXCLUDED.hike_event_count"),
					"drop_event_count":     gorm.Expr("EXCLUDED.drop_event_count"),
					"rename_event_count":   gorm.Expr("EXCLUDED.rename_event_count"),
					"remove_event_count":   gorm.Expr("EXCLUDED.remove_event_count"),
					"max_hike_bps":         gorm.Expr("EXCLUDED.max_hike_bps"),
					"summary_zh":           gorm.Expr("EXCLUDED.summary_zh"),
					"summary_en":           gorm.Expr("EXCLUDED.summary_en"),
					"metrics_json":         gorm.Expr("EXCLUDED.metrics_json"),
					"updated_at":           gorm.Expr("now()"),
					"deleted_at":           nil,
				}),
			},
			clause.Returning{},
		).
		Create(data)
	if res.Error != nil {
		return nil, res.Error
	}
	return data, nil
}

// UpdateStatus conditionally transitions a monthly report between draft (10) and published (20)
// (条件更新月报状态：草稿 <-> 已发布，冲突返回 ErrConflict)
func (m *customPublicMonthlyReportsModel) UpdateStatus(ctx context.Context, monthKey string, from, to domain.PublicReportStatus, publishedAt *time.Time) (*PublicMonthlyReports, error) {
	updates := map[string]any{
		"status":     to,
		"updated_at": gorm.Expr("now()"),
	}
	if to == domain.PublicReportStatusPublished && publishedAt != nil {
		updates["published_at"] = *publishedAt
	}
	var updated PublicMonthlyReports
	res := m.conn.WithContext(ctx).
		Model(&updated).
		Clauses(clause.Returning{}).
		Where("month_key = ? AND status = ?", monthKey, from).
		Updates(updates)
	if err := affected(res); err != nil {
		return nil, err
	}
	return &updated, nil
}

// ListPublished returns all published (status = 20) monthly reports ordered newest month first
// (按月份降序返回全部已发布月报)
func (m *customPublicMonthlyReportsModel) ListPublished(ctx context.Context) ([]PublicMonthlyReports, error) {
	rows := make([]PublicMonthlyReports, 0)
	err := m.conn.WithContext(ctx).
		Where("status = ?", domain.PublicReportStatusPublished).
		Order("month_key DESC").
		Find(&rows).Error
	return rows, err
}

// ListAll returns all live monthly reports (draft + published) ordered newest month first for admin view
// (按月份降序返回全部月报供管理员后台管理)
func (m *customPublicMonthlyReportsModel) ListAll(ctx context.Context) ([]PublicMonthlyReports, error) {
	rows := make([]PublicMonthlyReports, 0)
	err := m.conn.WithContext(ctx).
		Order("month_key DESC").
		Find(&rows).Error
	return rows, err
}
