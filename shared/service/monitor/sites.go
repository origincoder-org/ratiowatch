package monitor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/origincoder-org/ratiowatch/shared/service/identity"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

const maxSiteRemarkRunes = 64

type selectedGroup struct {
	group                probe.Group
	alertThresholdMicros *int64
}

// PreviewSite validates site parameters, enforces per-IP rate limits and anonymous proxy restrictions,
// and fetches the current upstream group list without persisting anything.
// (免登录或登录后实时试测中转站分组倍率：智能提取域名、支持 auto 协议探测、按 IP 限频，匿名调用严禁覆盖代理模式。)
func (s *Service) PreviewSite(ctx context.Context, in PreviewSiteInput) (*PreviewSiteOutput, error) {
	userID := strings.TrimSpace(in.UserID)
	rawProxyMode := strings.TrimSpace(in.ProxyMode)

	var (
		proxyMode domain.ProxyMode
		err       error
	)
	if userID == "" {
		// Unauthenticated callers always follow global proxy.enabled && proxy.for_probe and may not override proxy_mode
		// (未登录试测仅允许省略或 auto，严禁显式覆盖 proxy_mode)
		if rawProxyMode != "" && rawProxyMode != domain.ProxyModeAuto.String() {
			return nil, fmt.Errorf("%w: anonymous preview cannot override proxy_mode", bizerr.Unauthorized)
		}
		proxyMode = domain.ProxyModeAuto
	} else {
		proxyMode, err = s.resolveSiteProxyMode(rawProxyMode)
		if err != nil {
			return nil, err
		}
	}

	proto, auto, ok := domain.ParsePreviewProtocol(in.Protocol)
	if !ok {
		return nil, fmt.Errorf("%w: protocol %q", bizerr.SiteProtocolInvalid, in.Protocol)
	}
	normHost, err := domain.NormalizeHost(in.Host)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", bizerr.SiteHostBlocked, err)
	}
	if in.RatioPath != "" {
		checkProto := proto
		if auto {
			checkProto = domain.SiteProtocolSub2API
		}
		if _, pErr := domain.NormalizeRatioPath(checkProto, in.RatioPath); pErr != nil {
			return nil, fmt.Errorf("%w: %v", bizerr.SitePathInvalid, pErr)
		}
	}

	clientIP := resolveClientIP(ctx, in.ClientIP)
	if err := identity.CheckPreviewRateLimit(ctx, s.rdb, clientIP); err != nil {
		return nil, err
	}

	res, err := s.probe.ProbeWithOptions(ctx, probe.ProbeRequest{
		Host:      normHost,
		Protocol:  strings.TrimSpace(in.Protocol),
		RatioPath: in.RatioPath,
		ProxyMode: proxyMode,
		Timeout:   s.probeSettings().Timeout,
	})
	if err != nil {
		return nil, err
	}
	return &PreviewSiteOutput{
		Host:         res.Host,
		Protocol:     res.Protocol,
		RatioPath:    res.RatioPath,
		IsCustomPath: res.IsCustomPath,
		Groups:       res.Groups,
	}, nil
}

// ListFollows returns all active monitored sites owned by userID with today-vs-baseline summaries,
// threshold status, proxy availability, and enabled channel count.
// (按用户维度返回全部活跃监控站点、分组对比与阈值状态、最近快照、全局代理状态与启用渠道数)
func (s *Service) ListFollows(ctx context.Context, userID string) (*ListFollowsOutput, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, bizerr.Unauthorized
	}

	channels, err := models.NewAlertChannelsModel(s.db).ListByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list user channels: %w", err)
	}
	liveChannelIDs := make(map[string]struct{}, len(channels))
	enabledCount := 0
	for _, ch := range channels {
		liveChannelIDs[ch.Id] = struct{}{}
		if ch.Enabled {
			enabledCount++
		}
	}

	sites, err := models.NewMonitoredSitesModel(s.db).ListByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list user sites: %w", err)
	}

	groups, err := models.NewFollowedGroupsModel(s.db).ListByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list user followed groups: %w", err)
	}

	now := s.now()
	todayDate := domain.BizDate(now)
	yesterdayDate := domain.YesterdayBizDate(now)

	siteIDs := make([]string, 0, len(sites))
	for _, site := range sites {
		siteIDs = append(siteIDs, site.Id)
	}
	ratios, err := models.NewDailyGroupRatiosModel(s.db).ListRangeBySites(ctx, siteIDs, yesterdayDate, todayDate)
	if err != nil {
		return nil, fmt.Errorf("list user daily ratios: %w", err)
	}

	groupsBySite := make(map[string][]models.FollowedGroups, len(sites))
	for _, g := range groups {
		groupsBySite[g.SiteId] = append(groupsBySite[g.SiteId], g)
	}
	todayIndex, yesterdayIndex := indexRatiosByDate(ratios, todayDate, yesterdayDate)

	var lastProbeAt *time.Time
	views := make([]FollowedSiteView, 0, len(sites))
	for _, site := range sites {
		lastProbeAt = maxTimePtr(lastProbeAt, site.LastProbeAt)
		views = append(views, buildFollowedSiteView(site, groupsBySite[site.Id], todayIndex[site.Id], yesterdayIndex[site.Id], liveChannelIDs))
	}

	return &ListFollowsOutput{
		EnabledChannelCount: enabledCount,
		LastProbeAt:         lastProbeAt,
		ProxyConfigured:     s.proxyConfigured(),
		Sites:               views,
	}, nil
}

