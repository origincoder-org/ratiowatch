package monitor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/origincoder-org/ratiowatch/shared/service/notifier"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

const maxChannelNameRunes = 100

// ListChannels returns all non-deleted alert channels owned by userID in redacted form,
// enriched with the latest real alert delivery health via one batched DISTINCT ON query.
// (按用户归属返回全部未软删报警渠道的脱敏列表，并通过单次 DISTINCT ON 聚合查询补充近期真实投递健康态。)
func (s *Service) ListChannels(ctx context.Context, userID string) ([]ChannelView, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, bizerr.Unauthorized
	}

	rows, err := models.NewAlertChannelsModel(s.db).ListByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list user alert channels: %w", err)
	}
	channelIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		channelIDs = append(channelIDs, row.Id)
	}
	latestDeliveries, err := models.NewAlertDeliveriesModel(s.db).FindLatestByChannelIDsAndUser(ctx, channelIDs, userID)
	if err != nil {
		return nil, fmt.Errorf("list latest channel deliveries: %w", err)
	}
	return buildChannelViews(rows, latestDeliveries), nil
}

// CreateChannel validates credentials, seals them with cryptox AAD, and inserts or revives the channel
// scoped to userID in one transaction.
// (按用户归属校验渠道配置并加密，原子插入或复活同用户同类型同名渠道；复活旧行时按实际行 ID 重加密保证 AAD 一致)
func (s *Service) CreateChannel(ctx context.Context, userID string, in CreateChannelInput) (*ChannelView, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, bizerr.Unauthorized
	}
	if s.notifier == nil {
		return nil, fmt.Errorf("monitor: notifier dependency is nil")
	}
	kind, ok := domain.ParseChannelKind(strings.TrimSpace(in.Kind))
	if !ok {
		return nil, fmt.Errorf("%w: unsupported kind %q", bizerr.ChannelConfigInvalid, in.Kind)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > maxChannelNameRunes {
		return nil, fmt.Errorf("%w: invalid channel name", bizerr.ChannelConfigInvalid)
	}

	cleanCfg, maskedTarget, hasSecret, err := s.notifier.ValidateAndMask(kind, notifier.Config{
		WebhookURL: in.WebhookURL,
		Secret:     in.Secret,
		BotToken:   in.BotToken,
		ChatID:     in.ChatID,
	})
	if err != nil {
		return nil, err
	}

	maxChannels := s.notifySettings().MaxChannelsPerUser

	var saved models.AlertChannels
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		chModel := models.NewAlertChannelsModel(tx)

		// Serialize per-user channel creation under a transaction-scoped advisory lock to enforce quota safely
		// (使用用户级事务咨询锁串行化渠道计数，防止并发创建突破单账号渠道上限)
		if maxChannels > 0 {
			if err := tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(?)", quotaAdvisoryLockKey("channels", userID)).Error; err != nil {
				return fmt.Errorf("lock user channel quota: %w", err)
			}
			curChannels, err := chModel.CountByUser(ctx, userID)
			if err != nil {
				return fmt.Errorf("count user channels in tx: %w", err)
			}
			if curChannels >= int64(maxChannels) {
				return fmt.Errorf("%w: user=%s count=%d limit=%d", bizerr.ChannelQuotaExceededWithLimit(maxChannels), userID, curChannels, maxChannels)
			}
		}

		preID := uuid.NewString()
		cipherBytes, sealErr := s.notifier.SealConfig(preID, kind, cleanCfg)
		if sealErr != nil {
			return sealErr
		}

		row := &models.AlertChannels{
			Id:           preID,
			UserId:       userID,
			ChannelKey:   models.BuildChannelKey(userID, kind, name),
			Kind:         kind,
			Name:         name,
			ConfigCipher: cipherBytes,
			MaskedTarget: maskedTarget,
			HasSecret:    hasSecret,
			Enabled:      in.Enabled,
		}
		created, cErr := chModel.ReviveOrInsert(ctx, row)
		if cErr != nil {
			if errors.Is(cErr, models.ErrAlreadyExists) || models.IsDuplicate(cErr) {
				return fmt.Errorf("%w: channel %s/%s", bizerr.ChannelNameConflict, kind, name)
			}
			return fmt.Errorf("create or revive alert channel: %w", cErr)
		}

		// When a soft-deleted row was revived, PostgreSQL kept its original ID; re-seal under that ID in the same tx
		// (复活软删旧行时 PostgreSQL 保留原行 ID，须在同一事务内按原 ID 重封密文以确保 AAD 匹配)
		if created.Id != preID {
			resealed, rErr := s.notifier.SealConfig(created.Id, kind, cleanCfg)
			if rErr != nil {
				return rErr
			}
			if uErr := chModel.UpdateFields(ctx, created.Id, models.AlertChannelUpdate{
				ConfigCipher: resealed,
			}); uErr != nil {
				return fmt.Errorf("reseal revived channel %s: %w", created.Id, uErr)
			}
			created.ConfigCipher = resealed
		}

		saved = *created
		return nil
	})
	if err != nil {
		return nil, err
	}
	logx.WithContext(ctx).Infof("alert channel created id=%s user=%s kind=%s name=%s enabled=%v", saved.Id, userID, kind, name, in.Enabled)

	view := channelViewFromModel(saved)
	return &view, nil
}

