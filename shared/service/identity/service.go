package identity

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/origincoder-org/ratiowatch/shared/authx"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/origincoder-org/ratiowatch/shared/service/turnstile"
	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

const (
	maxNicknameRunes       = 64
	maxSessionIPLen        = 64
	maxSessionUALen        = 400
	lastSeenUpdateInterval = 5 * time.Minute
	defaultSessionTTL      = 30 * 24 * time.Hour
)

// Deps holds explicit collaborators for the identity Service (identity 服务的显式依赖)
type Deps struct {
	DB        *gorm.DB
	Rdb       redis.UniversalClient
	Settings  *models.Store
	Turnstile *turnstile.Service
	Now       func() time.Time
	KeyPrefix string // Optional Redis key prefix; defaults to "rw:" (可选 Redis 键前缀，默认 "rw:")
}

// Service implements multi-user account registration, password sign-in, session logout,
// profile lookup, rate limiting, and middleware.Authenticator.
// (实现多用户注册、密码登录、登出、资料查询、限频与 middleware.Authenticator 会话鉴权。)
type Service struct {
	db        *gorm.DB
	rdb       redis.UniversalClient
	settings  *models.Store
	turnstile *turnstile.Service
	now       func() time.Time
	keyPrefix string
	rlSeq     atomic.Uint64
}

// New constructs an identity Service from explicit dependencies (用显式依赖构造 identity 服务)
func New(deps Deps) *Service {
	nowFn := deps.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	prefix := deps.KeyPrefix
	if prefix == "" {
		prefix = defaultKeyPrefix
	}
	return &Service{
		db:        deps.DB,
		rdb:       deps.Rdb,
		settings:  deps.Settings,
		turnstile: deps.Turnstile,
		now:       nowFn,
		keyPrefix: prefix,
	}
}

// firstAdminBootstrapLockKey serializes concurrent first-user registrations so strictly one
// initial account can be promoted to admin on an empty database
// (首个管理员引导的事务级咨询锁键，防止空库并发注册产生多个管理员)
const firstAdminBootstrapLockKey int64 = 0x72775f61646d696e

