package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/origincoder-org/ratiowatch/shared/authx"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

const (
	defaultBootstrapAdminName = "Admin"

	// BootstrapAdminAction constants describe the idempotent outcome of EnsureBootstrapAdmin
	// (启动默认管理员引导的幂等执行结果常量)
	BootstrapActionSkipped   = "skipped"
	BootstrapActionCreated   = "created"
	BootstrapActionPromoted  = "promoted"
	BootstrapActionRestored  = "restored"
	BootstrapActionUnchanged = "unchanged"
)

// BootstrapAdminInput carries optional startup administrator credentials from config/env
// (启动配置或环境变量传入的可选默认管理员引导参数)
type BootstrapAdminInput struct {
	Email    string // Raw admin email; trimmed and normalized to lowercase (默认管理员原始邮箱，去空白并规范化为小写)
	Password string // Raw initial password, 8..72 valid UTF-8 bytes; never trimmed or logged (初始明文密码，8..72 字节合法 UTF-8，不裁剪首尾空格且严禁记日志)
	Name     string // Optional display name, <= 64 runes; defaults to "Admin" when blank (可选显示名，不超过 64 字符；留空默认 "Admin")
}

// BootstrapAdminResult reports what EnsureBootstrapAdmin did for observability and testing
// (默认管理员引导结果，便于日志记录与测试断言)
type BootstrapAdminResult struct {
	Action string // skipped / created / promoted / restored / unchanged (执行结果动作)
	UserID string // Created, updated, or existing admin user ID; empty when skipped (创建、更新或已存在的管理员用户 ID；跳过时为空)
}

