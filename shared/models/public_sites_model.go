package models

import (
	"context"
	"strings"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var _ PublicSitesModel = (*customPublicSitesModel)(nil)

type (
	// PublicSitesModel defines queries and conditional mutations on public_sites
	// (public_sites 公开观察站数据访问接口)
	PublicSitesModel interface {
		publicSitesModel
		FindBySiteKey(ctx context.Context, siteKey string) (*PublicSites, error)
		FindByHost(ctx context.Context, host string) (*PublicSites, error)
		FindProtocolsByIDs(ctx context.Context, ids []string) (map[string]domain.SiteProtocol, error)
		HasBlockedHost(ctx context.Context, host string) (bool, error)
		ReviveOrInsert(ctx context.Context, data *PublicSites) (*PublicSites, error)
		ListPublic(ctx context.Context, filter PublicSiteListFilter) ([]PublicSites, int64, error)
		ListAdmin(ctx context.Context, filter AdminPublicSiteFilter) ([]PublicSites, int64, error)
		StatsAdmin(ctx context.Context, minDays int) (AdminPublicSiteStats, error)
		ListActiveForScheduler(ctx context.Context) ([]PublicSites, error)
		ListForScheduler(ctx context.Context) ([]PublicSites, error)
		ListIndexableForSitemap(ctx context.Context, minDays int, limit, offset int) ([]PublicSites, error)
		CountIndexableForSitemap(ctx context.Context, minDays int) (int64, error)
		ListFeatured(ctx context.Context, limit int, featuredHost string) ([]PublicSites, error)
		UpdateMetrics(ctx context.Context, id string, fields PublicSiteMetricsUpdate) error
		RecordProbeFailure(ctx context.Context, id string, probedAt time.Time, maxFailStreak int) (*PublicSites, error)
		UpdateAdminMeta(ctx context.Context, id string, badge *domain.PublicBadgeKind, officialURL *string) error
		BlockSite(ctx context.Context, id, reason, operatorID string, blockedAt time.Time) error
		BlockByHost(ctx context.Context, host, reason, operatorID string, blockedAt time.Time) (int64, error)
		RestoreSite(ctx context.Context, id string) error
	}

	customPublicSitesModel struct {
		*defaultPublicSitesModel
	}

	// PublicSiteListFilter filters and sorts the public directory; when FeaturedHost is set on default
	// sort ("recent"/""), that disclosed partner host is pinned first while respecting all active filters.
	// (公开观察榜筛选与排序条件；默认排序下支持将已配置的合作站置顶第 1 位，同时严格遵守全部筛选条件)
	PublicSiteListFilter struct {
		Protocol         *domain.SiteProtocol
		Tag              string // "", "zero_hike_30d" (alias "zero_hike"), "changed_7d", "official_verified" (alias "verified")
		Query            string // Case-insensitive host substring search (域名搜索)
		Sort             string // "recent" (default), "observed_days", "changes", "median_asc"
		FeaturedHost     string // Optional lowercase host pinned first on default sort (可选默认排序置顶域名)
		Changed7dSiteIDs []string
		Page             int
		Size             int
	}

	// AdminPublicSiteFilter filters the admin public sites list (管理员公开观察站筛选条件)
	AdminPublicSiteFilter struct {
		Status   *domain.PublicSiteStatus
		Badge    *domain.PublicBadgeKind
		Protocol *domain.SiteProtocol
		Query    string
		Page     int
		Size     int
	}

	// AdminPublicSiteStats holds aggregate counts across all live public_sites rows (公开观察站全池统计摘要)
	AdminPublicSiteStats struct {
		Total       int64
		Active      int64
		Unreachable int64
		Blocked     int64
		Verified    int64
		Indexed     int64
	}

	// PublicSiteMetricsUpdate holds recomputed probe snapshot and 30-day aggregate metrics
	// (单次探测与近 30 天重算后的公开站聚合指标)
	PublicSiteMetricsUpdate struct {
		Protocol          domain.SiteProtocol
		ObservedDays      int
		GroupCount        int
		MinRatioMicros    int64
		MedianRatioMicros int64
		MaxRatioMicros    int64
		Changes30d        int
		MaxHikeBps30d     int64
		RenameCount30d    int
		RemoveCount30d    int
		LatestGroupsJson  string
		LastOkAt          time.Time
		LastProbeAt       time.Time
	}
)

// BuildPublicSiteKey builds the unique key host|ratio_path for public_sites
// (构造公开观察站唯一键 host|ratio_path)
func BuildPublicSiteKey(host, ratioPath string) string {
	return host + "|" + ratioPath
}

// NewPublicSitesModel returns a model for public_sites (返回 public_sites 数据访问模型)
func NewPublicSitesModel(conn *gorm.DB) PublicSitesModel {
	return &customPublicSitesModel{
		defaultPublicSitesModel: newPublicSitesModel(conn),
	}
}

// FindBySiteKey returns the live public site matching siteKey, or (nil, nil)
// (按 site_key 查询未软删公开观察站，找不到返回 nil, nil)
func (m *customPublicSitesModel) FindBySiteKey(ctx context.Context, siteKey string) (*PublicSites, error) {
	return first[PublicSites](m.conn.WithContext(ctx).Where("site_key = ?", siteKey))
}

// FindByHost returns the primary public site for host, prioritizing blocked rows first so
// a blocked host can never be bypassed, then active rows by most recent sample.
// (按域名查询公开观察站：优先命中已屏蔽行以防绕过 410，其次取活跃且最近采样的站点。)
func (m *customPublicSitesModel) FindByHost(ctx context.Context, host string) (*PublicSites, error) {
	return first[PublicSites](m.conn.WithContext(ctx).
		Where("host = ?", host).
		Order("CASE WHEN status = 30 THEN 0 WHEN status = 10 THEN 1 ELSE 2 END ASC, last_ok_at DESC NULLS LAST, updated_at DESC"))
}

// FindProtocolsByIDs returns a map of public_site_id -> protocol for the given IDs,
// including soft-deleted and soft-blocked rows so historical monthly report aggregation
// stays aligned with append-only public_daily_ratios.
// (按站点 ID 批量查询协议类型，包含历史已软删/软屏蔽站点以与永久只追加的日级留痕口径一致。)
func (m *customPublicSitesModel) FindProtocolsByIDs(ctx context.Context, ids []string) (map[string]domain.SiteProtocol, error) {
	out := make(map[string]domain.SiteProtocol)
	if len(ids) == 0 {
		return out, nil
	}
	uniqueIDs := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniqueIDs = append(uniqueIDs, id)
	}
	if len(uniqueIDs) == 0 {
		return out, nil
	}

	type idProtoRow struct {
		Id       string
		Protocol domain.SiteProtocol
	}
	const chunkSize = 500
	for start := 0; start < len(uniqueIDs); start += chunkSize {
		end := start + chunkSize
		if end > len(uniqueIDs) {
			end = len(uniqueIDs)
		}
		var rows []idProtoRow
		err := m.conn.WithContext(ctx).
			Unscoped().
			Model(&PublicSites{}).
			Select("id, protocol").
			Where("id IN ?", uniqueIDs[start:end]).
			Find(&rows).Error
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.Id] = r.Protocol
		}
	}
	return out, nil
}

