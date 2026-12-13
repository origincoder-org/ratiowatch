package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/origincoder-org/ratiowatch/shared/authx"
	"github.com/origincoder-org/ratiowatch/shared/cryptox"
	"github.com/origincoder-org/ratiowatch/shared/redisdb"
	"github.com/origincoder-org/ratiowatch/shared/service/identity"
	"github.com/origincoder-org/ratiowatch/shared/sqldb"
	"github.com/zeromicro/go-zero/rest"
)

const (
	maxAdminNameRunes = 64

	envAdminEmail    = "RATIOWATCH_ADMIN_EMAIL"
	envAdminPassword = "RATIOWATCH_ADMIN_PASSWORD"
	envAdminName     = "RATIOWATCH_ADMIN_NAME"
)

// Config holds start-up items only: listener and log, database, Redis, the AES-256-GCM key ring
// that opens secret settings, and optional default admin bootstrap credentials. All runtime options
// live in the settings table.
// (只放启动项：监听与日志、数据库、Redis、解密密字段的密钥环与可选默认管理员引导配置；其余运行配置统一存放在 settings 表热生效。)
type Config struct {
	rest.RestConf

	Database sqldb.Config
	Redis    redisdb.Config

	Secrets Secrets     `json:",optional"`
	Admin   AdminConfig `json:",optional"`
}

// Secrets is the AES-256-GCM key ring that seals secret settings and alert channel credentials:
// key id -> base64 of 32 random bytes (封存密字段与告警渠道凭据的密钥环：密钥 ID → 32 字节随机密钥的 base64)
type Secrets struct {
	Current string            `json:",optional"` // Key id used for new ciphertexts (新密文使用的密钥 ID)
	Keys    map[string]string `json:",optional"`
}

// AdminConfig optionally bootstraps a default administrator account at startup.
// Leave both Email and Password empty to keep the default "first registered user becomes admin" flow.
// (可选的启动默认管理员配置；Email 与 Password 均留空时沿用空库首位注册用户自动成为管理员。)
type AdminConfig struct {
	Email    string `json:",optional"` // Default administrator email, normalized to lowercase (默认管理员邮箱，规范化为小写)
	Password string `json:",optional"` // Initial administrator password, 8..72 UTF-8 bytes; never trimmed or logged (默认管理员初始密码，8..72 字节合法 UTF-8，不裁剪首尾空格且严禁记日志)
	Name     string `json:",optional"` // Optional display name, <= 64 runes; defaults to "Admin" when blank (可选显示名，不超过 64 字符；留空默认 "Admin")
}

// EffectiveAdmin returns the startup admin settings after applying non-empty RATIOWATCH_ADMIN_*
// environment overrides via os.LookupEnv. Using EffectiveAdmin instead of go-zero's env= tag
// works even when the optional Admin block is omitted from config.yaml and avoids proc.Env
// process-wide caching across tests.
// (通过 os.LookupEnv 叠加非空 RATIOWATCH_ADMIN_* 环境变量返回有效管理员引导配置，既支持 config.yaml 省略 Admin 块，也避免 go-zero proc.Env 进程级缓存污染。)
func (c Config) EffectiveAdmin() AdminConfig {
	out := c.Admin
	if v, ok := os.LookupEnv(envAdminEmail); ok && v != "" {
		out.Email = v
	}
	if v, ok := os.LookupEnv(envAdminPassword); ok && v != "" {
		out.Password = v
	}
	if v, ok := os.LookupEnv(envAdminName); ok && v != "" {
		out.Name = v
	}
	return out
}

// Validate checks required start-up items at boot and fails fast without echoing secret values
// (启动期校验必填启动项，非法时快速拒绝启动且绝不回显密钥与密码内容)
func (c Config) Validate() error {
	if _, err := cryptox.NewKeyring(c.Secrets.Current, c.Secrets.Keys); err != nil {
		return fmt.Errorf("secrets: %w", err)
	}
	if err := c.EffectiveAdmin().validate(); err != nil {
		return err
	}
	return nil
}

func (a AdminConfig) validate() error {
	trimmedEmail := strings.TrimSpace(a.Email)
	if trimmedEmail == "" && a.Password == "" {
		return nil
	}
	if trimmedEmail == "" {
		return errors.New("admin: email is required when password is set")
	}
	if a.Password == "" {
		return errors.New("admin: password is required when email is set")
	}
	if _, ok := authx.NormalizeEmail(trimmedEmail); !ok {
		return errors.New("admin.email: invalid email address")
	}
	if err := identity.ValidatePassword(a.Password); err != nil {
		// Never echo plaintext password in boot validation errors (启动校验报错绝不回显明文密码)
		return fmt.Errorf("admin.password: length must be %d..%d valid UTF-8 bytes", identity.MinPasswordBytes, identity.MaxPasswordBytes)
	}
	if utf8.RuneCountInString(strings.TrimSpace(a.Name)) > maxAdminNameRunes {
		return fmt.Errorf("admin.name: exceeds %d characters", maxAdminNameRunes)
	}
	return nil
}
