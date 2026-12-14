package publicpool

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

// ListPublicSites returns paginated non-blocked public sites using strictly neutral filtering and sorting
// (查询公开观察榜分页列表：支持协议/标签/排序/域名搜索，绝不因徽章加权排序)
func (s *Service) ListPublicSites(ctx context.Context, in ListPublicSitesInput) (*PublicSiteListView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if err := s.ensurePublicEnabled(); err != nil {
		return nil, err
	}

	filter := models.PublicSiteListFilter{
		Query: strings.TrimSpace(in.Query),
		Page:  in.Page,
		Size:  in.Size,
	}
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.Size <= 0 {
		filter.Size = 20
	}
	if filter.Size > 100 {
		filter.Size = 100
	}

	if rawProto := strings.TrimSpace(in.Protocol); rawProto != "" && rawProto != "all" {
		p, ok := domain.ParseSiteProtocol(rawProto)
		if !ok {
			return nil, fmt.Errorf("%w: protocol %q", bizerr.SiteProtocolInvalid, rawProto)
		}
		filter.Protocol = &p
	}

	tag, ok := normalizePublicSiteTag(in.Tag)
	if !ok {
		return nil, fmt.Errorf("%w: unsupported tag %q", bizerr.InvalidField("tag"), strings.TrimSpace(in.Tag))
	}
	switch tag {
	case "":
	case "zero_hike_30d", "official_verified":
		filter.Tag = tag
	case "changed_7d":
		filter.Tag = tag
		start7d := domain.BizDate(s.now().AddDate(0, 0, -6))
		ids, err := models.NewPublicDailyRatiosModel(s.db).ListChangedSiteIDsSince(ctx, start7d)
		if err != nil {
			return nil, fmt.Errorf("publicpool list changed_7d sites: %w", err)
		}
		filter.Changed7dSiteIDs = ids
	}

	switch sortBy := strings.TrimSpace(in.Sort); sortBy {
	case "", "recent", "observed_days", "changes", "median_asc":
		filter.Sort = sortBy
	default:
		return nil, fmt.Errorf("%w: unsupported sort %q", bizerr.InvalidField("sort"), sortBy)
	}

	cfg := s.PublicConfig()
	filter.FeaturedHost = cfg.FeaturedSiteHost()

	rows, total, err := models.NewPublicSitesModel(s.db).ListPublic(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("publicpool list public sites: %w", err)
	}
	featuredHost := cfg.FeaturedSiteHost()
	featuredURL := cfg.FeaturedSiteURL
	items := make([]PublicSiteSummaryView, 0, len(rows))
	for _, r := range rows {
		view := toSiteSummaryView(r, cfg.IndexMinDays)
		applyFeaturedPartnerMeta(&view, featuredHost, featuredURL)
		items = append(items, view)
	}
	return &PublicSiteListView{
		Total: total,
		Page:  filter.Page,
		Size:  filter.Size,
		Items: items,
	}, nil
}