// CreateFollow validates inputs, probes the upstream endpoint outside any transaction, and then
// atomically creates/revives the site owned by userID along with followed groups, thresholds,
// today's snapshots, and probe log.
// (校验参数并在事务外实时探测，通过后在单事务内为用户建站/复活、写入关注分组与阈值、当日快照与探测日志)
func (s *Service) CreateFollow(ctx context.Context, userID string, in CreateFollowInput) (*FollowedSiteView, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, bizerr.Unauthorized
	}

	proto, ok := domain.ParseSiteProtocol(strings.TrimSpace(in.Protocol))
	if !ok {
		return nil, fmt.Errorf("%w: protocol %q", bizerr.SiteProtocolInvalid, in.Protocol)
	}
	normHost, err := domain.NormalizeHost(in.Host)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", bizerr.SiteHostBlocked, err)
	}
	normPath, err := domain.NormalizeRatioPath(proto, in.RatioPath)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", bizerr.SitePathInvalid, err)
	}
	proxyMode, err := s.resolveSiteProxyMode(in.ProxyMode)
	if err != nil {
		return nil, err
	}
	if len(in.Groups) == 0 {
		return nil, bizerr.InvalidField("groups")
	}
	if err := validateGroupThresholds(in.Groups); err != nil {
		return nil, err
	}
	remark, err := normalizeSiteRemark(in.Remark)
	if err != nil {
		return nil, err
	}
	muted := false
	if in.Muted != nil {
		muted = *in.Muted
	}
	notifyOnlyIncrease := false
	if in.NotifyOnlyIncrease != nil {
		notifyOnlyIncrease = *in.NotifyOnlyIncrease
	}
	minDeltaBps := int64(0)
	if in.MinDeltaBps != nil {
		v, ok := domain.NormalizeMinDeltaBps(*in.MinDeltaBps)
		if !ok {
			return nil, fmt.Errorf("%w: min_delta_bps %d out of range", bizerr.InvalidField("min_delta_bps"), *in.MinDeltaBps)
		}
		minDeltaBps = v
	}
	aggregateAlerts := true
	if in.AggregateAlerts != nil {
		aggregateAlerts = *in.AggregateAlerts
	}

	channelIDs, err := s.validateChannelIDs(ctx, userID, in.ChannelIDs)
	if err != nil {
		return nil, err
	}

	// Fast conflict and quota checks before calling the upstream endpoint
	// (请求上游前先拦截同用户重复关注与单账号站点配额超限，避免无效出站探测)
	sitesRead := models.NewMonitoredSitesModel(s.db)
	existing, err := sitesRead.FindBySiteKey(ctx, models.BuildSiteKey(userID, normHost, normPath))
	if err != nil {
		return nil, fmt.Errorf("check existing site %s%s: %w", normHost, normPath, err)
	}
	if existing != nil {
		return nil, fmt.Errorf("%w: site %s%s", bizerr.SiteAlreadyFollowed, normHost, normPath)
	}
	probeCfg := s.probeSettings()
	if probeCfg.MaxSitesPerUser > 0 {
		curSites, countErr := sitesRead.CountByUser(ctx, userID)
		if countErr != nil {
			return nil, fmt.Errorf("count user sites before create: %w", countErr)
		}
		if curSites >= int64(probeCfg.MaxSitesPerUser) {
			return nil, fmt.Errorf("%w: user=%s count=%d limit=%d", bizerr.SiteQuotaExceededWithLimit(probeCfg.MaxSitesPerUser), userID, curSites, probeCfg.MaxSitesPerUser)
		}
	}

	// Live probe strictly outside DB transactions using the chosen proxy mode (事务外按选定代理模式实时探测，失败绝不建脏站)
	probeRes, err := s.probe.FetchWithProxy(ctx, normHost, proto, normPath, proxyMode, probeCfg.Timeout)
	if err != nil {
		return nil, err
	}

	fetchedByKey := make(map[string]probe.Group, len(probeRes.Groups))
	for _, g := range probeRes.Groups {
		fetchedByKey[g.GroupKey] = g
	}

	selectedGroups, err := resolveSelectedGroups(in.Groups, fetchedByKey)
	if err != nil {
		return nil, err
	}

	latestJSON, err := sonic.ConfigStd.MarshalToString(probeRes.Groups)
	if err != nil {
		return nil, fmt.Errorf("marshal latest groups: %w", err)
	}
	channelIDsJSON, err := sonic.ConfigStd.MarshalToString(channelIDs)
	if err != nil {
		return nil, fmt.Errorf("marshal channel ids: %w", err)
	}

	now := s.now()
	bizDate := domain.BizDate(now)
	reqID := request.IDFrom(ctx)
	var siteID string

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		sitesModel := models.NewMonitoredSitesModel(tx)
		groupsModel := models.NewFollowedGroupsModel(tx)
		dailyModel := models.NewDailyGroupRatiosModel(tx)
		probeLogsModel := models.NewProbeLogsModel(tx)

		// Serialize per-user site creation under a transaction-scoped advisory lock to prevent concurrent quota bypass
		// (使用用户级事务咨询锁串行化建站计数，防止并发请求突破单账号站点上限)
		if probeCfg.MaxSitesPerUser > 0 {
			if err := tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(?)", quotaAdvisoryLockKey("sites", userID)).Error; err != nil {
				return fmt.Errorf("lock user site quota: %w", err)
			}
			curSites, err := sitesModel.CountByUser(ctx, userID)
			if err != nil {
				return fmt.Errorf("count user sites in tx: %w", err)
			}
			if curSites >= int64(probeCfg.MaxSitesPerUser) {
				return fmt.Errorf("%w: user=%s count=%d limit=%d", bizerr.SiteQuotaExceededWithLimit(probeCfg.MaxSitesPerUser), userID, curSites, probeCfg.MaxSitesPerUser)
			}
		}

		site, err := sitesModel.ReviveOrInsert(ctx, &models.MonitoredSites{
			UserId:             userID,
			SiteKey:            models.BuildSiteKey(userID, normHost, normPath),
			Host:               normHost,
			Protocol:           proto,
			ProxyMode:          proxyMode,
			RatioPath:          normPath,
			ChannelIds:         channelIDsJSON,
			Remark:             remark,
			Muted:              muted,
			NotifyOnlyIncrease: notifyOnlyIncrease,
			MinDeltaBps:        minDeltaBps,
			AggregateAlerts:    aggregateAlerts,
			Status:             domain.SiteStatusActive,
			FailStreak:         0,
			LastOkAt:           &now,
			LastProbeAt:        &now,
			LastError:          "",
			LatestGroupsJson:   latestJSON,
		})
		if err != nil {
			if errors.Is(err, models.ErrAlreadyExists) || models.IsDuplicate(err) {
				return fmt.Errorf("%w: site %s%s", bizerr.SiteAlreadyFollowed, normHost, normPath)
			}
			return fmt.Errorf("create or revive site: %w", err)
		}
		siteID = site.Id

		groupRows := make([]*models.FollowedGroups, 0, len(selectedGroups))
		for _, fg := range selectedGroups {
			groupRows = append(groupRows, &models.FollowedGroups{
				UserId:               userID,
				GroupUniqueKey:       models.FollowedGroupUniqueKey(siteID, fg.group.GroupKey),
				SiteId:               siteID,
				GroupKey:             fg.group.GroupKey,
				UpstreamGroupId:      fg.group.UpstreamGroupID,
				DisplayName:          fg.group.Name,
				PreviousName:         "",
				Status:               domain.GroupStatusActive,
				AlertThresholdMicros: fg.alertThresholdMicros,
			})
		}
		if err := groupsModel.UpsertRevive(ctx, groupRows); err != nil {
			return fmt.Errorf("upsert followed groups for site %s: %w", siteID, err)
		}

		for _, g := range probeRes.Groups {
			snap := &models.DailyGroupRatios{
				SnapshotKey:      models.DailyRatioSnapshotKey(siteID, bizDate, g.GroupKey),
				SiteId:           siteID,
				BizDate:          bizDate,
				GroupKey:         g.GroupKey,
				GroupName:        g.Name,
				FirstRatioMicros: g.RatioMicros,
				RatioMicros:      g.RatioMicros,
			}
			if err := dailyModel.UpsertTodayOverwrite(ctx, snap); err != nil {
				return fmt.Errorf("upsert initial ratio snapshot for site %s group %s: %w", siteID, g.GroupKey, err)
			}
		}

		if err := probeLogsModel.InsertOne(ctx, &models.ProbeLogs{
			RequestId:     reqID,
			SiteId:        siteID,
			TriggerSource: domain.ProbeTriggerCreate,
			HttpStatus:    probeRes.HTTPStatus,
			Success:       true,
			GroupCount:    len(probeRes.Groups),
			DurationMs:    probeRes.Duration.Milliseconds(),
		}); err != nil {
			return fmt.Errorf("insert initial probe log for site %s: %w", siteID, err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}
	logx.WithContext(ctx).Infof("monitored site created id=%s user=%s host=%s protocol=%s proxy_mode=%s groups=%d", siteID, userID, normHost, proto, proxyMode, len(selectedGroups))

	return s.loadFollowedSiteView(ctx, userID, siteID)
}

