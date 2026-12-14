package models

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/cryptox"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

// AdminEditableGroups lists all 7 settings groups exposed for live hot-editing in /app/admin
// (管理员后台允许在线查看与热保存的全部 7 组系统设置白名单，顺序固定)
var AdminEditableGroups = []string{
	GroupSite,
	GroupAuth,
	GroupTurnstile,
	GroupProbe,
	GroupNotify,
	GroupProxy,
	GroupPublic,
}

// IsAdminEditableGroup reports whether name is in the admin settings edit allowlist
// (判断设置分组名是否在管理员后台可编辑白名单内)
func IsAdminEditableGroup(name string) bool {
	return slices.Contains(AdminEditableGroups, name)
}

// AdminSettingFieldView is the sanitized admin console representation of one catalog setting.
// Secret fields always leave Value empty and expose only IsSet + SecretHint.
// (管理员后台单条设置项的脱敏视图：密钥字段 Value 恒为空串，仅返回 IsSet 与脱敏摘要。)
type AdminSettingFieldView struct {
	Key          string
	ID           string
	Label        string
	Hint         string
	Type         domain.SettingType
	Secret       bool
	Required     bool
	Immutable    bool
	DefaultValue string
	Value        string
	IsSet        bool
	SecretHint   string
}

// AdminSettingGroupView represents one catalog group for the admin settings view
// (管理员后台按分组展示的系统设置视图)
type AdminSettingGroupView struct {
	Name       string
	Label      string
	Configured bool
	Fields     []AdminSettingFieldView
}

// BuildSecretHint returns a safe non-sensitive display summary for a configured secret value
// (构造密钥字段的安全脱敏摘要，绝不泄露完整明文或凭据)
func BuildSecretHint(settingID, plain string) string {
	trimmed := strings.TrimSpace(plain)
	if trimmed == "" {
		return ""
	}
	if settingID == GroupProxy+".url" {
		return MaskProxyURL(trimmed)
	}
	if len(trimmed) >= 16 {
		return "***" + trimmed[len(trimmed)-4:]
	}
	return "***"
}

// defaultValueForSetting returns the human-readable built-in default shown on the admin settings form
// (返回设置项的内置默认值展示串，供后台展示「默认 N」)
func defaultValueForSetting(id string) string {
	switch id {
	case GroupAuth + ".register_enabled":
		return "true"
	case GroupAuth + ".session_ttl_seconds":
		return fmt.Sprintf("%d", defaultSessionTTLSecs)
	case GroupTurnstile + ".enabled", GroupTurnstile + ".use_proxy":
		return "false"
	case GroupProbe + ".enabled":
		return "true"
	case GroupProbe + ".interval_seconds":
		return fmt.Sprintf("%d", defaultProbeIntervalSecs)
	case GroupProbe + ".timeout_seconds":
		return fmt.Sprintf("%d", defaultProbeTimeoutSecs)
	case GroupProbe + ".max_fail_streak":
		return fmt.Sprintf("%d", defaultProbeMaxFails)
	case GroupProbe + ".max_sites_per_user":
		return fmt.Sprintf("%d", defaultProbeMaxSitesPerUser)
	case GroupNotify + ".enabled":
		return "true"
	case GroupNotify + ".max_channels_per_user":
		return fmt.Sprintf("%d", defaultNotifyMaxChannelsPerUser)
	case GroupProxy + ".enabled":
		return "false"
	case GroupProxy + ".for_probe", GroupProxy + ".for_telegram":
		return "true"
	case GroupProxy + ".for_all_notify":
		return "false"
	case GroupPublic + ".enabled", GroupPublic + ".default_publish_snapshot":
		return "true"
	case GroupPublic + ".probe_interval_seconds":
		return fmt.Sprintf("%d", defaultPublicProbeIntervalSecs)
	case GroupPublic + ".recheck_cooldown_seconds":
		return fmt.Sprintf("%d", defaultPublicRecheckCooldownSecs)
	case GroupPublic + ".snapshot_rate_limit_per_min":
		return fmt.Sprintf("%d", defaultPublicSnapshotRateLimit)
	case GroupPublic + ".index_min_days":
		return fmt.Sprintf("%d", defaultPublicIndexMinDays)
	case GroupPublic + ".featured_site_url":
		return defaultPublicFeaturedSiteURL
	default:
		return ""
	}
}

