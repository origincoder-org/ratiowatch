package models

import (
	"context"
	"time"

	"gorm.io/gorm"
)

var _ AuthSessionsModel = (*customAuthSessionsModel)(nil)

type (
	// AuthSessionsModel is an interface to be customized, add more methods here,
	// and implement the added methods in customAuthSessionsModel.(AuthSessionsModel 是可扩展的数据访问接口，新增方法需由 customAuthSessionsModel 实现。)
	AuthSessionsModel interface {
		authSessionsModel
		FindByTokenHash(ctx context.Context, tokenHash []byte) (*AuthSessions, error)
		RevokeByIDAndUser(ctx context.Context, id, userID string, revokedAt time.Time) (int64, error)
		RevokeAllByUser(ctx context.Context, userID string, revokedAt time.Time) (int64, error)
		TouchLastSeen(ctx context.Context, id string, seenAt time.Time) (int64, error)
	}

	customAuthSessionsModel struct {
		*defaultAuthSessionsModel
	}
)

// NewAuthSessionsModel returns a model for the database table.(NewAuthSessionsModel 返回该表的数据访问模型。)
func NewAuthSessionsModel(conn *gorm.DB) AuthSessionsModel {
	return &customAuthSessionsModel{
		defaultAuthSessionsModel: newAuthSessionsModel(conn),
	}
}

// FindByTokenHash returns the live session matching tokenHash, or (nil, nil) when absent.
// (按令牌哈希查找未软删会话，不存在返回 nil, nil。)
func (m *customAuthSessionsModel) FindByTokenHash(ctx context.Context, tokenHash []byte) (*AuthSessions, error) {
	if len(tokenHash) == 0 {
		return nil, nil
	}
	return first[AuthSessions](m.conn.WithContext(ctx).Where("token_hash = ?", tokenHash))
}

// RevokeByIDAndUser conditionally revokes a single session owned by userID that has not yet been revoked.
// Returns the affected row count (1 on success, 0 if missing, foreign, or already revoked).
// (条件更新吊销指定用户所属的未吊销会话，返回影响行数，防止越权吊销或重复吊销。)
func (m *customAuthSessionsModel) RevokeByIDAndUser(ctx context.Context, id, userID string, revokedAt time.Time) (int64, error) {
	if id == "" || userID == "" {
		return 0, nil
	}
	res := m.conn.WithContext(ctx).
		Model(&AuthSessions{}).
		Where("id = ? AND user_id = ? AND revoked_at IS NULL", id, userID).
		Updates(map[string]any{
			"revoked_at": revokedAt,
			"updated_at": gorm.Expr("now()"),
		})
	return res.RowsAffected, res.Error
}

// RevokeAllByUser conditionally revokes all active sessions belonging to userID.
// (批量吊销指定用户的全部未吊销会话，用于账号停用或强制下线。)
func (m *customAuthSessionsModel) RevokeAllByUser(ctx context.Context, userID string, revokedAt time.Time) (int64, error) {
	if userID == "" {
		return 0, nil
	}
	res := m.conn.WithContext(ctx).
		Model(&AuthSessions{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Updates(map[string]any{
			"revoked_at": revokedAt,
			"updated_at": gorm.Expr("now()"),
		})
	return res.RowsAffected, res.Error
}

// TouchLastSeen conditionally updates last_seen_at for a live, non-revoked session and returns affected rows
// (0 means the session is missing, soft-deleted, or already revoked).
// (条件更新活跃未吊销会话的最近使用时间并返回影响行数，0 表示会话已吊销或不存在。)
func (m *customAuthSessionsModel) TouchLastSeen(ctx context.Context, id string, seenAt time.Time) (int64, error) {
	if id == "" {
		return 0, nil
	}
	res := m.conn.WithContext(ctx).
		Model(&AuthSessions{}).
		Where("id = ? AND revoked_at IS NULL", id).
		Updates(map[string]any{
			"last_seen_at": seenAt,
			"updated_at":   gorm.Expr("now()"),
		})
	return res.RowsAffected, res.Error
}
