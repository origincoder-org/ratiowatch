package monitor

import (
	"time"

	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
)

// PreviewSiteInput is the input for PreviewSite (实时预览站点分组入参)
type PreviewSiteInput struct {
	UserID    string // Authenticated user ID; empty for anonymous callers (已登录用户 ID，匿名试测为空)
	ClientIP  string // Optional client IP for per-IP rate limiting; falls back to request.InfoFrom(ctx) (可选客户端 IP，用于限频)
	Host      string
	Protocol  string // "auto" (or ""), "sub2api", or "newapi" (站点协议；auto 或空串自动识别)
	RatioPath string
	ProxyMode string // Optional: "", "auto", "proxy", or "direct" (可选代理模式；匿名调用仅允许空或 auto)
}

// PreviewSiteOutput is the output of PreviewSite (实时预览站点分组结果)
type PreviewSiteOutput struct {
	Host         string
	Protocol     domain.SiteProtocol
	RatioPath    string
	IsCustomPath bool
	Groups       []probe.Group
}

// FollowGroupInput selects one upstream group to follow (添加或编辑关注分组的单项入参)
type FollowGroupInput struct {
	GroupKey             string
	UpstreamGroupID      *int64
	DisplayName          string
	AlertThresholdMicros *int64 // Optional upper alert threshold in micro-units; nil or 0 clears it (可选上限微倍率阈值，nil 或 0 表示不限)
}

// CreateFollowInput is the input for CreateFollow (创建或复活关注站点入参)
type CreateFollowInput struct {
	Host               string
	Protocol           string
	RatioPath          string
	ProxyMode          string // Optional per-site proxy override; empty defaults to auto (可选单站代理模式，空默认 auto)
	Groups             []FollowGroupInput
	ChannelIDs         []string
	Remark             string // Optional site remark, trimmed <= 64 runes (可选站点备注，trim 后最多 64 字符)
	Muted              *bool  // Optional site mute switch; nil defaults to false (可选静音开关，省略默认 false)
	NotifyOnlyIncrease *bool  // Optional only-increase filter; nil defaults to false (可选仅涨价开关，省略默认 false)
	MinDeltaBps        *int64 // Optional min delta bps filter [0..100000]; nil defaults to 0 (可选最小波动门槛，省略默认 0)
	AggregateAlerts    *bool  // Optional per-site round aggregation; nil defaults to true (可选同轮聚合开关，省略默认 true)
}

// UpdateFollowInput is the input for UpdateFollow (更新关注站点配置与绑定渠道入参)
type UpdateFollowInput struct {
	Protocol           *string
	RatioPath          *string
	ProxyMode          *string
	ChannelIDs         []string
	UpdateChannels     bool
	Remark             *string
	Muted              *bool
	NotifyOnlyIncrease *bool
	MinDeltaBps        *int64
	AggregateAlerts    *bool
}

// GroupRebindInput describes one newapi missing-group rebind action (newapi 消失分组的一键改绑请求)
type GroupRebindInput struct {
	FromGroupKey  string
	ToGroupKey    string
	ToDisplayName string
}

// UpdateFollowGroupsInput is the input for UpdateFollowGroups (编辑关注分组及一键改绑入参)
type UpdateFollowGroupsInput struct {
	Groups  []FollowGroupInput // Nil leaves non-rebound groups untouched; non-nil syncs the checked set (为 nil 时只执行改绑不动其余分组；非 nil 时按勾选清单同步)
	Rebinds []GroupRebindInput
}

// FollowedGroupView summarizes one followed group with today vs baseline comparison
// (单个已关注分组的今日与基线对比视图)
type FollowedGroupView struct {
	ID                   string
	GroupKey             string
	UpstreamGroupID      *int64
	DisplayName          string
	PreviousName         string
	Status               domain.GroupStatus
	TodayRatioMicros     int64
	BaselineRatioMicros  int64
	DeltaBps             int64
	Direction            string
	HasYesterdayBaseline bool
	AlertThresholdMicros int64 // Upper threshold in micro-units; 0 means unset (分组上限微倍率，0 表示未设)
	ThresholdExceeded    bool  // True only when group is active, threshold > 0, and today ratio > threshold (仅活跃分组且最新倍率严格大于阈值时为 true)
}

