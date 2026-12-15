package models

import (
	"context"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var _ AuthSessionsModel = (*customAuthSessionsModel)(nil)

type (
	// AuthSessionsModel is an interface to be customized, add more methods here,
	// and implement the added methods in customAuthSessionsModel.(AuthSessionsModel 是可扩展的数据访问接口，新增方法需由 customAuthSessionsModel 实现。)
	AuthSessionsModel interface {
		authSessionsModel
		FindByTokenHash(ctx context.Context, tokenHash []byte) (*AuthSessions, error)
		ListActiveByUser(ctx context.Context, userID string, now time.Time) ([]AuthSessions, error)
		FindActiveByIDAndUser(ctx context.Context, id, userID string, now time.Time) (*AuthSessions, error)
		RevokeByIDAndUser(ctx context.Context, id, userID string, revokedAt time.Time) (int64, error)
		RevokeOthersByUser(ctx context.Context, userID, keepSessionID string, revokedAt time.Time) ([][]byte, error)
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

// ListActiveByUser returns all non-deleted, non-revoked, unexpired sessions belonging to userID,
// ordered by most recently active first.
// (查询当前用户所有未软删、未吊销且未过期的活跃会话，按最近活跃时间倒序排列。)
func (m *customAuthSessionsModel) ListActiveByUser(ctx context.Context, userID string, now time.Time) ([]AuthSessions, error) {
	rows := make([]AuthSessions, 0)
	if userID == "" {
		return rows, nil
	}
	err := m.conn.WithContext(ctx).
		Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", userID, now).
		Order("COALESCE(last_seen_at, created_at) DESC, id DESC").
		Find(&rows).Error
	return rows, err
}

// FindActiveByIDAndUser returns the live, non-revoked, unexpired session matching (id, userID), or (nil, nil).
// (按会话 ID 与用户归属查询未软删、未吊销且未过期的活跃会话，不存在或越权返回 nil, nil。)
func (m *customAuthSessionsModel) FindActiveByIDAndUser(ctx context.Context, id, userID string, now time.Time) (*AuthSessions, error) {
	if id == "" || userID == "" {
		return nil, nil
	}
	return first[AuthSessions](m.conn.WithContext(ctx).
		Where("id = ? AND user_id = ? AND revoked_at IS NULL AND expires_at > ?", id, userID, now))
}

// RevokeOthersByUser conditionally revokes all live, non-revoked, unexpired sessions owned by userID
// except keepSessionID, returning the revoked token_hash slices so callers can immediately evict them
// from the auth cache after commit without touching naturally expired historical sessions.
// (条件批量吊销指定用户除当前会话外仍活跃未过期的全部会话，返回被吊销会话的 token_hash 列表供提交后清缓存；
// 已自然过期的历史会话不写入 revoked_at、不写无意义缓存墓碑，也不计入吊销数。)
func (m *customAuthSessionsModel) RevokeOthersByUser(ctx context.Context, userID, keepSessionID string, revokedAt time.Time) ([][]byte, error) {
	if userID == "" {
		return nil, nil
	}
	var revoked []AuthSessions
	q := m.conn.WithContext(ctx).
		Model(&revoked).
		Clauses(clause.Returning{
			Columns: []clause.Column{
				{Name: "token_hash"},
			},
		}).
		Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", userID, revokedAt)
	if keepSessionID != "" {
		q = q.Where("id <> ?", keepSessionID)
	}
	if err := q.Updates(map[string]any{
		"revoked_at": revokedAt,
		"updated_at": gorm.Expr("now()"),
	}).Error; err != nil {
		return nil, err
	}
	hashes := make([][]byte, 0, len(revoked))
	for _, s := range revoked {
		if len(s.TokenHash) > 0 {
			hashes = append(hashes, slices.Clone(s.TokenHash))
		}
	}
	return hashes, nil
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
