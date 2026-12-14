package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"time"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/config"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/handler"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/svc"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/webpages"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/web"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/buildinfo"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	sharedmw "github.com/origincoder-org/ratiowatch/shared/middleware"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
	"github.com/origincoder-org/ratiowatch/shared/service/publicpool"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/router"
)

//go:generate goctl api format --dir ./desc
//go:generate goctl api go -home ../../tpls -api ./desc/api.api -dir . -style go_zero
//go:generate goctl api plugin -plugin "goctl-swagger='swagger -filename api.json'" -api ./desc/api.api -dir ./desc/

// Injected via go build -ldflags (编译时通过 go build -ldflags 注入)
var (
	buildVersion = "dev"
	buildCommit  = "unknown"
	buildDate    = "unknown"
)

var configFile = flag.String("f", "etc/config.yaml", "the config file")

// liveSiteConfig adapts models.Store live snapshots to webpages.SiteConfigProvider so changes to
// site.public_url and site.mirror_url take effect immediately on SSR pages without restart.
// (将 models.Store 的实时快照适配为 SSR 官网的站点配置读取接口，后台热改站点域名即刻生效。)
type liveSiteConfig struct {
	settings *models.Store
}

func (s liveSiteConfig) PublicURL() string {
	if s.settings == nil {
		return ""
	}
	return s.settings.Now().PublicURL()
}

func (s liveSiteConfig) MirrorURL() string {
	if s.settings == nil {
		return ""
	}
	return s.settings.Now().MirrorURL()
}

// publicWebAdapter bridges publicpool.PublicReader to webpages.PublicDataProvider so SSR pages,
// dynamic OG cards, and sitemaps consume live public pool data without coupling webpages to services.
// (将 publicpool.PublicReader 适配为 webpages.PublicDataProvider，解耦 SSR 与领域服务)
type publicWebAdapter struct {
	reader publicpool.PublicReader
}

var _ webpages.PublicDataProvider = (*publicWebAdapter)(nil)

func (a *publicWebAdapter) PublicFeatureEnabled() bool {
	if a == nil || a.reader == nil {
		return false
	}
	return a.reader.PublicConfig().Enabled
}

func (a *publicWebAdapter) DefaultPublishSnapshot() bool {
	if a == nil || a.reader == nil {
		return false
	}
	return a.reader.PublicConfig().DefaultPublishSnapshot
}

func (a *publicWebAdapter) IndexMinDays() int {
	if a == nil || a.reader == nil {
		return webpages.DefaultIndexMinDays
	}
	if days := a.reader.PublicConfig().IndexMinDays; days > 0 {
		return days
	}
	return webpages.DefaultIndexMinDays
}

func (a *publicWebAdapter) ListPublicSites(ctx context.Context, filter webpages.PublicSiteFilter) (webpages.PublicSiteList, error) {
	if a == nil || a.reader == nil {
		return webpages.PublicSiteList{}, nil
	}
	in := publicpool.ListPublicSitesInput{
		Protocol: filter.Protocol,
		Tag:      mapWebTagToPool(filter.Tag),
		Sort:     mapWebSortToPool(filter.Sort),
		Query:    filter.Query,
		Page:     filter.Page,
		Size:     filter.PageSize,
	}
	res, err := a.reader.ListPublicSites(ctx, in)
	if err != nil {
		return webpages.PublicSiteList{}, mapPublicWebErr(err)
	}

	items := make([]webpages.PublicSiteSummary, 0, len(res.Items))
	for _, s := range res.Items {
		items = append(items, toWebSiteSummary(s))
	}

	totalObserved := res.Total
	if in.Protocol != "" || in.Tag != "" || in.Query != "" {
		if allRes, allErr := a.reader.ListPublicSites(ctx, publicpool.ListPublicSitesInput{Page: 1, Size: 1}); allErr == nil && allRes != nil {
			totalObserved = allRes.Total
		}
	}

	var zeroHikeCount int64
	if in.Protocol == "" && in.Tag == "zero_hike_30d" && in.Query == "" {
		zeroHikeCount = res.Total
	} else if zhRes, zhErr := a.reader.ListPublicSites(ctx, publicpool.ListPublicSitesInput{Tag: "zero_hike_30d", Page: 1, Size: 1}); zhErr == nil && zhRes != nil {
		zeroHikeCount = zhRes.Total
	}

	return webpages.PublicSiteList{
		Items:         items,
		Total:         res.Total,
		TotalObserved: totalObserved,
		ZeroHikeCount: zeroHikeCount,
		Page:          res.Page,
		PageSize:      res.Size,
	}, nil
}