// Register creates a new email-and-password account and opens a DB-backed session in the same transaction.
// (注册新账号并在同事务内创建会话，返回一次性令牌。)
func (s *Service) Register(ctx context.Context, in RegisterInput) (*AuthResult, error) {
	if s.db == nil {
		return nil, errors.New("identity: db dependency is nil")
	}
	if !s.registerEnabled() {
		return nil, fmt.Errorf("%w: public registration is disabled", bizerr.RegisterDisabled)
	}

	normEmail, ok := authx.NormalizeEmail(in.Email)
	if !ok {
		return nil, fmt.Errorf("%w: invalid email", bizerr.InvalidField("email"))
	}
	if err := ValidatePassword(in.Password); err != nil {
		return nil, err
	}
	nickname := strings.TrimSpace(in.Nickname)
	if utf8.RuneCountInString(nickname) > maxNicknameRunes {
		return nil, fmt.Errorf("%w: nickname exceeds %d runes", bizerr.InvalidFieldTooLong("nickname", "64"), maxNicknameRunes)
	}

	clientIP, userAgent := resolveClientMeta(ctx, in.ClientIP, in.UserAgent)
	if err := s.checkRegisterRateLimit(ctx, clientIP); err != nil {
		return nil, err
	}
	// Verify Turnstile after rate limiting and before Argon2id hashing or DB writes
	// (在限频之后、Argon2id 密码哈希与数据库写入之前校验人机验证令牌)
	if s.turnstile != nil {
		if err := s.turnstile.Verify(ctx, in.TurnstileToken, clientIP, "register"); err != nil {
			return nil, err
		}
	}

	authCfg, err := s.authSettings()
	if err != nil {
		return nil, err
	}
	hasher, err := authx.NewHasher(authCfg.Pepper)
	if err != nil {
		return nil, fmt.Errorf("identity: init session hasher: %w", err)
	}

	// Compute Argon2id password hash and random session token strictly outside the DB transaction
	// (在事务外完成 Argon2id 密码哈希与随机令牌生成，避免事务与咨询锁被 CPU 密集运算长时间占用)
	passwordHash, err := HashPassword(in.Password, authCfg.Pepper)
	if err != nil {
		return nil, err
	}
	rawToken, err := authx.NewSessionToken()
	if err != nil {
		return nil, fmt.Errorf("identity: new session token: %w", err)
	}
	tokenHash := hasher.Hash(authx.PurposeSession, rawToken)

	now := s.now()
	sessionTTL := authCfg.SessionTTL
	if sessionTTL <= 0 {
		sessionTTL = defaultSessionTTL
	}
	expiresAt := now.Add(sessionTTL)

	emailCopy := normEmail
	user := &models.AuthUsers{
		Email:        &emailCopy,
		PasswordHash: passwordHash,
		Name:         nickname,
		NotifyLang:   string(domain.ResponseChinese),
		Role:         domain.UserRoleUser,
		Status:       domain.UserActive,
	}

	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize first-user check under a transaction-scoped advisory lock so the first account
		// on a fresh database deterministically becomes admin (事务级咨询锁串行化空库首号检测，确保首位注册用户唯一成为管理员)
		if err := tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(?)", firstAdminBootstrapLockKey).Error; err != nil {
			return fmt.Errorf("identity: lock first admin bootstrap: %w", err)
		}
		usersModel := models.NewAuthUsersModel(tx)
		totalUsers, err := usersModel.CountAll(ctx)
		if err != nil {
			return fmt.Errorf("identity: count users: %w", err)
		}
		if totalUsers == 0 {
			user.Role = domain.UserRoleAdmin
		}

		if err := usersModel.InsertOne(ctx, user); err != nil {
			if models.IsDuplicate(err) {
				return fmt.Errorf("%w: email %s", bizerr.EmailAlreadyExists, authx.MaskEmail(normEmail))
			}
			return fmt.Errorf("identity: insert user: %w", err)
		}

		sess := &models.AuthSessions{
			UserId:     user.Id,
			TokenHash:  tokenHash,
			ExpiresAt:  expiresAt,
			Ip:         clientIP,
			UserAgent:  userAgent,
			LastSeenAt: &now,
		}
		if err := models.NewAuthSessionsModel(tx).InsertOne(ctx, sess); err != nil {
			return fmt.Errorf("identity: insert session on register: %w", err)
		}
		return nil
	})
	if txErr != nil {
		return nil, txErr
	}
	logx.WithContext(ctx).Infof("user registered user_id=%s email=%s", user.Id, authx.MaskEmail(normEmail))

	return &AuthResult{
		Token:           rawToken,
		ExpiresAt:       expiresAt,
		User:            toUserProfile(user),
		ProxyConfigured: s.proxyConfigured(),
	}, nil
}

// Login verifies email and password with rate limits and timing-side-channel protection,
// and creates a DB session.
// (校验双维度限频、执行防枚举密码校验与状态检查并写入会话。)
func (s *Service) Login(ctx context.Context, in LoginInput) (*AuthResult, error) {
	if s.db == nil {
		return nil, errors.New("identity: db dependency is nil")
	}
	normEmail, ok := authx.NormalizeEmail(in.Email)
	if !ok {
		return nil, fmt.Errorf("%w: invalid email", bizerr.InvalidField("email"))
	}
	if in.Password == "" {
		return nil, fmt.Errorf("%w: password is required", bizerr.InvalidField("password"))
	}

	clientIP, userAgent := resolveClientMeta(ctx, in.ClientIP, in.UserAgent)
	if err := s.checkLoginRateLimit(ctx, clientIP, normEmail); err != nil {
		return nil, err
	}
	// Verify Turnstile after rate limiting and before DB lookup or Argon2id password checks
	// (在限频之后、查库与 Argon2id 校验之前验证人机验证令牌)
	if s.turnstile != nil {
		if err := s.turnstile.Verify(ctx, in.TurnstileToken, clientIP, "login"); err != nil {
			return nil, err
		}
	}

	authCfg, err := s.authSettings()
	if err != nil {
		return nil, err
	}
	hasher, err := authx.NewHasher(authCfg.Pepper)
	if err != nil {
		return nil, fmt.Errorf("identity: init session hasher: %w", err)
	}

	user, err := models.NewAuthUsersModel(s.db).FindByEmail(ctx, normEmail)
	if err != nil {
		return nil, fmt.Errorf("identity: find user by email: %w", err)
	}
	if user == nil || user.PasswordHash == "" {
		// Burn equivalent Argon2id work when the email does not exist to prevent timing-based account enumeration
		// (邮箱不存在时执行等量哑 Argon2id 运算，防止按响应耗时枚举已注册邮箱)
		runDummyArgon2(hasher)
		return nil, fmt.Errorf("%w: account not found for %s", bizerr.InvalidCredentials, authx.MaskEmail(normEmail))
	}

	matched, err := VerifyPassword(in.Password, user.PasswordHash, authCfg.Pepper)
	if err != nil {
		return nil, err
	}
	if !matched {
		return nil, fmt.Errorf("%w: password mismatch for %s", bizerr.InvalidCredentials, authx.MaskEmail(normEmail))
	}
	if !user.Status.CanSignIn() {
		return nil, fmt.Errorf("%w: user %s disabled", bizerr.AccountDisabled, user.Id)
	}

	rawToken, err := authx.NewSessionToken()
	if err != nil {
		return nil, fmt.Errorf("identity: new session token: %w", err)
	}
	tokenHash := hasher.Hash(authx.PurposeSession, rawToken)

	now := s.now()
	sessionTTL := authCfg.SessionTTL
	if sessionTTL <= 0 {
		sessionTTL = defaultSessionTTL
	}
	expiresAt := now.Add(sessionTTL)

	var sessionID string
	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		sess := &models.AuthSessions{
			UserId:     user.Id,
			TokenHash:  tokenHash,
			ExpiresAt:  expiresAt,
			Ip:         clientIP,
			UserAgent:  userAgent,
			LastSeenAt: &now,
		}
		if err := models.NewAuthSessionsModel(tx).InsertOne(ctx, sess); err != nil {
			return fmt.Errorf("identity: insert session on login: %w", err)
		}
		sessionID = sess.Id
		return nil
	})
	if txErr != nil {
		return nil, txErr
	}
	logx.WithContext(ctx).Infof("user logged in user_id=%s email=%s session_id=%s", user.Id, authx.MaskEmail(normEmail), sessionID)

	return &AuthResult{
		Token:           rawToken,
		ExpiresAt:       expiresAt,
		User:            toUserProfile(user),
		ProxyConfigured: s.proxyConfigured(),
	}, nil
}

