package publicpool

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/redislock"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

// ComputeGroupStats calculates min, integer median, and max micro-ratios for non-empty group slices
// (计算分组切片的最低、整数中位与最高微倍率，全链路禁用浮点)
func ComputeGroupStats(groups []probe.Group) (minMicros, medianMicros, maxMicros int64) {
	if len(groups) == 0 {
		return 0, 0, 0
	}
	vals := make([]int64, 0, len(groups))
	minMicros = groups[0].RatioMicros
	maxMicros = groups[0].RatioMicros
	for _, g := range groups {
		vals = append(vals, g.RatioMicros)
		if g.RatioMicros < minMicros {
			minMicros = g.RatioMicros
		}
		if g.RatioMicros > maxMicros {
			maxMicros = g.RatioMicros
		}
	}
	medianMicros = domain.MedianRatioMicros(vals)
	return minMicros, medianMicros, maxMicros
}

// ComputeDailyEvents diffs today's groups against the previous observed day's groups to produce
// objective, verifiable change events (ratio_hike, ratio_drop, group_renamed, group_removed, group_added).
// (将当日分组与前一观测日分组对比，产出客观可复核的涨价/降价/改名/下架/新增事件与当日最大涨幅。)
func ComputeDailyEvents(bizDate string, prevGroups, currGroups []probe.Group) (events []PublicChangeEvent, changeCount int, maxHikeBps int64) {
	if len(prevGroups) == 0 {
		return []PublicChangeEvent{}, 0, 0
	}
	prevByKey := make(map[string]probe.Group, len(prevGroups))
	for _, g := range prevGroups {
		prevByKey[g.GroupKey] = g
	}
	currByKey := make(map[string]probe.Group, len(currGroups))
	for _, g := range currGroups {
		currByKey[g.GroupKey] = g
	}

	events = make([]PublicChangeEvent, 0)
	for _, curr := range currGroups {
		prev, existed := prevByKey[curr.GroupKey]
		if !existed {
			events = append(events, PublicChangeEvent{
				Kind:        "group_added",
				BizDate:     bizDate,
				GroupKey:    curr.GroupKey,
				GroupName:   curr.Name,
				AfterMicros: curr.RatioMicros,
			})
			continue
		}
		if curr.Name != prev.Name {
			events = append(events, PublicChangeEvent{
				Kind:       "group_renamed",
				BizDate:    bizDate,
				GroupKey:   curr.GroupKey,
				GroupName:  curr.Name,
				BeforeName: prev.Name,
				AfterName:  curr.Name,
			})
		}
		if curr.RatioMicros != prev.RatioMicros {
			deltaBps := domain.CalcDeltaBps(prev.RatioMicros, curr.RatioMicros)
			kind := "ratio_hike"
			if curr.RatioMicros < prev.RatioMicros {
				kind = "ratio_drop"
			} else if deltaBps > maxHikeBps {
				maxHikeBps = deltaBps
			}
			events = append(events, PublicChangeEvent{
				Kind:         kind,
				BizDate:      bizDate,
				GroupKey:     curr.GroupKey,
				GroupName:    curr.Name,
				BeforeMicros: prev.RatioMicros,
				AfterMicros:  curr.RatioMicros,
				DeltaBps:     deltaBps,
			})
			changeCount++
		}
	}
	for _, prev := range prevGroups {
		if _, exists := currByKey[prev.GroupKey]; !exists {
			events = append(events, PublicChangeEvent{
				Kind:         "group_removed",
				BizDate:      bizDate,
				GroupKey:     prev.GroupKey,
				GroupName:    prev.Name,
				BeforeMicros: prev.RatioMicros,
			})
		}
	}

	slices.SortFunc(events, func(a, b PublicChangeEvent) int {
		if a.Kind != b.Kind {
			return strings.Compare(a.Kind, b.Kind)
		}
		return strings.Compare(a.GroupKey, b.GroupKey)
	})
	return events, changeCount, maxHikeBps
}