// HasBlockedHost reports whether any live row for host is currently soft-blocked (status = 30)
// (判断该域名下是否存在任何已软屏蔽行)
func (m *customPublicSitesModel) HasBlockedHost(ctx context.Context, host string) (bool, error) {
	var count int64
	err := m.conn.WithContext(ctx).
		Model(&PublicSites{}).
		Where("host = ? AND status = ?", host, domain.PublicSiteStatusBlocked).
		Count(&count).Error
	return count > 0, err
}

// ReviveOrInsert atomically inserts a new public site or revives a soft-deleted row with the same site_key.
// If an active/live row already exists, returns ErrAlreadyExists without mutating it.
// (原子插入公开观察站或复活同 site_key 的软删旧行；已存在活跃行时返回 ErrAlreadyExists 不覆盖。)
func (m *customPublicSitesModel) ReviveOrInsert(ctx context.Context, data *PublicSites) (*PublicSites, error) {
	if data.SiteKey == "" {
		data.SiteKey = BuildPublicSiteKey(data.Host, data.RatioPath)
	}
	if data.Status == 0 {
		data.Status = domain.PublicSiteStatusActive
	}
	if data.SourceKind == 0 {
		data.SourceKind = domain.PublicSourceQuickCheck
	}
	if data.LatestGroupsJson == "" {
		data.LatestGroupsJson = "[]"
	}

	res := m.conn.WithContext(ctx).
		Clauses(
			clause.OnConflict{
				Columns: []clause.Column{{Name: "site_key"}},
				DoUpdates: clause.Assignments(map[string]any{
					"host":                gorm.Expr("EXCLUDED.host"),
					"protocol":            gorm.Expr("EXCLUDED.protocol"),
					"ratio_path":          gorm.Expr("EXCLUDED.ratio_path"),
					"status":              gorm.Expr("EXCLUDED.status"),
					"source_kind":         gorm.Expr("EXCLUDED.source_kind"),
					"observed_days":       gorm.Expr("EXCLUDED.observed_days"),
					"group_count":         gorm.Expr("EXCLUDED.group_count"),
					"min_ratio_micros":    gorm.Expr("EXCLUDED.min_ratio_micros"),
					"median_ratio_micros": gorm.Expr("EXCLUDED.median_ratio_micros"),
					"max_ratio_micros":    gorm.Expr("EXCLUDED.max_ratio_micros"),
					"latest_groups_json":  gorm.Expr("EXCLUDED.latest_groups_json"),
					"fail_streak":         0,
					"last_ok_at":          gorm.Expr("EXCLUDED.last_ok_at"),
					"last_probe_at":       gorm.Expr("EXCLUDED.last_probe_at"),
					"blocked_reason":      "",
					"blocked_by":          "",
					"blocked_at":          nil,
					"updated_at":          gorm.Expr("now()"),
					"deleted_at":          nil,
				}),
				Where: clause.Where{
					Exprs: []clause.Expression{
						clause.Expr{SQL: "public_sites.deleted_at IS NOT NULL"},
					},
				},
			},
			clause.Returning{},
		).
		Create(data)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, ErrAlreadyExists
	}
	return data, nil
}