// FollowedSiteView summarizes one monitored site along with its followed groups and latest snapshot
// (单个关注站点的状态、分组摘要、最近快照与今日代表涨跌视图)
type FollowedSiteView struct {
	ID                 string
	Host               string
	Protocol           domain.SiteProtocol
	RatioPath          string
	IsCustomPath       bool
	ProxyMode          domain.ProxyMode
	Status             domain.SiteStatus
	FailStreak         int
	LastOkAt           *time.Time
	LastProbeAt        *time.Time
	LastError          string
	ChannelIDs         []string
	FollowedGroups     []FollowedGroupView
	LatestGroups       []probe.Group
	RepDeltaBps        int64
	RepDirection       string
	MissingCount       int
	Remark             string
	Muted              bool
	NotifyOnlyIncrease bool
	MinDeltaBps        int64
	AggregateAlerts    bool
}

// ListFollowsOutput is the output of ListFollows (关注站点列表与渠道概况结果)
type ListFollowsOutput struct {
	EnabledChannelCount int
	LastProbeAt         *time.Time
	ProxyConfigured     bool
	Sites               []FollowedSiteView
}

// ProbeSiteOutput is the output of ProbeSite (单站探测结果)
type ProbeSiteOutput struct {
	Site            FollowedSiteView
	GroupCount      int
	AlertsTriggered int
	ProbedAt        time.Time
}

// TodayRatioCounts holds tab filter counts for GET /api/ratios/today (今日对比页各筛选胶囊计数)
type TodayRatioCounts struct {
	Changed  int
	Up       int
	Down     int
	All      int
	Exceeded int
	Missing  int
}

// RatioTrendPointView is one daily data point on a group's ratio trend curve
// (分组倍率波动曲线上的单日记录点)
type RatioTrendPointView struct {
	BizDate     string
	RatioMicros int64
	DeltaBps    int64
	Direction   string
}

// TodayRatioItem represents one row in the today-vs-yesterday comparison list (今日对比清单单行视图)
type TodayRatioItem struct {
	SiteID               string
	SiteHost             string
	SiteRemark           string
	SiteMuted            bool
	Protocol             domain.SiteProtocol
	RatioPath            string
	IsCustomPath         bool
	GroupID              string
	GroupKey             string
	DisplayName          string
	PreviousName         string
	GroupStatus          domain.GroupStatus
	BaselineRatioMicros  int64
	TodayRatioMicros     int64
	DeltaBps             int64
	Direction            string
	HasYesterdayBaseline bool
	AlertThresholdMicros int64
	ThresholdExceeded    bool
	UpdatedAt            time.Time
	Candidates           []probe.Group
	RecentPoints         []RatioTrendPointView
}

// RatioHistoryView holds a group's N-day daily ratio trend curve and period summary statistics
// (指定分组近 N 天倍率波动曲线及区间统计摘要)
type RatioHistoryView struct {
	SiteID               string
	SiteHost             string
	Protocol             domain.SiteProtocol
	GroupKey             string
	DisplayName          string
	PreviousName         string
	GroupStatus          domain.GroupStatus
	Days                 int
	StartDate            string
	EndDate              string
	LatestRatioMicros    int64
	MinRatioMicros       int64
	MaxRatioMicros       int64
	PeriodDeltaBps       int64
	PeriodDirection      string
	AlertThresholdMicros int64
	ThresholdExceeded    bool
	Points               []RatioTrendPointView
}

// TodayRatiosQuery filters, sorts, and paginates ListTodayRatios (今日对比清单搜索、筛选、排序与分页入参)
type TodayRatiosQuery struct {
	SiteID   string
	Filter   string
	Query    string
	SortBy   string
	SortDir  string
	Page     int
	PageSize int
}

// TodayRatiosOutput is the output of ListTodayRatios (今日对比清单聚合结果)
type TodayRatiosOutput struct {
	BizDate       string
	YesterdayDate string
	LastProbeAt   *time.Time
	Counts        TodayRatioCounts
	Items         []TodayRatioItem
	Total         int64
	Page          int
	PageSize      int
}