// Aggregate30dMetrics computes 30-day objective change counters from public_daily_ratios rows
// (从近 30 天日级留痕记录汇总客观调价次数、最大涨幅、改名与下架次数)
func Aggregate30dMetrics(rows []models.PublicDailyRatios) (changes30d int, maxHikeBps30d int64, renameCount30d int, removeCount30d int) {
	for _, row := range rows {
		changes30d += row.ChangeCount
		if row.MaxHikeBps > maxHikeBps30d {
			maxHikeBps30d = row.MaxHikeBps
		}
		events := parseEventsJSON(row.EventsJson)
		for _, ev := range events {
			switch ev.Kind {
			case "group_renamed":
				renameCount30d++
			case "group_removed":
				removeCount30d++
			}
		}
	}
	return changes30d, maxHikeBps30d, renameCount30d, removeCount30d
}

// PublishFromProbe persists an opt-in no-key public snapshot, enforces 10-minute same-hash dedup,
// and upserts the corresponding public_sites profile and today's public_daily_ratios record.
// (将免 Key 公开试测结果写入永久快照、执行 10 分钟同哈希去重，并同步更新公开观察站与当日留痕。)
func (s *Service) PublishFromProbe(ctx context.Context, in PublishFromProbeInput) (*PublishSnapshotResult, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if err := s.ensurePublicEnabled(); err != nil {
		return nil, err
	}
	if in.ProbeResult == nil || len(in.ProbeResult.Groups) == 0 {
		return nil, fmt.Errorf("%w: probe returned no groups", bizerr.ProbeFailed)
	}

	res := in.ProbeResult
	blocked, err := models.NewPublicSitesModel(s.db).HasBlockedHost(ctx, res.Host)
	if err != nil {
		return nil, fmt.Errorf("publicpool check blocked host %s: %w", res.Host, err)
	}
	if blocked {
		return nil, fmt.Errorf("%w: host %s", bizerr.PublicSiteBlocked, res.Host)
	}

	digests := make([]domain.PublicGroupDigest, 0, len(res.Groups))
	for _, g := range res.Groups {
		digests = append(digests, domain.PublicGroupDigest{
			GroupKey:    g.GroupKey,
			Name:        g.Name,
			RatioMicros: g.RatioMicros,
		})
	}
	groupsHash := domain.GroupsHash(digests)
	now := s.now()

	// 10-minute deduplication: reuse existing short_id when host, ratio_path, and groups_hash match
	// (10 分钟同内容防膨胀去重：域名、路径与分组哈希完全一致时直接复用旧 short_id)
	dup, err := models.NewPublicSnapshotsModel(s.db).FindRecentDuplicate(ctx, res.Host, res.RatioPath, groupsHash, now.Add(-dedupWindow))
	if err != nil {
		return nil, fmt.Errorf("publicpool check duplicate snapshot %s: %w", res.Host, err)
	}
	if dup != nil {
		return &PublishSnapshotResult{
			ShortID:        dup.ShortId,
			SnapshotURL:    "/r/" + dup.ShortId,
			SiteProfileURL: "/site/" + res.Host,
			Reused:         true,
		}, nil
	}

	sourceKind := in.SourceKind
	if !sourceKind.Valid() {
		sourceKind = domain.PublicSourceQuickCheck
	}
	creatorIPHash := s.hashCreatorIP(in.ClientIP)
	minMicros, _, maxMicros := ComputeGroupStats(res.Groups)
	groupsJSON, err := sonic.ConfigStd.MarshalToString(res.Groups)
	if err != nil {
		return nil, fmt.Errorf("publicpool marshal groups: %w", err)
	}

	var shortID string
	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		site, upsertErr := s.upsertSiteAndDailyTx(ctx, tx, res, sourceKind, now)
		if upsertErr != nil {
			return upsertErr
		}

		snapsModel := models.NewPublicSnapshotsModel(tx)
		for attempt := 0; attempt < maxShortIDRetries; attempt++ {
			candidate, genErr := domain.GenerateShortID()
			if genErr != nil {
				return fmt.Errorf("publicpool generate short_id: %w", genErr)
			}
			snap := &models.PublicSnapshots{
				ShortId:        candidate,
				PublicSiteId:   site.Id,
				Host:           res.Host,
				Protocol:       res.Protocol,
				RatioPath:      res.RatioPath,
				GroupCount:     len(res.Groups),
				MinRatioMicros: minMicros,
				MaxRatioMicros: maxMicros,
				GroupsJson:     groupsJSON,
				GroupsHash:     groupsHash,
				CreatorIpHash:  creatorIPHash,
				Status:         domain.PublicSnapshotStatusSuccess,
				ProbedAt:       now,
			}
			inserted, insErr := snapsModel.InsertIgnoreConflict(ctx, snap)
			if insErr != nil {
				return fmt.Errorf("publicpool insert snapshot: %w", insErr)
			}
			if !inserted {
				continue
			}
			shortID = candidate
			return nil
		}
		return errors.New("publicpool: exhausted short_id generation retries")
	})
	if txErr != nil {
		return nil, txErr
	}

	s.notifyCacheInvalidate(CacheInvalidationEvent{
		Host:    res.Host,
		ShortID: shortID,
		Reason:  "snapshot_published",
	})
	logx.WithContext(ctx).Infof("public snapshot published short_id=%s host=%s protocol=%s groups=%d", shortID, res.Host, res.Protocol, len(res.Groups))

	return &PublishSnapshotResult{
		ShortID:        shortID,
		SnapshotURL:    "/r/" + shortID,
		SiteProfileURL: "/site/" + res.Host,
		Reused:         false,
	}, nil
}