func (a *publicWebAdapter) ListFeaturedPublicSites(ctx context.Context, limit int) ([]webpages.PublicSiteSummary, error) {
	if a == nil || a.reader == nil {
		return nil, nil
	}
	rows, err := a.reader.ListFeaturedSites(ctx, limit)
	if err != nil {
		return nil, mapPublicWebErr(err)
	}
	out := make([]webpages.PublicSiteSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, toWebSiteSummary(r))
	}
	return out, nil
}

func (a *publicWebAdapter) GetPublicSiteProfile(ctx context.Context, host string) (*webpages.PublicSiteProfile, error) {
	if a == nil || a.reader == nil {
		return nil, nil
	}
	detail, err := a.reader.GetPublicSite(ctx, host)
	if err != nil {
		if isPublicNotFoundErr(err) {
			return nil, nil
		}
		return nil, mapPublicWebErr(err)
	}
	if detail == nil {
		return nil, nil
	}

	daySampledAt := make(map[string]time.Time, len(detail.DailyPoints))
	points := make([]webpages.PublicDailyPoint, 0, len(detail.DailyPoints))
	for _, pt := range detail.DailyPoints {
		daySampledAt[pt.BizDate] = pt.SampledAt
		points = append(points, webpages.PublicDailyPoint{
			BizDate:           pt.BizDate,
			MinRatioMicros:    pt.MinRatioMicros,
			MedianRatioMicros: pt.MedianRatioMicros,
			MaxRatioMicros:    pt.MaxRatioMicros,
			GroupCount:        pt.GroupCount,
			ChangeCount:       pt.ChangeCount,
			MaxHikeBps:        pt.MaxHikeBps,
			SampledAt:         pt.SampledAt,
		})
	}

	type groupStat struct {
		deltaBps     int64
		hasDelta     bool
		previousName string
		minMicros    int64
		maxMicros    int64
	}
	statsByKey := make(map[string]*groupStat)
	updateBounds := func(st *groupStat, v int64) {
		if v <= 0 {
			return
		}
		if st.minMicros == 0 || v < st.minMicros {
			st.minMicros = v
		}
		if v > st.maxMicros {
			st.maxMicros = v
		}
	}

	events := make([]webpages.PublicSiteEvent, 0, len(detail.RecentEvents))
	for _, ev := range detail.RecentEvents {
		evTime := daySampledAt[ev.BizDate]
		if evTime.IsZero() && ev.BizDate != "" {
			if parsed, pErr := time.ParseInLocation(domain.BizDateLayout, ev.BizDate, domain.CST); pErr == nil {
				evTime = parsed
			}
		}
		if evTime.IsZero() {
			evTime = detail.Site.UpdatedAt
		}
		groupName := ev.GroupName
		if groupName == "" {
			groupName = ev.AfterName
		}
		kind := mapPoolEventKindToWeb(ev.Kind)
		events = append(events, webpages.PublicSiteEvent{
			EventTime:    evTime,
			Kind:         kind,
			GroupKey:     ev.GroupKey,
			GroupName:    groupName,
			PreviousName: ev.BeforeName,
			BeforeMicros: ev.BeforeMicros,
			AfterMicros:  ev.AfterMicros,
			DeltaBps:     ev.DeltaBps,
		})

		if ev.GroupKey != "" {
			st := statsByKey[ev.GroupKey]
			if st == nil {
				st = &groupStat{}
				statsByKey[ev.GroupKey] = st
			}
			if !st.hasDelta && (kind == "hike" || kind == "drop") {
				st.deltaBps = ev.DeltaBps
				st.hasDelta = true
			}
			if st.previousName == "" && kind == "rename" && ev.BeforeName != "" {
				st.previousName = ev.BeforeName
			}
			updateBounds(st, ev.BeforeMicros)
			updateBounds(st, ev.AfterMicros)
		}
	}

	groups := make([]webpages.PublicGroupItem, 0, len(detail.LatestGroups))
	for _, g := range detail.LatestGroups {
		item := webpages.PublicGroupItem{
			GroupKey:          g.GroupKey,
			Name:              g.Name,
			RatioMicros:       g.RatioMicros,
			MinRatioMicros30d: g.RatioMicros,
			MaxRatioMicros30d: g.RatioMicros,
		}
		if st := statsByKey[g.GroupKey]; st != nil {
			item.PreviousName = st.previousName
			item.DeltaBps = st.deltaBps
			item.HasDelta = st.hasDelta
			if st.minMicros > 0 && st.minMicros < item.MinRatioMicros30d {
				item.MinRatioMicros30d = st.minMicros
			}
			if st.maxMicros > item.MaxRatioMicros30d {
				item.MaxRatioMicros30d = st.maxMicros
			}
		}
		groups = append(groups, item)
	}

	return &webpages.PublicSiteProfile{
		Site:        toWebSiteSummary(detail.Site),
		Groups:      groups,
		DailyPoints: points,
		Events:      events,
		Indexable:   detail.Site.Indexable,
	}, nil
}