// ChannelView is the redacted view of an alert channel; secrets and ciphertexts never enter it
// (脱敏后的报警渠道视图，绝不包含明文凭据或密文)
type ChannelView struct {
	ID                 string
	Kind               domain.ChannelKind
	Name               string
	MaskedTarget       string
	HasSecret          bool
	Enabled            bool
	LastTestAt         *time.Time
	LastTestError      string
	LastDeliveryAt     *time.Time
	LastDeliveryStatus string
	LastDeliveryError  string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// CreateChannelInput is the input for CreateChannel (新建或复活报警渠道入参)
type CreateChannelInput struct {
	Kind       string
	Name       string
	WebhookURL string
	Secret     string
	BotToken   string
	ChatID     string
	Enabled    bool
}

// UpdateChannelInput is the input for UpdateChannel (更新报警渠道入参，未传凭据字段保持原密文)
type UpdateChannelInput struct {
	Name        *string
	WebhookURL  *string
	Secret      *string
	ClearSecret bool
	BotToken    *string
	ChatID      *string
	Enabled     *bool
}

// TestChannelOutput is the output of TestChannel (渠道测试告警结果)
type TestChannelOutput struct {
	OK     bool
	SentAt time.Time
}

// ListAlertsQuery carries tenant-scoped filter and pagination parameters for GET /api/alerts
// (告警历史查询的筛选与分页参数)
type ListAlertsQuery struct {
	SiteID         string
	Kind           string
	DeliveryStatus string
	Page           int
	PageSize       int
}

// AlertDeliveryView represents one delivery record associated with an alert event, preserving historical
// channel metadata even after the channel is soft-deleted.
// (告警事件关联的单条渠道投递记录视图，已软删渠道仍保留历史名称与类型。)
type AlertDeliveryView struct {
	ID             string
	ChannelID      string
	ChannelKind    domain.ChannelKind
	ChannelName    string
	MaskedTarget   string
	ChannelDeleted bool
	Status         domain.DeliveryStatus
	Attempts       int
	SentAt         *time.Time
	LastError      string
	CreatedAt      time.Time
}

// AlertEventView represents one historical alert event along with its batched delivery outcomes
// (单条历史告警事件及关联投递明细视图)
type AlertEventView struct {
	ID                   string
	SiteID               string
	SiteHost             string
	SiteRemark           string
	SiteProtocol         domain.SiteProtocol
	BizDate              string
	GroupKey             string
	Kind                 domain.AlertKind
	GroupName            string
	PreviousName         string
	BaselineRatioMicros  int64
	TodayRatioMicros     int64
	ThresholdRatioMicros int64
	DeltaBps             int64
	HasYesterdayBaseline bool
	TriggeredAt          time.Time
	Deliveries           []AlertDeliveryView
}

// ListAlertsOutput is the paginated response of ListAlerts (告警历史分页响应视图)
type ListAlertsOutput struct {
	Items    []AlertEventView
	Total    int64
	Page     int
	PageSize int
}

// ListFollowProbesQuery carries filter and pagination parameters for GET /api/follows/:id/probes
// (单站探测日志查询的筛选与分页参数)
type ListFollowProbesQuery struct {
	Success  string // "all" | "true" | "false" (探测结果筛选)
	Page     int
	PageSize int
}

// ProbeLogView represents one append-only probe log row for a monitored site (单站探测日志视图)
type ProbeLogView struct {
	ID            string
	SiteID        string
	TriggerSource domain.ProbeTrigger
	HTTPStatus    int
	Success       bool
	GroupCount    int
	DurationMs    int64
	ErrorMessage  string
	CreatedAt     time.Time
}

// ListFollowProbesOutput is the paginated response of ListFollowProbes (单站探测日志分页响应视图)
type ListFollowProbesOutput struct {
	SiteID     string
	SiteHost   string
	SiteRemark string
	Items      []ProbeLogView
	Total      int64
	Page       int
	PageSize   int
}
