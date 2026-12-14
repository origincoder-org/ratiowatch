package monitor

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
)

const (
	FilterChanged  = "changed"
	FilterUp       = "up"
	FilterDown     = "down"
	FilterAll      = "all"
	FilterExceeded = "exceeded"
	FilterMissing  = "missing"

	SortByDefault    = "default"
	SortBySite       = "site"
	SortByGroup      = "group"
	SortByTodayRatio = "today_ratio"
	SortByDeltaBps   = "delta_bps"
	SortByUpdatedAt  = "updated_at"

	SortDirAsc  = "asc"
	SortDirDesc = "desc"

	defaultHistoryDays   = 30
	minHistoryDays       = 7
	maxHistoryDays       = 90
	defaultTodayPage     = 1
	defaultTodayPageSize = 20
	maxTodayPageSize     = 100
)

// ListTodayRatios computes today's latest vs yesterday's baseline comparison across active sites owned by userID
// (or one verified site), applies optional keyword search, computes filter tab counts before direction filtering
// and pagination, and returns a paginated slice. Passing a siteID owned by another user returns bizerr.SiteNotFound (404).
// (按用户归属聚合今日最新与昨日基线对比清单，支持关键词搜索、分页切片与不受分页影响的筛选计数；跨用户 site_id 一律返回 404 防枚举)
func (s *Service) ListTodayRatios(ctx context.Context, userID string, q TodayRatiosQuery) (*TodayRatiosOutput, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, bizerr.Unauthorized
	}

	filter := normalizeTodayFilter(q.Filter)
	siteID := strings.TrimSpace(q.SiteID)
	page, pageSize := normalizeTodayRatiosPagination(q.Page, q.PageSize)

	nowCST := s.now().In(domain.CST)
	todayDate := domain.BizDate(nowCST)
	yesterdayDate := domain.YesterdayBizDate(nowCST)
	rangeStartDate := domain.BizDate(nowCST.AddDate(0, 0, -(defaultHistoryDays - 1)))

	var sites []models.MonitoredSites
	if siteID != "" {
		st, err := models.NewMonitoredSitesModel(s.db).FindOneByUser(ctx, siteID, userID)
		if err != nil {
			return nil, fmt.Errorf("find user site %s: %w", siteID, err)
		}
		if st == nil {
			return nil, fmt.Errorf("%w: site %s", bizerr.SiteNotFound, siteID)
		}
		sites = []models.MonitoredSites{*st}
	} else {
		var err error
		sites, err = models.NewMonitoredSitesModel(s.db).ListByUser(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("list user sites: %w", err)
		}
	}

	siteMap := make(map[string]models.MonitoredSites, len(sites))
	activeSiteIDs := make([]string, 0, len(sites))
	var lastProbeAt *time.Time
	for _, st := range sites {
		siteMap[st.Id] = st
		activeSiteIDs = append(activeSiteIDs, st.Id)
		lastProbeAt = maxTimePtr(lastProbeAt, st.LastProbeAt)
	}

	if len(siteMap) == 0 {
		return &TodayRatiosOutput{
			BizDate:       todayDate,
			YesterdayDate: yesterdayDate,
			LastProbeAt:   lastProbeAt,
			Counts:        TodayRatioCounts{},
			Items:         []TodayRatioItem{},
			Total:         0,
			Page:          page,
			PageSize:      pageSize,
		}, nil
	}

	var (
		followed []models.FollowedGroups
		err      error
	)
	if siteID != "" {
		followed, err = models.NewFollowedGroupsModel(s.db).ListBySiteAndUser(ctx, siteID, userID)
	} else {
		followed, err = models.NewFollowedGroupsModel(s.db).ListByUser(ctx, userID)
	}
	if err != nil {
		return nil, fmt.Errorf("list user followed groups: %w", err)
	}

	// Single batched 30-day range query serves today, yesterday baseline, and inline sparklines with zero N+1
	// (单次 30 天范围查询同时满足今日、昨日基线与行内迷你曲线，零 N+1)
	ratios, err := models.NewDailyGroupRatiosModel(s.db).ListRangeBySites(ctx, activeSiteIDs, rangeStartDate, todayDate)
	if err != nil {
		return nil, fmt.Errorf("list 30-day daily ratios: %w", err)
	}
	todayIndex, yesterdayIndex := indexRatiosByDate(ratios, todayDate, yesterdayDate)
	historyIndex := indexHistoryBySiteGroup(ratios)

	// Precompute followed keys & latest groups per site for candidate generation (按站点预处理已关注键与最新快照以构造候选分组)
	followedKeysBySite := make(map[string]map[string]struct{}, len(siteMap))
	latestBySite := make(map[string][]probe.Group, len(siteMap))
	latestMapBySite := make(map[string]map[string]probe.Group, len(siteMap))
	for id, st := range siteMap {
		followedKeysBySite[id] = make(map[string]struct{})
		lg := unmarshalGroupsJSON(st.LatestGroupsJson)
		latestBySite[id] = lg
		m := make(map[string]probe.Group, len(lg))
		for _, g := range lg {
			m[g.GroupKey] = g
		}
		latestMapBySite[id] = m
	}
	for _, fg := range followed {
		if set, ok := followedKeysBySite[fg.SiteId]; ok {
			set[fg.GroupKey] = struct{}{}
		}
	}

	allItems := make([]TodayRatioItem, 0, len(followed))

	for _, fg := range followed {
		site, ok := siteMap[fg.SiteId]
		if !ok {
			continue
		}
		todayRow, hasToday := todayIndex[site.Id][fg.GroupKey]
		yesterdayRow, hasYesterday := yesterdayIndex[site.Id][fg.GroupKey]
		latestSnap, hasLatest := latestMapBySite[site.Id][fg.GroupKey]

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

		updatedAt := fg.UpdatedAt
		if hasToday && !todayRow.UpdatedAt.IsZero() {
			updatedAt = todayRow.UpdatedAt
		} else if site.LastProbeAt != nil {
			updatedAt = *site.LastProbeAt
		}

		cands := []probe.Group{}
		if fg.Status == domain.GroupStatusMissing && site.Protocol == domain.SiteProtocolNewAPI {
			cands = computeCandidates(latestBySite[site.Id], followedKeysBySite[site.Id])
		}

		allItems = append(allItems, TodayRatioItem{
			SiteID:               site.Id,
			SiteHost:             site.Host,
			SiteRemark:           site.Remark,
			SiteMuted:            site.Muted,
			Protocol:             site.Protocol,
			RatioPath:            site.RatioPath,
			IsCustomPath:         site.RatioPath != site.Protocol.DefaultRatioPath(),
			GroupID:              fg.Id,
			GroupKey:             fg.GroupKey,
			DisplayName:          fg.DisplayName,
			PreviousName:         fg.PreviousName,
			GroupStatus:          fg.Status,
			BaselineRatioMicros:  baselineRatio,
			TodayRatioMicros:     todayRatio,
			DeltaBps:             deltaBps,
			Direction:            direction,
			HasYesterdayBaseline: hasYestBase,
			AlertThresholdMicros: thresholdMicros,
			ThresholdExceeded:    thresholdExceeded,
			UpdatedAt:            updatedAt,
			Candidates:           cands,
			RecentPoints:         buildTrendPoints(historyIndex[site.Id][fg.GroupKey]),
		})
	}

	counts, pageItems, total, page, pageSize := filterSortAndPaginateTodayRatios(allItems, q.Query, filter, q.SortBy, q.SortDir, page, pageSize)

	return &TodayRatiosOutput{
		BizDate:       todayDate,
		YesterdayDate: yesterdayDate,
		LastProbeAt:   lastProbeAt,
		Counts:        counts,
		Items:         pageItems,
		Total:         total,
		Page:          page,
		PageSize:      pageSize,
	}, nil
}

