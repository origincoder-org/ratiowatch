package webpages

import (
	"context"
	"errors"
	"time"
)

const (
	// PublicSiteStatusActive marks an actively observed public relay site
	// (正常公开观测中的中转站)
	PublicSiteStatusActive int16 = 10

	// PublicSiteStatusUnreachable marks a temporarily unreachable public relay site with preserved history
	// (连续探测失败但保留历史档案的公开站)
	PublicSiteStatusUnreachable int16 = 20

	// PublicSiteStatusBlocked marks a soft-blocked site that returns HTTP 410 Gone
	// (应申诉或合规要求软屏蔽的站点，统一返回 HTTP 410 Gone)
	PublicSiteStatusBlocked int16 = 30

	// PublicBadgeNone indicates a regular public site without any badge
	// (普通公开观测站，无特殊徽章)
	PublicBadgeNone int16 = 0

	// PublicBadgeOfficialVerified indicates ownership verified via DNS TXT or official claim
	// (站长完成官方自证公开核验的中立徽章，不影响排序)
	PublicBadgeOfficialVerified int16 = 10

	// PublicBadgeCommunitySponsor indicates an explicitly labeled community sponsor
	// (明确标识的社区赞助徽章，不影响排序)
	PublicBadgeCommunitySponsor int16 = 20

	// PublicSnapshotStatusSuccess marks a valid snapshot with >= 1 group
	// (成功采集且包含至少 1 个分组的公开快照)
	PublicSnapshotStatusSuccess int16 = 10

	// PublicSnapshotStatusFailed marks a failed or empty snapshot excluded from search indexes
	// (失败或零分组快照，不纳入公开索引)
	PublicSnapshotStatusFailed int16 = 20

	// DefaultIndexMinDays is the minimum observed-day threshold before /site/{host} becomes indexable
	// (单站档案页自动放开搜索引擎索引的默认最低公开观测天数)
	DefaultIndexMinDays = 3
)

var (
	// ErrPublicSiteBlocked indicates the requested public site or snapshot belongs to a soft-blocked host (HTTP 410)
	// (表示目标公开站或其关联快照已被软屏蔽，需返回 HTTP 410 Gone)
	ErrPublicSiteBlocked = errors.New("webpages: public site blocked")

	// ErrPublicFeatureDisabled indicates the public archive and snapshot feature is disabled in settings
	// (表示公开观察档案与快照总开关已关闭)
	ErrPublicFeatureDisabled = errors.New("webpages: public feature disabled")
)

// PublicSiteFilter carries validated query filters for the public directory page (/sites and /en/sites)
// (公开观察榜筛选、排序与分页参数)
type PublicSiteFilter struct {
	Protocol string
	Tag      string
	Sort     string
	Query    string
	Page     int
	PageSize int
}

// PublicGroupItem represents one group's exact integer multiplier and optional 30-day bounds
// (单个公开分组的整数微倍率、昨日涨跌万分比及近 30 天极值)
type PublicGroupItem struct {
	GroupKey          string
	Name              string
	PreviousName      string
	RatioMicros       int64
	DeltaBps          int64
	HasDelta          bool
	MinRatioMicros30d int64
	MaxRatioMicros30d int64
	Status            string
}

// PublicSiteSummary summarizes one public relay site for directory listings and homepage radar
// (公开观察榜与首页速览使用的单站客观摘要)
type PublicSiteSummary struct {
	Host              string
	Protocol          string
	RatioPath         string
	Status            int16
	VerifiedBadge     int16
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
	LastOKAt          time.Time
	UpdatedAt         time.Time
	LatestSnapshotID  string
	DailyPoints       []PublicDailyPoint
}

// PublicSiteList holds a paginated slice of public sites along with global directory counters
// (公开观察榜分页结果及全网客观统计计数)
type PublicSiteList struct {
	Items         []PublicSiteSummary
	Total         int64
	TotalObserved int64
	ZeroHikeCount int64
	Page          int
	PageSize      int
}

// PublicDailyPoint stores one genuine Asia/Shanghai day observation for a public site's step curve
// (单站近 30 天真实采集日快照点，绝不伪造接入前数据)
type PublicDailyPoint struct {
	BizDate           string
	MinRatioMicros    int64
	MedianRatioMicros int64
	MaxRatioMicros    int64
	GroupCount        int
	ChangeCount       int
	MaxHikeBps        int64
	SampledAt         time.Time
}