// ListPublic returns paginated non-blocked public sites using strictly neutral sorting (never weighted by badges)
// (分页查询非屏蔽公开观察站，排序严格中立、绝不因徽章加权)
func (m *customPublicSitesModel) ListPublic(ctx context.Context, filter PublicSiteListFilter) ([]PublicSites, int64, error) {
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	size := filter.Size
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}

	q := m.conn.WithContext(ctx).Model(&PublicSites{}).
		Where("status IN ? AND NOT EXISTS (SELECT 1 FROM public_sites b WHERE b.host = public_sites.host AND b.deleted_at IS NULL AND b.status = ?)",
			[]domain.PublicSiteStatus{
				domain.PublicSiteStatusActive,
				domain.PublicSiteStatusUnreachable,
			},
			domain.PublicSiteStatusBlocked,
		)

	if filter.Protocol != nil && filter.Protocol.Valid() {
		q = q.Where("protocol = ?", *filter.Protocol)
	}
	if trimmed := strings.ToLower(strings.TrimSpace(filter.Query)); trimmed != "" {
		q = q.Where("host LIKE ?", "%"+escapeLike(trimmed)+"%")
	}
	switch filter.Tag {
	case "zero_hike_30d", "zero_hike":
		q = q.Where("observed_days >= 1 AND max_hike_bps_30d <= 0")
	case "changed_7d":
		if len(filter.Changed7dSiteIDs) == 0 {
			return []PublicSites{}, 0, nil
		}
		q = q.Where("id IN ?", filter.Changed7dSiteIDs)
	case "official_verified", "verified":
		q = q.Where("verified_badge = ?", domain.PublicBadgeOfficialVerified)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []PublicSites{}, 0, nil
	}

	// Whitelist order clauses; default sort pins configured FeaturedHost first via parameterized CASE
	// while explicit user sorts remain strictly neutral (排序白名单；默认排序按参数化 CASE 置顶合作站，用户切换排序时不干预)
	rows := make([]PublicSites, 0, size)
	switch filter.Sort {
	case "observed_days":
		q = q.Order("observed_days DESC, last_ok_at DESC NULLS LAST, id ASC")
	case "changes":
		q = q.Order("changes_30d DESC, last_ok_at DESC NULLS LAST, id ASC")
	case "median_asc":
		q = q.Order("median_ratio_micros ASC, observed_days DESC, id ASC")
	default:
		if fh := strings.ToLower(strings.TrimSpace(filter.FeaturedHost)); fh != "" {
			q = q.Clauses(clause.OrderBy{
				Expression: clause.Expr{
					SQL:  "CASE WHEN host = ? THEN 0 ELSE 1 END ASC, last_ok_at DESC NULLS LAST, observed_days DESC, id ASC",
					Vars: []any{fh},
				},
			})
		} else {
			q = q.Order("last_ok_at DESC NULLS LAST, observed_days DESC, id ASC")
		}
	}

	err := q.Limit(size).Offset((page - 1) * size).Find(&rows).Error
	return rows, total, err
}