// EnsureFeaturedSiteSeeded asynchronously ensures the configured featured_site_url exists in public_sites
// via one genuine SSRF-safe probe without ever fabricating data or reviving a soft-blocked host.
// (按配置自动真实探测一次默认置顶合作站入池：绝不造假数据，若已存在或已被管理员软屏蔽则直接跳过绝不复活)
func (s *Service) EnsureFeaturedSiteSeeded(ctx context.Context) error {
	if s.db == nil || s.probe == nil {
		return nil
	}
	cfg := s.PublicConfig()
	if !cfg.Enabled {
		return nil
	}
	featuredURL := strings.TrimSpace(cfg.FeaturedSiteURL)
	featuredHost := cfg.FeaturedSiteHost()
	if featuredURL == "" || featuredHost == "" {
		return nil
	}
	normHost, err := domain.NormalizeHost(featuredHost)
	if err != nil {
		logx.WithContext(ctx).Infof("public featured site skipped invalid host=%s", featuredHost)
		return nil
	}

	sitesModel := models.NewPublicSitesModel(s.db)
	existing, err := sitesModel.FindByHost(ctx, normHost)
	if err != nil {
		return fmt.Errorf("publicpool check featured site %s: %w", normHost, err)
	}
	if existing != nil {
		// Respect existing active/unreachable/blocked rows without re-probing or reviving blocked hosts
		// (站点已存在或已被软屏蔽时直接跳过，绝不覆盖后台配置或复活屏蔽站点)
		return nil
	}

	var dl *redislock.Locker
	if s.rdb != nil {
		dl = redislock.New(s.rdb, s.keyPrefix+"public:seed:"+normHost, s.probeTimeout()+15*time.Second)
		acquired, lockErr := dl.TryLock(ctx)
		if lockErr != nil {
			return fmt.Errorf("publicpool acquire featured seed lock %s: %w", normHost, lockErr)
		}
		if !acquired {
			return nil
		}
		defer func() {
			unlockCtx, cancel := context.WithTimeout(context.Background(), redisOpTimeout)
			defer cancel()
			if uErr := dl.Unlock(unlockCtx); uErr != nil {
				logx.WithContext(ctx).Errorf("publicpool release featured seed lock host=%s: %v", normHost, uErr)
			}
		}()

		// Re-check after acquiring lock in case another replica seeded it first (持锁后二次确认避免重复探测)
		existing, err = sitesModel.FindByHost(ctx, normHost)
		if err != nil {
			return fmt.Errorf("publicpool recheck featured site %s: %w", normHost, err)
		}
		if existing != nil {
			return nil
		}
	}

	// Genuine SSRF-safe live probe strictly outside DB transactions (事务外执行真实 SSRF 防护探测)
	probeRes, probeErr := s.probe.ProbeWithOptions(ctx, probe.ProbeRequest{
		Host:      normHost,
		Protocol:  "auto",
		ProxyMode: domain.ProxyModeAuto,
		Timeout:   s.probeTimeout(),
	})
	if probeErr != nil {
		return fmt.Errorf("publicpool probe featured site %s: %w", normHost, probeErr)
	}
	if probeRes == nil || len(probeRes.Groups) == 0 {
		return fmt.Errorf("publicpool probe featured site %s returned empty groups", normHost)
	}

	now := s.now()
	badge := domain.PublicBadgeCommunitySponsor
	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		blocked, bErr := models.NewPublicSitesModel(tx).HasBlockedHost(ctx, probeRes.Host)
		if bErr != nil {
			return bErr
		}
		if blocked {
			return nil
		}
		site, upErr := s.upsertSiteAndDailyTx(ctx, tx, probeRes, domain.PublicSourceAdminSubmit, now)
		if upErr != nil {
			return upErr
		}
		return models.NewPublicSitesModel(tx).UpdateAdminMeta(ctx, site.Id, &badge, &featuredURL)
	})
	if txErr != nil {
		return fmt.Errorf("publicpool persist featured site %s: %w", normHost, txErr)
	}

	s.notifyCacheInvalidate(CacheInvalidationEvent{
		Host:   probeRes.Host,
		Reason: "featured_site_seeded",
	})
	logx.WithContext(ctx).Infof("public featured site seeded host=%s protocol=%s groups=%d", probeRes.Host, probeRes.Protocol.String(), len(probeRes.Groups))
	return nil
}