// UpdateChannel updates channel metadata, enabled flag, and/or credentials for a channel owned by userID.
// Cross-user IDs return bizerr.ChannelNotFound (404) to prevent ID enumeration.
// (按用户归属更新渠道名称、启停或凭据，未传入凭据保持原密文不变；跨用户访问返回 404 防枚举)
func (s *Service) UpdateChannel(ctx context.Context, userID, id string, in UpdateChannelInput) (*ChannelView, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, bizerr.Unauthorized
	}
	if s.notifier == nil {
		return nil, fmt.Errorf("monitor: notifier dependency is nil")
	}

	var (
		updatedKind domain.ChannelKind
		credChanged bool
	)
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		chModel := models.NewAlertChannelsModel(tx)
		existing, err := chModel.FindOneByUser(ctx, id, userID)
		if err != nil {
			return fmt.Errorf("find channel %s: %w", id, err)
		}
		if existing == nil {
			return fmt.Errorf("%w: channel %s", bizerr.ChannelNotFound, id)
		}

		update := models.AlertChannelUpdate{
			Enabled: in.Enabled,
		}
		if in.Name != nil {
			name := strings.TrimSpace(*in.Name)
			if name == "" || len([]rune(name)) > maxChannelNameRunes {
				return fmt.Errorf("%w: invalid channel name", bizerr.ChannelConfigInvalid)
			}
			key := models.BuildChannelKey(userID, existing.Kind, name)
			update.Name = &name
			update.ChannelKey = &key
		}

		credChanged = in.WebhookURL != nil || in.Secret != nil || in.ClearSecret || in.BotToken != nil || in.ChatID != nil
		if credChanged {
			cfg, openErr := s.notifier.OpenConfig(existing.Id, existing.Kind, existing.ConfigCipher)
			if openErr != nil {
				return fmt.Errorf("open channel %s config: %w", existing.Id, openErr)
			}
			if in.WebhookURL != nil && strings.TrimSpace(*in.WebhookURL) != "" {
				cfg.WebhookURL = strings.TrimSpace(*in.WebhookURL)
			}
			if in.ClearSecret {
				cfg.Secret = ""
			} else if in.Secret != nil && strings.TrimSpace(*in.Secret) != "" {
				cfg.Secret = strings.TrimSpace(*in.Secret)
			}
			if in.BotToken != nil && strings.TrimSpace(*in.BotToken) != "" {
				cfg.BotToken = strings.TrimSpace(*in.BotToken)
			}
			if in.ChatID != nil && strings.TrimSpace(*in.ChatID) != "" {
				cfg.ChatID = strings.TrimSpace(*in.ChatID)
			}

			cleanCfg, maskedTarget, hasSecret, vErr := s.notifier.ValidateAndMask(existing.Kind, cfg)
			if vErr != nil {
				return vErr
			}
			cipherBytes, sErr := s.notifier.SealConfig(existing.Id, existing.Kind, cleanCfg)
			if sErr != nil {
				return sErr
			}
			update.ConfigCipher = cipherBytes
			update.MaskedTarget = &maskedTarget
			update.HasSecret = &hasSecret
		}

		if err := chModel.UpdateFields(ctx, existing.Id, update); err != nil {
			if errors.Is(err, models.ErrConflict) {
				return fmt.Errorf("%w: channel %s", bizerr.ChannelNotFound, existing.Id)
			}
			if models.IsDuplicate(err) {
				return fmt.Errorf("%w: channel name conflict", bizerr.ChannelNameConflict)
			}
			return fmt.Errorf("update channel %s: %w", existing.Id, err)
		}

		updatedKind = existing.Kind
		return nil
	})
	if err != nil {
		return nil, err
	}
	logx.WithContext(ctx).Infof("alert channel updated id=%s user=%s kind=%s creds_changed=%v", id, userID, updatedKind, credChanged)

	updated, err := models.NewAlertChannelsModel(s.db).FindOneByUser(ctx, id, userID)
	if err != nil {
		return nil, fmt.Errorf("reload channel %s: %w", id, err)
	}
	if updated == nil {
		return nil, fmt.Errorf("%w: channel %s", bizerr.ChannelNotFound, id)
	}
	latestDeliveries, err := models.NewAlertDeliveriesModel(s.db).FindLatestByChannelIDsAndUser(ctx, []string{updated.Id}, userID)
	if err != nil {
		return nil, fmt.Errorf("load latest delivery for channel %s: %w", id, err)
	}
	views := buildChannelViews([]models.AlertChannels{*updated}, latestDeliveries)
	return &views[0], nil
}