// ListAdmin returns paginated public sites across all statuses for the admin console
// (分页查询管理员后台公开观察站列表，支持状态/徽章/协议/域名筛选)
func (m *customPublicSitesModel) ListAdmin(ctx context.Context, filter AdminPublicSiteFilter) ([]PublicSites, int64, error) {
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	size := filter.Size
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}

	q := m.conn.WithContext(ctx).Model(&PublicSites{})
	if filter.Status != nil && filter.Status.Valid() {
		q = q.Where("status = ?", *filter.Status)
	}
	if filter.Badge != nil && filter.Badge.Valid() {
		q = q.Where("verified_badge = ?", *filter.Badge)
	}
	if filter.Protocol != nil && filter.Protocol.Valid() {
		q = q.Where("protocol = ?", *filter.Protocol)
	}
	if trimmed := strings.ToLower(strings.TrimSpace(filter.Query)); trimmed != "" {
		q = q.Where("host LIKE ?", "%"+escapeLike(trimmed)+"%")
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []PublicSites{}, 0, nil
	}

	rows := make([]PublicSites, 0, size)
	err := q.Order("updated_at DESC, id ASC").Limit(size).Offset((page - 1) * size).Find(&rows).Error
	return rows, total, err
}

// StatsAdmin returns aggregate counts across all live public_sites for the admin dashboard header
// (统计公开观察站各状态、官方自证与入索引数量，供管理员后台顶部统计卡展示)
func (m *customPublicSitesModel) StatsAdmin(ctx context.Context, minDays int) (AdminPublicSiteStats, error) {
	if minDays < 1 {
		minDays = 3
	}
	var stats AdminPublicSiteStats
	err := m.conn.WithContext(ctx).
		Model(&PublicSites{}).
		Select(
			"COUNT(*) AS total, "+
				"COUNT(*) FILTER (WHERE status = ?) AS active, "+
				"COUNT(*) FILTER (WHERE status = ?) AS unreachable, "+
				"COUNT(*) FILTER (WHERE status = ?) AS blocked, "+
				"COUNT(*) FILTER (WHERE verified_badge = ?) AS verified, "+
				"COUNT(*) FILTER (WHERE status IN (?, ?) AND (observed_days >= ? OR verified_badge = ?)) AS indexed",
			domain.PublicSiteStatusActive,
			domain.PublicSiteStatusUnreachable,
			domain.PublicSiteStatusBlocked,
			domain.PublicBadgeOfficialVerified,
			domain.PublicSiteStatusActive,
			domain.PublicSiteStatusUnreachable,
			minDays,
			domain.PublicBadgeOfficialVerified,
		).
		Scan(&stats).Error
	return stats, err
}

