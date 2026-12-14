package models

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm/clause"
)

type envSeedBinding struct {
	envKey    string
	settingID string
}

// envSeedBindings lists all 7 groups' startup environment variables that initialize unset settings rows once.
// Existing rows in the settings table always take precedence (Seed-if-unset).
// (覆盖全部 7 组的启动期环境变量初始化清单；settings 表已有记录时绝不覆盖。)
var envSeedBindings = []envSeedBinding{
	{
		envKey:    "RATIOWATCH_PUBLIC_URL",
		settingID: "site.public_url",
	},
	{
		envKey:    "RATIOWATCH_MIRROR_URL",
		settingID: "site.mirror_url",
	},
	{
		envKey:    "RATIOWATCH_REGISTER_ENABLED",
		settingID: "auth.register_enabled",
	},
	{
		envKey:    "RATIOWATCH_AUTH_SESSION_TTL_SECONDS",
		settingID: "auth.session_ttl_seconds",
	},
	{
		envKey:    "RATIOWATCH_TURNSTILE_ENABLED",
		settingID: "turnstile.enabled",
	},
	{
		envKey:    "RATIOWATCH_TURNSTILE_SITE_KEY",
		settingID: "turnstile.site_key",
	},
	{
		envKey:    "RATIOWATCH_TURNSTILE_SECRET_KEY",
		settingID: "turnstile.secret_key",
	},
	{
		envKey:    "RATIOWATCH_TURNSTILE_USE_PROXY",
		settingID: "turnstile.use_proxy",
	},
	{
		envKey:    "RATIOWATCH_PROBE_ENABLED",
		settingID: "probe.enabled",
	},
	{
		envKey:    "RATIOWATCH_PROBE_INTERVAL_SECONDS",
		settingID: "probe.interval_seconds",
	},
	{
		envKey:    "RATIOWATCH_PROBE_TIMEOUT_SECONDS",
		settingID: "probe.timeout_seconds",
	},
	{
		envKey:    "RATIOWATCH_PROBE_MAX_FAIL_STREAK",
		settingID: "probe.max_fail_streak",
	},
	{
		envKey:    "RATIOWATCH_PROBE_MAX_SITES_PER_USER",
		settingID: "probe.max_sites_per_user",
	},
	{
		envKey:    "RATIOWATCH_NOTIFY_ENABLED",
		settingID: "notify.enabled",
	},
	{
		envKey:    "RATIOWATCH_NOTIFY_MAX_CHANNELS_PER_USER",
		settingID: "notify.max_channels_per_user",
	},
	{
		envKey:    "RATIOWATCH_PROXY_ENABLED",
		settingID: "proxy.enabled",
	},
	{
		envKey:    "RATIOWATCH_PROXY_URL",
		settingID: "proxy.url",
	},
	{
		envKey:    "RATIOWATCH_PROXY_FOR_PROBE",
		settingID: "proxy.for_probe",
	},
	{
		envKey:    "RATIOWATCH_PROXY_FOR_TELEGRAM",
		settingID: "proxy.for_telegram",
	},
	{
		envKey:    "RATIOWATCH_PROXY_FOR_ALL_NOTIFY",
		settingID: "proxy.for_all_notify",
	},
	{
		envKey:    "RATIOWATCH_PUBLIC_ENABLED",
		settingID: "public.enabled",
	},
	{
		envKey:    "RATIOWATCH_PUBLIC_DEFAULT_PUBLISH_SNAPSHOT",
		settingID: "public.default_publish_snapshot",
	},
	{
		envKey:    "RATIOWATCH_PUBLIC_PROBE_INTERVAL_SECONDS",
		settingID: "public.probe_interval_seconds",
	},
	{
		envKey:    "RATIOWATCH_PUBLIC_RECHECK_COOLDOWN_SECONDS",
		settingID: "public.recheck_cooldown_seconds",
	},
	{
		envKey:    "RATIOWATCH_PUBLIC_SNAPSHOT_RATE_LIMIT_PER_MIN",
		settingID: "public.snapshot_rate_limit_per_min",
	},
	{
		envKey:    "RATIOWATCH_PUBLIC_INDEX_MIN_DAYS",
		settingID: "public.index_min_days",
	},
	{
		envKey:    "RATIOWATCH_PUBLIC_FEATURED_SITE_URL",
		settingID: "public.featured_site_url",
	},
}

// SeedEnvDefaults reads supported RATIOWATCH_* environment variables at boot, validates and seals
// secret values, inserts only keys absent from the settings table (ON CONFLICT DO NOTHING), and
// reloads the snapshot when at least one row was seeded. Optional lookup overrides os.LookupEnv in tests.
// (启动期按 Seed-if-unset 语义读取 RATIOWATCH_* 环境变量，校验并加密敏感字段后仅插入尚不存在的键，有写入时刷新快照。)
func (s *Store) SeedEnvDefaults(ctx context.Context, lookup ...func(string) (string, bool)) error {
	lookupFn := os.LookupEnv
	if len(lookup) > 0 && lookup[0] != nil {
		lookupFn = lookup[0]
	}

	pending := make([]*Settings, 0, len(envSeedBindings))
	for _, b := range envSeedBindings {
		raw, ok := lookupFn(b.envKey)
		if !ok {
			continue
		}
		_, field, known := fieldByID(b.settingID)
		if !known {
			return fmt.Errorf("seed env %s: unknown setting %s", b.envKey, b.settingID)
		}
		val := strings.TrimSpace(raw)
		if val == "" {
			continue
		}
		if field.Type == domain.SettingBool {
			val = strings.ToLower(val)
		}
		if err := field.validate(val); err != nil {
			// Validation error intentionally excludes raw value so secret URLs/keys never enter logs or boot errors
			// (校验报错不携带原值，防止代理地址或密钥泄漏进启动日志)
			return fmt.Errorf("seed env %s (%s): %v", b.envKey, b.settingID, err)
		}
		if b.settingID == GroupSite+".public_url" || b.settingID == GroupSite+".mirror_url" || b.settingID == GroupPublic+".featured_site_url" {
			val = strings.TrimRight(val, "/")
		}
		stored := val
		if field.Secret {
			if s.Keyring == nil {
				return fmt.Errorf("seed env %s (%s): keyring is required for secret setting", b.envKey, b.settingID)
			}
			sealed, err := s.Keyring.Seal([]byte(val), aad(b.settingID))
			if err != nil {
				return fmt.Errorf("seed env %s (%s): seal failed: %w", b.envKey, b.settingID, err)
			}
			stored = sealed
		}
		pending = append(pending, &Settings{
			Id:     b.settingID,
			Value:  stored,
			Secret: field.Secret,
		})
	}
	if len(pending) == 0 {
		return nil
	}

	seededKeys := make([]string, 0, len(pending))
	for _, row := range pending {
		res := s.DB.WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "id"}},
				DoNothing: true,
			}).
			Create(row)
		if res.Error != nil {
			return fmt.Errorf("seed setting %s: %w", row.Id, res.Error)
		}
		if res.RowsAffected > 0 {
			seededKeys = append(seededKeys, row.Id)
		}
	}
	if len(seededKeys) == 0 {
		return nil
	}

	logx.WithContext(ctx).Infof("settings seeded from env: keys %v", seededKeys)
	if s.Rdb != nil {
		if err := s.Rdb.Incr(ctx, VersionKey).Err(); err != nil {
			logx.WithContext(ctx).Errorf("bump settings version after env seed: %v", err)
		}
	}
	return s.Reload(ctx)
}
