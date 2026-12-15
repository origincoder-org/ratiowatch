package identity

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

// UpdateProfile applies optional self-service updates to the authenticated user's nickname and
// notification language preference, then returns the fresh MeOutput.
// (局部更新当前登录用户的昵称与通知推送语言偏好，并返回最新的用户档案视图。)
func (s *Service) UpdateProfile(ctx context.Context, actor request.Actor, in UpdateProfileInput) (*MeOutput, error) {
	if actor.UserID == "" {
		return nil, bizerr.Unauthorized
	}

	var fields models.AuthUserProfileUpdate
	if in.Nickname != nil {
		trimmed := strings.TrimSpace(*in.Nickname)
		if utf8.RuneCountInString(trimmed) > maxNicknameRunes {
			return nil, fmt.Errorf("%w: nickname exceeds %d runes", bizerr.InvalidFieldTooLong("nickname", "64"), maxNicknameRunes)
		}
		fields.Name = &trimmed
	}
	if in.NotifyLang != nil {
		lang, ok := domain.ParseResponseLanguage(*in.NotifyLang)
		if !ok {
			return nil, fmt.Errorf("%w: unsupported notify_lang %q", bizerr.InvalidField("notify_lang"), *in.NotifyLang)
		}
		langStr := string(lang)
		fields.NotifyLang = &langStr
	}
	if s.db == nil {
		return nil, errors.New("identity: db dependency is nil")
	}

	if fields.Name != nil || fields.NotifyLang != nil {
		if err := models.NewAuthUsersModel(s.db).UpdateProfile(ctx, actor.UserID, fields); err != nil {
			if errors.Is(err, models.ErrConflict) {
				return nil, fmt.Errorf("%w: user %s unavailable for profile update", bizerr.Unauthorized, actor.UserID)
			}
			return nil, fmt.Errorf("identity: update profile user_id=%s: %w", actor.UserID, err)
		}
		logx.WithContext(ctx).Infof("user profile updated user_id=%s", actor.UserID)
	}

	return s.GetMe(ctx, actor)
}

// ChangePassword verifies the caller's current password outside any DB transaction, enforces per-user
// sliding-window rate limits, atomically updates password_hash while revoking all other sessions and
// recording an audit log inside one transaction, and immediately evicts every revoked session from the
// auth cache after commit while keeping the caller's current session active.
// (按用户限频并在事务外校验原密码与计算新 Argon2id 哈希；单事务内条件更新密码、批量吊销除当前外全部会话并写审计；
// 提交后立即逐个清理被吊销会话缓存并写入墓碑，保留当前会话继续有效。)
func (s *Service) ChangePassword(ctx context.Context, actor request.Actor, in ChangePasswordInput) (*ChangePasswordOutput, error) {
	if actor.UserID == "" || actor.SessionID == "" {
		return nil, bizerr.Unauthorized
	}
	if in.CurrentPassword == "" {
		return nil, fmt.Errorf("%w: current_password is required", bizerr.InvalidField("current_password"))
	}
	if err := ValidatePassword(in.NewPassword); err != nil {
		return nil, fmt.Errorf("%w: new_password length must be %d..%d bytes", bizerr.InvalidField("new_password"), MinPasswordBytes, MaxPasswordBytes)
	}
	if in.NewPassword == in.CurrentPassword {
		return nil, fmt.Errorf("%w: new_password must differ from current_password", bizerr.InvalidField("new_password"))
	}
	if s.db == nil {
		return nil, errors.New("identity: db dependency is nil")
	}

	// Enforce per-user sliding-window limit before touching Argon2id or DB so guessing current_password is throttled
	// (先执行用户维度滑窗限频，再查库校验原密码，防止暴力猜解原密码)
	if err := s.checkChangePasswordRateLimit(ctx, actor.UserID); err != nil {
		return nil, err
	}

	authCfg, err := s.authSettings()
	if err != nil {
		return nil, err
	}

	user, err := models.NewAuthUsersModel(s.db).FindOne(ctx, actor.UserID)
	if err != nil {
		return nil, fmt.Errorf("identity: find user for change password user_id=%s: %w", actor.UserID, err)
	}
	if user == nil || !user.Status.CanSignIn() {
		return nil, bizerr.Unauthorized
	}

	// Run CPU-intensive Argon2id verification and hashing strictly outside DB transactions
	// (在事务外完成原密码校验与新密码 Argon2id 派生，避免长事务持锁)
	matched, err := VerifyPassword(in.CurrentPassword, user.PasswordHash, authCfg.Pepper)
	if err != nil {
		return nil, err
	}
	if !matched {
		return nil, fmt.Errorf("%w: current password mismatch user_id=%s", bizerr.InvalidCredentials, actor.UserID)
	}

	newHash, err := HashPassword(in.NewPassword, authCfg.Pepper)
	if err != nil {
		return nil, err
	}

	now := s.now()
	reqID := request.IDFrom(ctx)
	var revokedHashes [][]byte

	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		usersModel := models.NewAuthUsersModel(tx)
		sessionsModel := models.NewAuthSessionsModel(tx)
		auditModel := models.NewAuditLogsModel(tx)

		if err := usersModel.UpdatePasswordHash(ctx, actor.UserID, newHash); err != nil {
			if errors.Is(err, models.ErrConflict) {
				return fmt.Errorf("%w: user %s unavailable for password update", bizerr.Unauthorized, actor.UserID)
			}
			return fmt.Errorf("identity: update password hash user_id=%s: %w", actor.UserID, err)
		}

		hashes, err := sessionsModel.RevokeOthersByUser(ctx, actor.UserID, actor.SessionID, now)
		if err != nil {
			return fmt.Errorf("identity: revoke other sessions user_id=%s: %w", actor.UserID, err)
		}
		revokedHashes = hashes

		if err := auditModel.RecordTx(ctx, models.AuditLogEntry{
			RequestID:  reqID,
			ActorID:    actor.UserID,
			Action:     "auth.password_changed",
			TargetType: "auth_user",
			TargetID:   actor.UserID,
			Detail: map[string]any{
				"kept_session_id":       actor.SessionID,
				"revoked_session_count": len(revokedHashes),
			},
		}); err != nil {
			return fmt.Errorf("identity: record password change audit user_id=%s: %w", actor.UserID, err)
		}
		return nil
	})
	if txErr != nil {
		return nil, txErr
	}

	// Evict every revoked session strictly after commit so other devices fail on the very next request
	// (事务提交后立即清理全部被吊销会话缓存并写墓碑，确保其他设备下一次鉴权立刻返回 401)
	for _, tokenHash := range revokedHashes {
		if err := s.InvalidateSession(ctx, tokenHash); err != nil {
			logx.WithContext(ctx).Errorf("identity change password cache eviction failed user_id=%s: %v", actor.UserID, err)
		}
	}
	logx.WithContext(ctx).Infof("user password changed user_id=%s kept_session_id=%s revoked_sessions=%d", actor.UserID, actor.SessionID, len(revokedHashes))

	return &ChangePasswordOutput{
		RevokedSessionCount: int64(len(revokedHashes)),
	}, nil
}

