package publicpool

import (
	"context"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
)

// CacheInvalidationEvent describes a public resource change that downstream SSR/OG/sitemap caches
// should evict immediately after commit (公开档案或设置提交变更后发给 SSR/OG/Sitemap 缓存的失效事件)
type CacheInvalidationEvent struct {
	Host     string
	ShortID  string
	MonthKey string
	Reason   string
}

// CacheInvalidator receives cache invalidation events synchronously after DB commit
// (由 webpages 等下游注册的缓存失效回调函数)
type CacheInvalidator func(ev CacheInvalidationEvent)

// PublicReader defines the read-only + cache-hook surface consumed by Stage 2 SSR webpages and OG renderers
// (面向 SSR 页面与动态 OG 渲染器的只读查询与缓存失效订阅接口)
type PublicReader interface {
	PublicConfig() models.PublicSettings
	ListPublicSites(ctx context.Context, in ListPublicSitesInput) (*PublicSiteListView, error)
	GetPublicSite(ctx context.Context, host string) (*PublicSiteDetailView, error)
	GetSnapshot(ctx context.Context, shortID string) (*PublicSnapshotView, error)
	ListPublishedReports(ctx context.Context) ([]PublicMonthlyReportView, error)
	GetPublishedReport(ctx context.Context, monthKey string) (*PublicMonthlyReportView, error)
	ListFeaturedSites(ctx context.Context, limit int) ([]PublicSiteSummaryView, error)
	ListSitemapSites(ctx context.Context, limit, offset int) ([]SitemapEntry, error)
	CountSitemapSites(ctx context.Context) (int64, error)
	ListSitemapSnapshots(ctx context.Context, limit, offset int) ([]SitemapEntry, error)
	CountSitemapSnapshots(ctx context.Context) (int64, error)
	RegisterCacheInvalidator(fn CacheInvalidator)
}

// SitemapEntry carries canonical path identifier and real last-modified timestamp for dynamic sitemaps
// (动态 sitemap 单条记录的标识符与真实更新时间)
type SitemapEntry struct {
	Key       string // Normalized host for sites, or short_id for snapshots (站点域名或快照短码)
	UpdatedAt time.Time
}

// PublicChangeEvent is one objective, verifiable group change recorded in public_daily_ratios.events_json
// (记录在日级留痕中的单条客观可复核变更事件)
type PublicChangeEvent struct {
	Kind         string `json:"kind"`                    // ratio_hike / ratio_drop / group_renamed / group_removed / group_added
	BizDate      string `json:"biz_date,omitempty"`      // Beijing business date YYYY-MM-DD (北京时间业务日)
	GroupKey     string `json:"group_key"`               // Stable group key (分组键)
	GroupName    string `json:"group_name"`              // Current or affected group name (分组名)
	BeforeName   string `json:"before_name,omitempty"`   // Previous name when renamed (改名前名称)
	AfterName    string `json:"after_name,omitempty"`    // New name when renamed (改名后名称)
	BeforeMicros int64  `json:"before_micros,omitempty"` // Previous micro-ratio (变更前微倍率)
	AfterMicros  int64  `json:"after_micros,omitempty"`  // New micro-ratio (变更后微倍率)
	DeltaBps     int64  `json:"delta_bps,omitempty"`     // Basis points delta (万分比涨跌幅)
}

// PublicDailyPointView is one day's summary point on a site's 30-day transparency chart
// (单站近 30 天倍率透明度曲线的日级节点)
type PublicDailyPointView struct {
	BizDate           string
	GroupCount        int
	MinRatioMicros    int64
	MedianRatioMicros int64
	MaxRatioMicros    int64
	ChangeCount       int
	MaxHikeBps        int64
	SampledAt         time.Time
	Events            []PublicChangeEvent
}

// PublicSiteSummaryView is a neutral summary row for /sites, featured strips, and admin listings
// (公开观察榜、首页速览与后台列表共用的公开站摘要视图)
type PublicSiteSummaryView struct {
	ID                string
	Host              string
	Protocol          domain.SiteProtocol
	RatioPath         string
	Status            domain.PublicSiteStatus
	SourceKind        domain.PublicSourceKind
	VerifiedBadge     domain.PublicBadgeKind
	IsFeaturedPartner bool
	OfficialURL       string
	ObservedDays      int
	GroupCount        int
	MinRatioMicros    int64
	MedianRatioMicros int64
	MaxRatioMicros    int64
	Changes30d        int
	MaxHikeBps30d     int64
	RenameCount30d    int
	RemoveCount30d    int
	FailStreak        int
	Indexable         bool
	LastOkAt          *time.Time
	LastProbeAt       *time.Time
	BlockedReason     string
	BlockedBy         string
	BlockedAt         *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
	DailyPoints       []PublicDailyPointView
}

// PublicSiteDetailView carries full single-site transparency profile data
// (单站倍率透明度档案详情视图)
type PublicSiteDetailView struct {
	Site         PublicSiteSummaryView
	LatestGroups []probe.Group
	DailyPoints  []PublicDailyPointView
	RecentEvents []PublicChangeEvent
}

// ListPublicSitesInput carries query filters for the public directory
// (公开观察榜筛选分页入参)
type ListPublicSitesInput struct {
	Protocol string
	Tag      string // "", "zero_hike_30d" (alias "zero_hike"), "changed_7d", "official_verified" (alias "verified")
	Sort     string // "", "recent", "observed_days", "changes", "median_asc"
	Query    string
	Page     int
	Size     int
}