func (a *publicWebAdapter) GetPublicSnapshot(ctx context.Context, shortID string) (*webpages.PublicSnapshotDetail, error) {
	if a == nil || a.reader == nil {
		return nil, nil
	}
	snap, err := a.reader.GetSnapshot(ctx, shortID)
	if err != nil {
		if isPublicNotFoundErr(err) {
			return nil, nil
		}
		return nil, mapPublicWebErr(err)
	}
	if snap == nil {
		return nil, nil
	}

	return &webpages.PublicSnapshotDetail{
		ShortID:        snap.ShortID,
		Host:           snap.Host,
		Protocol:       snap.Protocol.String(),
		RatioPath:      snap.RatioPath,
		Status:         int16(snap.Status),
		GroupCount:     snap.GroupCount,
		MinRatioMicros: snap.MinRatioMicros,
		MaxRatioMicros: snap.MaxRatioMicros,
		Groups:         toWebGroups(snap.Groups),
		ProbedAt:       snap.ProbedAt,
		SiteExists:     snap.PublicSiteID != "",
		SiteBlocked:    false,
	}, nil
}

func (a *publicWebAdapter) ListPublishedReports(ctx context.Context) ([]webpages.PublicReportSummary, error) {
	if a == nil || a.reader == nil {
		return nil, nil
	}
	rows, err := a.reader.ListPublishedReports(ctx)
	if err != nil {
		return nil, mapPublicWebErr(err)
	}
	out := make([]webpages.PublicReportSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, toWebReportSummary(r))
	}
	return out, nil
}

func (a *publicWebAdapter) GetPublishedReport(ctx context.Context, month string) (*webpages.PublicReportDetail, error) {
	if a == nil || a.reader == nil {
		return nil, nil
	}
	row, err := a.reader.GetPublishedReport(ctx, month)
	if err != nil {
		if isPublicNotFoundErr(err) {
			return nil, nil
		}
		return nil, mapPublicWebErr(err)
	}
	if row == nil {
		return nil, nil
	}

	dist := webpages.PublicReportDistribution{
		Drops:          row.DropEventCount,
		RenameOrRemove: row.RenameEventCount + row.RemoveEventCount,
	}
	var sub2Count, newAPICount int
	if row.MetricsJSON != "" {
		var m struct {
			Sub2APISiteCount int `json:"sub2api_site_count"`
			NewAPISiteCount  int `json:"newapi_site_count"`
			SmallHikes       int `json:"small_hikes"`
			MediumHikes      int `json:"medium_hikes"`
			LargeHikes       int `json:"large_hikes"`
		}
		if uErr := sonic.ConfigStd.UnmarshalFromString(row.MetricsJSON, &m); uErr == nil {
			sub2Count = m.Sub2APISiteCount
			newAPICount = m.NewAPISiteCount
			dist.SmallHikes = m.SmallHikes
			dist.MediumHikes = m.MediumHikes
			dist.LargeHikes = m.LargeHikes
		}
	}
	// Fallback when metrics_json does not break down hike buckets (当历史 metrics_json 未细分子区间时按最大涨幅归档)
	if row.HikeEventCount > 0 && dist.SmallHikes+dist.MediumHikes+dist.LargeHikes == 0 {
		switch {
		case row.MaxHikeBps > 5000:
			dist.LargeHikes = row.HikeEventCount
		case row.MaxHikeBps > 2000:
			dist.MediumHikes = row.HikeEventCount
		default:
			dist.SmallHikes = row.HikeEventCount
		}
	}

	return &webpages.PublicReportDetail{
		Summary:          toWebReportSummary(*row),
		Sub2APISiteCount: sub2Count,
		NewAPISiteCount:  newAPICount,
		Distribution:     dist,
	}, nil
}