// Logout conditionally revokes actor's current session and immediately evicts the session
// from the auth cache after commit.
// (条件更新吊销当前会话，提交后立即清除该会话的认证缓存。)
func (s *Service) Logout(ctx context.Context, actor request.Actor) error {
	if s.db == nil {
		return errors.New("identity: db dependency is nil")
	}
	if actor.UserID == "" || actor.SessionID == "" {
		return bizerr.Unauthorized
	}

	now := s.now()
	var (
		tokenHash []byte
		revoked   bool
	)

	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		sessionsModel := models.NewAuthSessionsModel(tx)
		sess, err := sessionsModel.FindOne(ctx, actor.SessionID)
		if err != nil {
			return fmt.Errorf("identity: find session for logout: %w", err)
		}
		if sess != nil && sess.UserId == actor.UserID {
			tokenHash = slices.Clone(sess.TokenHash)
		}

		affected, err := sessionsModel.RevokeByIDAndUser(ctx, actor.SessionID, actor.UserID, now)
		if err != nil {
			return fmt.Errorf("identity: revoke session: %w", err)
		}
		revoked = affected > 0
		return nil
	})
	if txErr != nil {
		return txErr
	}
	if revoked {
		logx.WithContext(ctx).Infof("user logged out user_id=%s session_id=%s", actor.UserID, actor.SessionID)
	}

	// Evict session cache strictly after commit; log failure without rolling back a committed logout
	// (提交成功后再清缓存；清缓存失败只记日志，不把已提交的登出报成失败)
	if len(tokenHash) > 0 {
		if err := s.InvalidateSession(ctx, tokenHash); err != nil {
			logx.WithContext(ctx).Errorf("identity logout cache eviction failed user_id=%s session_id=%s: %v", actor.UserID, actor.SessionID, err)
		}
	}
	return nil
}