// upsertSiteAndDailyTx creates/updates public_sites, upserts today's public_daily_ratios with diff events,
// and recomputes the site's 30-day objective metrics inside an existing transaction.
// (在事务内写入或更新公开观察站、当日日级留痕与近 30 天聚合指标。)
func (s *Service) upsertSiteAndDailyTx(
	ctx context.Context,
	tx *gorm.DB,
	res *probe.Result,
	sourceKind domain.PublicSourceKind,
	now time.Time,
) (*models.PublicSites, error) {
	sitesModel := models.NewPublicSitesModel(tx)
	dailyModel := models.NewPublicDailyRatiosModel(tx)

	siteKey := models.BuildPublicSiteKey(res.Host, res.RatioPath)
	minMicros, medianMicros, maxMicros := ComputeGroupStats(res.Groups)
	groupsJSON, err := sonic.ConfigStd.MarshalToString(res.Groups)
	if err != nil {
		return nil, fmt.Errorf("publicpool marshal latest groups: %w", err)
	}

	site, err := sitesModel.FindBySiteKey(ctx, siteKey)
	if err != nil {
		return nil, fmt.Errorf("publicpool find site by key %s: %w", siteKey, err)
	}
	if site != nil && site.Status.IsBlocked() {
		return nil, fmt.Errorf("%w: host %s", bizerr.PublicSiteBlocked, res.Host)
	}
	if site == nil {
		inserted, insErr := sitesModel.ReviveOrInsert(ctx, &models.PublicSites{
			SiteKey:           siteKey,
			Host:              res.Host,
			Protocol:          res.Protocol,
			RatioPath:         res.RatioPath,
			Status:            domain.PublicSiteStatusActive,
			SourceKind:        sourceKind,
			VerifiedBadge:     domain.PublicBadgeNone,
			ObservedDays:      1,
			GroupCount:        len(res.Groups),
			MinRatioMicros:    minMicros,
			MedianRatioMicros: medianMicros,
			MaxRatioMicros:    maxMicros,
			LatestGroupsJson:  groupsJSON,
			LastOkAt:          &now,
			LastProbeAt:       &now,
		})
		if insErr != nil {
			if errors.Is(insErr, models.ErrAlreadyExists) {
				site, err = sitesModel.FindBySiteKey(ctx, siteKey)
				if err != nil || site == nil {
					return nil, fmt.Errorf("publicpool reload concurrent site %s: %w", siteKey, err)
				}
				if site.Status.IsBlocked() {
					return nil, fmt.Errorf("%w: host %s", bizerr.PublicSiteBlocked, res.Host)
				}
			} else {
				return nil, fmt.Errorf("publicpool create or revive site %s: %w", siteKey, insErr)
			}
		} else {
			site = inserted
		}
	}

	bizDate := domain.BizDate(now)
	prevDay, err := dailyModel.FindLatestBefore(ctx, site.Id, bizDate)
	if err != nil {
		return nil, fmt.Errorf("publicpool find prev daily ratio site=%s: %w", site.Id, err)
	}
	var prevGroups []probe.Group
	if prevDay != nil {
		prevGroups = parseGroupsJSON(prevDay.GroupsJson)
	}
	events, changeCount, maxHikeBps := ComputeDailyEvents(bizDate, prevGroups, res.Groups)
	eventsJSON, err := sonic.ConfigStd.MarshalToString(events)
	if err != nil {
		return nil, fmt.Errorf("publicpool marshal daily events: %w", err)
	}

	if err := dailyModel.UpsertDay(ctx, &models.PublicDailyRatios{
		PublicSiteId:      site.Id,
		BizDate:           bizDate,
		DayKey:            models.BuildPublicDailyKey(site.Id, bizDate),
		GroupCount:        len(res.Groups),
		MinRatioMicros:    minMicros,
		MedianRatioMicros: medianMicros,
		MaxRatioMicros:    maxMicros,
		GroupsJson:        groupsJSON,
		EventsJson:        eventsJSON,
		ChangeCount:       changeCount,
		MaxHikeBps:        maxHikeBps,
		SampledAt:         now,
	}); err != nil {
		return nil, fmt.Errorf("publicpool upsert daily ratio site=%s date=%s: %w", site.Id, bizDate, err)
	}

	start30d := domain.BizDate(now.AddDate(0, 0, -29))
	recentRows, err := dailyModel.ListBySiteRange(ctx, site.Id, start30d, bizDate)
	if err != nil {
		return nil, fmt.Errorf("publicpool list 30d daily ratios site=%s: %w", site.Id, err)
	}
	observedDays, err := dailyModel.CountDaysBySite(ctx, site.Id)
	if err != nil {
		return nil, fmt.Errorf("publicpool count observed days site=%s: %w", site.Id, err)
	}
	changes30d, maxHikeBps30d, renameCount30d, removeCount30d := Aggregate30dMetrics(recentRows)

	if err := sitesModel.UpdateMetrics(ctx, site.Id, models.PublicSiteMetricsUpdate{
		Protocol:          res.Protocol,
		ObservedDays:      int(observedDays),
		GroupCount:        len(res.Groups),
		MinRatioMicros:    minMicros,
		MedianRatioMicros: medianMicros,
		MaxRatioMicros:    maxMicros,
		Changes30d:        changes30d,
		MaxHikeBps30d:     maxHikeBps30d,
		RenameCount30d:    renameCount30d,
		RemoveCount30d:    removeCount30d,
		LatestGroupsJson:  groupsJSON,
		LastOkAt:          now,
		LastProbeAt:       now,
	}); err != nil {
		if errors.Is(err, models.ErrConflict) {
			return nil, fmt.Errorf("%w: site %s blocked concurrently", bizerr.PublicSiteBlocked, res.Host)
		}
		return nil, fmt.Errorf("publicpool update metrics site=%s: %w", site.Id, err)
	}

	return site, nil
}