// PublicSiteEvent records one objective multiplier change, rename, or removal event
// (单站客观调价、分组改名或下架时间线事件)
type PublicSiteEvent struct {
	EventTime    time.Time
	Kind         string
	GroupKey     string
	GroupName    string
	PreviousName string
	BeforeMicros int64
	AfterMicros  int64
	DeltaBps     int64
}

// PublicSiteProfile carries the complete SSR dataset for /site/{host} and /og/site/{host}.png
// (单站倍率透明度档案页与动态 OG 图所需的完整公开数据)
type PublicSiteProfile struct {
	Site        PublicSiteSummary
	Groups      []PublicGroupItem
	DailyPoints []PublicDailyPoint
	Events      []PublicSiteEvent
	Indexable   bool
}

// PublicSnapshotDetail carries the immutable keyless check record for /r/{id} and /og/r/{id}.png
// (单次免 Key 查价永久快照页与动态 OG 图所需的不可变记录)
type PublicSnapshotDetail struct {
	ShortID        string
	Host           string
	Protocol       string
	RatioPath      string
	Status         int16
	GroupCount     int
	MinRatioMicros int64
	MaxRatioMicros int64
	Groups         []PublicGroupItem
	ProbedAt       time.Time
	SiteExists     bool
	SiteBlocked    bool
}

// PublicReportDistribution breaks down monthly change events by magnitude bucket
// (月度调价观察报告中的事件幅度分布统计)
type PublicReportDistribution struct {
	Drops          int
	SmallHikes     int
	MediumHikes    int
	LargeHikes     int
	RenameOrRemove int
}

// PublicReportSummary summarizes one published monthly observation report
// (已发布的单期月度调价观察报告摘要)
type PublicReportSummary struct {
	MonthKey           string
	ObservedSiteCount  int
	TotalSnapshotCount int
	ZeroHikeSiteCount  int
	HikeEventCount     int
	DropEventCount     int
	RenameEventCount   int
	RemoveEventCount   int
	MaxHikeBps         int64
	SummaryZH          string
	SummaryEN          string
	PublishedAt        time.Time
	UpdatedAt          time.Time
}

// PublicReportDetail carries the full dataset for /reports/{yyyy-mm} and /en/reports/{yyyy-mm}
// (月度调价观察报告详情页所需的全量脱敏统计数据)
type PublicReportDetail struct {
	Summary          PublicReportSummary
	Sub2APISiteCount int
	NewAPISiteCount  int
	Distribution     PublicReportDistribution
	FindingsZH       []string
	FindingsEN       []string
}

// PublicSitemapRecord identifies one indexable dynamic entry and its real last-modified timestamp
// (单条可索引动态页面的标识键及其真实最后更新时间)
type PublicSitemapRecord struct {
	Key       string
	UpdatedAt time.Time
}

// PublicSitemapData aggregates all indexable public records for dynamic /sitemap.xml and sharding
// (汇总动态 /sitemap.xml 与分片索引所需的全部合规公开条目)
type PublicSitemapData struct {
	Sites         []PublicSitemapRecord
	Snapshots     []PublicSitemapRecord
	Reports       []PublicSitemapRecord
	StaticLastMod time.Time
}

// PublicDataProvider decouples webpages SSR rendering and dynamic OG generation from backend services.
// Returning ErrPublicSiteBlocked yields HTTP 410 Gone; returning (nil, nil) yields HTTP 404 Not Found.
// (解耦 SSR 与动态 OG 图渲染对后端服务的直接依赖；返回 ErrPublicSiteBlocked 渲染 410 Gone，返回 nil,nil 渲染 404)
type PublicDataProvider interface {
	PublicFeatureEnabled() bool
	DefaultPublishSnapshot() bool
	IndexMinDays() int
	ListPublicSites(ctx context.Context, filter PublicSiteFilter) (PublicSiteList, error)
	ListFeaturedPublicSites(ctx context.Context, limit int) ([]PublicSiteSummary, error)
	GetPublicSiteProfile(ctx context.Context, host string) (*PublicSiteProfile, error)
	GetPublicSnapshot(ctx context.Context, shortID string) (*PublicSnapshotDetail, error)
	ListPublishedReports(ctx context.Context) ([]PublicReportSummary, error)
	GetPublishedReport(ctx context.Context, month string) (*PublicReportDetail, error)
	ListSitemapEntries(ctx context.Context) (PublicSitemapData, error)
}