// GetRatioHistory returns the N-day (default 30, 7..90) daily ratio trend curve, threshold state,
// and integer summary stats for a group owned by userID. Cross-user siteIDs return bizerr.SiteNotFound (404).
// (按用户归属查询指定站点分组近 N 天每日倍率波动曲线、上限阈值状态与整型统计；跨用户访问一律返回 404 防枚举)
func (s *Service) GetRatioHistory(ctx context.Context, userID, siteID, groupKey string, days int) (*RatioHistoryView, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, bizerr.Unauthorized
	}
	siteID = strings.TrimSpace(siteID)
	groupKey = strings.TrimSpace(groupKey)
	if days == 0 {
		days = defaultHistoryDays
	}
	if days < minHistoryDays || days > maxHistoryDays {
		return nil, bizerr.InvalidField("days")
	}

	site, err := models.NewMonitoredSitesModel(s.db).FindOneByUser(ctx, siteID, userID)
	if err != nil {
		return nil, fmt.Errorf("find site %s for ratio history: %w", siteID, err)
	}
	if site == nil {
		return nil, fmt.Errorf("%w: site %s", bizerr.SiteNotFound, siteID)
	}

	nowCST := s.now().In(domain.CST)
	endDate := domain.BizDate(nowCST)
	startDate := domain.BizDate(nowCST.AddDate(0, 0, -(days - 1)))

	fg, err := models.NewFollowedGroupsModel(s.db).FindBySiteUserAndKey(ctx, site.Id, userID, groupKey)
	if err != nil {
		return nil, fmt.Errorf("find followed group site=%s key=%s: %w", site.Id, groupKey, err)
	}

	rows, err := models.NewDailyGroupRatiosModel(s.db).ListRangeBySiteAndGroup(ctx, site.Id, groupKey, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("list ratio history site=%s key=%s: %w", site.Id, groupKey, err)
	}

	if fg == nil && len(rows) == 0 {
		return nil, fmt.Errorf("%w: group %s on site %s", bizerr.GroupNotFound, groupKey, site.Id)
	}

	displayName := ""
	previousName := ""
	groupStatus := domain.GroupStatusActive
	var thresholdPtr *int64
	if fg != nil {
		displayName = fg.DisplayName
		previousName = fg.PreviousName
		groupStatus = fg.Status
		thresholdPtr = fg.AlertThresholdMicros
	} else if len(rows) > 0 {
		displayName = rows[len(rows)-1].GroupName
	}

	points, latest, minVal, maxVal, periodDelta, periodDir := summarizeTrendPoints(rows)
	thresholdMicros, thresholdExceeded := evalThreshold(groupStatus, thresholdPtr, latest)

	return &RatioHistoryView{
		SiteID:               site.Id,
		SiteHost:             site.Host,
		Protocol:             site.Protocol,
		GroupKey:             groupKey,
		DisplayName:          displayName,
		PreviousName:         previousName,
		GroupStatus:          groupStatus,
		Days:                 days,
		StartDate:            startDate,
		EndDate:              endDate,
		LatestRatioMicros:    latest,
		MinRatioMicros:       minVal,
		MaxRatioMicros:       maxVal,
		PeriodDeltaBps:       periodDelta,
		PeriodDirection:      periodDir,
		AlertThresholdMicros: thresholdMicros,
		ThresholdExceeded:    thresholdExceeded,
		Points:               points,
	}, nil
}

