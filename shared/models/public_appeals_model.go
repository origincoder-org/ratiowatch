package models

import (
	"context"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var _ PublicAppealsModel = (*customPublicAppealsModel)(nil)

type (
	// PublicAppealsModel defines queries and conditional status updates on public_appeals
	// (public_appeals 异议申诉单数据访问接口)
	PublicAppealsModel interface {
		publicAppealsModel
		ListByStatus(ctx context.Context, status *domain.PublicAppealStatus, page, size int) ([]PublicAppeals, int64, error)
		CountPending(ctx context.Context) (int64, error)
		HandlePending(ctx context.Context, id string, to domain.PublicAppealStatus, operatorID, note string, handledAt time.Time) (*PublicAppeals, error)
	}

	customPublicAppealsModel struct {
		*defaultPublicAppealsModel
	}
)

// NewPublicAppealsModel returns a model for public_appeals (返回 public_appeals 数据访问模型)
func NewPublicAppealsModel(conn *gorm.DB) PublicAppealsModel {
	return &customPublicAppealsModel{
		defaultPublicAppealsModel: newPublicAppealsModel(conn),
	}
}

// ListByStatus returns paginated appeals optionally filtered by status, newest first
// (按状态分页查询异议申诉单，最新在前)
func (m *customPublicAppealsModel) ListByStatus(ctx context.Context, status *domain.PublicAppealStatus, page, size int) ([]PublicAppeals, int64, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	q := m.conn.WithContext(ctx).Model(&PublicAppeals{})
	if status != nil && status.Valid() {
		q = q.Where("status = ?", *status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []PublicAppeals{}, 0, nil
	}
	rows := make([]PublicAppeals, 0, size)
	err := q.Order("created_at DESC, id ASC").Limit(size).Offset((page - 1) * size).Find(&rows).Error
	return rows, total, err
}

// CountPending counts pending (status = 10) appeals awaiting admin action (统计待处理申诉总数)
func (m *customPublicAppealsModel) CountPending(ctx context.Context) (int64, error) {
	var total int64
	err := m.conn.WithContext(ctx).
		Model(&PublicAppeals{}).
		Where("status = ?", domain.PublicAppealStatusPending).
		Count(&total).Error
	return total, err
}

// HandlePending conditionally transitions a pending (10) appeal to accepted (20) or rejected (30)
// (条件更新待处理申诉单至已采纳或已驳回，已被处理时返回 ErrConflict)
func (m *customPublicAppealsModel) HandlePending(ctx context.Context, id string, to domain.PublicAppealStatus, operatorID, note string, handledAt time.Time) (*PublicAppeals, error) {
	var updated PublicAppeals
	res := m.conn.WithContext(ctx).
		Model(&updated).
		Clauses(clause.Returning{}).
		Where("id = ? AND status = ?", id, domain.PublicAppealStatusPending).
		Updates(map[string]any{
			"status":      to,
			"handled_by":  operatorID,
			"handle_note": note,
			"handled_at":  handledAt,
			"updated_at":  gorm.Expr("now()"),
		})
	if err := affected(res); err != nil {
		return nil, err
	}
	return &updated, nil
}