// AdminGroups reads the requested settings groups from the database and returns sanitized admin views.
// Secret values are never placed into Value; only IsSet and SecretHint are populated.
// (从数据库读取指定分组的设置并返回脱敏视图，密钥字段永不回显明文。)
func (s *Store) AdminGroups(ctx context.Context, groupNames []string) ([]AdminSettingGroupView, error) {
	if len(groupNames) == 0 {
		groupNames = AdminEditableGroups
	}
	rows, err := s.SettingsModel.All(ctx)
	if err != nil {
		return nil, fmt.Errorf("admin settings list rows: %w", err)
	}
	return buildAdminGroups(groupNames, rows, s.Now(), s.Keyring), nil
}

func buildAdminGroups(
	groupNames []string,
	rows []Settings,
	snap *Snapshot,
	keyring *cryptox.Keyring,
) []AdminSettingGroupView {
	byID := make(map[string]Settings, len(rows))
	for _, r := range rows {
		byID[r.Id] = r
	}

	groups := make([]AdminSettingGroupView, 0, len(groupNames))
	for _, name := range groupNames {
		if !IsAdminEditableGroup(name) {
			continue
		}
		g, ok := lookup(name)
		if !ok {
			continue
		}
		fields := make([]AdminSettingFieldView, 0, len(g.Fields))
		for _, f := range g.Fields {
			id := g.ID(f)
			view := AdminSettingFieldView{
				Key:          f.Key,
				ID:           id,
				Label:        f.Label,
				Hint:         f.Hint,
				Type:         f.Type,
				Secret:       f.Secret,
				Required:     f.Required,
				Immutable:    f.Immutable,
				DefaultValue: defaultValueForSetting(id),
			}
			row, exists := byID[id]
			// Surface legacy auth.sessionTTL in admin UI when auth.session_ttl_seconds is not yet saved
			// (新键尚未写入时在后台回显旧键 auth.sessionTTL 的有效值，便于平滑迁移)
			if (!exists || row.Value == "") && id == GroupAuth+".session_ttl_seconds" {
				if legacyRow, ok := byID[legacyAuthSessionTTLID]; ok && legacyRow.Value != "" {
					row = legacyRow
					exists = true
				}
			}
			if exists && row.Value != "" {
				if f.Secret {
					view.IsSet = true
					if keyring != nil {
						if plain, openErr := keyring.Open(row.Value, aad(id)); openErr == nil {
							view.SecretHint = BuildSecretHint(id, string(plain))
						} else {
							view.SecretHint = "***"
						}
					} else {
						view.SecretHint = "***"
					}
				} else {
					view.Value = row.Value
					view.IsSet = true
				}
			} else if id == GroupTurnstile+"."+enabledKey && snap != nil && snap.Turnstile().Enabled {
				// Reflect implicit auto-enabled or fail-closed active Turnstile state when turnstile.enabled
				// is unset in DB so editing sibling fields never silently disables live protection
				// (数据库未显式写 turnstile.enabled 但运行时已自动开启或走拒绝侧时回显 "true"，防止编辑同组其他字段时误关线上校验)
				view.Value = "true"
			} else if !exists && id == GroupPublic+".featured_site_url" {
				// Surface the built-in featured partner URL when unset so admins can see and explicitly clear it
				// (未写入库时在后台回显默认置顶合作站地址，便于管理员直观查看或显式清空关闭)
				view.Value = defaultPublicFeaturedSiteURL
			}
			fields = append(fields, view)
		}
		groups = append(groups, AdminSettingGroupView{
			Name:       g.Name,
			Label:      g.Label,
			Configured: groupConfigured(snap, g.Name),
			Fields:     fields,
		})
	}
	return groups
}

func (s *Store) groupConfigured(name string) bool {
	return groupConfigured(s.Now(), name)
}