// Authenticate implements shared/middleware.Authenticator: validates rawToken via short-TTL Redis cache
// backed by auth_sessions and auth_users, enforcing non-revoked, non-expired, and CanSignIn().
// (实现 middleware.Authenticator：经短 TTL 认证缓存与 DB 双重校验会话有效性与用户状态，异常或脏值一律拒绝返回 401。)
func (s *Service) Authenticate(ctx context.Context, rawToken string) (request.Actor, error) {
	if s.db == nil {
		return request.Actor{}, errors.New("identity: db dependency is nil")
	}
	token := strings.TrimSpace(rawToken)
	if token == "" || !strings.HasPrefix(token, authx.SessionTokenPrefix) {
		return request.Actor{}, bizerr.Unauthorized
	}

	authCfg, err := s.authSettings()
	if err != nil {
		return request.Actor{}, err
	}
	hasher, err := authx.NewHasher(authCfg.Pepper)
	if err != nil {
		return request.Actor{}, fmt.Errorf("identity: init session hasher: %w", err)
	}
	tokenHash := hasher.Hash(authx.PurposeSession, token)
	now := s.now()

	if cached, ok, revoked := s.readCachedSession(ctx, tokenHash, now); revoked {
		return request.Actor{}, bizerr.Unauthorized
	} else if ok {
		if cached.LastSeenUnix == 0 || now.Unix()-cached.LastSeenUnix >= int64(lastSeenUpdateInterval/time.Second) {
			affected, err := models.NewAuthSessionsModel(s.db).TouchLastSeen(ctx, cached.SessionID, now)
			if err != nil {
				logx.WithContext(ctx).Errorf("identity touch last_seen_at session_id=%s: %v", cached.SessionID, err)
			} else if affected == 0 {
				// Session was revoked or removed in DB; evict cache with tombstone and reject immediately
				// (数据库影响行数为 0 说明会话已被吊销，绝不回写缓存，立即清除并写墓碑后拒绝)
				_ = s.InvalidateSession(ctx, tokenHash)
				return request.Actor{}, bizerr.Unauthorized
			} else {
				updated := *cached
				updated.LastSeenUnix = now.Unix()
				s.writeCachedSession(ctx, tokenHash, updated, now)
			}
		}
		return request.Actor{
			UserID:    cached.UserID,
			SessionID: cached.SessionID,
			Role:      cached.Role,
		}, nil
	}

	sess, err := models.NewAuthSessionsModel(s.db).FindByTokenHash(ctx, tokenHash)
	if err != nil {
		return request.Actor{}, fmt.Errorf("identity: lookup session: %w", err)
	}
	if sess == nil {
		return request.Actor{}, bizerr.Unauthorized
	}
	if sess.RevokedAt != nil || !sess.ExpiresAt.After(now) {
		return request.Actor{}, bizerr.Unauthorized
	}

	// Snapshot per-user version BEFORE reading auth_users so a concurrent Disable/RoleChange + InvalidateUser
	// leaves the stale entry with an outdated version that immediately misses on the next request.
	// (在查 auth_users 之前读取用户缓存版本，避免并发停用/改角色导致旧快照被写成新版本。)
	userVerBefore, verOK := s.currentUserVersion(ctx, sess.UserId)

	user, err := models.NewAuthUsersModel(s.db).FindOne(ctx, sess.UserId)
	if err != nil {
		return request.Actor{}, fmt.Errorf("identity: lookup session user: %w", err)
	}
	if user == nil {
		return request.Actor{}, bizerr.Unauthorized
	}
	if !user.Status.CanSignIn() {
		logx.WithContext(ctx).Infof("auth rejected user_id=%s session_id=%s reason=user_disabled", user.Id, sess.Id)
		return request.Actor{}, bizerr.Unauthorized
	}

	lastSeenUnix := int64(0)
	if sess.LastSeenAt != nil {
		lastSeenUnix = sess.LastSeenAt.Unix()
	}
	if sess.LastSeenAt == nil || now.Sub(*sess.LastSeenAt) >= lastSeenUpdateInterval {
		affected, err := models.NewAuthSessionsModel(s.db).TouchLastSeen(ctx, sess.Id, now)
		if err != nil {
			logx.WithContext(ctx).Errorf("identity touch last_seen_at session_id=%s: %v", sess.Id, err)
		} else if affected == 0 {
			// Session was revoked concurrently between lookup and TouchLastSeen; never populate cache
			// (查库后并发登出导致更新影响行数为 0，立即清理并写墓碑后拒绝，绝不回写缓存)
			_ = s.InvalidateSession(ctx, tokenHash)
			return request.Actor{}, bizerr.Unauthorized
		} else {
			lastSeenUnix = now.Unix()
		}
	}

	if verOK && user.Role.Valid() {
		s.writeCachedSession(ctx, tokenHash, cachedSession{
			SessionID:     sess.Id,
			UserID:        user.Id,
			Role:          user.Role,
			UserVer:       userVerBefore,
			ExpiresAtNano: sess.ExpiresAt.UnixNano(),
			LastSeenUnix:  lastSeenUnix,
		}, now)
	}

	return request.Actor{
		UserID:    user.Id,
		SessionID: sess.Id,
		Role:      user.Role,
	}, nil
}