// UpdateFollow updates a site's protocol, ratio_path, proxy_mode, and/or bound alert channels for userID.
// Cross-user IDs always return bizerr.SiteNotFound (404) to prevent ID enumeration.
// (按用户归属更新站点协议、路径、代理模式或绑定渠道；跨用户访问一律返回 404 防枚举)
func (s *Service) UpdateFollow(ctx context.Context, userID, id string, in UpdateFollowInput) (*FollowedSiteView, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, bizerr.Unauthorized
	}

	site, err := models.NewMonitoredSitesModel(s.db).FindOneByUser(ctx, id, userID)
	if err != nil {
		return nil, fmt.Errorf("find site %s: %w", id, err)
	}
	if site == nil {
		return nil, fmt.Errorf("%w: site %s", bizerr.SiteNotFound, id)
	}

	targetProto := site.Protocol
	if in.Protocol != nil && strings.TrimSpace(*in.Protocol) != "" {
		parsed, ok := domain.ParseSiteProtocol(strings.TrimSpace(*in.Protocol))
		if !ok {
			return nil, fmt.Errorf("%w: protocol %q", bizerr.SiteProtocolInvalid, *in.Protocol)
		}
		targetProto = parsed
	}

	targetPath := site.RatioPath
	if in.RatioPath != nil {
		normPath, pErr := domain.NormalizeRatioPath(targetProto, *in.RatioPath)
		if pErr != nil {
			return nil, fmt.Errorf("%w: %v", bizerr.SitePathInvalid, pErr)
		}
		targetPath = normPath
	} else if targetProto != site.Protocol && site.RatioPath == site.Protocol.DefaultRatioPath() {
		targetPath = targetProto.DefaultRatioPath()
	}

	targetProxyMode := effectiveProxyMode(site.ProxyMode)
	if in.ProxyMode != nil {
		parsedMode, mErr := s.resolveSiteProxyMode(*in.ProxyMode)
		if mErr != nil {
			return nil, mErr
		}
		targetProxyMode = parsedMode
	}

	endpointChanged := targetProto != site.Protocol || targetPath != site.RatioPath
	newSiteKey := models.BuildSiteKey(userID, site.Host, targetPath)
	if newSiteKey != site.SiteKey {
		conflict, cErr := models.NewMonitoredSitesModel(s.db).FindBySiteKey(ctx, newSiteKey)
		if cErr != nil {
			return nil, fmt.Errorf("check site key conflict: %w", cErr)
		}
		if conflict != nil && conflict.Id != site.Id {
			return nil, fmt.Errorf("%w: site %s%s", bizerr.SiteAlreadyFollowed, site.Host, targetPath)
		}
	}

	var channelIDsJSON *string
	if in.UpdateChannels || len(in.ChannelIDs) > 0 {
		validatedIDs, cErr := s.validateChannelIDs(ctx, userID, in.ChannelIDs)
		if cErr != nil {
			return nil, cErr
		}
		encoded, mErr := sonic.ConfigStd.MarshalToString(validatedIDs)
		if mErr != nil {
			return nil, fmt.Errorf("marshal channel ids: %w", mErr)
		}
		channelIDsJSON = &encoded
	}

	var normRemark *string
	if in.Remark != nil {
		trimmed, rErr := normalizeSiteRemark(*in.Remark)
		if rErr != nil {
			return nil, rErr
		}
		normRemark = &trimmed
	}
	var normMinDeltaBps *int64
	if in.MinDeltaBps != nil {
		v, ok := domain.NormalizeMinDeltaBps(*in.MinDeltaBps)
		if !ok {
			return nil, fmt.Errorf("%w: min_delta_bps %d out of range", bizerr.InvalidField("min_delta_bps"), *in.MinDeltaBps)
		}
		normMinDeltaBps = &v
	}

	var probeRes *probe.Result
	var latestJSON string
	if endpointChanged {
		probeRes, err = s.probe.FetchWithProxy(ctx, site.Host, targetProto, targetPath, targetProxyMode, s.probeSettings().Timeout)
		if err != nil {
			return nil, err
		}
		latestJSON, err = sonic.ConfigStd.MarshalToString(probeRes.Groups)
		if err != nil {
			return nil, fmt.Errorf("marshal latest groups: %w", err)
		}
	}

	now := s.now()
	bizDate := domain.BizDate(now)

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		sitesModel := models.NewMonitoredSitesModel(tx)
		liveSite, fErr := sitesModel.FindOneByUser(ctx, site.Id, userID)
		if fErr != nil {
			return fmt.Errorf("reload site %s in update tx: %w", site.Id, fErr)
		}
		if liveSite == nil {
			return fmt.Errorf("%w: site %s", bizerr.SiteNotFound, site.Id)
		}

		fields := models.MonitoredSiteConfigUpdate{
			ChannelIds:         channelIDsJSON,
			Remark:             normRemark,
			Muted:              in.Muted,
			NotifyOnlyIncrease: in.NotifyOnlyIncrease,
			MinDeltaBps:        normMinDeltaBps,
			AggregateAlerts:    in.AggregateAlerts,
		}
		if targetProto != liveSite.Protocol {
			fields.Protocol = &targetProto
		}
		if targetProxyMode != effectiveProxyMode(liveSite.ProxyMode) {
			fields.ProxyMode = &targetProxyMode
		}
		if targetPath != liveSite.RatioPath {
			fields.RatioPath = &targetPath
			fields.SiteKey = &newSiteKey
		}

		if err := sitesModel.UpdateConfig(ctx, liveSite.Id, fields); err != nil {
			if errors.Is(err, models.ErrConflict) {
				return fmt.Errorf("%w: site %s", bizerr.SiteNotFound, liveSite.Id)
			}
			if models.IsDuplicate(err) {
				return fmt.Errorf("%w: site %s%s", bizerr.SiteAlreadyFollowed, liveSite.Host, targetPath)
			}
			return fmt.Errorf("update site config %s: %w", liveSite.Id, err)
		}

		if probeRes != nil {
			if err := sitesModel.RecordProbeSuccess(ctx, liveSite.Id, now, latestJSON); err != nil {
				return fmt.Errorf("record endpoint update probe success %s: %w", liveSite.Id, err)
			}
			dailyModel := models.NewDailyGroupRatiosModel(tx)
			for _, g := range probeRes.Groups {
				snap := &models.DailyGroupRatios{
					SnapshotKey:      models.DailyRatioSnapshotKey(liveSite.Id, bizDate, g.GroupKey),
					SiteId:           liveSite.Id,
					BizDate:          bizDate,
					GroupKey:         g.GroupKey,
					GroupName:        g.Name,
					FirstRatioMicros: g.RatioMicros,
					RatioMicros:      g.RatioMicros,
				}
				if err := dailyModel.UpsertTodayOverwrite(ctx, snap); err != nil {
					return fmt.Errorf("upsert ratio after site update %s: %w", liveSite.Id, err)
				}
			}
		}

		// When protocol changes, soft-delete existing followed_groups whose key prefix is incompatible with the new protocol
		// (切换站点协议时，同事务软删与新协议前缀不兼容的旧关注分组，防止残留跨协议幽灵分组)
		if targetProto != liveSite.Protocol {
			groupsModel := models.NewFollowedGroupsModel(tx)
			followed, fErr := groupsModel.ListBySiteAndUser(ctx, liveSite.Id, userID)
			if fErr != nil {
				return fmt.Errorf("list followed groups for protocol switch %s: %w", liveSite.Id, fErr)
			}
			wantPrefix := protocolGroupKeyPrefix(targetProto)
			incompatibleIDs := make([]string, 0)
			for _, fg := range followed {
				if !strings.HasPrefix(fg.GroupKey, wantPrefix) {
					incompatibleIDs = append(incompatibleIDs, fg.Id)
				}
			}
			if len(incompatibleIDs) > 0 {
				if dErr := groupsModel.SoftDeleteByIDs(ctx, liveSite.Id, incompatibleIDs); dErr != nil {
					return fmt.Errorf("soft delete incompatible groups on protocol switch %s: %w", liveSite.Id, dErr)
				}
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}
	logx.WithContext(ctx).Infof("monitored site updated id=%s user=%s protocol=%s path=%s proxy_mode=%s", site.Id, userID, targetProto, targetPath, targetProxyMode)

	return s.loadFollowedSiteView(ctx, userID, site.Id)
}