func indexHistoryBySiteGroup(rows []models.DailyGroupRatios) map[string]map[string][]models.DailyGroupRatios {
	out := make(map[string]map[string][]models.DailyGroupRatios)
	for _, r := range rows {
		if out[r.SiteId] == nil {
			out[r.SiteId] = make(map[string][]models.DailyGroupRatios)
		}
		out[r.SiteId][r.GroupKey] = append(out[r.SiteId][r.GroupKey], r)
	}
	return out
}

// buildTrendPoints converts ascending daily snapshots into relative-delta trend points
// (将按业务日升序排列的日快照转换为带相对前一点涨跌幅的趋势点列表)
func buildTrendPoints(rows []models.DailyGroupRatios) []RatioTrendPointView {
	points := make([]RatioTrendPointView, 0, len(rows))
	for i, r := range rows {
		var delta int64
		dir := domain.DeltaDirectionFlat
		if i > 0 {
			prev := rows[i-1].RatioMicros
			delta = domain.CalcDeltaBps(prev, r.RatioMicros)
			dir = domain.DeltaDirection(prev, r.RatioMicros)
		}
		points = append(points, RatioTrendPointView{
			BizDate:     r.BizDate,
			RatioMicros: r.RatioMicros,
			DeltaBps:    delta,
			Direction:   dir,
		})
	}
	return points
}