// GetMe loads the authenticated user's freshest database record along with global proxy availability
// (读取当前登录用户的最新数据库档案及全局出站代理配置状态)
func (s *Service) GetMe(ctx context.Context, actor request.Actor) (*MeOutput, error) {
	if s.db == nil {
		return nil, errors.New("identity: db dependency is nil")
	}
	if actor.UserID == "" {
		return nil, bizerr.Unauthorized
	}
	user, err := models.NewAuthUsersModel(s.db).FindOne(ctx, actor.UserID)
	if err != nil {
		return nil, fmt.Errorf("identity: get me user_id=%s: %w", actor.UserID, err)
	}
	if user == nil || !user.Status.CanSignIn() {
		return nil, bizerr.Unauthorized
	}
	return &MeOutput{
		User:            toUserProfile(user),
		ProxyConfigured: s.proxyConfigured(),
	}, nil
}

// UpdateUserRole conditionally updates a user's role and immediately invalidates all cached sessions
// for that user after commit so a demoted admin is refused on the very next request.
// (条件更新用户角色，并在事务提交后立即失效该用户全部会话缓存，确保降权后下一次请求立刻被拒。)
func (s *Service) UpdateUserRole(ctx context.Context, userID string, from, to domain.UserRole) error {
	if s.db == nil {
		return errors.New("identity: db dependency is nil")
	}
	if userID == "" || !from.Valid() || !to.Valid() {
		return bizerr.InvalidField("role")
	}
	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := models.NewAuthUsersModel(tx).UpdateRole(ctx, userID, from, to); err != nil {
			if errors.Is(err, models.ErrConflict) {
				return fmt.Errorf("%w: user role mismatch user_id=%s", bizerr.Conflict, userID)
			}
			return fmt.Errorf("identity: update role user_id=%s: %w", userID, err)
		}
		return nil
	})
	if txErr != nil {
		return txErr
	}
	if err := s.InvalidateUser(ctx, userID); err != nil {
		logx.WithContext(ctx).Errorf("identity role update cache eviction failed user_id=%s: %v", userID, err)
	}
	logx.WithContext(ctx).Infof("user role updated user_id=%s from=%s to=%s", userID, from.String(), to.String())
	return nil
}

// AuthConfig returns live public registration and Turnstile widget settings without exposing any secret key
// (实时返回公开的注册开关与 Turnstile 前端组件参数，绝不暴露私钥)
func (s *Service) AuthConfig() AuthConfigOutput {
	out := AuthConfigOutput{
		RegisterEnabled: s.registerEnabled(),
	}
	if s.turnstile != nil {
		out.TurnstileEnabled, out.TurnstileSiteKey = s.turnstile.PublicStatus()
	}
	return out
}

func (s *Service) authSettings() (models.Auth, error) {
	if s.settings == nil {
		return models.Auth{}, errors.New("identity: settings store is nil")
	}
	snap := s.settings.Now()
	if snap == nil {
		return models.Auth{}, errors.New("identity: settings snapshot is nil")
	}
	authCfg, _ := snap.Auth()
	if len(authCfg.Pepper) < 32 {
		return models.Auth{}, errors.New("identity: auth.pepper is not initialized")
	}
	return authCfg, nil
}

func (s *Service) registerEnabled() bool {
	if s.settings == nil {
		return true
	}
	return s.settings.Now().RegisterEnabled()
}

func (s *Service) proxyConfigured() bool {
	if s.settings == nil {
		return false
	}
	return s.settings.Now().Proxy().Configured()
}

func resolveClientMeta(ctx context.Context, ipOverride, uaOverride string) (ip string, ua string) {
	ip = strings.TrimSpace(ipOverride)
	ua = strings.TrimSpace(uaOverride)
	if info, err := request.InfoFrom(ctx); err == nil {
		if ip == "" && info.IP.IsValid() {
			ip = info.IP.String()
		}
		if ua == "" {
			ua = strings.TrimSpace(info.Agent)
		}
	}
	return clipRunes(ip, maxSessionIPLen), clipRunes(ua, maxSessionUALen)
}

func clipRunes(s string, limit int) string {
	s = strings.ToValidUTF8(s, "")
	if len(s) <= limit {
		return s
	}
	r := []rune(s)
	if len(r) > limit {
		return string(r[:limit])
	}
	return s
}