func groupConfigured(snap *Snapshot, name string) bool {
	if snap == nil {
		return false
	}
	switch name {
	case GroupSite:
		return snap.PublicURL() != "" || snap.MirrorURL() != ""
	case GroupAuth:
		_, ok := snap.Auth()
		return ok
	case GroupTurnstile:
		ts := snap.Turnstile()
		return ts.Enabled && !ts.Misconfigured
	case GroupProbe:
		return snap.Probe().Enabled
	case GroupNotify:
		return snap.Notify().Enabled
	case GroupProxy:
		return snap.Proxy().Configured()
	case GroupPublic:
		return snap.Public().Enabled
	default:
		return snap.configured(name)
	}
}

// prepareGroupSave validates incoming values for group g, preserves existing secrets on blank submission,
// rejects unknown or immutable fields, checks group-level required fields, and returns rows to upsert.
// (纯函数校验单组待保存设置：拒绝未知键与不可变字段、密钥留空保留旧密文、检查组级必填联动并加密新密文。)
func prepareGroupSave(
	g Group,
	existingByID map[string]Settings,
	incoming map[string]string,
	keyring *cryptox.Keyring,
) ([]*Settings, []string, error) {
	// Reject unknown or immutable keys before writing anything (拒绝未知字段或不可变字段)
	for rawKey := range incoming {
		id := rawKey
		if !strings.HasPrefix(rawKey, g.Name+".") {
			id = g.Name + "." + rawKey
		}
		f, exists := g.field(id)
		if !exists {
			return nil, nil, fmt.Errorf("%w: unknown setting key %q", bizerr.InvalidField(rawKey), rawKey)
		}
		if f.Immutable {
			return nil, nil, fmt.Errorf("%w: setting %s is immutable", bizerr.InvalidField(f.Key), id)
		}
	}

	mergedPlain := make(map[string]string, len(g.Fields))
	toUpsert := make([]*Settings, 0, len(g.Fields))
	changedKeys := make([]string, 0, len(g.Fields))

	for _, f := range g.Fields {
		id := g.ID(f)
		existing, rowExists := existingByID[id]

		// Resolve existing plaintext for validation of group-level required rules (还原已有明文以校验组内必填联动)
		existingPlain := ""
		if existing.Value != "" {
			if f.Secret {
				if keyring != nil {
					if p, openErr := keyring.Open(existing.Value, aad(id)); openErr == nil {
						existingPlain = string(p)
					}
				}
			} else {
				existingPlain = existing.Value
			}
		}

		rawVal, provided := incoming[f.Key]
		if !provided {
			rawVal, provided = incoming[id]
		}
		if !provided {
			mergedPlain[id] = existingPlain
			continue
		}

		trimmed := strings.TrimSpace(rawVal)
		if f.Secret {
			// Empty secret submission preserves existing ciphertext so admins can edit sibling toggles safely
			// (密钥字段留空提交时不覆盖已有密文，避免调整同组其他开关时误清密码)
			if trimmed == "" {
				mergedPlain[id] = existingPlain
				continue
			}
			if err := f.validate(trimmed); err != nil {
				return nil, nil, fmt.Errorf("%w: %s", bizerr.InvalidField(f.Key), err.Error())
			}
			if keyring == nil {
				return nil, nil, fmt.Errorf("seal setting %s: keyring is nil", id)
			}
			sealed, err := keyring.Seal([]byte(trimmed), aad(id))
			if err != nil {
				return nil, nil, fmt.Errorf("seal setting %s: %w", id, err)
			}
			mergedPlain[id] = trimmed
			toUpsert = append(toUpsert, &Settings{
				Id:     id,
				Value:  sealed,
				Secret: true,
			})
			changedKeys = append(changedKeys, id)
			continue
		}

		if trimmed != "" {
			if f.Type == domain.SettingBool {
				trimmed = strings.ToLower(trimmed)
			}
			if err := f.validate(trimmed); err != nil {
				return nil, nil, fmt.Errorf("%w: %s", bizerr.InvalidField(f.Key), err.Error())
			}
			if id == GroupSite+".public_url" || id == GroupSite+".mirror_url" || id == GroupPublic+".featured_site_url" {
				trimmed = strings.TrimRight(trimmed, "/")
			}
		}
		mergedPlain[id] = trimmed
		// Persist an explicit empty row when clearing a field that carries a non-empty built-in default
		// (对自带非空默认值的字段显式清空时写入空值行，确保重启与快照重载后明确保持关闭状态)
		clearBuiltInDefault := !rowExists && trimmed == "" && id == GroupPublic+".featured_site_url"
		if trimmed != existingPlain || clearBuiltInDefault {
			toUpsert = append(toUpsert, &Settings{
				Id:     id,
				Value:  trimmed,
				Secret: false,
			})
			changedKeys = append(changedKeys, id)
		}
	}

	if missingID, missing := missingRequired(g, mergedPlain); missing {
		key := strings.TrimPrefix(missingID, g.Name+".")
		return nil, nil, fmt.Errorf("%w: required setting %s is missing", bizerr.InvalidField(key), missingID)
	}

	slices.Sort(changedKeys)
	return toUpsert, changedKeys, nil
}