// RecheckSite performs a cooldown-protected live public probe for a single public site and updates its archive.
// (受 Redis 冷却保护的单站实时公开复测：始终走全局代理默认策略，绝不接收自定义代理覆盖。)
func (s *Service) RecheckSite(ctx context.Context, rawHost string) (*RecheckSiteResult, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if err := s.ensurePublicEnabled(); err != nil {
		return nil, err
	}
	if s.probe == nil {
		return nil, errors.New("publicpool: probe dependency is nil")
	}

	normHost, err := domain.NormalizeHost(rawHost)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid host %q", bizerr.PublicSiteNotFound, rawHost)
	}

	site, err := models.NewPublicSitesModel(s.db).FindByHost(ctx, normHost)
	if err != nil {
		return nil, fmt.Errorf("publicpool find host %s: %w", normHost, err)
	}
	if site == nil {
		return nil, fmt.Errorf("%w: host %s", bizerr.PublicSiteNotFound, normHost)
	}
	if site.Status.IsBlocked() {
		return nil, fmt.Errorf("%w: host %s", bizerr.PublicSiteBlocked, normHost)
	}

	cooldownSecs, err := s.acquireRecheckCooldown(ctx, site.SiteKey)
	if err != nil {
		return nil, err
	}

	// Probe strictly outside DB transactions using ProxyModeAuto (事务外探测，强制 ProxyModeAuto)
	probeRes, probeErr := s.probe.FetchWithProxy(ctx, site.Host, site.Protocol, site.RatioPath, domain.ProxyModeAuto, s.probeTimeout())
	now := s.now()
	if probeErr != nil {
		if _, recErr := models.NewPublicSitesModel(s.db).RecordProbeFailure(ctx, site.Id, now, s.maxFailStreak()); recErr != nil && !errors.Is(recErr, models.ErrConflict) {
			logx.WithContext(ctx).Errorf("publicpool record recheck failure site=%s: %v", site.Id, recErr)
		}
		return nil, probeErr
	}

	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, upErr := s.upsertSiteAndDailyTx(ctx, tx, probeRes, site.SourceKind, now)
		return upErr
	})
	if txErr != nil {
		return nil, txErr
	}

	s.notifyCacheInvalidate(CacheInvalidationEvent{
		Host:   site.Host,
		Reason: "site_rechecked",
	})

	detail, err := s.GetPublicSite(ctx, site.Host)
	if err != nil {
		return nil, err
	}
	return &RecheckSiteResult{
		Detail:          *detail,
		CooldownSeconds: cooldownSecs,
		ProbedAt:        now,
	}, nil
}