func (a *publicWebAdapter) ListSitemapEntries(ctx context.Context) (webpages.PublicSitemapData, error) {
	if a == nil || a.reader == nil || !a.PublicFeatureEnabled() {
		return webpages.PublicSitemapData{}, nil
	}

	const pageSize = 1000
	const maxPages = 200
	var out webpages.PublicSitemapData

	for page := 0; page < maxPages; page++ {
		batch, err := a.reader.ListSitemapSites(ctx, pageSize, page*pageSize)
		if err != nil {
			return webpages.PublicSitemapData{}, mapPublicWebErr(err)
		}
		for _, item := range batch {
			out.Sites = append(out.Sites, webpages.PublicSitemapRecord{
				Key:       item.Key,
				UpdatedAt: item.UpdatedAt,
			})
			if item.UpdatedAt.After(out.StaticLastMod) {
				out.StaticLastMod = item.UpdatedAt
			}
		}
		if len(batch) < pageSize {
			break
		}
	}

	for page := 0; page < maxPages; page++ {
		batch, err := a.reader.ListSitemapSnapshots(ctx, pageSize, page*pageSize)
		if err != nil {
			return webpages.PublicSitemapData{}, mapPublicWebErr(err)
		}
		for _, item := range batch {
			out.Snapshots = append(out.Snapshots, webpages.PublicSitemapRecord{
				Key:       item.Key,
				UpdatedAt: item.UpdatedAt,
			})
			if item.UpdatedAt.After(out.StaticLastMod) {
				out.StaticLastMod = item.UpdatedAt
			}
		}
		if len(batch) < pageSize {
			break
		}
	}

	reports, err := a.reader.ListPublishedReports(ctx)
	if err != nil {
		return webpages.PublicSitemapData{}, mapPublicWebErr(err)
	}
	for _, r := range reports {
		mod := r.UpdatedAt
		if r.PublishedAt != nil && r.PublishedAt.After(mod) {
			mod = *r.PublishedAt
		}
		out.Reports = append(out.Reports, webpages.PublicSitemapRecord{
			Key:       r.MonthKey,
			UpdatedAt: mod,
		})
		if mod.After(out.StaticLastMod) {
			out.StaticLastMod = mod
		}
	}

	return out, nil
}

func mapPublicWebErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, bizerr.PublicSiteBlocked) {
		return webpages.ErrPublicSiteBlocked
	}
	if errors.Is(err, bizerr.PublicFeatureDisabled) {
		return webpages.ErrPublicFeatureDisabled
	}
	return err
}

func isPublicNotFoundErr(err error) bool {
	return errors.Is(err, bizerr.PublicSiteNotFound) ||
		errors.Is(err, bizerr.PublicSnapshotNotFound) ||
		errors.Is(err, bizerr.PublicReportNotFound) ||
		errors.Is(err, bizerr.NotFound)
}

func mapWebTagToPool(tag string) string {
	switch tag {
	case "zero_hike":
		return "zero_hike_30d"
	case "changed_7d":
		return "changed_7d"
	case "verified":
		return "official_verified"
	default:
		return ""
	}
}

func mapWebSortToPool(sortBy string) string {
	switch sortBy {
	case "observed":
		return "observed_days"
	case "changes":
		return "changes"
	case "median_asc":
		return "median_asc"
	case "latest":
		return "recent"
	default:
		return "recent"
	}
}

func mapPoolEventKindToWeb(kind string) string {
	switch kind {
	case "ratio_hike":
		return "hike"
	case "ratio_drop":
		return "drop"
	case "group_renamed":
		return "rename"
	case "group_removed":
		return "remove"
	default:
		return kind
	}
}

func toWebSiteSummary(s publicpool.PublicSiteSummaryView) webpages.PublicSiteSummary {
	var lastOK time.Time
	if s.LastOkAt != nil {
		lastOK = *s.LastOkAt
	}
	var dailyPoints []webpages.PublicDailyPoint
	if len(s.DailyPoints) > 0 {
		dailyPoints = make([]webpages.PublicDailyPoint, 0, len(s.DailyPoints))
		for _, pt := range s.DailyPoints {
			dailyPoints = append(dailyPoints, webpages.PublicDailyPoint{
				BizDate:           pt.BizDate,
				MinRatioMicros:    pt.MinRatioMicros,
				MedianRatioMicros: pt.MedianRatioMicros,
				MaxRatioMicros:    pt.MaxRatioMicros,
				GroupCount:        pt.GroupCount,
				ChangeCount:       pt.ChangeCount,
				MaxHikeBps:        pt.MaxHikeBps,
				SampledAt:         pt.SampledAt,
			})
		}
	}
	return webpages.PublicSiteSummary{
		Host:              s.Host,
		Protocol:          s.Protocol.String(),
		RatioPath:         s.RatioPath,
		Status:            int16(s.Status),
		VerifiedBadge:     int16(s.VerifiedBadge),
		IsFeaturedPartner: s.IsFeaturedPartner,
		OfficialURL:       s.OfficialURL,
		ObservedDays:      s.ObservedDays,
		GroupCount:        s.GroupCount,
		MinRatioMicros:    s.MinRatioMicros,
		MedianRatioMicros: s.MedianRatioMicros,
		MaxRatioMicros:    s.MaxRatioMicros,
		Changes30d:        s.Changes30d,
		MaxHikeBps30d:     s.MaxHikeBps30d,
		RenameCount30d:    s.RenameCount30d,
		RemoveCount30d:    s.RemoveCount30d,
		LastOKAt:          lastOK,
		UpdatedAt:         s.UpdatedAt,
		DailyPoints:       dailyPoints,
	}
}