// GetPublicSite loads a single site's full transparency archive, 30-day daily points, and recent change events.
// Soft-blocked sites return bizerr.PublicSiteBlocked (410001).
// (读取单站倍率透明度档案、近 30 天日级节点与变更事件；已软屏蔽站返回 410001。)
func (s *Service) GetPublicSite(ctx context.Context, rawHost string) (*PublicSiteDetailView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if err := s.ensurePublicEnabled(); err != nil {
		return nil, err
	}

	normHost, err := domain.NormalizeHost(rawHost)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid host %q", bizerr.PublicSiteNotFound, rawHost)
	}

	site, err := models.NewPublicSitesModel(s.db).FindByHost(ctx, normHost)
	if err != nil {
		return nil, fmt.Errorf("publicpool find public site %s: %w", normHost, err)
	}
	if site == nil {
		return nil, fmt.Errorf("%w: host %s", bizerr.PublicSiteNotFound, normHost)
	}
	if site.Status.IsBlocked() {
		return nil, fmt.Errorf("%w: host %s", bizerr.PublicSiteBlocked, normHost)
	}
	if !site.Status.AllowsPublicView() {
		return nil, fmt.Errorf("%w: host %s status %d", bizerr.PublicSiteNotFound, normHost, site.Status)
	}

	now := s.now()
	endDate := domain.BizDate(now)
	startDate := domain.BizDate(now.AddDate(0, 0, -29))
	dailyRows, err := models.NewPublicDailyRatiosModel(s.db).ListBySiteRange(ctx, site.Id, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("publicpool list daily ratios site=%s: %w", site.Id, err)
	}

	points := make([]PublicDailyPointView, 0, len(dailyRows))
	recentEvents := make([]PublicChangeEvent, 0)
	for _, dr := range dailyRows {
		evs := parseEventsJSON(dr.EventsJson)
		for i := range evs {
			if evs[i].BizDate == "" {
				evs[i].BizDate = dr.BizDate
			}
		}
		points = append(points, PublicDailyPointView{
			BizDate:           dr.BizDate,
			GroupCount:        dr.GroupCount,
			MinRatioMicros:    dr.MinRatioMicros,
			MedianRatioMicros: dr.MedianRatioMicros,
			MaxRatioMicros:    dr.MaxRatioMicros,
			ChangeCount:       dr.ChangeCount,
			MaxHikeBps:        dr.MaxHikeBps,
			SampledAt:         dr.SampledAt,
			Events:            evs,
		})
	}
	// Collect recent events newest-day first (按时间倒序汇总近 30 天事件时间线)
	for i := len(points) - 1; i >= 0; i-- {
		recentEvents = append(recentEvents, points[i].Events...)
	}

	cfg := s.PublicConfig()
	siteView := toSiteSummaryView(*site, cfg.IndexMinDays)
	applyFeaturedPartnerMeta(&siteView, cfg.FeaturedSiteHost(), cfg.FeaturedSiteURL)
	return &PublicSiteDetailView{
		Site:         siteView,
		LatestGroups: parseGroupsJSON(site.LatestGroupsJson),
		DailyPoints:  points,
		RecentEvents: recentEvents,
	}, nil
}

// GetSnapshot loads a shareable public snapshot by its 8-character Base62 short_id.
// If the associated site (or host) has been soft-blocked, returns bizerr.PublicSiteBlocked (410001).
// (按 8 位短码读取单次公开查价快照；关联站点已被软屏蔽时同样返回 410001。)
func (s *Service) GetSnapshot(ctx context.Context, shortID string) (*PublicSnapshotView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if err := s.ensurePublicEnabled(); err != nil {
		return nil, err
	}
	if !domain.ValidShortID(shortID) {
		return nil, fmt.Errorf("%w: invalid short_id %q", bizerr.PublicSnapshotNotFound, shortID)
	}

	snap, err := models.NewPublicSnapshotsModel(s.db).FindByShortID(ctx, shortID)
	if err != nil {
		return nil, fmt.Errorf("publicpool find snapshot %s: %w", shortID, err)
	}
	if snap == nil {
		return nil, fmt.Errorf("%w: short_id %s", bizerr.PublicSnapshotNotFound, shortID)
	}

	siteStatus := domain.PublicSiteStatusActive
	sitesModel := models.NewPublicSitesModel(s.db)
	if snap.PublicSiteId != "" {
		site, siteErr := sitesModel.FindOne(ctx, snap.PublicSiteId)
		if siteErr != nil {
			return nil, fmt.Errorf("publicpool find snapshot parent site %s: %w", snap.PublicSiteId, siteErr)
		}
		if site != nil {
			siteStatus = site.Status
		}
	}
	if siteStatus.IsBlocked() {
		return nil, fmt.Errorf("%w: snapshot %s host %s", bizerr.PublicSiteBlocked, shortID, snap.Host)
	}
	if blocked, bErr := sitesModel.HasBlockedHost(ctx, snap.Host); bErr != nil {
		return nil, fmt.Errorf("publicpool check blocked host %s: %w", snap.Host, bErr)
	} else if blocked {
		return nil, fmt.Errorf("%w: snapshot %s host %s", bizerr.PublicSiteBlocked, shortID, snap.Host)
	}

	return &PublicSnapshotView{
		ID:             snap.Id,
		ShortID:        snap.ShortId,
		PublicSiteID:   snap.PublicSiteId,
		Host:           snap.Host,
		Protocol:       snap.Protocol,
		RatioPath:      snap.RatioPath,
		GroupCount:     snap.GroupCount,
		MinRatioMicros: snap.MinRatioMicros,
		MaxRatioMicros: snap.MaxRatioMicros,
		Groups:         parseGroupsJSON(snap.GroupsJson),
		Status:         snap.Status,
		Indexable:      IsSnapshotIndexable(snap.Status, snap.GroupCount, siteStatus),
		ProbedAt:       snap.ProbedAt,
		CreatedAt:      snap.CreatedAt,
	}, nil
}