// DeleteFollow soft-deletes the monitored site owned by userID and all its followed groups; history rows stay intact.
// (按用户归属软删监控站点及其全部关注分组，严禁物理硬删，历史快照与日志完整保留)
func (s *Service) DeleteFollow(ctx context.Context, userID, id string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return bizerr.Unauthorized
	}

	var deletedHost string
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		sitesModel := models.NewMonitoredSitesModel(tx)
		groupsModel := models.NewFollowedGroupsModel(tx)

		site, err := sitesModel.FindOneByUser(ctx, id, userID)
		if err != nil {
			return fmt.Errorf("find site %s for delete: %w", id, err)
		}
		if site == nil {
			return fmt.Errorf("%w: site %s", bizerr.SiteNotFound, id)
		}
		if err := sitesModel.SoftDeleteByUser(ctx, id, userID); err != nil {
			if errors.Is(err, models.ErrConflict) {
				return fmt.Errorf("%w: site %s", bizerr.SiteNotFound, id)
			}
			return fmt.Errorf("soft delete site %s: %w", id, err)
		}
		if err := groupsModel.SoftDeleteBySiteID(ctx, id); err != nil {
			return fmt.Errorf("soft delete followed groups of site %s: %w", id, err)
		}
		deletedHost = site.Host
		return nil
	}); err != nil {
		return err
	}
	logx.WithContext(ctx).Infof("monitored site soft-deleted id=%s user=%s host=%s", id, userID, deletedHost)
	return nil
}