func toWebGroups(groups []probe.Group) []webpages.PublicGroupItem {
	out := make([]webpages.PublicGroupItem, 0, len(groups))
	for _, g := range groups {
		out = append(out, webpages.PublicGroupItem{
			GroupKey:          g.GroupKey,
			Name:              g.Name,
			RatioMicros:       g.RatioMicros,
			MinRatioMicros30d: g.RatioMicros,
			MaxRatioMicros30d: g.RatioMicros,
		})
	}
	return out
}

func toWebReportSummary(r publicpool.PublicMonthlyReportView) webpages.PublicReportSummary {
	var pubAt time.Time
	if r.PublishedAt != nil {
		pubAt = *r.PublishedAt
	}
	return webpages.PublicReportSummary{
		MonthKey:           r.MonthKey,
		ObservedSiteCount:  r.ObservedSiteCount,
		TotalSnapshotCount: r.TotalSnapshotCount,
		ZeroHikeSiteCount:  r.ZeroHikeSiteCount,
		HikeEventCount:     r.HikeEventCount,
		DropEventCount:     r.DropEventCount,
		RenameEventCount:   r.RenameEventCount,
		RemoveEventCount:   r.RemoveEventCount,
		MaxHikeBps:         r.MaxHikeBps,
		SummaryZH:          r.SummaryZh,
		SummaryEN:          r.SummaryEn,
		PublishedAt:        pubAt,
		UpdatedAt:          r.UpdatedAt,
	}
}

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c, conf.UseEnv())
	logx.AddGlobalFields(logx.Field("service_name", c.Log.ServiceName))
	buildinfo.Set(buildVersion, buildCommit, buildDate)

	svcCtx := svc.NewServiceContext(c)
	defer svcCtx.Close()

	server := rest.MustNewServer(
		c.RestConf,
		// Request ID outermost, payload limit inside it, or a 413 has no X-Request-Id
		// (请求 ID 在最外层、体积上限在里层，反过来超限的 413 没有 X-Request-Id)
		rest.WithRouter(sharedmw.NewRequestIDRouter(sharedmw.NewPayloadLimitRouter(router.NewRouter(), c.MaxBytes))),
		rest.WithNotFoundHandler(web.RegisterWithOptions(web.RegisterOptions{
			SiteConfig: liveSiteConfig{settings: svcCtx.Settings},
			PublicData: &publicWebAdapter{reader: svcCtx.PublicPool},
			BindInvalidator: func(invalidate func(host, shortID string)) {
				if svcCtx.PublicPool != nil {
					svcCtx.PublicPool.RegisterCacheInvalidator(func(ev publicpool.CacheInvalidationEvent) {
						invalidate(ev.Host, ev.ShortID)
					})
				}
				if svcCtx.Settings != nil {
					svcCtx.Settings.OnChange(func(changedGroups []string) {
						for _, g := range changedGroups {
							if g == models.GroupSite || g == models.GroupPublic {
								invalidate("", "")
								return
							}
						}
					})
				}
			},
		})),
	)
	defer server.Stop()

	// The order is fixed: request log before recover, so a panic's 500 still gets its reject line (顺序不能换：请求日志先于 recover，panic 的 500 才有 reject 行)
	server.Use(sharedmw.NewRequestLogMiddleware().Handle)
	server.Use(sharedmw.NewRecoverMiddleware().Handle)
	server.Use(rest.ToMiddleware(sharedmw.AccessLogHandler)) // Middlewares.Log is off in config, so this adds the access log (配置里关了 Middlewares.Log，这里补访问日志)
	server.Use(sharedmw.NewVersionMiddleware(c.Mode).Handle)
	server.Use(sharedmw.NewI18nMiddleware().Handle)
	server.Use(rest.ToMiddleware(sharedmw.CorsMiddleware)) // CorsMiddleware is an http.Handler wrapper, so it goes through rest.ToMiddleware (CorsMiddleware 是 http.Handler 包装，要经 rest.ToMiddleware)

	handler.RegisterHandlers(server, svcCtx)

	fmt.Printf("Starting server at %s:%d...\n", c.Host, c.Port)
	server.Start()
}