// ListPublishedReports returns all published monthly reports newest first
// (返回全部已发布月度观察报告，草稿绝不外露)
func (s *Service) ListPublishedReports(ctx context.Context) ([]PublicMonthlyReportView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if err := s.ensurePublicEnabled(); err != nil {
		return nil, err
	}
	rows, err := models.NewPublicMonthlyReportsModel(s.db).ListPublished(ctx)
	if err != nil {
		return nil, fmt.Errorf("publicpool list published reports: %w", err)
	}
	out := make([]PublicMonthlyReportView, 0, len(rows))
	for _, r := range rows {
		out = append(out, toMonthlyReportView(r))
	}
	return out, nil
}

// GetPublishedReport returns a single published (status = 20) monthly report by YYYY-MM
// (按月份键查询已发布月报，草稿或不存在均返回 404007)
func (s *Service) GetPublishedReport(ctx context.Context, monthKey string) (*PublicMonthlyReportView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if err := s.ensurePublicEnabled(); err != nil {
		return nil, err
	}
	if !domain.ValidMonthKey(monthKey) {
		return nil, fmt.Errorf("%w: invalid month %q", bizerr.PublicReportNotFound, monthKey)
	}
	row, err := models.NewPublicMonthlyReportsModel(s.db).FindPublishedByMonthKey(ctx, monthKey)
	if err != nil {
		return nil, fmt.Errorf("publicpool find published report %s: %w", monthKey, err)
	}
	if row == nil || !row.Status.IsPublished() {
		return nil, fmt.Errorf("%w: month %s", bizerr.PublicReportNotFound, monthKey)
	}
	view := toMonthlyReportView(*row)
	return &view, nil
}