// UpdateFollowGroups executes missing-group rebinds (carrying over 30-day history and alert thresholds)
// and optionally synchronizes the checked followed group set and thresholds inside one transaction.
// (按用户归属在同一事务内先执行 newapi 消失分组一键改绑并承接 30 天历史与原上限阈值，再按需增删同步关注分组与阈值)
func (s *Service) UpdateFollowGroups(ctx context.Context, userID, id string, in UpdateFollowGroupsInput) (*FollowedSiteView, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, bizerr.Unauthorized
	}
	if err := validateGroupThresholds(in.Groups); err != nil {
		return nil, err
	}

	// Pre-check ownership and whether any requested target key requires refreshing the cached site snapshot outside the tx
	// (事务外先校验站点归属并预判是否需要刷新上游快照)
	sitePre, err := models.NewMonitoredSitesModel(s.db).FindOneByUser(ctx, id, userID)
	if err != nil {
		return nil, fmt.Errorf("find site %s: %w", id, err)
	}
	if sitePre == nil {
		return nil, fmt.Errorf("%w: site %s", bizerr.SiteNotFound, id)
	}
	if len(in.Rebinds) > 0 && sitePre.Protocol != domain.SiteProtocolNewAPI {
		return nil, fmt.Errorf("%w: rebind is only supported for newapi sites", bizerr.RebindInvalid)
	}
	followedPre, err := models.NewFollowedGroupsModel(s.db).ListBySiteAndUser(ctx, id, userID)
	if err != nil {
		return nil, fmt.Errorf("list followed groups of site %s: %w", id, err)
	}

	var (
		refreshedRes  *probe.Result
		refreshedJSON string
	)
	if needsSnapshotRefresh(sitePre.LatestGroupsJson, followedPre, in) {
		if probeRes, pErr := s.probe.FetchWithProxy(ctx, sitePre.Host, sitePre.Protocol, sitePre.RatioPath, effectiveProxyMode(sitePre.ProxyMode), s.probeSettings().Timeout); pErr == nil && probeRes != nil {
			if encoded, mErr := sonic.ConfigStd.MarshalToString(probeRes.Groups); mErr == nil {
				refreshedRes = probeRes
				refreshedJSON = encoded
			}
		}
	}

	now := s.now()
	nowCST := now.In(domain.CST)
	todayDate := domain.BizDate(nowCST)
	yesterdayDate := domain.YesterdayBizDate(nowCST)
	historyStartDate := domain.BizDate(nowCST.AddDate(0, 0, -defaultHistoryDays))

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		sitesModel := models.NewMonitoredSitesModel(tx)
		groupsModel := models.NewFollowedGroupsModel(tx)
		dailyModel := models.NewDailyGroupRatiosModel(tx)

		site, err := sitesModel.FindOneByUser(ctx, id, userID)
		if err != nil {
			return fmt.Errorf("find site %s: %w", id, err)
		}
		if site == nil {
			return fmt.Errorf("%w: site %s", bizerr.SiteNotFound, id)
		}

		latestGroups := unmarshalGroupsJSON(site.LatestGroupsJson)
		if refreshedRes != nil {
			latestGroups = refreshedRes.Groups
			if err := sitesModel.RecordProbeSuccess(ctx, site.Id, now, refreshedJSON); err != nil {
				return fmt.Errorf("update refreshed snapshot for site %s: %w", site.Id, err)
			}
			for _, g := range refreshedRes.Groups {
				snap := &models.DailyGroupRatios{
					SnapshotKey:      models.DailyRatioSnapshotKey(site.Id, todayDate, g.GroupKey),
					SiteId:           site.Id,
					BizDate:          todayDate,
					GroupKey:         g.GroupKey,
					GroupName:        g.Name,
					FirstRatioMicros: g.RatioMicros,
					RatioMicros:      g.RatioMicros,
				}
				if err := dailyModel.UpsertTodayOverwrite(ctx, snap); err != nil {
					return fmt.Errorf("upsert refreshed today ratio site=%s group=%s: %w", site.Id, g.GroupKey, err)
				}
			}
		}

		latestByKey := make(map[string]probe.Group, len(latestGroups))
		for _, g := range latestGroups {
			latestByKey[g.GroupKey] = g
		}

		followed, err := groupsModel.ListBySiteAndUser(ctx, site.Id, userID)
		if err != nil {
			return fmt.Errorf("list followed groups of site %s: %w", site.Id, err)
		}
		followedByKey := make(map[string]models.FollowedGroups, len(followed))
		for _, fg := range followed {
			followedByKey[fg.GroupKey] = fg
		}

		// Step 1: validate and apply rebinds first so subsequent group sync sees the new keys
		// RebindKey preserves alert_threshold_micros automatically.
		// (先校验并执行一键改绑，RebindKey 保留原分组上限阈值，并使后续勾选同步看到改绑后的新键)
		if len(in.Rebinds) > 0 && site.Protocol != domain.SiteProtocolNewAPI {
			return fmt.Errorf("%w: rebind is only supported for newapi sites", bizerr.RebindInvalid)
		}
		reboundTargets := make(map[string]struct{}, len(in.Rebinds))
		for _, rb := range in.Rebinds {
			fromKey := strings.TrimSpace(rb.FromGroupKey)
			toKey := strings.TrimSpace(rb.ToGroupKey)
			src, exists := followedByKey[fromKey]
			if !exists || src.Status != domain.GroupStatusMissing {
				return fmt.Errorf("%w: source group %q is not missing", bizerr.RebindInvalid, fromKey)
			}
			if toKey == "" || toKey == fromKey {
				return fmt.Errorf("%w: invalid target group %q", bizerr.RebindInvalid, toKey)
			}
			targetSnap, inLatest := latestByKey[toKey]
			if !inLatest {
				return fmt.Errorf("%w: target group %q absent from latest snapshot", bizerr.RebindInvalid, toKey)
			}
			if _, occupied := followedByKey[toKey]; occupied {
				return fmt.Errorf("%w: target group %q already followed", bizerr.RebindInvalid, toKey)
			}

			toName := strings.TrimSpace(rb.ToDisplayName)
			if toName == "" {
				toName = targetSnap.Name
			}

			if err := groupsModel.RebindKey(ctx, src.Id, site.Id, toKey, toName, src.DisplayName); err != nil {
				if errors.Is(err, models.ErrConflict) || models.IsDuplicate(err) {
					return fmt.Errorf("%w: rebind %s -> %s conflict", bizerr.RebindInvalid, fromKey, toKey)
				}
				return fmt.Errorf("rebind group %s -> %s: %w", fromKey, toKey, err)
			}
			if err := dailyModel.CarryOverHistoryBaseline(ctx, site.Id, historyStartDate, yesterdayDate, fromKey, toKey, toName); err != nil {
				return fmt.Errorf("carry over 30-day history baseline %s -> %s: %w", fromKey, toKey, err)
			}
			// Ensure today's row exists for the rebound target key (确保改绑目标在今日已有快照)
			todayRow, err := dailyModel.FindBySiteDateKey(ctx, site.Id, todayDate, toKey)
			if err != nil {
				return fmt.Errorf("check today ratio for rebound target %s: %w", toKey, err)
			}
			if todayRow == nil {
				if err := dailyModel.UpsertTodayOverwrite(ctx, &models.DailyGroupRatios{
					SnapshotKey:      models.DailyRatioSnapshotKey(site.Id, todayDate, toKey),
					SiteId:           site.Id,
					BizDate:          todayDate,
					GroupKey:         toKey,
					GroupName:        toName,
					FirstRatioMicros: targetSnap.RatioMicros,
					RatioMicros:      targetSnap.RatioMicros,
				}); err != nil {
					return fmt.Errorf("ensure today ratio for rebound target %s: %w", toKey, err)
				}
			}

			delete(followedByKey, fromKey)
			src.GroupKey = toKey
			src.PreviousName = src.DisplayName
			src.DisplayName = toName
			src.Status = domain.GroupStatusActive
			followedByKey[toKey] = src
			reboundTargets[toKey] = struct{}{}
		}

		// Step 2: if Groups slice is explicitly supplied, sync additions, removals, and threshold edits
		// (当显式传入 groups 列表时执行增删同步与上限阈值更新，不覆盖已有保留行的状态与原名)
		if in.Groups != nil {
			desiredKeys := make(map[string]struct{}, len(in.Groups))
			toAdd := make([]*models.FollowedGroups, 0)
			for _, g := range in.Groups {
				key := strings.TrimSpace(g.GroupKey)
				if key == "" {
					return bizerr.InvalidField("groups")
				}
				if _, dup := desiredKeys[key]; dup {
					continue
				}
				desiredKeys[key] = struct{}{}

				normThreshold, validThreshold := domain.NormalizeThresholdMicros(g.AlertThresholdMicros)
				if !validThreshold {
					return fmt.Errorf("%w: group %q threshold invalid", bizerr.ThresholdInvalid, key)
				}

				if existing, alreadyFollowed := followedByKey[key]; alreadyFollowed {
					_, wasRebound := reboundTargets[key]
					// Keep the inherited threshold on a newly rebound group unless the caller explicitly passed a value
					// (同一请求内刚改绑的分组若未显式传入新阈值，自动保留原分组阈值；显式传值则以新值为准)
					if wasRebound && g.AlertThresholdMicros == nil {
						continue
					}
					if !sameInt64Ptr(existing.AlertThresholdMicros, normThreshold) {
						if uErr := groupsModel.UpdateThreshold(ctx, existing.Id, site.Id, userID, normThreshold); uErr != nil {
							return fmt.Errorf("update threshold for site %s group %s: %w", site.Id, key, uErr)
						}
					}
					continue
				}

				snap, ok := latestByKey[key]
				if !ok {
					return fmt.Errorf("%w: group %q not found in site snapshot", bizerr.GroupNotFound, key)
				}
				displayName := strings.TrimSpace(g.DisplayName)
				if displayName == "" {
					displayName = snap.Name
				}
				upID := snap.UpstreamGroupID
				if upID == nil && g.UpstreamGroupID != nil && *g.UpstreamGroupID > 0 {
					v := *g.UpstreamGroupID
					upID = &v
				}
				toAdd = append(toAdd, &models.FollowedGroups{
					UserId:               userID,
					GroupUniqueKey:       models.FollowedGroupUniqueKey(site.Id, key),
					SiteId:               site.Id,
					GroupKey:             key,
					UpstreamGroupId:      upID,
					DisplayName:          displayName,
					PreviousName:         "",
					Status:               domain.GroupStatusActive,
					AlertThresholdMicros: normThreshold,
				})
			}

			if len(toAdd) > 0 {
				if err := groupsModel.UpsertRevive(ctx, toAdd); err != nil {
					return fmt.Errorf("add followed groups for site %s: %w", site.Id, err)
				}
			}

			removeIDs := make([]string, 0)
			for key, existing := range followedByKey {
				if _, keep := desiredKeys[key]; !keep {
					removeIDs = append(removeIDs, existing.Id)
				}
			}
			if len(removeIDs) > 0 {
				if err := groupsModel.SoftDeleteByIDs(ctx, site.Id, removeIDs); err != nil {
					return fmt.Errorf("soft delete unchecked groups for site %s: %w", site.Id, err)
				}
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}
	logx.WithContext(ctx).Infof("followed groups updated site=%s user=%s rebinds=%d synced=%v", id, userID, len(in.Rebinds), in.Groups != nil)

	return s.loadFollowedSiteView(ctx, userID, id)
}