// EnsureBootstrapAdmin idempotently ensures the configured startup administrator exists and is active.
// Existing live accounts keep their original password hash (strategy A: promote/activate only, never overwrite password).
// Soft-deleted accounts with the same email are resurrected with the configured password hash and display name.
// (幂等确保启动配置的默认管理员存在且处于启用态：已有未软删账号按方案 A 仅提权/激活且保留原密码，软删账号则复活并写入新密码与昵称。)
func (s *Service) EnsureBootstrapAdmin(ctx context.Context, in BootstrapAdminInput) (BootstrapAdminResult, error) {
	trimmedEmail := strings.TrimSpace(in.Email)
	if trimmedEmail == "" && in.Password == "" {
		return BootstrapAdminResult{Action: BootstrapActionSkipped}, nil
	}
	if trimmedEmail == "" {
		return BootstrapAdminResult{}, errors.New("identity: bootstrap admin email is required when password is set")
	}
	if in.Password == "" {
		return BootstrapAdminResult{}, errors.New("identity: bootstrap admin password is required when email is set")
	}

	normEmail, ok := authx.NormalizeEmail(trimmedEmail)
	if !ok {
		return BootstrapAdminResult{}, errors.New("identity: bootstrap admin email is invalid")
	}
	if err := ValidatePassword(in.Password); err != nil {
		// Never echo plaintext password in startup error messages (启动报错绝不回显明文密码)
		return BootstrapAdminResult{}, fmt.Errorf("identity: bootstrap admin password must be %d..%d valid UTF-8 bytes", MinPasswordBytes, MaxPasswordBytes)
	}

	name := strings.TrimSpace(in.Name)
	if utf8.RuneCountInString(name) > maxNicknameRunes {
		return BootstrapAdminResult{}, fmt.Errorf("identity: bootstrap admin name exceeds %d characters", maxNicknameRunes)
	}
	if name == "" {
		name = defaultBootstrapAdminName
	}

	if s.db == nil {
		return BootstrapAdminResult{}, errors.New("identity: db dependency is nil")
	}

	// Read auth.pepper and compute Argon2id outside the transaction so CPU work never holds the advisory lock
	// (在事务与咨询锁之外读取 auth.pepper 并计算 Argon2id 哈希，避免锁持有时间过长)
	authCfg, err := s.authSettings()
	if err != nil {
		return BootstrapAdminResult{}, err
	}
	passwordHash, err := HashPassword(in.Password, authCfg.Pepper)
	if err != nil {
		return BootstrapAdminResult{}, fmt.Errorf("identity: hash bootstrap admin password: %w", err)
	}

	maskedEmail := authx.MaskEmail(normEmail)
	var (
		res            BootstrapAdminResult
		needInvalidate bool
	)

	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Share firstAdminBootstrapLockKey with Register so concurrent first-boot instances and registrations
		// serialize cleanly without unique constraint races (与空库首注册复用同一事务级咨询锁，避免多副本并发启动或首注册竞态)
		if err := tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(?)", firstAdminBootstrapLockKey).Error; err != nil {
			return fmt.Errorf("identity: lock bootstrap admin: %w", err)
		}

		usersModel := models.NewAuthUsersModel(tx)
		auditModel := models.NewAuditLogsModel(tx)

		existing, err := usersModel.FindByEmailUnscoped(ctx, normEmail)
		if err != nil {
			return fmt.Errorf("identity: find bootstrap admin by email: %w", err)
		}

		if existing == nil {
			emailCopy := normEmail
			user := &models.AuthUsers{
				Email:        &emailCopy,
				PasswordHash: passwordHash,
				Name:         name,
				Role:         domain.UserRoleAdmin,
				Status:       domain.UserActive,
			}
			if err := usersModel.InsertOne(ctx, user); err != nil {
				return fmt.Errorf("identity: insert bootstrap admin: %w", err)
			}
			if err := auditModel.RecordTx(ctx, models.AuditLogEntry{
				ActorID:    "system",
				Action:     "admin.bootstrap_created",
				TargetType: "auth_user",
				TargetID:   user.Id,
				Reason:     "startup bootstrap admin",
				Detail: map[string]any{
					"email_masked": maskedEmail,
					"role":         domain.UserRoleAdmin.String(),
				},
			}); err != nil {
				return fmt.Errorf("identity: record bootstrap admin create audit: %w", err)
			}
			res = BootstrapAdminResult{
				Action: BootstrapActionCreated,
				UserID: user.Id,
			}
			return nil
		}

		if existing.DeletedAt.Valid {
			if err := usersModel.RestoreBootstrapAdmin(ctx, existing.Id, passwordHash, name); err != nil {
				return fmt.Errorf("identity: restore bootstrap admin user_id=%s: %w", existing.Id, err)
			}
			// Revoke all pre-deletion sessions in the same transaction so unexpired tokens issued
			// before soft-delete cannot gain administrator access after resurrection
			// (同事务吊销软删前遗留的全部会话，防止旧未过期令牌在账号复活后直接获得管理员权限)
			if _, err := models.NewAuthSessionsModel(tx).RevokeAllByUser(ctx, existing.Id, s.now()); err != nil {
				return fmt.Errorf("identity: revoke sessions on restore bootstrap admin user_id=%s: %w", existing.Id, err)
			}
			if err := auditModel.RecordTx(ctx, models.AuditLogEntry{
				ActorID:    "system",
				Action:     "admin.bootstrap_restored",
				TargetType: "auth_user",
				TargetID:   existing.Id,
				Reason:     "startup bootstrap admin",
				Detail: map[string]any{
					"email_masked": maskedEmail,
					"role":         domain.UserRoleAdmin.String(),
					"status":       domain.UserActive.String(),
				},
			}); err != nil {
				return fmt.Errorf("identity: record bootstrap admin restore audit: %w", err)
			}
			needInvalidate = true
			res = BootstrapAdminResult{
				Action: BootstrapActionRestored,
				UserID: existing.Id,
			}
			return nil
		}

		if existing.Role == domain.UserRoleAdmin && existing.Status == domain.UserActive {
			res = BootstrapAdminResult{
				Action: BootstrapActionUnchanged,
				UserID: existing.Id,
			}
			return nil
		}

		// Strategy A: preserve original password hash and display name for existing live accounts
		// (方案 A：已有未软删账号仅提权/激活，绝不覆盖既有密码哈希与显示名)
		if err := usersModel.PromoteAndActivate(ctx, existing.Id, existing.Role, existing.Status); err != nil {
			return fmt.Errorf("identity: promote bootstrap admin user_id=%s: %w", existing.Id, err)
		}
		if err := auditModel.RecordTx(ctx, models.AuditLogEntry{
			ActorID:    "system",
			Action:     "admin.bootstrap_promoted",
			TargetType: "auth_user",
			TargetID:   existing.Id,
			Reason:     "startup bootstrap admin",
			Detail: map[string]any{
				"email_masked": maskedEmail,
				"from_role":    existing.Role.String(),
				"to_role":      domain.UserRoleAdmin.String(),
				"from_status":  existing.Status.String(),
				"to_status":    domain.UserActive.String(),
			},
		}); err != nil {
			return fmt.Errorf("identity: record bootstrap admin promote audit: %w", err)
		}
		needInvalidate = true
		res = BootstrapAdminResult{
			Action: BootstrapActionPromoted,
			UserID: existing.Id,
		}
		return nil
	})
	if txErr != nil {
		return BootstrapAdminResult{}, txErr
	}

	// Evict cached sessions strictly after commit so existing tokens see the new admin role immediately
	// (仅在事务提交成功后立即失效该用户全部会话缓存，确保旧会话下次请求立刻识别最新管理员角色)
	if needInvalidate {
		if err := s.InvalidateUser(ctx, res.UserID); err != nil {
			logx.WithContext(ctx).Errorf("identity bootstrap admin cache eviction failed user_id=%s: %v", res.UserID, err)
		}
	}

	logx.WithContext(ctx).Infof("bootstrap admin action=%s user_id=%s email=%s", res.Action, res.UserID, maskedEmail)
	return res, nil
}