// SubmitAppeal records a data dispute, takedown request, or official verification claim in public_appeals
// together with an append-only audit_logs row in the same transaction.
// (提交异议、下架或官方自证申诉，并在同事务写入 audit_logs 留痕。)
func (s *Service) SubmitAppeal(ctx context.Context, in SubmitAppealInput) (*PublicAppealView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if err := s.ensurePublicEnabled(); err != nil {
		return nil, err
	}
	if err := s.checkAppealRateLimit(ctx, in.ClientIP); err != nil {
		return nil, err
	}

	normHost, err := domain.NormalizeHost(in.Host)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid appeal host", bizerr.SiteHostBlocked)
	}
	appealType, ok := domain.ParsePublicAppealType(strings.TrimSpace(in.AppealType))
	if !ok {
		return nil, fmt.Errorf("%w: invalid appeal_type %q", bizerr.InvalidField("appeal_type"), in.AppealType)
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, fmt.Errorf("%w: appeal reason is empty", bizerr.ReasonRequired)
	}
	if utf8.RuneCountInString(reason) > maxAppealReasonRunes {
		return nil, fmt.Errorf("%w: appeal reason exceeds limit", bizerr.InvalidFieldTooLong("reason", "2000"))
	}
	contact := strings.TrimSpace(in.Contact)
	if contact == "" {
		return nil, fmt.Errorf("%w: appeal contact is required", bizerr.InvalidField("contact"))
	}
	if utf8.RuneCountInString(contact) > maxAppealContactRunes {
		return nil, fmt.Errorf("%w: appeal contact exceeds limit", bizerr.InvalidFieldTooLong("contact", "255"))
	}
	// Verify Turnstile strictly outside the DB transaction after rate limit and field validation
	// (在限频与参数校验之后、数据库事务之前完成 Turnstile 人机验证)
	if err := s.verifyAppealTurnstile(ctx, in.TurnstileToken, in.ClientIP); err != nil {
		return nil, err
	}

	row := &models.PublicAppeals{
		Host:       normHost,
		AppealType: appealType,
		Reason:     reason,
		Contact:    contact,
		Status:     domain.PublicAppealStatusPending,
	}
	reqID := request.IDFrom(ctx)

	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := models.NewPublicAppealsModel(tx).InsertOne(ctx, row); err != nil {
			return fmt.Errorf("publicpool insert appeal: %w", err)
		}
		if err := models.NewAuditLogsModel(tx).RecordTx(ctx, models.AuditLogEntry{
			RequestID:  reqID,
			ActorID:    "",
			Action:     "public.appeal.submit",
			TargetType: "public_appeal",
			TargetID:   row.Id,
			Reason:     reason,
			Detail: map[string]any{
				"host":        normHost,
				"appeal_type": appealType.String(),
			},
		}); err != nil {
			return fmt.Errorf("publicpool audit appeal submit: %w", err)
		}
		return nil
	})
	if txErr != nil {
		return nil, txErr
	}

	logx.WithContext(ctx).Infof("public appeal submitted id=%s host=%s type=%s", row.Id, normHost, appealType.String())
	view := toAppealView(*row)
	return &view, nil
}

// ListFeaturedSites returns recently active public sites for homepage chips and preview strips,
// batch-loading their recent 30 Beijing-calendar-day objective snapshots in a single query.
// (返回最近采样的活跃公开站，并用单次批量查询附带近 30 个北京自然日的客观日级巡检摘要，杜绝 N+1)
func (s *Service) ListFeaturedSites(ctx context.Context, limit int) ([]PublicSiteSummaryView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	cfg := s.PublicConfig()
	if !cfg.Enabled {
		return []PublicSiteSummaryView{}, nil
	}
	featuredHost := cfg.FeaturedSiteHost()
	rows, err := models.NewPublicSitesModel(s.db).ListFeatured(ctx, limit, featuredHost)
	if err != nil {
		return nil, fmt.Errorf("publicpool list featured sites: %w", err)
	}
	if len(rows) == 0 {
		return []PublicSiteSummaryView{}, nil
	}

	siteIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		siteIDs = append(siteIDs, r.Id)
	}
	startDate, endDate := featuredDailyDateRange(s.now())
	dailyRows, err := models.NewPublicDailyRatiosModel(s.db).ListSummaryBySiteIDsRange(ctx, siteIDs, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("publicpool list featured daily ratios: %w", err)
	}
	pointsBySite := groupDailyPointsBySite(dailyRows)

	out := make([]PublicSiteSummaryView, 0, len(rows))
	for _, r := range rows {
		view := toSiteSummaryView(r, cfg.IndexMinDays)
		view.DailyPoints = pointsBySite[r.Id]
		applyFeaturedPartnerMeta(&view, featuredHost, cfg.FeaturedSiteURL)
		out = append(out, view)
	}
	return out, nil
}

// applyFeaturedPartnerMeta marks the configured featured partner (or community sponsor) site and
// fills OfficialURL with featuredURL as a fallback when the site record has no explicit URL yet.
// (标记当前生效的官方推荐/社区赞助合作站，并在站点未单独配置官方链接时回退使用 featured_site_url)
func applyFeaturedPartnerMeta(view *PublicSiteSummaryView, featuredHost, featuredURL string) {
	if view == nil {
		return
	}
	isMatch := featuredHost != "" && strings.EqualFold(strings.TrimSpace(view.Host), featuredHost)
	if isMatch || view.VerifiedBadge == domain.PublicBadgeCommunitySponsor {
		view.IsFeaturedPartner = true
	}
	if isMatch && strings.TrimSpace(view.OfficialURL) == "" && strings.TrimSpace(featuredURL) != "" {
		view.OfficialURL = strings.TrimSpace(featuredURL)
	}
}