// DeleteChannel soft-deletes the alert channel owned by userID and prunes stale references from userID's active sites
// in the same transaction.
// (按用户归属软删报警渠道并仅清理同一用户名下活跃站点的失效引用，严禁物理硬删)
func (s *Service) DeleteChannel(ctx context.Context, userID, id string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return bizerr.Unauthorized
	}

	var (
		deletedKind domain.ChannelKind
		deletedName string
	)
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		chModel := models.NewAlertChannelsModel(tx)
		sitesModel := models.NewMonitoredSitesModel(tx)

		existing, err := chModel.FindOneByUser(ctx, id, userID)
		if err != nil {
			return fmt.Errorf("find channel %s for delete: %w", id, err)
		}
		if existing == nil {
			return fmt.Errorf("%w: channel %s", bizerr.ChannelNotFound, id)
		}
		if err := chModel.SoftDeleteByUser(ctx, id, userID); err != nil {
			if errors.Is(err, models.ErrConflict) {
				return fmt.Errorf("%w: channel %s", bizerr.ChannelNotFound, id)
			}
			return fmt.Errorf("soft delete channel %s: %w", id, err)
		}

		// Prune references to the deleted channel strictly across the same user's active sites
		// (仅清理同一用户活跃站点中的失效渠道引用，严防跨租户修改)
		sites, err := sitesModel.ListByUser(ctx, userID)
		if err != nil {
			return fmt.Errorf("list user sites to prune channel %s: %w", id, err)
		}
		for _, st := range sites {
			ids := unmarshalStringSliceJSON(st.ChannelIds)
			if !slices.Contains(ids, id) {
				continue
			}
			next := make([]string, 0, len(ids)-1)
			for _, cid := range ids {
				if cid != id {
					next = append(next, cid)
				}
			}
			encoded, mErr := sonic.ConfigStd.MarshalToString(next)
			if mErr != nil {
				return fmt.Errorf("marshal pruned channel ids for site %s: %w", st.Id, mErr)
			}
			if uErr := sitesModel.UpdateConfig(ctx, st.Id, models.MonitoredSiteConfigUpdate{
				ChannelIds: &encoded,
			}); uErr != nil && !errors.Is(uErr, models.ErrConflict) {
				return fmt.Errorf("prune deleted channel %s from site %s: %w", id, st.Id, uErr)
			}
		}

		deletedKind = existing.Kind
		deletedName = existing.Name
		return nil
	}); err != nil {
		return err
	}
	logx.WithContext(ctx).Infof("alert channel soft-deleted id=%s user=%s kind=%s name=%s", id, userID, deletedKind, deletedName)
	return nil
}