// PublicSiteListView is the paginated public directory result
// (公开观察榜分页结果)
type PublicSiteListView struct {
	Total int64
	Page  int
	Size  int
	Items []PublicSiteSummaryView
}

// PublicSnapshotView carries a shareable no-key ratio snapshot
// (单次免 Key 查价永久快照视图)
type PublicSnapshotView struct {
	ID             string
	ShortID        string
	PublicSiteID   string
	Host           string
	Protocol       domain.SiteProtocol
	RatioPath      string
	GroupCount     int
	MinRatioMicros int64
	MaxRatioMicros int64
	Groups         []probe.Group
	Status         domain.PublicSnapshotStatus
	Indexable      bool
	ProbedAt       time.Time
	CreatedAt      time.Time
}

// PublishFromProbeInput supplies a successful probe result to persist a shareable public snapshot
// (将单次公开试测成功结果落库为永久快照与公开档案的入参)
type PublishFromProbeInput struct {
	ProbeResult *probe.Result
	ClientIP    string
	SourceKind  domain.PublicSourceKind
}

// PublishSnapshotResult is returned to callers after publishing or deduplicating a public snapshot
// (公开快照落库或 10 分钟去重复用的返回结果)
type PublishSnapshotResult struct {
	ShortID        string
	SnapshotURL    string
	SiteProfileURL string
	Reused         bool
}

// RecheckSiteResult is returned after a cooldown-protected public recheck completes
// (单站公开复测成功后的返回结果)
type RecheckSiteResult struct {
	Detail          PublicSiteDetailView
	CooldownSeconds int64
	ProbedAt        time.Time
}

// SubmitAppealInput carries caller inputs for POST /api/public/appeals
// (站长或权益方提交异议/下架/官方自证申诉入参)
type SubmitAppealInput struct {
	Host           string
	AppealType     string
	Reason         string
	Contact        string
	TurnstileToken string
	ClientIP       string
}

// PublicAppealView represents an appeal record
// (异议申诉单视图)
type PublicAppealView struct {
	ID         string
	Host       string
	AppealType domain.PublicAppealType
	Reason     string
	Contact    string
	Status     domain.PublicAppealStatus
	HandledBy  string
	HandleNote string
	HandledAt  *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// PublicMonthlyReportView represents a monthly observation report
// (月度调价观察报告视图)
type PublicMonthlyReportView struct {
	ID                 string
	MonthKey           string
	Status             domain.PublicReportStatus
	ObservedSiteCount  int
	TotalSnapshotCount int
	ZeroHikeSiteCount  int
	HikeEventCount     int
	DropEventCount     int
	RenameEventCount   int
	RemoveEventCount   int
	MaxHikeBps         int64
	SummaryZh          string
	SummaryEn          string
	MetricsJSON        string
	PublishedAt        *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// AdminListSitesInput filters the admin public sites table
// (管理员后台公开观察站筛选入参)
type AdminListSitesInput struct {
	Status   *domain.PublicSiteStatus
	Badge    *domain.PublicBadgeKind
	Protocol string
	Query    string
	Page     int
	Size     int
}

// AdminSiteListView is the paginated admin public sites result with summary counters
// (管理员后台公开观察站分页结果及顶部统计摘要)
type AdminSiteListView struct {
	Total        int64
	Page         int
	PageSize     int
	IndexMinDays int
	Stats        models.AdminPublicSiteStats
	Items        []PublicSiteSummaryView
}

// AdminBatchSubmitInput carries seed hosts submitted by an admin
// (管理员批量录入公开种子站入参)
type AdminBatchSubmitInput struct {
	Hosts     []string
	Protocol  string // Optional: "auto" (default), "sub2api", "newapi"
	RatioPath string // Optional custom ratio path
}

// AdminBatchSubmitItem reports the per-host outcome of batch seeding
// (批量录入中单个域名的校验与探测结果明细)
type AdminBatchSubmitItem struct {
	Input      string
	Host       string
	SiteID     string
	Protocol   string
	GroupCount int
	OK         bool
	Action     string // "created", "revived", "updated"
	Error      string
	RefCode    int64
}

// AdminBatchSubmitResult summarizes a batch seed operation
// (管理员批量录入公开种子站汇总结果)
type AdminBatchSubmitResult struct {
	Results      []AdminBatchSubmitItem
	CreatedCount int
	UpdatedCount int
	FailedCount  int
}

// AdminUpdateSiteInput updates badge, official_url, or block/restore status on one public site
// (管理员编辑公开站徽章、官网链接或执行软屏蔽/恢复的入参)
type AdminUpdateSiteInput struct {
	VerifiedBadge *domain.PublicBadgeKind
	OfficialURL   *string
	Status        *domain.PublicSiteStatus
	BlockedReason string // Required when transitioning to PublicSiteStatusBlocked (软屏蔽时必填)
}

// AdminListAppealsInput filters the admin appeals queue
// (管理员申诉列表筛选入参)
type AdminListAppealsInput struct {
	Status *domain.PublicAppealStatus
	Page   int
	Size   int
}

// AdminHandleAppealInput resolves a pending appeal
// (管理员处理待审核申诉单入参)
type AdminHandleAppealInput struct {
	Status     domain.PublicAppealStatus // Accepted (20) or Rejected (30)
	HandleNote string                    // Required handling note (必填处理备注)
	BlockSite  bool                      // When true with Accepted, soft-blocks host in same tx (采纳并同事务软屏蔽)
}

// AdminAppealListView is the paginated admin appeals result
// (管理员申诉列表分页结果)
type AdminAppealListView struct {
	Total        int64
	PendingCount int64
	Page         int
	Size         int
	Items        []PublicAppealView
}