// featuredDailyDateRange returns the inclusive 30-day Beijing calendar date window [today-29d, today]
// (计算包含今日在内的最近 30 个北京自然日起止区间)
func featuredDailyDateRange(now time.Time) (string, string) {
	todayCST := now.In(domain.CST)
	return todayCST.AddDate(0, 0, -29).Format(domain.BizDateLayout), todayCST.Format(domain.BizDateLayout)
}

// groupDailyPointsBySite indexes batch-loaded daily ratio summaries by public_site_id without parsing event blobs
// (按 public_site_id 归组批量查出的日级摘要，不解析 events_json 以降低首页查询开销)
func groupDailyPointsBySite(rows []models.PublicDailyRatios) map[string][]PublicDailyPointView {
	if len(rows) == 0 {
		return nil
	}
	out := make(map[string][]PublicDailyPointView)
	for _, dr := range rows {
		if dr.PublicSiteId == "" || dr.BizDate == "" {
			continue
		}
		out[dr.PublicSiteId] = append(out[dr.PublicSiteId], PublicDailyPointView{
			BizDate:           dr.BizDate,
			GroupCount:        dr.GroupCount,
			MinRatioMicros:    dr.MinRatioMicros,
			MedianRatioMicros: dr.MedianRatioMicros,
			MaxRatioMicros:    dr.MaxRatioMicros,
			ChangeCount:       dr.ChangeCount,
			MaxHikeBps:        dr.MaxHikeBps,
			SampledAt:         dr.SampledAt,
		})
	}
	return out
}

// ListSitemapSites returns indexable public sites for dynamic sitemap generation
// (分页返回满足索引守卫条件的公开站条目，供动态 sitemap 使用)
func (s *Service) ListSitemapSites(ctx context.Context, limit, offset int) ([]SitemapEntry, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	cfg := s.PublicConfig()
	if !cfg.Enabled {
		return []SitemapEntry{}, nil
	}
	rows, err := models.NewPublicSitesModel(s.db).ListIndexableForSitemap(ctx, cfg.IndexMinDays, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("publicpool list sitemap sites: %w", err)
	}
	out := make([]SitemapEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, SitemapEntry{
			Key:       r.Host,
			UpdatedAt: r.UpdatedAt,
		})
	}
	return out, nil
}

// CountSitemapSites returns the count of indexable public sites for sitemap sharding decisions
// (统计满足索引条件的公开站总数，供 sitemap 是否分片判断)
func (s *Service) CountSitemapSites(ctx context.Context) (int64, error) {
	if err := s.requireDB(); err != nil {
		return 0, err
	}
	cfg := s.PublicConfig()
	if !cfg.Enabled {
		return 0, nil
	}
	return models.NewPublicSitesModel(s.db).CountIndexableForSitemap(ctx, cfg.IndexMinDays)
}

// ListSitemapSnapshots returns indexable snapshots for dynamic sitemap generation
// (分页返回允许进入 sitemap 的公开快照条目)
func (s *Service) ListSitemapSnapshots(ctx context.Context, limit, offset int) ([]SitemapEntry, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if !s.PublicConfig().Enabled {
		return []SitemapEntry{}, nil
	}
	rows, err := models.NewPublicSnapshotsModel(s.db).ListIndexableForSitemap(ctx, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("publicpool list sitemap snapshots: %w", err)
	}
	out := make([]SitemapEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, SitemapEntry{
			Key:       r.ShortId,
			UpdatedAt: r.ProbedAt,
		})
	}
	return out, nil
}

