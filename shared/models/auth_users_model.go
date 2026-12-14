package models

import (
	"context"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"gorm.io/gorm"
)

var _ AuthUsersModel = (*customAuthUsersModel)(nil)

type (
	// AuthUsersModel is an interface to be customized, add more methods here,
	// and implement the added methods in customAuthUsersModel.(AuthUsersModel 是可扩展的数据访问接口，新增方法需由 customAuthUsersModel 实现。)
	AuthUsersModel interface {
		authUsersModel
		FindByEmail(ctx context.Context, email string) (*AuthUsers, error)
		FindByEmailUnscoped(ctx context.Context, email string) (*AuthUsers, error)
		CountAll(ctx context.Context) (int64, error)
		UpdateStatus(ctx context.Context, id string, from, to domain.UserStatus) error
		UpdateRole(ctx context.Context, id string, from, to domain.UserRole) error
		PromoteAndActivate(ctx context.Context, id string, fromRole domain.UserRole, fromStatus domain.UserStatus) error
		RestoreBootstrapAdmin(ctx context.Context, id, passwordHash, name string) error
		UpdateProfile(ctx context.Context, id string, fields AuthUserProfileUpdate) error
		UpdatePasswordHash(ctx context.Context, id, passwordHash string) error
	}

	customAuthUsersModel struct {
		*defaultAuthUsersModel
	}

	// AuthUserProfileUpdate carries optional self-service profile fields (用户自助资料可选更新字段)
	AuthUserProfileUpdate struct {
		Name       *string
		NotifyLang *string
	}
)

// NewAuthUsersModel returns a model for the database table.(NewAuthUsersModel 返回该表的数据访问模型。)
func NewAuthUsersModel(conn *gorm.DB) AuthUsersModel {
	return &customAuthUsersModel{
		defaultAuthUsersModel: newAuthUsersModel(conn),
	}
}

// FindByEmail returns the live user with the normalized email, (nil, nil) when none
// (按规范化邮箱取未删除的用户，没有返回 nil, nil)
func (m *customAuthUsersModel) FindByEmail(ctx context.Context, email string) (*AuthUsers, error) {
	return first[AuthUsers](m.conn.WithContext(ctx).Where("email = ?", email))
}

// FindByEmailUnscoped returns the user with the normalized email including soft-deleted rows,
// or (nil, nil) when none exists (按规范化邮箱取用户，包含软删记录；没有返回 nil, nil)
func (m *customAuthUsersModel) FindByEmailUnscoped(ctx context.Context, email string) (*AuthUsers, error) {
	return first[AuthUsers](m.conn.WithContext(ctx).Unscoped().Where("email = ?", email))
}

// CountAll returns the total number of user rows (including soft-deleted ones).
// (统计全部用户记录数，含软删记录。)
func (m *customAuthUsersModel) CountAll(ctx context.Context) (int64, error) {
	var total int64
	err := m.conn.WithContext(ctx).Unscoped().Model(&AuthUsers{}).Count(&total).Error
	return total, err
}

// UpdateStatus moves the status from one value to another; ErrConflict when the row is gone
// or no longer holds from (状态从旧值改到新值；行不存在或已不是旧值返回 ErrConflict)
func (m *customAuthUsersModel) UpdateStatus(ctx context.Context, id string, from, to domain.UserStatus) error {
	return affected(m.conn.WithContext(ctx).Model(&AuthUsers{}).
		Where("id = ? AND status = ?", id, from).
		Updates(map[string]any{"status": to}))
}

// UpdateRole moves the user's role from one value to another; ErrConflict when the row is gone
// or no longer holds from (条件更新用户角色；行不存在或已不是旧值返回 ErrConflict)
func (m *customAuthUsersModel) UpdateRole(ctx context.Context, id string, from, to domain.UserRole) error {
	return affected(m.conn.WithContext(ctx).Model(&AuthUsers{}).
		Where("id = ? AND role = ?", id, from).
		Updates(map[string]any{"role": to}))
}

// PromoteAndActivate conditionally promotes a live user to active administrator while preserving
// its existing password hash and display name; returns ErrConflict when preconditions no longer hold
// (条件更新存活用户为启用态管理员，保留原密码与昵称；前提不再成立时返回 ErrConflict)
func (m *customAuthUsersModel) PromoteAndActivate(ctx context.Context, id string, fromRole domain.UserRole, fromStatus domain.UserStatus) error {
	return affected(m.conn.WithContext(ctx).Model(&AuthUsers{}).
		Where("id = ? AND role = ? AND status = ?", id, fromRole, fromStatus).
		Updates(map[string]any{
			"role":   domain.UserRoleAdmin,
			"status": domain.UserActive,
		}))
}

// RestoreBootstrapAdmin conditionally resurrects a soft-deleted user as an active administrator
// with a fresh password hash and display name; returns ErrConflict when the row is not soft-deleted
// (条件复活软删账号为启用态管理员并写入新密码哈希与显示名；行未软删或不存在时返回 ErrConflict)
func (m *customAuthUsersModel) RestoreBootstrapAdmin(ctx context.Context, id, passwordHash, name string) error {
	return affected(m.conn.WithContext(ctx).Unscoped().Model(&AuthUsers{}).
		Where("id = ? AND deleted_at IS NOT NULL", id).
		Updates(map[string]any{
			"deleted_at":    nil,
			"role":          domain.UserRoleAdmin,
			"status":        domain.UserActive,
			"password_hash": passwordHash,
			"name":          name,
		}))
}

// UpdateProfile conditionally updates mutable self-service profile fields for an active user;
// returns ErrConflict when the user is missing, soft-deleted, or no longer active
// (条件更新启用态用户的昵称与通知语言偏好；账号不存在、已软删或已停用返回 ErrConflict)
func (m *customAuthUsersModel) UpdateProfile(ctx context.Context, id string, fields AuthUserProfileUpdate) error {
	if id == "" {
		return ErrConflict
	}
	updates := map[string]any{
		"updated_at": gorm.Expr("now()"),
	}
	if fields.Name != nil {
		updates["name"] = *fields.Name
	}
	if fields.NotifyLang != nil {
		updates["notify_lang"] = *fields.NotifyLang
	}
	if len(updates) == 1 {
		return nil
	}
	return affected(m.conn.WithContext(ctx).Model(&AuthUsers{}).
		Where("id = ? AND status = ?", id, domain.UserActive).
		Updates(updates))
}

// UpdatePasswordHash conditionally replaces password_hash for an active user;
// returns ErrConflict when the user is missing, soft-deleted, or disabled
// (条件更新启用态用户的密码哈希；账号不存在、已软删或已停用返回 ErrConflict)
func (m *customAuthUsersModel) UpdatePasswordHash(ctx context.Context, id, passwordHash string) error {
	if id == "" || passwordHash == "" {
		return ErrConflict
	}
	return affected(m.conn.WithContext(ctx).Model(&AuthUsers{}).
		Where("id = ? AND status = ?", id, domain.UserActive).
		Updates(map[string]any{
			"password_hash": passwordHash,
			"updated_at":    gorm.Expr("now()"),
		}))
}