// TestChannel decrypts the credentials of a channel owned by userID, sends a live test alert outside any DB transaction,
// records an append-only alert_deliveries row (is_test=true), and updates last_test_* fields.
// (按用户归属解密凭据并在事务外实时推送测试告警，永久留痕至 alert_deliveries 并更新渠道测试结果；跨用户返回 404)
func (s *Service) TestChannel(ctx context.Context, userID, id string) (*TestChannelOutput, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, bizerr.Unauthorized
	}
	if s.notifier == nil {
		return nil, fmt.Errorf("monitor: notifier dependency is nil")
	}
	chModel := models.NewAlertChannelsModel(s.db)
	ch, err := chModel.FindOneByUser(ctx, id, userID)
	if err != nil {
		return nil, fmt.Errorf("find channel %s for test: %w", id, err)
	}
	if ch == nil {
		return nil, fmt.Errorf("%w: channel %s", bizerr.ChannelNotFound, id)
	}
	if err := s.checkTestChannelRateLimit(ctx, userID); err != nil {
		return nil, err
	}

	cfg, err := s.notifier.OpenConfig(ch.Id, ch.Kind, ch.ConfigCipher)
	if err != nil {
		return nil, fmt.Errorf("open channel %s config for test: %w", ch.Id, err)
	}

	reqID := request.IDFrom(ctx)
	keySuffix := reqID
	if keySuffix == "" {
		keySuffix = uuid.NewString()
	} else {
		keySuffix = reqID + ":" + uuid.NewString()[:8]
	}
	delivery := &models.AlertDeliveries{
		UserId:       ch.UserId,
		RequestId:    reqID,
		DispatchKey:  models.ChannelTestDispatchKey(keySuffix, ch.Id),
		AlertEventId: nil,
		ChannelId:    ch.Id,
		ChannelKind:  ch.Kind,
		IsTest:       true,
		Status:       domain.DeliveryStatusPending,
		Attempts:     0,
	}
	deliveriesModel := models.NewAlertDeliveriesModel(s.db)
	if _, err := deliveriesModel.InsertDedup(ctx, delivery); err != nil {
		return nil, fmt.Errorf("insert test delivery for channel %s: %w", ch.Id, err)
	}

	// Outbound HTTP send runs outside any DB transaction using the user's preferred notification language
	// (严禁在事务内执行外部推送，并按用户通知语言渲染测试模板)
	notifyLang := s.loadUserNotifyLang(ctx, userID)
	sendErr := s.notifier.SendTestWithLang(ctx, *ch, cfg, notifyLang)
	testedAt := s.now()

	// Detach post-HTTP persistence from caller cancellation so alert_deliveries never stalls in pending
	// (外部 HTTP 完成后改用 WithoutCancel 落库结果，防止客户端超时断连留下永久 pending)
	writeCtx, cancelWrite := context.WithTimeout(context.WithoutCancel(ctx), postHTTPWriteTimeout)
	defer cancelWrite()

	if sendErr != nil {
		safeErr := notifier.SafeErrorSummary(sendErr)
		if uErr := deliveriesModel.UpdateOutcome(writeCtx, delivery.Id, domain.DeliveryStatusFailed, 1, nil, safeErr); uErr != nil {
			return nil, fmt.Errorf("record failed test delivery %s: %w", delivery.Id, uErr)
		}
		if uErr := chModel.UpdateTestResult(writeCtx, ch.Id, testedAt, false, safeErr); uErr != nil && !errors.Is(uErr, models.ErrConflict) {
			return nil, fmt.Errorf("update channel %s test failure: %w", ch.Id, uErr)
		}
		return nil, fmt.Errorf("%w: %s", bizerr.ChannelTestFailed, safeErr)
	}

	if uErr := deliveriesModel.UpdateOutcome(writeCtx, delivery.Id, domain.DeliveryStatusSent, 1, &testedAt, ""); uErr != nil {
		return nil, fmt.Errorf("record sent test delivery %s: %w", delivery.Id, uErr)
	}
	if uErr := chModel.UpdateTestResult(writeCtx, ch.Id, testedAt, true, ""); uErr != nil && !errors.Is(uErr, models.ErrConflict) {
		return nil, fmt.Errorf("update channel %s test success: %w", ch.Id, uErr)
	}

	return &TestChannelOutput{
		OK:     true,
		SentAt: testedAt,
	}, nil
}

func channelViewFromModel(row models.AlertChannels) ChannelView {
	return ChannelView{
		ID:            row.Id,
		Kind:          row.Kind,
		Name:          row.Name,
		MaskedTarget:  row.MaskedTarget,
		HasSecret:     row.HasSecret,
		Enabled:       row.Enabled,
		LastTestAt:    row.LastTestAt,
		LastTestError: row.LastTestError,
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
	}
}

func buildChannelViews(rows []models.AlertChannels, latestDeliveries []models.AlertDeliveries) []ChannelView {
	latestByChannel := make(map[string]models.AlertDeliveries, len(latestDeliveries))
	for _, d := range latestDeliveries {
		latestByChannel[d.ChannelId] = d
	}
	out := make([]ChannelView, 0, len(rows))
	for _, row := range rows {
		view := channelViewFromModel(row)
		if d, ok := latestByChannel[row.Id]; ok {
			at := d.CreatedAt
			if d.SentAt != nil && !d.SentAt.IsZero() {
				at = *d.SentAt
			} else if !d.UpdatedAt.IsZero() {
				at = d.UpdatedAt
			}
			atCopy := at
			view.LastDeliveryAt = &atCopy
			view.LastDeliveryStatus = d.Status.String()
			view.LastDeliveryError = d.LastError
		}
		out = append(out, view)
	}
	return out
}

func (s *Service) loadUserNotifyLang(ctx context.Context, userID string) domain.ResponseLanguage {
	if s.db == nil || strings.TrimSpace(userID) == "" {
		return domain.ResponseChinese
	}
	user, err := models.NewAuthUsersModel(s.db).FindOne(ctx, userID)
	if err != nil {
		logx.WithContext(ctx).Errorf("load user notify_lang user=%s: %v", userID, err)
		return domain.ResponseChinese
	}
	if user == nil {
		return domain.ResponseChinese
	}
	return domain.NormalizeResponseLanguage(user.NotifyLang)
}