// ScheduledProbeSite probes one active or unreachable public site on behalf of publicscheduler.
// Unreachable sites that return valid groups automatically recover to active with fail_streak reset to 0.
// It never touches private user tables or personal alert channels.
// (供独立低频公开巡检调度器调用的单站巡检方法：支持活跃站常规巡检与失联站低频自愈恢复，绝不触发任何私域告警。)
func (s *Service) ScheduledProbeSite(ctx context.Context, site models.PublicSites) error {
	if err := s.requireDB(); err != nil {
		return err
	}
	if s.probe == nil {
		return errors.New("publicpool: probe dependency is nil")
	}
	if !isScheduledProbeEligibleStatus(site.Status) {
		return nil
	}

	probeRes, probeErr := s.probe.FetchWithProxy(ctx, site.Host, site.Protocol, site.RatioPath, domain.ProxyModeAuto, s.probeTimeout())
	now := s.now()
	if probeErr != nil || probeRes == nil || len(probeRes.Groups) == 0 {
		if probeErr == nil {
			probeErr = errors.New("publicpool: scheduled probe returned empty groups")
		}
		if _, recErr := models.NewPublicSitesModel(s.db).RecordProbeFailure(ctx, site.Id, now, s.maxFailStreak()); recErr != nil && !errors.Is(recErr, models.ErrConflict) {
			return fmt.Errorf("publicpool record scheduled failure site=%s: %w", site.Id, recErr)
		}
		return probeErr
	}

	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, upErr := s.upsertSiteAndDailyTx(ctx, tx, probeRes, site.SourceKind, now)
		return upErr
	})
	if txErr != nil {
		return txErr
	}

	if site.Status == domain.PublicSiteStatusUnreachable {
		logx.WithContext(ctx).Infof("public site recovered from unreachable site_id=%s host=%s groups=%d", site.Id, site.Host, len(probeRes.Groups))
	}
	s.notifyCacheInvalidate(CacheInvalidationEvent{
		Host:   site.Host,
		Reason: "scheduled_probe",
	})
	return nil
}

// isScheduledProbeEligibleStatus restricts scheduled probes to active and unreachable sites,
// always failing closed for blocked or unrecognized statuses.
// (仅允许活跃与失联公开站进入定时巡检，已屏蔽与未知脏状态一律走拒绝侧。)
func isScheduledProbeEligibleStatus(status domain.PublicSiteStatus) bool {
	return status == domain.PublicSiteStatusActive || status == domain.PublicSiteStatusUnreachable
}

func parseGroupsJSON(raw string) []probe.Group {
	if strings.TrimSpace(raw) == "" {
		return []probe.Group{}
	}
	var out []probe.Group
	if err := sonic.ConfigStd.Unmarshal([]byte(raw), &out); err != nil {
		return []probe.Group{}
	}
	if out == nil {
		return []probe.Group{}
	}
	return out
}

func parseEventsJSON(raw string) []PublicChangeEvent {
	if strings.TrimSpace(raw) == "" {
		return []PublicChangeEvent{}
	}
	var out []PublicChangeEvent
	if err := sonic.ConfigStd.Unmarshal([]byte(raw), &out); err != nil {
		return []PublicChangeEvent{}
	}
	if out == nil {
		return []PublicChangeEvent{}
	}
	return out
}