// SaveGroup validates, seals secrets, persists one admin-editable settings group in a single transaction
// alongside settings_logs and audit_logs, then bumps the Redis settings version and reloads the snapshot.
// Leaving a Secret field empty preserves the existing stored ciphertext instead of clearing it.
// (按组校验、加密密钥并在同事务写入 settings_logs 与 audit_logs，提交后递增 Redis 版本并热重载快照；密钥留空不覆盖旧密文。)
func (s *Store) SaveGroup(
	ctx context.Context,
	groupName string,
	incoming map[string]string,
	operatorID string,
	requestID string,
) (*AdminSettingGroupView, error) {
	if !IsAdminEditableGroup(groupName) {
		return nil, fmt.Errorf("%w: unsupported settings group %q", bizerr.InvalidField("group"), groupName)
	}
	g, ok := lookup(groupName)
	if !ok {
		return nil, fmt.Errorf("%w: unknown settings group %q", bizerr.InvalidField("group"), groupName)
	}

	existingRows, err := s.SettingsModel.FindByIDs(ctx, g.ids())
	if err != nil {
		return nil, fmt.Errorf("load settings group %s: %w", groupName, err)
	}
	existingByID := make(map[string]Settings, len(existingRows))
	for _, r := range existingRows {
		existingByID[r.Id] = r
	}

	toUpsert, changedKeys, err := prepareGroupSave(g, existingByID, incoming, s.Keyring)
	if err != nil {
		return nil, err
	}

	if len(toUpsert) > 0 {
		txErr := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := NewSettingsModel(tx).Upsert(ctx, toUpsert); err != nil {
				return fmt.Errorf("upsert settings group %s: %w", groupName, err)
			}
			if err := NewSettingsLogsModel(tx).RecordChange(ctx, requestID, operatorID, groupName, changedKeys); err != nil {
				return fmt.Errorf("record settings log for group %s: %w", groupName, err)
			}
			if err := NewAuditLogsModel(tx).RecordTx(ctx, AuditLogEntry{
				RequestID:  requestID,
				ActorID:    operatorID,
				Action:     "admin.settings.update",
				TargetType: "settings_group",
				TargetID:   groupName,
				Reason:     "admin settings hot update",
				Detail: map[string]any{
					"group":        groupName,
					"changed_keys": changedKeys,
				},
			}); err != nil {
				return fmt.Errorf("record audit log for settings group %s: %w", groupName, err)
			}
			return nil
		})
		if txErr != nil {
			return nil, txErr
		}

		if s.Rdb != nil {
			if err := s.Rdb.Incr(ctx, VersionKey).Err(); err != nil {
				logx.WithContext(ctx).Errorf("bump settings version after save group %s: %v", groupName, err)
			}
		}
		if err := s.Reload(ctx); err != nil {
			return nil, fmt.Errorf("reload settings after saving group %s: %w", groupName, err)
		}
		logx.WithContext(ctx).Infof("admin settings updated group=%s operator=%s keys=%v", groupName, operatorID, changedKeys)
	}

	groups, err := s.AdminGroups(ctx, []string{groupName})
	if err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return nil, fmt.Errorf("reload admin view for group %s: empty", groupName)
	}
	return &groups[0], nil
}