// ListSessions returns all active (non-deleted, non-revoked, unexpired) sessions for the caller,
// marking the caller's current session and never exposing token_hash.
// (列出当前用户全部有效活跃会话，标注当前会话且绝不返回 token_hash。)
func (s *Service) ListSessions(ctx context.Context, actor request.Actor) ([]SessionView, error) {
	if s.db == nil {
		return nil, errors.New("identity: db dependency is nil")
	}
	if actor.UserID == "" {
		return nil, bizerr.Unauthorized
	}
	rows, err := models.NewAuthSessionsModel(s.db).ListActiveByUser(ctx, actor.UserID, s.now())
	if err != nil {
		return nil, fmt.Errorf("identity: list active sessions user_id=%s: %w", actor.UserID, err)
	}
	out := make([]SessionView, 0, len(rows))
	for _, row := range rows {
		out = append(out, SessionView{
			ID:         row.Id,
			IP:         row.Ip,
			UserAgent:  row.UserAgent,
			CreatedAt:  row.CreatedAt,
			LastSeenAt: row.LastSeenAt,
			ExpiresAt:  row.ExpiresAt,
			IsCurrent:  row.Id == actor.SessionID,
		})
	}
	return out, nil
}

// RevokeSession conditionally revokes one non-current active session belonging to the caller,
// writes an audit log in the same transaction, and immediately evicts the revoked session from the auth cache.
// Attempting to revoke the current session returns 400 (use logout instead); missing or foreign IDs return 404.
// (踢出当前用户指定的非当前活跃会话，同事务写审计日志并在提交后立即失效缓存；踢当前会话返 400，跨用户或不存在返 404。)
func (s *Service) RevokeSession(ctx context.Context, actor request.Actor, targetSessionID string) error {
	if actor.UserID == "" || actor.SessionID == "" {
		return bizerr.Unauthorized
	}
	targetID := strings.TrimSpace(targetSessionID)
	if targetID == "" {
		return bizerr.InvalidField("id")
	}
	if targetID == actor.SessionID {
		return fmt.Errorf("%w: cannot revoke current session; use logout instead", bizerr.Invalid)
	}
	if s.db == nil {
		return errors.New("identity: db dependency is nil")
	}

	now := s.now()
	reqID := request.IDFrom(ctx)
	var tokenHash []byte

	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		sessionsModel := models.NewAuthSessionsModel(tx)
		auditModel := models.NewAuditLogsModel(tx)

		target, err := sessionsModel.FindActiveByIDAndUser(ctx, targetID, actor.UserID, now)
		if err != nil {
			return fmt.Errorf("identity: find session %s for revoke: %w", targetID, err)
		}
		if target == nil {
			return fmt.Errorf("%w: session %s", bizerr.SessionNotFound, targetID)
		}
		tokenHash = slices.Clone(target.TokenHash)

		affected, err := sessionsModel.RevokeByIDAndUser(ctx, target.Id, actor.UserID, now)
		if err != nil {
			return fmt.Errorf("identity: revoke session %s: %w", target.Id, err)
		}
		if affected == 0 {
			return fmt.Errorf("%w: session %s already revoked", bizerr.SessionNotFound, targetID)
		}

		if err := auditModel.RecordTx(ctx, models.AuditLogEntry{
			RequestID:  reqID,
			ActorID:    actor.UserID,
			Action:     "auth.session_revoked",
			TargetType: "auth_session",
			TargetID:   target.Id,
			Detail: map[string]any{
				"actor_session_id": actor.SessionID,
			},
		}); err != nil {
			return fmt.Errorf("identity: record session revoke audit user_id=%s session_id=%s: %w", actor.UserID, target.Id, err)
		}
		return nil
	})
	if txErr != nil {
		return txErr
	}

	if len(tokenHash) > 0 {
		if err := s.InvalidateSession(ctx, tokenHash); err != nil {
			logx.WithContext(ctx).Errorf("identity revoke session cache eviction failed user_id=%s session_id=%s: %v", actor.UserID, targetID, err)
		}
	}
	logx.WithContext(ctx).Infof("auth session revoked user_id=%s target_session_id=%s by_session_id=%s", actor.UserID, targetID, actor.SessionID)
	return nil
}