// CountSitemapSnapshots returns the count of indexable public snapshots for sitemap sharding
// (统计允许进入 sitemap 的公开快照总数)
func (s *Service) CountSitemapSnapshots(ctx context.Context) (int64, error) {
	if err := s.requireDB(); err != nil {
		return 0, err
	}
	if !s.PublicConfig().Enabled {
		return 0, nil
	}
	return models.NewPublicSnapshotsModel(s.db).CountIndexableForSitemap(ctx)
}

// normalizePublicSiteTag canonicalizes public directory tag filters, accepting both API canonical names
// and SSR shorthand aliases so /sites and /api/public/sites share one consistent filter contract.
// (规范化公开观察榜标签筛选入参，同时兼容 API 规范名与 SSR 简写别名，消除跨层口径不一致。)
func normalizePublicSiteTag(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "all":
		return "", true
	case "zero_hike_30d", "zero_hike":
		return "zero_hike_30d", true
	case "changed_7d":
		return "changed_7d", true
	case "official_verified", "verified":
		return "official_verified", true
	default:
		return "", false
	}
}

func toSiteSummaryView(r models.PublicSites, minDays int) PublicSiteSummaryView {
	return PublicSiteSummaryView{
		ID:                r.Id,
		Host:              r.Host,
		Protocol:          r.Protocol,
		RatioPath:         r.RatioPath,
		Status:            r.Status,
		SourceKind:        r.SourceKind,
		VerifiedBadge:     r.VerifiedBadge,
		OfficialURL:       r.OfficialUrl,
		ObservedDays:      r.ObservedDays,
		GroupCount:        r.GroupCount,
		MinRatioMicros:    r.MinRatioMicros,
		MedianRatioMicros: r.MedianRatioMicros,
		MaxRatioMicros:    r.MaxRatioMicros,
		Changes30d:        r.Changes30d,
		MaxHikeBps30d:     r.MaxHikeBps30d,
		RenameCount30d:    r.RenameCount30d,
		RemoveCount30d:    r.RemoveCount30d,
		FailStreak:        r.FailStreak,
		Indexable:         IsSiteIndexable(r.Status, r.ObservedDays, r.VerifiedBadge, minDays),
		LastOkAt:          r.LastOkAt,
		LastProbeAt:       r.LastProbeAt,
		BlockedReason:     r.BlockedReason,
		BlockedBy:         r.BlockedBy,
		BlockedAt:         r.BlockedAt,
		CreatedAt:         r.CreatedAt,
		UpdatedAt:         r.UpdatedAt,
	}
}

func toAppealView(r models.PublicAppeals) PublicAppealView {
	return PublicAppealView{
		ID:         r.Id,
		Host:       r.Host,
		AppealType: r.AppealType,
		Reason:     r.Reason,
		Contact:    r.Contact,
		Status:     r.Status,
		HandledBy:  r.HandledBy,
		HandleNote: r.HandleNote,
		HandledAt:  r.HandledAt,
		CreatedAt:  r.CreatedAt,
		UpdatedAt:  r.UpdatedAt,
	}
}

func toMonthlyReportView(r models.PublicMonthlyReports) PublicMonthlyReportView {
	return PublicMonthlyReportView{
		ID:                 r.Id,
		MonthKey:           r.MonthKey,
		Status:             r.Status,
		ObservedSiteCount:  r.ObservedSiteCount,
		TotalSnapshotCount: r.TotalSnapshotCount,
		ZeroHikeSiteCount:  r.ZeroHikeSiteCount,
		HikeEventCount:     r.HikeEventCount,
		DropEventCount:     r.DropEventCount,
		RenameEventCount:   r.RenameEventCount,
		RemoveEventCount:   r.RemoveEventCount,
		MaxHikeBps:         r.MaxHikeBps,
		SummaryZh:          r.SummaryZh,
		SummaryEn:          r.SummaryEn,
		MetricsJSON:        r.MetricsJson,
		PublishedAt:        r.PublishedAt,
		CreatedAt:          r.CreatedAt,
		UpdatedAt:          r.UpdatedAt,
	}
}