// summarizeTrendPoints computes points plus integer latest/min/max/period-delta statistics
// (计算趋势点及纯整数的最新、最低、最高与窗口首尾涨跌幅统计)
func summarizeTrendPoints(rows []models.DailyGroupRatios) (
	points []RatioTrendPointView,
	latest int64,
	minVal int64,
	maxVal int64,
	periodDelta int64,
	periodDir string,
) {
	points = buildTrendPoints(rows)
	if len(rows) == 0 {
		return points, 0, 0, 0, 0, domain.DeltaDirectionFlat
	}
	first := rows[0].RatioMicros
	latest = rows[len(rows)-1].RatioMicros
	minVal = first
	maxVal = first
	for _, r := range rows[1:] {
		if r.RatioMicros < minVal {
			minVal = r.RatioMicros
		}
		if r.RatioMicros > maxVal {
			maxVal = r.RatioMicros
		}
	}
	periodDelta = domain.CalcDeltaBps(first, latest)
	periodDir = domain.DeltaDirection(first, latest)
	return points, latest, minVal, maxVal, periodDelta, periodDir
}

func indexRatiosByDate(
	rows []models.DailyGroupRatios,
	todayDate, yesterdayDate string,
) (today map[string]map[string]models.DailyGroupRatios, yesterday map[string]map[string]models.DailyGroupRatios) {
	today = make(map[string]map[string]models.DailyGroupRatios)
	yesterday = make(map[string]map[string]models.DailyGroupRatios)
	for _, r := range rows {
		switch r.BizDate {
		case todayDate:
			if today[r.SiteId] == nil {
				today[r.SiteId] = make(map[string]models.DailyGroupRatios)
			}
			today[r.SiteId][r.GroupKey] = r
		case yesterdayDate:
			if yesterday[r.SiteId] == nil {
				yesterday[r.SiteId] = make(map[string]models.DailyGroupRatios)
			}
			yesterday[r.SiteId][r.GroupKey] = r
		}
	}
	return today, yesterday
}

// computeGroupComparison resolves today's ratio, baseline (yesterday final or today first), delta_bps, and direction
// (计算单分组今日最新值、对比基线、万分比涨跌幅与涨跌方向；消失态不归类为上涨或下跌)
func computeGroupComparison(
	status domain.GroupStatus,
	todayRow models.DailyGroupRatios,
	hasToday bool,
	yesterdayRow models.DailyGroupRatios,
	hasYesterday bool,
	latestSnap probe.Group,
	hasLatest bool,
) (todayRatio, baselineRatio int64, hasYestBase bool, deltaBps int64, direction string) {
	if hasToday {
		todayRatio = todayRow.RatioMicros
	} else if hasLatest && status == domain.GroupStatusActive {
		todayRatio = latestSnap.RatioMicros
	}

	if hasYesterday {
		baselineRatio = yesterdayRow.RatioMicros
		hasYestBase = true
	} else if hasToday {
		baselineRatio = todayRow.FirstRatioMicros
		hasYestBase = false
	} else {
		baselineRatio = todayRatio
		hasYestBase = false
	}

	if status == domain.GroupStatusMissing {
		return todayRatio, baselineRatio, hasYestBase, 0, domain.DeltaDirectionFlat
	}

	deltaBps = domain.CalcDeltaBps(baselineRatio, todayRatio)
	direction = domain.DeltaDirection(baselineRatio, todayRatio)
	return todayRatio, baselineRatio, hasYestBase, deltaBps, direction
}

func normalizeTodayFilter(filter string) string {
	filter = strings.TrimSpace(filter)
	if filter == "" {
		return FilterChanged
	}
	return filter
}

func normalizeTodayRatiosPagination(page, pageSize int) (int, int) {
	if page < 1 {
		page = defaultTodayPage
	}
	if pageSize < 1 {
		pageSize = defaultTodayPageSize
	}
	if pageSize > maxTodayPageSize {
		pageSize = maxTodayPageSize
	}
	return page, pageSize
}