// ListActiveForScheduler returns only active (status = 10) public sites for background low-frequency probing
// (仅返回 status=10 的活跃公开观察站供后台低频调度器巡检)
func (m *customPublicSitesModel) ListActiveForScheduler(ctx context.Context) ([]PublicSites, error) {
	rows := make([]PublicSites, 0)
	err := m.conn.WithContext(ctx).
		Where("status = ?", domain.PublicSiteStatusActive).
		Order("last_probe_at ASC NULLS FIRST, id ASC").
		Find(&rows).Error
	return rows, err
}

// ListForScheduler returns active (status = 10) and unreachable (status = 20) public sites so the
// scheduler can run normal active probes alongside 24h low-frequency recovery checks while excluding blocked rows.
// (返回活跃与失联公开观察站，支持常规巡检与失联站 24 小时低频自愈复检，始终排除已屏蔽站点。)
func (m *customPublicSitesModel) ListForScheduler(ctx context.Context) ([]PublicSites, error) {
	rows := make([]PublicSites, 0)
	err := m.conn.WithContext(ctx).
		Where("status IN ?", []domain.PublicSiteStatus{
			domain.PublicSiteStatusActive,
			domain.PublicSiteStatusUnreachable,
		}).
		Order("last_probe_at ASC NULLS FIRST, id ASC").
		Find(&rows).Error
	return rows, err
}

// ListIndexableForSitemap returns non-blocked sites meeting the thin-content guard (observed_days >= minDays or OfficialVerified)
// (返回满足索引守卫条件的非屏蔽公开观察站，排除同域名下存在已屏蔽路径的记录，用于动态 sitemap)
func (m *customPublicSitesModel) ListIndexableForSitemap(ctx context.Context, minDays int, limit, offset int) ([]PublicSites, error) {
	if minDays < 1 {
		minDays = 3
	}
	rows := make([]PublicSites, 0)
	q := m.conn.WithContext(ctx).
		Where("status IN ? AND (observed_days >= ? OR verified_badge = ?) AND NOT EXISTS (SELECT 1 FROM public_sites b WHERE b.host = public_sites.host AND b.deleted_at IS NULL AND b.status = ?)",
			[]domain.PublicSiteStatus{domain.PublicSiteStatusActive, domain.PublicSiteStatusUnreachable},
			minDays,
			domain.PublicBadgeOfficialVerified,
			domain.PublicSiteStatusBlocked,
		).
		Order("updated_at DESC, id ASC")
	if limit > 0 {
		q = q.Limit(limit)
	}
	if offset > 0 {
		q = q.Offset(offset)
	}
	err := q.Find(&rows).Error
	return rows, err
}

// CountIndexableForSitemap counts non-blocked sites eligible for search indexing
// (统计满足索引条件的公开观察站数量，排除同域名下存在已屏蔽路径的记录)
func (m *customPublicSitesModel) CountIndexableForSitemap(ctx context.Context, minDays int) (int64, error) {
	if minDays < 1 {
		minDays = 3
	}
	var total int64
	err := m.conn.WithContext(ctx).
		Model(&PublicSites{}).
		Where("status IN ? AND (observed_days >= ? OR verified_badge = ?) AND NOT EXISTS (SELECT 1 FROM public_sites b WHERE b.host = public_sites.host AND b.deleted_at IS NULL AND b.status = ?)",
			[]domain.PublicSiteStatus{domain.PublicSiteStatusActive, domain.PublicSiteStatusUnreachable},
			minDays,
			domain.PublicBadgeOfficialVerified,
			domain.PublicSiteStatusBlocked,
		).
		Count(&total).Error
	return total, err
}

