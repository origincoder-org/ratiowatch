package identity

import (
	"time"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
)

// RegisterInput carries caller inputs for creating a new email-and-password account
// (邮箱密码自助注册入参)
type RegisterInput struct {
	Email          string // Raw email address; normalized via authx.NormalizeEmail (原始邮箱，将经 authx.NormalizeEmail 规范化)
	Password       string // Raw password, 8..72 bytes; never logged or stored in plaintext (原始密码，8..72 字节，严禁记日志或明文落库)
	Nickname       string // Optional display name, trimmed and <= 64 runes (可选昵称，去首尾空白且不超过 64 字符)
	TurnstileToken string // Optional Cloudflare Turnstile response token; never logged (可选 Turnstile 人机验证令牌，严禁记日志)
	ClientIP       string // Optional client IP override; falls back to request.InfoFrom(ctx) (可选客户端 IP，为空时从请求上下文读取)
	UserAgent      string // Optional User-Agent override; falls back to request.InfoFrom(ctx) (可选 UA，为空时从请求上下文读取)
}

// LoginInput carries credentials for signing into an existing account
// (邮箱密码登录入参)
type LoginInput struct {
	Email          string // Raw email address (原始邮箱)
	Password       string // Raw password; never logged (原始密码，严禁记日志)
	TurnstileToken string // Optional Cloudflare Turnstile response token; never logged (可选 Turnstile 人机验证令牌，严禁记日志)
	ClientIP       string // Optional client IP override (可选客户端 IP)
	UserAgent      string // Optional User-Agent override (可选 UA)
}

// UserProfile is the domain view of a user returned by auth and profile flows
// (认证与个人信息接口返回的用户领域视图)
type UserProfile struct {
	ID         string
	Email      string
	Nickname   string
	NotifyLang domain.ResponseLanguage
	Role       domain.UserRole
	Status     domain.UserStatus
	CreatedAt  time.Time
}

// UpdateProfileInput carries optional self-service profile updates for PATCH /api/me
// (用户自助修改资料与通知偏好入参)
type UpdateProfileInput struct {
	Nickname   *string
	NotifyLang *string
}

// ChangePasswordInput carries current and new plaintext passwords; never logged
// (用户自助修改密码入参，严禁记日志)
type ChangePasswordInput struct {
	CurrentPassword string
	NewPassword     string
}

// ChangePasswordOutput reports how many other active sessions were revoked on password change
// (修改密码成功后同步吊销的其他设备会话计数)
type ChangePasswordOutput struct {
	RevokedSessionCount int64
}

// SessionView is the safe domain view of one active auth session; token_hash is never included
// (活跃登录会话的脱敏视图，绝不包含 token_hash)
type SessionView struct {
	ID         string
	IP         string
	UserAgent  string
	CreatedAt  time.Time
	LastSeenAt *time.Time
	ExpiresAt  time.Time
	IsCurrent  bool
}

// AuthResult is returned once on register or login; Token is the only time the raw session secret leaves the service
// (注册或登录的一次性返回结果；Token 仅在此处返回一次明文，服务端不留明文)
type AuthResult struct {
	Token           string
	ExpiresAt       time.Time
	User            UserProfile
	ProxyConfigured bool
}

// MeOutput is the authenticated user's latest database profile and global proxy availability flag
// (当前登录用户最新档案与全局出站代理是否已配置标记)
type MeOutput struct {
	User            UserProfile
	ProxyConfigured bool
}

// AuthConfigOutput holds public registration and Turnstile widget settings safe to expose to guests
// (可公开给未登录访客的注册开关与人机验证公开参数)
type AuthConfigOutput struct {
	RegisterEnabled  bool
	TurnstileEnabled bool
	TurnstileSiteKey string
}

func toUserProfile(u *models.AuthUsers) UserProfile {
	if u == nil {
		return UserProfile{}
	}
	email := ""
	if u.Email != nil {
		email = *u.Email
	}
	return UserProfile{
		ID:         u.Id,
		Email:      email,
		Nickname:   u.Name,
		NotifyLang: domain.NormalizeResponseLanguage(u.NotifyLang),
		Role:       u.Role,
		Status:     u.Status,
		CreatedAt:  u.CreatedAt,
	}
}