// matchesRatioQuery performs case-insensitive substring matching across host, site remark, display name,
// previous name, protocol (including "new api" display form), and custom-path labels ("custom" / "自定义").
// (大小写不敏感匹配站点域名、站点备注、分组名、原名、协议及自定义路径标记)
func matchesRatioQuery(item TodayRatioItem, rawQuery string) bool {
	needle := strings.ToLower(strings.TrimSpace(rawQuery))
	if needle == "" {
		return true
	}
	if strings.Contains(strings.ToLower(item.SiteHost), needle) {
		return true
	}
	if item.SiteRemark != "" && strings.Contains(strings.ToLower(item.SiteRemark), needle) {
		return true
	}
	if strings.Contains(strings.ToLower(item.DisplayName), needle) {
		return true
	}
	if item.PreviousName != "" && strings.Contains(strings.ToLower(item.PreviousName), needle) {
		return true
	}
	if strings.Contains(strings.ToLower(item.Protocol.String()), needle) {
		return true
	}
	if item.Protocol == domain.SiteProtocolNewAPI && strings.Contains("new api", needle) {
		return true
	}
	if item.IsCustomPath && (strings.Contains("custom", needle) || strings.Contains("自定义", needle)) {
		return true
	}
	return false
}

// filterSortAndPaginateTodayRatios computes query-scoped counts before applying direction/status filter,
// server-side stable sort, and pagination slicing; out-of-range pages return a non-nil empty slice
// while preserving total/page/pageSize.
// (按搜索词过滤并统计全量各态计数，再按筛选条件过滤、分页前服务端稳定排序并切片；越界页码返回空切片且保留真实总数)
func filterSortAndPaginateTodayRatios(
	items []TodayRatioItem,
	rawQuery, filter, sortBy, sortDir string,
	page, pageSize int,
) (TodayRatioCounts, []TodayRatioItem, int64, int, int) {
	page, pageSize = normalizeTodayRatiosPagination(page, pageSize)
	filter = normalizeTodayFilter(filter)

	counts := TodayRatioCounts{}
	filtered := make([]TodayRatioItem, 0, len(items))
	for _, item := range items {
		if !matchesRatioQuery(item, rawQuery) {
			continue
		}
		counts.All++
		if item.ThresholdExceeded {
			counts.Exceeded++
		}
		switch {
		case item.GroupStatus == domain.GroupStatusMissing:
			counts.Missing++
			counts.Changed++
		case item.Direction == domain.DeltaDirectionUp:
			counts.Up++
			counts.Changed++
		case item.Direction == domain.DeltaDirectionDown:
			counts.Down++
			counts.Changed++
		case item.ThresholdExceeded:
			counts.Changed++
		}

		if matchesRatioFilter(item, filter) {
			filtered = append(filtered, item)
		}
	}

	sortTodayRatioItems(filtered, sortBy, sortDir)

	total := int64(len(filtered))
	offset := (page - 1) * pageSize
	if offset >= len(filtered) {
		return counts, []TodayRatioItem{}, total, page, pageSize
	}
	end := offset + pageSize
	if end > len(filtered) {
		end = len(filtered)
	}
	return counts, filtered[offset:end], total, page, pageSize
}

func matchesRatioFilter(item TodayRatioItem, filter string) bool {
	switch filter {
	case FilterAll:
		return true
	case FilterUp:
		return item.GroupStatus == domain.GroupStatusActive && item.Direction == domain.DeltaDirectionUp
	case FilterDown:
		return item.GroupStatus == domain.GroupStatusActive && item.Direction == domain.DeltaDirectionDown
	case FilterExceeded:
		return item.ThresholdExceeded
	case FilterMissing:
		return item.GroupStatus == domain.GroupStatusMissing
	case FilterChanged:
		return item.GroupStatus == domain.GroupStatusMissing || item.Direction != domain.DeltaDirectionFlat || item.ThresholdExceeded
	default:
		return item.GroupStatus == domain.GroupStatusMissing || item.Direction != domain.DeltaDirectionFlat || item.ThresholdExceeded
	}
}