// ListFeatured returns recently sampled active public sites for homepage dynamic chips and overview rows,
// optionally pinning featuredHost first when active and non-blocked.
// (返回最近采样活跃的公开观察站，用于首页动态示例芯片与公开速览；配置了 featuredHost 且其活跃未屏蔽时置顶第 1 位)
func (m *customPublicSitesModel) ListFeatured(ctx context.Context, limit int, featuredHost string) ([]PublicSites, error) {
	if limit <= 0 {
		limit = 6
	}
	if limit > 50 {
		limit = 50
	}
	rows := make([]PublicSites, 0, limit)
	q := m.conn.WithContext(ctx).
		Where("status = ? AND group_count > 0 AND NOT EXISTS (SELECT 1 FROM public_sites b WHERE b.host = public_sites.host AND b.deleted_at IS NULL AND b.status = ?)",
			domain.PublicSiteStatusActive,
			domain.PublicSiteStatusBlocked,
		)
	if fh := strings.ToLower(strings.TrimSpace(featuredHost)); fh != "" {
		q = q.Clauses(clause.OrderBy{
			Expression: clause.Expr{
				SQL:  "CASE WHEN host = ? THEN 0 ELSE 1 END ASC, last_ok_at DESC NULLS LAST, observed_days DESC, id ASC",
				Vars: []any{fh},
			},
		})
	} else {
		q = q.Order("last_ok_at DESC NULLS LAST, observed_days DESC, id ASC")
	}
	err := q.Limit(limit).Find(&rows).Error
	return rows, err
}

// UpdateMetrics updates a non-blocked public site's latest probe snapshot and recomputed 30-day metrics.
// Blocked sites are never revived implicitly by a probe (WHERE status != 30).
// (更新非屏蔽公开站的采样快照与 30 天聚合指标；条件更新排除已软屏蔽站点，避免探测误恢复。)
func (m *customPublicSitesModel) UpdateMetrics(ctx context.Context, id string, f PublicSiteMetricsUpdate) error {
	latestJSON := f.LatestGroupsJson
	if latestJSON == "" {
		latestJSON = "[]"
	}
	return affected(m.conn.WithContext(ctx).
		Model(&PublicSites{}).
		Where("id = ? AND status <> ?", id, domain.PublicSiteStatusBlocked).
		Updates(map[string]any{
			"protocol":            f.Protocol,
			"status":              domain.PublicSiteStatusActive,
			"observed_days":       f.ObservedDays,
			"group_count":         f.GroupCount,
			"min_ratio_micros":    f.MinRatioMicros,
			"median_ratio_micros": f.MedianRatioMicros,
			"max_ratio_micros":    f.MaxRatioMicros,
			"changes_30d":         f.Changes30d,
			"max_hike_bps_30d":    f.MaxHikeBps30d,
			"rename_count_30d":    f.RenameCount30d,
			"remove_count_30d":    f.RemoveCount30d,
			"latest_groups_json":  latestJSON,
			"fail_streak":         0,
			"last_ok_at":          f.LastOkAt,
			"last_probe_at":       f.LastProbeAt,
			"updated_at":          gorm.Expr("now()"),
		}))
}