func (s *Service) loadFollowedSiteView(ctx context.Context, userID, siteID string) (*FollowedSiteView, error) {
	site, err := models.NewMonitoredSitesModel(s.db).FindOneByUser(ctx, siteID, userID)
	if err != nil {
		return nil, fmt.Errorf("reload site %s: %w", siteID, err)
	}
	if site == nil {
		return nil, fmt.Errorf("%w: site %s", bizerr.SiteNotFound, siteID)
	}
	groups, err := models.NewFollowedGroupsModel(s.db).ListBySiteAndUser(ctx, siteID, userID)
	if err != nil {
		return nil, fmt.Errorf("reload followed groups of site %s: %w", siteID, err)
	}
	channels, err := models.NewAlertChannelsModel(s.db).ListByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list user channels: %w", err)
	}
	liveChannels := make(map[string]struct{}, len(channels))
	for _, ch := range channels {
		liveChannels[ch.Id] = struct{}{}
	}

	now := s.now()
	todayDate := domain.BizDate(now)
	yesterdayDate := domain.YesterdayBizDate(now)
	todayRows, err := models.NewDailyGroupRatiosModel(s.db).ListBySiteAndDate(ctx, siteID, todayDate)
	if err != nil {
		return nil, fmt.Errorf("reload today ratios of site %s: %w", siteID, err)
	}
	yesterdayRows, err := models.NewDailyGroupRatiosModel(s.db).ListBySiteAndDate(ctx, siteID, yesterdayDate)
	if err != nil {
		return nil, fmt.Errorf("reload yesterday ratios of site %s: %w", siteID, err)
	}

	todayMap := make(map[string]models.DailyGroupRatios, len(todayRows))
	for _, r := range todayRows {
		todayMap[r.GroupKey] = r
	}
	yesterdayMap := make(map[string]models.DailyGroupRatios, len(yesterdayRows))
	for _, r := range yesterdayRows {
		yesterdayMap[r.GroupKey] = r
	}

	view := buildFollowedSiteView(*site, groups, todayMap, yesterdayMap, liveChannels)
	return &view, nil
}