func normalizeTodaySort(sortBy, sortDir string) (string, bool) {
	by := strings.ToLower(strings.TrimSpace(sortBy))
	switch by {
	case SortBySite, SortByGroup, SortByTodayRatio, SortByDeltaBps, SortByUpdatedAt:
	default:
		by = SortByDefault
	}
	asc := strings.ToLower(strings.TrimSpace(sortDir)) == SortDirAsc
	return by, asc
}

// sortTodayRatioItems applies either the default priority sort (missing -> exceeded -> moved -> abs delta desc)
// or a stable user-requested column sort with deterministic tie-breakers before pagination.
// (分页前稳定排序：默认按缺失→超上限→有变化→涨跌幅绝对值降序；指定列时按升降序稳定排序并附确定性兜底键)
func sortTodayRatioItems(items []TodayRatioItem, sortBy, sortDir string) {
	by, asc := normalizeTodaySort(sortBy, sortDir)
	if by == SortByDefault {
		sort.SliceStable(items, func(i, j int) bool {
			a, b := items[i], items[j]
			aMissing := a.GroupStatus == domain.GroupStatusMissing
			bMissing := b.GroupStatus == domain.GroupStatusMissing
			if aMissing != bMissing {
				return aMissing
			}
			if a.ThresholdExceeded != b.ThresholdExceeded {
				return a.ThresholdExceeded
			}
			aMoved := a.Direction != domain.DeltaDirectionFlat
			bMoved := b.Direction != domain.DeltaDirectionFlat
			if aMoved != bMoved {
				return aMoved
			}
			absA := absInt64(a.DeltaBps)
			absB := absInt64(b.DeltaBps)
			if absA != absB {
				return absA > absB
			}
			if !a.UpdatedAt.Equal(b.UpdatedAt) {
				return a.UpdatedAt.After(b.UpdatedAt)
			}
			return compareRatioTieBreaker(a, b)
		})
		return
	}

	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		var cmp int
		switch by {
		case SortBySite:
			cmp = strings.Compare(strings.ToLower(a.SiteHost), strings.ToLower(b.SiteHost))
		case SortByGroup:
			cmp = strings.Compare(strings.ToLower(a.DisplayName), strings.ToLower(b.DisplayName))
		case SortByTodayRatio:
			cmp = compareInt64(a.TodayRatioMicros, b.TodayRatioMicros)
		case SortByDeltaBps:
			cmp = compareInt64(a.DeltaBps, b.DeltaBps)
		case SortByUpdatedAt:
			if a.UpdatedAt.Before(b.UpdatedAt) {
				cmp = -1
			} else if a.UpdatedAt.After(b.UpdatedAt) {
				cmp = 1
			}
		}
		if cmp != 0 {
			if asc {
				return cmp < 0
			}
			return cmp > 0
		}
		return compareRatioTieBreaker(a, b)
	})
}

func compareInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func compareRatioTieBreaker(a, b TodayRatioItem) bool {
	if a.SiteHost != b.SiteHost {
		return a.SiteHost < b.SiteHost
	}
	if a.DisplayName != b.DisplayName {
		return a.DisplayName < b.DisplayName
	}
	return a.GroupKey < b.GroupKey
}

// pickRepresentativeDelta picks the single active followed group with the largest magnitude change today
// (挑选单个站点今日变动幅度最大的活跃分组作为卡片代表涨跌)
func pickRepresentativeDelta(groups []FollowedGroupView) (int64, string) {
	var (
		bestFound bool
		bestDelta int64
		bestDir   = domain.DeltaDirectionFlat
	)
	for _, g := range groups {
		if g.Status != domain.GroupStatusActive {
			continue
		}
		if g.Direction == domain.DeltaDirectionFlat {
			continue
		}
		if !bestFound || absInt64(g.DeltaBps) > absInt64(bestDelta) {
			bestFound = true
			bestDelta = g.DeltaBps
			bestDir = g.Direction
		}
	}
	return bestDelta, bestDir
}

func absInt64(v int64) uint64 {
	if v < 0 {
		return uint64(-(v + 1)) + 1
	}
	return uint64(v)
}