// RecordProbeFailure increments fail_streak on an active public site and marks it unreachable when threshold is reached
// (递增公开站连续失败次数，达阈值时迁为暂不可达态；不改动已软屏蔽站点)
func (m *customPublicSitesModel) RecordProbeFailure(ctx context.Context, id string, probedAt time.Time, maxFailStreak int) (*PublicSites, error) {
	if maxFailStreak <= 0 {
		maxFailStreak = 3
	}
	var updated PublicSites
	res := m.conn.WithContext(ctx).
		Model(&updated).
		Clauses(clause.Returning{}).
		Where("id = ? AND status <> ?", id, domain.PublicSiteStatusBlocked).
		Updates(map[string]any{
			"fail_streak":   gorm.Expr("fail_streak + 1"),
			"status":        gorm.Expr("CASE WHEN fail_streak + 1 >= ? THEN ? ELSE status END", maxFailStreak, domain.PublicSiteStatusUnreachable),
			"last_probe_at": probedAt,
			"updated_at":    gorm.Expr("now()"),
		})
	if err := affected(res); err != nil {
		return nil, err
	}
	return &updated, nil
}

// UpdateAdminMeta updates optional badge and official_url fields on a live public site
// (更新公开站的透明徽章或脱敏官方链接)
func (m *customPublicSitesModel) UpdateAdminMeta(ctx context.Context, id string, badge *domain.PublicBadgeKind, officialURL *string) error {
	updates := map[string]any{
		"updated_at": gorm.Expr("now()"),
	}
	if badge != nil {
		updates["verified_badge"] = *badge
	}
	if officialURL != nil {
		updates["official_url"] = *officialURL
	}
	if len(updates) == 1 {
		return nil
	}
	return affected(m.conn.WithContext(ctx).Model(&PublicSites{}).Where("id = ?", id).Updates(updates))
}

// BlockSite conditionally soft-blocks a public site (status != 30 -> 30) while preserving historical rows
// (条件更新软屏蔽公开站，保留历史留痕不物理硬删)
func (m *customPublicSitesModel) BlockSite(ctx context.Context, id, reason, operatorID string, blockedAt time.Time) error {
	return affected(m.conn.WithContext(ctx).
		Model(&PublicSites{}).
		Where("id = ? AND status <> ?", id, domain.PublicSiteStatusBlocked).
		Updates(map[string]any{
			"status":         domain.PublicSiteStatusBlocked,
			"blocked_reason": reason,
			"blocked_by":     operatorID,
			"blocked_at":     blockedAt,
			"updated_at":     gorm.Expr("now()"),
		}))
}

// BlockByHost soft-blocks all non-blocked public_sites rows matching host and returns rows affected
// (按域名批量软屏蔽该域名下的公开观察站，返回受影响行数)
func (m *customPublicSitesModel) BlockByHost(ctx context.Context, host, reason, operatorID string, blockedAt time.Time) (int64, error) {
	res := m.conn.WithContext(ctx).
		Model(&PublicSites{}).
		Where("host = ? AND status <> ?", host, domain.PublicSiteStatusBlocked).
		Updates(map[string]any{
			"status":         domain.PublicSiteStatusBlocked,
			"blocked_reason": reason,
			"blocked_by":     operatorID,
			"blocked_at":     blockedAt,
			"updated_at":     gorm.Expr("now()"),
		})
	return res.RowsAffected, res.Error
}

// RestoreSite conditionally restores a soft-blocked or unreachable public site back to active (status != 10 -> 10)
// (条件更新将已软屏蔽或暂不可达的公开站恢复为正常公开观测状态)
func (m *customPublicSitesModel) RestoreSite(ctx context.Context, id string) error {
	return affected(m.conn.WithContext(ctx).
		Model(&PublicSites{}).
		Where("id = ? AND status <> ?", id, domain.PublicSiteStatusActive).
		Updates(map[string]any{
			"status":         domain.PublicSiteStatusActive,
			"fail_streak":    0,
			"blocked_reason": "",
			"blocked_by":     "",
			"blocked_at":     nil,
			"updated_at":     gorm.Expr("now()"),
		}))
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