func (s *Service) validateChannelIDs(ctx context.Context, userID string, rawIDs []string) ([]string, error) {
	unique := dedupeStrings(rawIDs)
	if len(unique) == 0 {
		return []string{}, nil
	}
	found, err := models.NewAlertChannelsModel(s.db).ListByIDsAndUser(ctx, unique, userID)
	if err != nil {
		return nil, fmt.Errorf("verify user alert channels: %w", err)
	}
	if len(found) != len(unique) {
		return nil, fmt.Errorf("%w: one or more bound channels do not exist", bizerr.ChannelNotFound)
	}
	return unique, nil
}

func (s *Service) resolveSiteProxyMode(raw string) (domain.ProxyMode, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return domain.ProxyModeAuto, nil
	}
	mode, ok := domain.ParseProxyMode(trimmed)
	if !ok {
		return 0, fmt.Errorf("%w: proxy_mode %q", bizerr.ProxyModeInvalid, raw)
	}
	if mode == domain.ProxyModeProxy && !s.proxyConfigured() {
		return 0, fmt.Errorf("%w: global outbound proxy is not configured", bizerr.ProxyNotConfigured)
	}
	return mode, nil
}

func effectiveProxyMode(mode domain.ProxyMode) domain.ProxyMode {
	if mode.Valid() {
		return mode
	}
	return domain.ProxyModeAuto
}

func validateGroupThresholds(groups []FollowGroupInput) error {
	for _, g := range groups {
		if _, ok := domain.NormalizeThresholdMicros(g.AlertThresholdMicros); !ok {
			return fmt.Errorf("%w: group %q threshold invalid", bizerr.ThresholdInvalid, g.GroupKey)
		}
	}
	return nil
}

func resolveSelectedGroups(requested []FollowGroupInput, fetchedByKey map[string]probe.Group) ([]selectedGroup, error) {
	seen := make(map[string]struct{}, len(requested))
	selected := make([]selectedGroup, 0, len(requested))
	for _, item := range requested {
		key := strings.TrimSpace(item.GroupKey)
		if key == "" {
			return nil, bizerr.InvalidField("groups")
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		normThreshold, ok := domain.NormalizeThresholdMicros(item.AlertThresholdMicros)
		if !ok {
			return nil, fmt.Errorf("%w: group %q threshold invalid", bizerr.ThresholdInvalid, key)
		}
		fetched, ok := fetchedByKey[key]
		if !ok {
			return nil, fmt.Errorf("%w: group %q not present in upstream response", bizerr.GroupNotFound, key)
		}
		selected = append(selected, selectedGroup{
			group:                fetched,
			alertThresholdMicros: normThreshold,
		})
	}
	if len(selected) == 0 {
		return nil, bizerr.InvalidField("groups")
	}
	return selected, nil
}

func buildFollowedSiteView(
	site models.MonitoredSites,
	followed []models.FollowedGroups,
	todayMap map[string]models.DailyGroupRatios,
	yesterdayMap map[string]models.DailyGroupRatios,
	liveChannels map[string]struct{},
) FollowedSiteView {
	latestGroups := unmarshalGroupsJSON(site.LatestGroupsJson)
	latestByKey := make(map[string]probe.Group, len(latestGroups))
	for _, g := range latestGroups {
		latestByKey[g.GroupKey] = g
	}

	rawChannelIDs := unmarshalStringSliceJSON(site.ChannelIds)
	channelIDs := make([]string, 0, len(rawChannelIDs))
	for _, cid := range rawChannelIDs {
		if _, ok := liveChannels[cid]; ok {
			channelIDs = append(channelIDs, cid)
		}
	}

	groupViews := make([]FollowedGroupView, 0, len(followed))
	missingCount := 0
	for _, fg := range followed {
		if fg.Status == domain.GroupStatusMissing {
			missingCount++
		}
		todayRow, hasToday := todayMap[fg.GroupKey]
		yesterdayRow, hasYesterday := yesterdayMap[fg.GroupKey]
		latestSnap, hasLatest := latestByKey[fg.GroupKey]

		todayRatio, baselineRatio, hasYestBase, deltaBps, direction := computeGroupComparison(
			fg.Status,
			todayRow,
			hasToday,
			yesterdayRow,
			hasYesterday,
			latestSnap,
			hasLatest,
		)
		thresholdMicros, thresholdExceeded := evalThreshold(fg.Status, fg.AlertThresholdMicros, todayRatio)

		groupViews = append(groupViews, FollowedGroupView{
			ID:                   fg.Id,
			GroupKey:             fg.GroupKey,
			UpstreamGroupID:      fg.UpstreamGroupId,
			DisplayName:          fg.DisplayName,
			PreviousName:         fg.PreviousName,
			Status:               fg.Status,
			TodayRatioMicros:     todayRatio,
			BaselineRatioMicros:  baselineRatio,
			DeltaBps:             deltaBps,
			Direction:            direction,
			HasYesterdayBaseline: hasYestBase,
			AlertThresholdMicros: thresholdMicros,
			ThresholdExceeded:    thresholdExceeded,
		})
	}

	repDelta, repDir := pickRepresentativeDelta(groupViews)

	return FollowedSiteView{
		ID:                 site.Id,
		Host:               site.Host,
		Protocol:           site.Protocol,
		RatioPath:          site.RatioPath,
		IsCustomPath:       site.RatioPath != site.Protocol.DefaultRatioPath(),
		ProxyMode:          effectiveProxyMode(site.ProxyMode),
		Status:             site.Status,
		FailStreak:         site.FailStreak,
		LastOkAt:           site.LastOkAt,
		LastProbeAt:        site.LastProbeAt,
		LastError:          site.LastError,
		ChannelIDs:         channelIDs,
		FollowedGroups:     groupViews,
		LatestGroups:       latestGroups,
		RepDeltaBps:        repDelta,
		RepDirection:       repDir,
		MissingCount:       missingCount,
		Remark:             site.Remark,
		Muted:              site.Muted,
		NotifyOnlyIncrease: site.NotifyOnlyIncrease,
		MinDeltaBps:        site.MinDeltaBps,
		AggregateAlerts:    site.AggregateAlerts,
	}
}

func normalizeSiteRemark(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if utf8.RuneCountInString(trimmed) > maxSiteRemarkRunes {
		return "", fmt.Errorf("%w: remark exceeds %d runes", bizerr.InvalidFieldTooLong("remark", "64"), maxSiteRemarkRunes)
	}
	return trimmed, nil
}

func evalThreshold(status domain.GroupStatus, threshold *int64, ratioMicros int64) (int64, bool) {
	if threshold == nil || *threshold <= 0 {
		return 0, false
	}
	limit := *threshold
	return limit, status == domain.GroupStatusActive && ratioMicros > limit
}

func sameInt64Ptr(a, b *int64) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func resolveClientIP(ctx context.Context, override string) string {
	ip := strings.TrimSpace(override)
	if ip != "" {
		return ip
	}
	if info, err := request.InfoFrom(ctx); err == nil && info.IP.IsValid() {
		return info.IP.String()
	}
	return ""
}

func dedupeStrings(in []string) []string {
	out := make([]string, 0, len(in))
	for _, raw := range in {
		v := strings.TrimSpace(raw)
		if v == "" || slices.Contains(out, v) {
			continue
		}
		out = append(out, v)
	}
	return out
}

func unmarshalGroupsJSON(raw string) []probe.Group {
	if strings.TrimSpace(raw) == "" {
		return []probe.Group{}
	}
	var out []probe.Group
	if err := sonic.ConfigStd.UnmarshalFromString(raw, &out); err != nil || out == nil {
		return []probe.Group{}
	}
	return out
}

func unmarshalStringSliceJSON(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	var out []string
	if err := sonic.ConfigStd.UnmarshalFromString(raw, &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

func protocolGroupKeyPrefix(proto domain.SiteProtocol) string {
	if proto == domain.SiteProtocolSub2API {
		return "id:"
	}
	return "name:"
}

func needsSnapshotRefresh(latestGroupsJSON string, followed []models.FollowedGroups, in UpdateFollowGroupsInput) bool {
	cached := make(map[string]struct{})
	for _, g := range unmarshalGroupsJSON(latestGroupsJSON) {
		cached[g.GroupKey] = struct{}{}
	}
	followedSet := make(map[string]struct{}, len(followed))
	for _, fg := range followed {
		followedSet[fg.GroupKey] = struct{}{}
	}
	for _, rb := range in.Rebinds {
		toKey := strings.TrimSpace(rb.ToGroupKey)
		if toKey != "" {
			if _, ok := cached[toKey]; !ok {
				return true
			}
		}
	}
	for _, g := range in.Groups {
		key := strings.TrimSpace(g.GroupKey)
		if key == "" {
			continue
		}
		if _, already := followedSet[key]; already {
			continue
		}
		if _, ok := cached[key]; !ok {
			return true
		}
	}
	return false
}

func maxTimePtr(a, b *time.Time) *time.Time {
	if b == nil {
		return a
	}
	if a == nil || b.After(*a) {
		v := *b
		return &v
	}
	return a
}
