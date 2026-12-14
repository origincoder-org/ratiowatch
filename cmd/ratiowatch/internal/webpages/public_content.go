package webpages

import (
	"fmt"
	"net/url"
	"strings"
)

// AppealModalData holds localized copy for the shared objection / takedown / official-claim modal dialog
// (全站公开档案页与观察榜共用的站长异议、下架与官方自证申诉弹框文案)
type AppealModalData struct {
	Title              string
	Subtitle           string
	CloseAria          string
	HostLabel          string
	HostPlaceholder    string
	TypeLabel          string
	TypeDispute        string
	TypeTakedown       string
	TypeClaim          string
	ReasonLabel        string
	ReasonPlaceholder  string
	ContactLabel       string
	ContactPlaceholder string
	SubmitLabel        string
	SubmittingLabel    string
	SuccessText        string
	ErrHostRequired    string
	ErrReasonRequired  string
	ErrContactRequired string
	ErrNetwork         string
}

func buildAppealModal(isEN bool) AppealModalData {
	if isEN {
		return AppealModalData{
			Title:              "Submit Data Dispute, Takedown, or Official Claim",
			Subtitle:           "Reviewed manually by administrators. Verified takedowns soft-block the archive (HTTP 410 Gone) and remove it from the sitemap immediately.",
			CloseAria:          "Close appeal dialog",
			HostLabel:          "Relay Host / Domain",
			HostPlaceholder:    "e.g. relay.example.com",
			TypeLabel:          "Request Type",
			TypeDispute:        "Data accuracy dispute",
			TypeTakedown:       "Request archive takedown (HTTP 410)",
			TypeClaim:          "Official public verification claim",
			ReasonLabel:        "Details & Verification Info",
			ReasonPlaceholder:  "Explain the issue, or provide DNS TXT / ownership verification details...",
			ContactLabel:       "Contact Email or Handle",
			ContactPlaceholder: "ops@example.com",
			SubmitLabel:        "Submit Request",
			SubmittingLabel:    "Submitting…",
			SuccessText:        "Appeal recorded. An administrator will verify and process your request.",
			ErrHostRequired:    "Please enter a valid relay domain.",
			ErrReasonRequired:  "Please describe your request (at least 10 characters).",
			ErrContactRequired: "Please provide a contact email or handle.",
			ErrNetwork:         "Submission failed. Please try again later.",
		}
	}
	return AppealModalData{
		Title:              "提交数据异议 / 合规下架 / 官方自证申诉",
		Subtitle:           "申诉工单由管理员人工核验留痕；确认下架后将立即软屏蔽该站档案及关联快照（返回 HTTP 410 Gone 并移出 Sitemap）。",
		CloseAria:          "关闭申诉弹窗",
		HostLabel:          "涉及站点域名",
		HostPlaceholder:    "例如 relay.example.com",
		TypeLabel:          "申诉类型",
		TypeDispute:        "数据异议（倍率或路径核对）",
		TypeTakedown:       "申请下架软屏蔽（返回 HTTP 410）",
		TypeClaim:          "申请官方自证公开徽章（DNS TXT 核验）",
		ReasonLabel:        "具体说明与核验依据",
		ReasonPlaceholder:  "请说明异议细节、下架理由或域名归属证明方式（至少 10 个字）…",
		ContactLabel:       "联系邮箱或方式",
		ContactPlaceholder: "ops@example.com",
		SubmitLabel:        "提交申诉工单",
		SubmittingLabel:    "提交中…",
		SuccessText:        "申诉工单已记录并留痕，管理员将尽快核验处理。",
		ErrHostRequired:    "请输入有效的站点域名。",
		ErrReasonRequired:  "请填写具体说明（至少 10 个字）。",
		ErrContactRequired: "请填写有效的联系邮箱或联系方式。",
		ErrNetwork:         "提交失败，请检查网络或稍后重试。",
	}
}

// SitesRowView formats one public site row for /sites and /en/sites templates
// (公开观察榜表格的单行展示模型)
type SitesRowView struct {
	Host            string
	ProfileHref     string
	Protocol        string
	ProtocolLabel   string
	ProtocolBadge   string
	RatioPath       string
	VerifiedBadge   int16
	PartnerLabel    string
	BadgeLabel      string
	BadgeClass      string
	OfficialURL     string
	OfficialLinkRel string
	GroupCount      int
	GroupCountText  string
	RangeText       string
	ObservedDays    int
	Changes30d      int
	ChangeBadgeText string
	ChangeBadgeCls  string
	LastOKShort     string
}

// SitesPageData drives templates/sites.html for /sites and /en/sites
// (公开观察榜页面完整渲染数据)
type SitesPageData struct {
	IsEN               bool
	BaseRoute          string
	BreadcrumbAria     string
	BreadcrumbHome     string
	BreadcrumbCurrent  string
	H1                 string
	AnswerCapsule      string
	MetaTotalBadge     string
	MetaZeroHikeBadge  string
	MetaCadenceBadge   string
	MetaCanonicalNote  string
	HeroCTALabel       string
	HeroCTAHref        string
	NeutralTitle       string
	NeutralBody        string
	FilterAria         string
	ProtoAllLabel      string
	TagAllLabel        string
	TagZeroHikeLabel   string
	TagChanged7dLabel  string
	TagVerifiedLabel   string
	SortAria           string
	SortLatestLabel    string
	SortObservedLabel  string
	SortChangesLabel   string
	SortMedianAscLabel string
	SearchPlaceholder  string
	SearchAria         string
	SearchSubmit       string
	TableAria          string
	ColHost            string
	ColProtocol        string
	ColGroups          string
	ColRange           string
	ColObserved        string
	ColChanges         string
	ColUpdated         string
	ColActions         string
	DaysUnit           string
	ViewProfileLabel   string
	VisitSiteLabel     string
	RecheckLabel       string
	EmptyTitle         string
	EmptyBody          string
	EmptyCTALabel      string
	NoticeTitle        string
	NoticeBodyPrefix   string
	NoticeBodySuffix   string
	AppealTriggerText  string
	IndexMinDays       int
	Filter             PublicSiteFilter
	Total              int64
	Page               int
	TotalPages         int
	PrevPageHref       string
	NextPageHref       string
	PrevPageLabel      string
	NextPageLabel      string
	PageSummary        string
	Rows               []SitesRowView
}

func buildSitesPageData(list PublicSiteList, filter PublicSiteFilter, indexMinDays int, isEN bool) *SitesPageData {
	baseRoute := RouteSitesZH
	sitePrefix := "/site/"
	homeHref := RouteHomeZH
	if isEN {
		baseRoute = RouteSitesEN
		sitePrefix = "/en/site/"
		homeHref = RouteHomeEN
	}

	page := list.Page
	if page < 1 {
		page = 1
	}
	pageSize := list.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	totalPages := int((list.Total + int64(pageSize) - 1) / int64(pageSize))
	if totalPages < 1 {
		totalPages = 1
	}

	rows := make([]SitesRowView, 0, len(list.Items))
	for _, item := range list.Items {
		protoBadge := "badge"
		if strings.EqualFold(item.Protocol, "sub2api") {
			protoBadge = "badge badge-pri"
		}
		isPartner := item.IsFeaturedPartner || item.VerifiedBadge == PublicBadgeCommunitySponsor
		partnerLabel := ""
		if isPartner {
			if isEN {
				partnerLabel = "Featured Partner"
			} else {
				partnerLabel = "官方推荐"
			}
		}
		badgeLabel := ""
		badgeClass := ""
		if item.VerifiedBadge == PublicBadgeOfficialVerified {
			badgeClass = "badge badge-verified"
			if isEN {
				badgeLabel = "Official Verified"
			} else {
				badgeLabel = "官方自证公开"
			}
		}
		officialURL := SanitizeOfficialURL(item.OfficialURL)
		officialRel := "nofollow noopener noreferrer"
		if isPartner {
			officialRel = "sponsored noopener noreferrer"
		}

		changeText, changeCls := formatChangeSummary(item.Changes30d, item.MaxHikeBps30d, item.RenameCount30d, item.RemoveCount30d, isEN)
		rangeText := fmt.Sprintf(
			"%s – %s – %s",
			FormatRatioMicros(item.MinRatioMicros),
			FormatRatioMicros(item.MedianRatioMicros),
			FormatRatioMicros(item.MaxRatioMicros),
		)

		groupCountText := fmt.Sprintf("%d 组", item.GroupCount)
		if isEN {
			groupCountText = PluralizeEN(item.GroupCount, "group", "groups")
		}

		rows = append(rows, SitesRowView{
			Host:            item.Host,
			ProfileHref:     sitePrefix + url.PathEscape(item.Host),
			Protocol:        item.Protocol,
			ProtocolLabel:   FormatProtocolDisplay(item.Protocol),
			ProtocolBadge:   protoBadge,
			RatioPath:       item.RatioPath,
			VerifiedBadge:   item.VerifiedBadge,
			PartnerLabel:    partnerLabel,
			BadgeLabel:      badgeLabel,
			BadgeClass:      badgeClass,
			OfficialURL:     officialURL,
			OfficialLinkRel: officialRel,
			GroupCount:      item.GroupCount,
			GroupCountText:  groupCountText,
			RangeText:       rangeText,
			ObservedDays:    item.ObservedDays,
			Changes30d:      item.Changes30d,
			ChangeBadgeText: changeText,
			ChangeBadgeCls:  changeCls,
			LastOKShort:     FormatCSTShort(item.LastOKAt),
		})
	}

	buildPageHref := func(targetPage int) string {
		q := url.Values{}
		if filter.Protocol != "" {
			q.Set("protocol", filter.Protocol)
		}
		if filter.Tag != "" {
			q.Set("tag", filter.Tag)
		}
		if filter.Sort != "" && filter.Sort != "latest" {
			q.Set("sort", filter.Sort)
		}
		if filter.Query != "" {
			q.Set("q", filter.Query)
		}
		if targetPage > 1 {
			q.Set("page", fmt.Sprintf("%d", targetPage))
		}
		encoded := q.Encode()
		if encoded == "" {
			return baseRoute
		}
		return baseRoute + "?" + encoded
	}

	prevHref := ""
	if page > 1 {
		prevHref = buildPageHref(page - 1)
	}
	nextHref := ""
	if page < totalPages {
		nextHref = buildPageHref(page + 1)
	}

	if isEN {
		return &SitesPageData{
			IsEN:               true,
			BaseRoute:          baseRoute,
			BreadcrumbAria:     "Breadcrumb",
			BreadcrumbHome:     "Home",
			BreadcrumbCurrent:  "Public Directory",
			H1:                 "Public AI Relay Ratio Directory",
			AnswerCapsule:      "Objective, verifiable multiplier records collected keyless from public Sub2API and New API endpoints on a 6-hour low-frequency schedule — strictly isolated from private accounts with zero subjective ratings.",
			MetaTotalBadge:     PluralizeInt64EN(list.TotalObserved, "Public Site", "Public Sites"),
			MetaZeroHikeBadge:  fmt.Sprintf("%d Zero-Hike (30d)", list.ZeroHikeCount),
			MetaCadenceBadge:   "6h Public Poll",
			MetaCanonicalNote:  "Canonical: /en/sites",
			HeroCTALabel:       "Check a Relay Keyless",
			HeroCTAHref:        homeHref + "#quick-check",
			NeutralTitle:       "Objective Neutrality Guarantee: ",
			NeutralBody:        "Featured partner is clearly labeled; all multipliers and 30-day traces are collected via automated probing with zero manual alteration. Official Verified badges strictly confirm domain ownership via DNS TXT and never hide historical price changes.",
			FilterAria:         "Filter and sort public relay directory",
			ProtoAllLabel:      "All Protocols",
			TagAllLabel:        "All Records",
			TagZeroHikeLabel:   "30d Zero Hike",
			TagChanged7dLabel:  "Changed (7d)",
			TagVerifiedLabel:   "Official Verified",
			SortAria:           "Sort order",
			SortLatestLabel:    "Sort by Latest Sample",
			SortObservedLabel:  "Sort by Observed Days",
			SortChangesLabel:   "Sort by 30d Changes",
			SortMedianAscLabel: "Sort by Median Ratio (Low → High)",
			SearchPlaceholder:  "Search relay domain…",
			SearchAria:         "Search relay domain",
			SearchSubmit:       "Filter",
			TableAria:          "Public relay ratio directory table",
			ColHost:            "Relay Host",
			ColProtocol:        "Protocol",
			ColGroups:          "Groups",
			ColRange:           "Ratio (Min–Med–Max)",
			ColObserved:        "Observed",
			ColChanges:         "30d Changes",
			ColUpdated:         "Updated",
			ColActions:         "Actions",
			DaysUnit:           "d",
			ViewProfileLabel:   "View",
			VisitSiteLabel:     "Visit site",
			RecheckLabel:       "Recheck",
			EmptyTitle:         "No matching public relays yet",
			EmptyBody:          "Try clearing active filters, or paste any public relay URL on the homepage with public snapshot enabled to add the first record.",
			EmptyCTALabel:      "Check a Relay Now",
			NoticeTitle:        "Indexing Hygiene & Takedown Appeals: ",
			NoticeBodyPrefix:   fmt.Sprintf("Newly observed sites with fewer than %s automatically carry noindex, follow to keep search indexes clean. Site operators can verify ownership or request compliant archive removal (HTTP 410 Gone) anytime via ", PluralizeEN(indexMinDays, "public day", "public days")),
			NoticeBodySuffix:   ".",
			AppealTriggerText:  "Dispute & Takedown Appeal",
			IndexMinDays:       indexMinDays,
			Filter:             filter,
			Total:              list.Total,
			Page:               page,
			TotalPages:         totalPages,
			PrevPageHref:       prevHref,
			NextPageHref:       nextHref,
			PrevPageLabel:      "Previous",
			NextPageLabel:      "Next",
			PageSummary:        fmt.Sprintf("Page %d of %d (%s)", page, totalPages, PluralizeInt64EN(list.Total, "site", "sites")),
			Rows:               rows,
		}
	}

	return &SitesPageData{
		IsEN:               false,
		BaseRoute:          baseRoute,
		BreadcrumbAria:     "面包屑导航",
		BreadcrumbHome:     "首页",
		BreadcrumbCurrent:  "公开观察榜",
		H1:                 "全网 AI 中转站倍率公开观察榜",
		AnswerCapsule:      "免 API Key 客观留痕公开观察池中的 Sub2API 与 New API 中转站倍率变化，每 6 小时低频巡检，与个人私域监控表完全隔离，绝不做主观打分或红黑榜排名。",
		MetaTotalBadge:     fmt.Sprintf("累计公开观测 %d 站", list.TotalObserved),
		MetaZeroHikeBadge:  fmt.Sprintf("30 天零涨价 %d 站", list.ZeroHikeCount),
		MetaCadenceBadge:   "每 6 小时低频巡检",
		MetaCanonicalNote:  "Canonical: /sites",
		HeroCTALabel:       "免 Key 试测并收录新站",
		HeroCTAHref:        homeHref + "#quick-check",
		NeutralTitle:       "客观中立声明：",
		NeutralBody:        "官方推荐合作站单独标注，所有倍率与 30 天留痕均来自真实自动探测，不做主观评分与数据美化；「官方自证公开」仅代表站长通过 DNS TXT 核验域名归属，不隐藏任何历史调价记录。",
		FilterAria:         "公开观察榜筛选与排序",
		ProtoAllLabel:      "全部协议",
		TagAllLabel:        "全部记录",
		TagZeroHikeLabel:   "30 天零涨价",
		TagChanged7dLabel:  "近 7 天有调价",
		TagVerifiedLabel:   "官方自证公开",
		SortAria:           "排序方式",
		SortLatestLabel:    "按最近更新排序",
		SortObservedLabel:  "按观测天数排序",
		SortChangesLabel:   "按 30 天调价次数排序",
		SortMedianAscLabel: "按中位倍率从低到高排序",
		SearchPlaceholder:  "搜索公开站域名…",
		SearchAria:         "按域名搜索",
		SearchSubmit:       "筛选",
		TableAria:          "公开观察站数据表",
		ColHost:            "站点域名",
		ColProtocol:        "协议",
		ColGroups:          "分组数",
		ColRange:           "倍率区间（低–中–高）",
		ColObserved:        "公开观测",
		ColChanges:         "30 天调价",
		ColUpdated:         "最近更新",
		ColActions:         "操作",
		DaysUnit:           "天",
		ViewProfileLabel:   "查看档案",
		VisitSiteLabel:     "直达官网",
		RecheckLabel:       "复测",
		EmptyTitle:         "暂无符合条件的公开观察站",
		EmptyBody:          "你可以重置筛选条件，或返回首页免登录试测任意合规公开中转站并勾选生成公开快照，立即沉淀公开档案。",
		EmptyCTALabel:      "去首页免 Key 试测",
		NoticeTitle:        "索引卫生与异议申诉机制：",
		NoticeBodyPrefix:   fmt.Sprintf("累计公开观测天数未满 %d 天的新收录站点自动标记 noindex, follow，满 %d 天或完成官方自证后自动进入搜索引擎 Sitemap。如您是站长并对收录信息有异议，可随时提交 ", indexMinDays, indexMinDays),
		NoticeBodySuffix:   "。",
		AppealTriggerText:  "异议与下架申诉",
		IndexMinDays:       indexMinDays,
		Filter:             filter,
		Total:              list.Total,
		Page:               page,
		TotalPages:         totalPages,
		PrevPageHref:       prevHref,
		NextPageHref:       nextHref,
		PrevPageLabel:      "上一页",
		NextPageLabel:      "下一页",
		PageSummary:        fmt.Sprintf("第 %d / %d 页（共 %d 家）", page, totalPages, list.Total),
		Rows:               rows,
	}
}

func formatChangeSummary(changes int, maxHikeBps int64, renames, removes int, isEN bool) (string, string) {
	if changes == 0 && renames == 0 && removes == 0 {
		if isEN {
			return "0 changes · Zero hike", "badge badge-down"
		}
		return "0 次 · 零涨价", "badge badge-down"
	}
	if maxHikeBps > 0 {
		if isEN {
			return fmt.Sprintf("%s · %s", PluralizeEN(changes, "change", "changes"), FormatDeltaBps(maxHikeBps)), "badge badge-up"
		}
		return fmt.Sprintf("%d 次 · %s", changes, FormatDeltaBps(maxHikeBps)), "badge badge-up"
	}
	if removes > 0 || renames > 0 {
		if isEN {
			return fmt.Sprintf("%s · %d rename/rm", PluralizeEN(changes, "change", "changes"), renames+removes), "badge badge-warn"
		}
		return fmt.Sprintf("%d 次 · 改名/下架 %d", changes, renames+removes), "badge badge-warn"
	}
	if isEN {
		return fmt.Sprintf("%s · No hike", PluralizeEN(changes, "change", "changes")), "badge badge-down"
	}
	return fmt.Sprintf("%d 次 · 仅回调", changes), "badge badge-down"
}

// SiteProfileGroupRow renders one group row inside /site/{host}
// (单站档案页全分组倍率表格单行视图模型)
type SiteProfileGroupRow struct {
	GroupKey      string
	Name          string
	PreviousName  string
	RatioStr      string
	RatioMicros   string
	ValClass      string
	DeltaText     string
	DeltaBadgeCls string
	Range30dText  string
	StatusLabel   string
	StatusClass   string
}

// SiteProfileEventRow renders one objective timeline item inside /site/{host}
// (单站档案页客观时间线单条视图模型)
type SiteProfileEventRow struct {
	TimeCST    string
	Title      string
	GroupLabel string
	Detail     string
	BadgeText  string
	BadgeClass string
}

// SiteProfilePageData drives templates/site_profile.html
// (单站倍率透明度档案页完整渲染数据)
type SiteProfilePageData struct {
	IsEN               bool
	Host               string
	Protocol           string
	ProtocolLabel      string
	RatioPath          string
	OfficialURL        string
	OfficialLinkRel    string
	BadgeLabel         string
	BadgeClass         string
	BreadcrumbAria     string
	BreadcrumbHome     string
	BreadcrumbSites    string
	SitesHref          string
	H1                 string
	AnswerCapsule      string
	IndexStatusBadge   string
	IndexStatusClass   string
	KeylessBadge       string
	UpdatedBadge       string
	RecheckBtnLabel    string
	ExportBtnLabel     string
	WatchBtnLabel      string
	WatchHref          string
	WatchAuthedHref    string
	WatchAuthedLabel   string
	LatestSnapshotHref string
	LatestSnapshotText string
	KPIGroupsLabel     string
	KPIGroupsVal       string
	KPIGroupsSub       string
	KPIRangeLabel      string
	KPIRangeVal        string
	KPIRangeSub        string
	KPIObservedLabel   string
	KPIObservedVal     string
	KPIObservedSub     string
	KPIChangesLabel    string
	KPIChangesVal      string
	KPIChangesClass    string
	KPIChangesSub      string
	GroupsHeading      string
	GroupsSub          string
	TableAria          string
	ColGroupName       string
	ColCurrentRatio    string
	ColDelta           string
	ColRange30d        string
	ColStatus          string
	PrevNamePrefix     string
	Groups             []SiteProfileGroupRow
	ChartHeading       string
	ChartSub           string
	ChartLegendCurve   string
	ChartLegendCutover string
	ChartEmptyText     string
	Chart              StepChartView
	EventsHeading      string
	EventsEmptyText    string
	Events             []SiteProfileEventRow
	AppealTitle        string
	AppealBodyPrefix   string
	AppealBodySuffix   string
	AppealBtnText      string
	ExportJSON         string
	OGImageURL         string
	CanonicalURL       string
}

func buildSiteProfilePageData(profile *PublicSiteProfile, meta SEOMeta, indexable bool, indexMinDays int, isEN bool) *SiteProfilePageData {
	site := profile.Site
	sitesHref := RouteSitesZH
	snapPrefix := "/r/"
	if isEN {
		sitesHref = RouteSitesEN
		snapPrefix = "/en/r/"
	}

	badgeLabel := ""
	badgeClass := ""
	officialRel := "noopener noreferrer"
	switch site.VerifiedBadge {
	case PublicBadgeOfficialVerified:
		badgeClass = "badge badge-verified"
		if isEN {
			badgeLabel = "Official Verified Public"
		} else {
			badgeLabel = "官方自证公开"
		}
	case PublicBadgeCommunitySponsor:
		badgeClass = "badge badge-partner"
		officialRel = "sponsored noopener noreferrer"
		if isEN {
			badgeLabel = "Featured Partner"
		} else {
			badgeLabel = "官方推荐"
		}
	}
	if site.IsFeaturedPartner && badgeLabel == "" {
		badgeClass = "badge badge-partner"
		officialRel = "sponsored noopener noreferrer"
		if isEN {
			badgeLabel = "Featured Partner"
		} else {
			badgeLabel = "官方推荐"
		}
	} else if site.IsFeaturedPartner {
		officialRel = "sponsored noopener noreferrer"
	}

	// Only expose OfficialURL when verified/partner and valid http(s) URL (仅合规徽章或官方推荐站展示安全外链)
	safeOfficialURL := ""
	if site.VerifiedBadge != PublicBadgeNone || site.IsFeaturedPartner {
		safeOfficialURL = SanitizeOfficialURL(site.OfficialURL)
	}

	groupRows := make([]SiteProfileGroupRow, 0, len(profile.Groups))
	for _, g := range profile.Groups {
		valCls := ""
		if g.RatioMicros >= ogHighRatioFloor {
			valCls = "is-up"
		} else if g.RatioMicros > 0 && g.RatioMicros <= ogLowRatioCeil {
			valCls = "is-ok"
		}

		deltaText := "0.0%"
		deltaCls := "badge"
		statusLbl := "正常观测"
		statusCls := "badge"
		if isEN {
			statusLbl = "Observed"
		}
		if g.HasDelta {
			if g.DeltaBps > 0 {
				deltaText = fmt.Sprintf("%s (+%d bps)", FormatDeltaBps(g.DeltaBps), g.DeltaBps)
				deltaCls = "badge badge-up"
				if isEN {
					statusLbl = "Recent Hike"
				} else {
					statusLbl = "近期上调"
				}
				statusCls = "badge badge-up"
			} else if g.DeltaBps < 0 {
				deltaText = fmt.Sprintf("%s (%d bps)", FormatDeltaBps(g.DeltaBps), g.DeltaBps)
				deltaCls = "badge badge-down"
				if isEN {
					statusLbl = "Recent Drop"
				} else {
					statusLbl = "近期下调"
				}
				statusCls = "badge badge-down"
			} else {
				if isEN {
					deltaText = "0.0% Flat"
					statusLbl = "Stable"
				} else {
					deltaText = "0.0% 持平"
					statusLbl = "稳定"
				}
				statusCls = "badge badge-down"
			}
		}

		min30 := g.MinRatioMicros30d
		max30 := g.MaxRatioMicros30d
		if min30 <= 0 {
			min30 = g.RatioMicros
		}
		if max30 <= 0 {
			max30 = g.RatioMicros
		}
		groupRows = append(groupRows, SiteProfileGroupRow{
			GroupKey:      g.GroupKey,
			Name:          g.Name,
			PreviousName:  g.PreviousName,
			RatioStr:      FormatRatioMicros(g.RatioMicros),
			RatioMicros:   FormatInt64Grouped(g.RatioMicros),
			ValClass:      valCls,
			DeltaText:     deltaText,
			DeltaBadgeCls: deltaCls,
			Range30dText:  fmt.Sprintf("%s / %s", FormatRatioMicros(min30), FormatRatioMicros(max30)),
			StatusLabel:   statusLbl,
			StatusClass:   statusCls,
		})
	}

	eventRows := make([]SiteProfileEventRow, 0, len(profile.Events))
	for _, ev := range profile.Events {
		var (
			title      string
			detail     string
			bText      string
			bClass     string
			groupLabel = ev.GroupName
		)
		if groupLabel == "" {
			groupLabel = ev.GroupKey
		}
		switch ev.Kind {
		case "hike":
			if isEN {
				title = "Multiplier Increased"
				detail = fmt.Sprintf("Changed from %s (%s) to %s (%s)", FormatRatioMicros(ev.BeforeMicros), FormatInt64Grouped(ev.BeforeMicros), FormatRatioMicros(ev.AfterMicros), FormatInt64Grouped(ev.AfterMicros))
			} else {
				title = "分组倍率上调"
				detail = fmt.Sprintf("由 %s (%s) 变更为 %s (%s)", FormatRatioMicros(ev.BeforeMicros), FormatInt64Grouped(ev.BeforeMicros), FormatRatioMicros(ev.AfterMicros), FormatInt64Grouped(ev.AfterMicros))
			}
			bText = FormatDeltaBps(ev.DeltaBps)
			bClass = "badge badge-up"
		case "drop":
			if isEN {
				title = "Multiplier Decreased"
				detail = fmt.Sprintf("Changed from %s (%s) to %s (%s)", FormatRatioMicros(ev.BeforeMicros), FormatInt64Grouped(ev.BeforeMicros), FormatRatioMicros(ev.AfterMicros), FormatInt64Grouped(ev.AfterMicros))
			} else {
				title = "分组倍率下调"
				detail = fmt.Sprintf("由 %s (%s) 变更为 %s (%s)", FormatRatioMicros(ev.BeforeMicros), FormatInt64Grouped(ev.BeforeMicros), FormatRatioMicros(ev.AfterMicros), FormatInt64Grouped(ev.AfterMicros))
			}
			bText = FormatDeltaBps(ev.DeltaBps)
			bClass = "badge badge-down"
		case "rename":
			if isEN {
				title = "Group Renamed"
				detail = fmt.Sprintf("Upstream name changed from %s to %s", ev.PreviousName, ev.GroupName)
				bText = "Renamed"
			} else {
				title = "分组名称变更"
				detail = fmt.Sprintf("上游名称由 %s 更改为 %s", ev.PreviousName, ev.GroupName)
				bText = "分组改名"
			}
			bClass = "badge badge-warn"
		case "remove":
			if isEN {
				title = "Group Removed"
				detail = fmt.Sprintf("Group %s was no longer present in public endpoint", groupLabel)
				bText = "Removed"
			} else {
				title = "分组已下架"
				detail = fmt.Sprintf("分组 %s 从公开倍率接口中消失", groupLabel)
				bText = "分组下架"
			}
			bClass = "badge badge-warn"
		default:
			if isEN {
				title = "Observed Change"
				detail = fmt.Sprintf("%s updated to %s", groupLabel, FormatRatioMicros(ev.AfterMicros))
				bText = "Updated"
			} else {
				title = "公开倍率变更"
				detail = fmt.Sprintf("%s 更新为 %s", groupLabel, FormatRatioMicros(ev.AfterMicros))
				bText = "变更"
			}
			bClass = "badge"
		}
		eventRows = append(eventRows, SiteProfileEventRow{
			TimeCST:    FormatCST(ev.EventTime),
			Title:      title,
			GroupLabel: groupLabel,
			Detail:     detail,
			BadgeText:  bText,
			BadgeClass: bClass,
		})
	}

	watchParams := url.Values{}
	watchParams.Set("host", site.Host)
	if site.Protocol != "" {
		watchParams.Set("protocol", site.Protocol)
	}
	if site.RatioPath != "" {
		watchParams.Set("ratio_path", site.RatioPath)
	}
	watchHref := "/register?" + watchParams.Encode()

	authedWatchParams := url.Values{}
	authedWatchParams.Set("prefill_host", site.Host)
	if site.Protocol != "" {
		authedWatchParams.Set("prefill_protocol", site.Protocol)
	}
	if site.RatioPath != "" {
		authedWatchParams.Set("prefill_path", site.RatioPath)
	}
	watchAuthedHref := "/app?" + authedWatchParams.Encode()

	latestSnapHref := ""
	latestSnapText := ""
	if site.LatestSnapshotID != "" {
		latestSnapHref = snapPrefix + url.PathEscape(site.LatestSnapshotID)
		if isEN {
			latestSnapText = fmt.Sprintf("View latest snapshot /r/%s", site.LatestSnapshotID)
		} else {
			latestSnapText = fmt.Sprintf("查看最新永久快照 /r/%s", site.LatestSnapshotID)
		}
	}

	chart := BuildStepChartView(site.Host, profile.DailyPoints, isEN)
	rangeVal := fmt.Sprintf("%s – %s", FormatRatioMicros(site.MinRatioMicros), FormatRatioMicros(site.MaxRatioMicros))
	changesCls := "is-ok"
	if site.MaxHikeBps30d > 0 {
		changesCls = "is-up"
	}

	exportJSON := marshalShareCardPayload(site.Host, site.Protocol, site.RatioPath, FormatCST(site.LastOKAt), meta.Canonical, profile.Groups)

	if isEN {
		idxBadge := fmt.Sprintf("Indexed · %s", PluralizeEN(site.ObservedDays, "Observed Day", "Observed Days"))
		idxCls := "badge badge-down"
		if !indexable {
			idxBadge = fmt.Sprintf("New Site (<%dd · noindex)", indexMinDays)
			idxCls = "badge badge-warn"
		}
		chgVal := "0 · Zero hike"
		if site.Changes30d > 0 {
			if site.MaxHikeBps30d > 0 {
				chgVal = fmt.Sprintf("%d · %s", site.Changes30d, FormatDeltaBps(site.MaxHikeBps30d))
			} else {
				chgVal = fmt.Sprintf("%d · No hike", site.Changes30d)
			}
		}
		return &SiteProfilePageData{
			IsEN:               true,
			Host:               site.Host,
			Protocol:           site.Protocol,
			ProtocolLabel:      FormatProtocolDisplay(site.Protocol),
			RatioPath:          site.RatioPath,
			OfficialURL:        safeOfficialURL,
			OfficialLinkRel:    officialRel,
			BadgeLabel:         badgeLabel,
			BadgeClass:         badgeClass,
			BreadcrumbAria:     "Breadcrumb",
			BreadcrumbHome:     "Home",
			BreadcrumbSites:    "Public Directory",
			SitesHref:          sitesHref,
			H1:                 fmt.Sprintf("%s Multiplier Transparency Archive", site.Host),
			AnswerCapsule:      fmt.Sprintf("Objective keyless archive from public endpoint %s: %s (%s), %s, %s in the past 30 days.", site.RatioPath, PluralizeEN(site.GroupCount, "public group", "public groups"), rangeVal, PluralizeEN(site.ObservedDays, "observed day", "observed days"), PluralizeEN(site.Changes30d, "recorded change", "recorded changes")),
			IndexStatusBadge:   idxBadge,
			IndexStatusClass:   idxCls,
			KeylessBadge:       "Zero API Key Verified",
			UpdatedBadge:       "Updated " + FormatCST(site.LastOKAt),
			RecheckBtnLabel:    "Recheck Now",
			ExportBtnLabel:     "Download Share Card",
			WatchBtnLabel:      "Add to 5-Min Watchlist",
			WatchHref:          watchHref,
			WatchAuthedHref:    watchAuthedHref,
			WatchAuthedLabel:   "Open Console & Watch",
			LatestSnapshotHref: latestSnapHref,
			LatestSnapshotText: latestSnapText,
			KPIGroupsLabel:     "Public Groups",
			KPIGroupsVal:       fmt.Sprintf("%d", site.GroupCount),
			KPIGroupsSub:       "Read directly from public endpoint",
			KPIRangeLabel:      fmt.Sprintf("Multiplier Range (Med %s)", FormatRatioMicros(site.MedianRatioMicros)),
			KPIRangeVal:        rangeVal,
			KPIRangeSub:        "Exact int64 micro-ratio math",
			KPIObservedLabel:   "Observed Days (30d)",
			KPIObservedVal:     PluralizeEN(site.ObservedDays, "day", "days"),
			KPIObservedSub:     "6h automated public polling",
			KPIChangesLabel:    "30d Changes / Max Hike",
			KPIChangesVal:      chgVal,
			KPIChangesClass:    changesCls,
			KPIChangesSub:      fmt.Sprintf("%s · %s", PluralizeEN(site.RenameCount30d, "rename", "renames"), PluralizeEN(site.RemoveCount30d, "removal", "removals")),
			GroupsHeading:      "Current Public Group Multipliers",
			GroupsSub:          "All values are stored as exact int64 micro-ratios (1.00× = 1,000,000) and compared against Asia/Shanghai daily baselines.",
			TableAria:          "Public group multiplier table",
			ColGroupName:       "Group Name",
			ColCurrentRatio:    "Current Ratio",
			ColDelta:           "Daily Delta",
			ColRange30d:        "30d Min / Max",
			ColStatus:          "Status",
			PrevNamePrefix:     "was ",
			Groups:             groupRows,
			ChartHeading:       "30-Day Genuine Public Observation Curve",
			ChartSub:           "Plots real observation days only — zero synthetic pre-onboarding points.",
			ChartLegendCurve:   "Daily median public ratio",
			ChartLegendCutover: "Cutover at Asia/Shanghai 00:00 CST",
			ChartEmptyText:     "Historical curve will appear after the first daily public snapshot is recorded.",
			Chart:              chart,
			EventsHeading:      "Objective Price Change, Rename & Removal Timeline",
			EventsEmptyText:    "No multiplier hikes, drops, renames, or removals recorded during the observation window.",
			Events:             eventRows,
			AppealTitle:        "Transparency Boundary & Operator Appeal: ",
			AppealBodyPrefix:   fmt.Sprintf("This page mirrors public endpoint responses for %s with zero subjective ratings. Click Recheck Now if data looks stale, or if you operate this domain and wish to verify ownership or request compliant takedown (HTTP 410 Gone), ", site.Host),
			AppealBodySuffix:   ".",
			AppealBtnText:      "submit an appeal",
			ExportJSON:         exportJSON,
			OGImageURL:         meta.OGImage,
			CanonicalURL:       meta.Canonical,
		}
	}

	idxBadge := fmt.Sprintf("已入索引 · %d 天公开观测", site.ObservedDays)
	idxCls := "badge badge-down"
	if !indexable {
		idxBadge = fmt.Sprintf("新收录（未满 %d 天 · noindex）", indexMinDays)
		idxCls = "badge badge-warn"
	}
	chgVal := "0 次 · 零涨价"
	if site.Changes30d > 0 {
		if site.MaxHikeBps30d > 0 {
			chgVal = fmt.Sprintf("%d 次 · %s", site.Changes30d, FormatDeltaBps(site.MaxHikeBps30d))
		} else {
			chgVal = fmt.Sprintf("%d 次 · 仅回调", site.Changes30d)
		}
	}
	return &SiteProfilePageData{
		IsEN:               false,
		Host:               site.Host,
		Protocol:           site.Protocol,
		ProtocolLabel:      FormatProtocolDisplay(site.Protocol),
		RatioPath:          site.RatioPath,
		OfficialURL:        safeOfficialURL,
		OfficialLinkRel:    officialRel,
		BadgeLabel:         badgeLabel,
		BadgeClass:         badgeClass,
		BreadcrumbAria:     "面包屑导航",
		BreadcrumbHome:     "首页",
		BreadcrumbSites:    "公开观察榜",
		SitesHref:          sitesHref,
		H1:                 fmt.Sprintf("%s 倍率透明度档案", site.Host),
		AnswerCapsule:      fmt.Sprintf("基于公开接口 %s 的客观留痕：当前共 %d 个公开分组，倍率区间 %s，累计公开观测 %d 天，近 30 天记录 %d 次变动。", site.RatioPath, site.GroupCount, rangeVal, site.ObservedDays, site.Changes30d),
		IndexStatusBadge:   idxBadge,
		IndexStatusClass:   idxCls,
		KeylessBadge:       "零 API Key 验证",
		UpdatedBadge:       "更新于 " + FormatCST(site.LastOKAt),
		RecheckBtnLabel:    "立即复测",
		ExportBtnLabel:     "下载分享卡片",
		WatchBtnLabel:      "加入我的 5 分钟监控",
		WatchHref:          watchHref,
		WatchAuthedHref:    watchAuthedHref,
		WatchAuthedLabel:   "前往控制台监控",
		LatestSnapshotHref: latestSnapHref,
		LatestSnapshotText: latestSnapText,
		KPIGroupsLabel:     "当前公开分组数",
		KPIGroupsVal:       fmt.Sprintf("%d 个", site.GroupCount),
		KPIGroupsSub:       "全部来自公开倍率接口",
		KPIRangeLabel:      fmt.Sprintf("微倍率区间（中位 %s）", FormatRatioMicros(site.MedianRatioMicros)),
		KPIRangeVal:        rangeVal,
		KPIRangeSub:        "int64 微倍率精确核算",
		KPIObservedLabel:   "累计公开观测天数",
		KPIObservedVal:     fmt.Sprintf("%d 天", site.ObservedDays),
		KPIObservedSub:     "每 6 小时自动低频巡检留痕",
		KPIChangesLabel:    "30 天调价 / 最大涨幅",
		KPIChangesVal:      chgVal,
		KPIChangesClass:    changesCls,
		KPIChangesSub:      fmt.Sprintf("另记录 %d 次改名 · %d 次下架", site.RenameCount30d, site.RemoveCount30d),
		GroupsHeading:      "全分组当前倍率明细",
		GroupsSub:          "全部数值以整数微倍率（1.00× = 1,000,000）存储并对比北京时间日级基线。",
		TableAria:          "单站全分组倍率表",
		ColGroupName:       "分组名称",
		ColCurrentRatio:    "当前倍率",
		ColDelta:           "日涨跌",
		ColRange30d:        "近 30 天最低 / 最高",
		ColStatus:          "客观状态",
		PrevNamePrefix:     "曾用名 ",
		Groups:             groupRows,
		ChartHeading:       "近 30 天公开观测倍率阶梯走势",
		ChartSub:           "仅绘制真实公开观测日数据，绝不伪造接入前数据点。",
		ChartLegendCurve:   "日级公开观测中位倍率",
		ChartLegendCutover: "按北京时间 Asia/Shanghai 00:00 切日",
		ChartEmptyText:     "首日公开快照落库后，将自动绘制连续观测阶梯曲线。",
		Chart:              chart,
		EventsHeading:      "客观调价与改名 / 下架事件时间线",
		EventsEmptyText:    "当前观测窗口内未记录到分组涨跌、改名或下架事件。",
		Events:             eventRows,
		AppealTitle:        "数据透明边界与申诉通道：",
		AppealBodyPrefix:   fmt.Sprintf("本档案仅记录 %s 公开接口返回结果，绝不包含任何主观评价。如数据与当前最新定价存在延迟，请点击顶部「立即复测」；如您是站长并希望申请官方自证徽章或合规下架（软屏蔽后返回 HTTP 410 并移出 Sitemap），请 ", site.Host),
		AppealBodySuffix:   "。",
		AppealBtnText:      "提交工单申诉",
		ExportJSON:         exportJSON,
		OGImageURL:         meta.OGImage,
		CanonicalURL:       meta.Canonical,
	}
}

// SnapshotGroupRow renders one immutable group line in /r/{id}
// (单次查价永久快照页的单个分组行)
type SnapshotGroupRow struct {
	GroupKey    string
	Name        string
	RatioMicros string
	RatioStr    string
	ValClass    string
}

// SnapshotPageData drives templates/snapshot.html
// (单次免 Key 查价永久快照页完整渲染数据)
type SnapshotPageData struct {
	IsEN              bool
	ShortID           string
	Host              string
	Protocol          string
	ProtocolLabel     string
	RatioPath         string
	ProbedAtCST       string
	GroupCount        int
	RangeText         string
	BreadcrumbAria    string
	BreadcrumbHome    string
	BreadcrumbSnap    string
	H1Prefix          string
	AnswerCapsule     string
	ShortLinkBadge    string
	StatusBadge       string
	StatusBadgeClass  string
	OGPathBadge       string
	CopyLinkLabel     string
	ExportCardLabel   string
	CanonicalURL      string
	ShortDisplayURL   string
	OGImageURL        string
	CardStageHeading  string
	CardStageSub      string
	CardDownloadLabel string
	CardBrandText     string
	CardStampText     string
	CardFootSummary   string
	PreviewCards      []SnapshotGroupRow
	TableHeading      string
	TableAria         string
	ColGroupName      string
	ColGroupKey       string
	ColMicros         string
	ColDisplayRatio   string
	Groups            []SnapshotGroupRow
	CTATitle          string
	CTASub            string
	ProfileHref       string
	ProfileBtnLabel   string
	WatchHref         string
	WatchBtnLabel     string
	WatchAuthedHref   string
	WatchAuthedLabel  string
	ExportJSON        string
}

func buildSnapshotPageData(snap *PublicSnapshotDetail, meta SEOMeta, isEN bool) *SnapshotPageData {
	profileHref := "/site/" + url.PathEscape(snap.Host)
	if isEN {
		profileHref = "/en/site/" + url.PathEscape(snap.Host)
	}
	watchParams := url.Values{}
	watchParams.Set("host", snap.Host)
	if snap.Protocol != "" {
		watchParams.Set("protocol", snap.Protocol)
	}
	if snap.RatioPath != "" {
		watchParams.Set("ratio_path", snap.RatioPath)
	}
	watchHref := "/register?" + watchParams.Encode()

	authedWatchParams := url.Values{}
	authedWatchParams.Set("prefill_host", snap.Host)
	if snap.Protocol != "" {
		authedWatchParams.Set("prefill_protocol", snap.Protocol)
	}
	if snap.RatioPath != "" {
		authedWatchParams.Set("prefill_path", snap.RatioPath)
	}
	watchAuthedHref := "/app?" + authedWatchParams.Encode()

	rows := make([]SnapshotGroupRow, 0, len(snap.Groups))
	for _, g := range snap.Groups {
		valCls := ""
		if g.RatioMicros >= ogHighRatioFloor {
			valCls = "is-up"
		} else if g.RatioMicros > 0 && g.RatioMicros <= ogLowRatioCeil {
			valCls = "is-ok"
		}
		name := g.Name
		if name == "" {
			name = g.GroupKey
		}
		rows = append(rows, SnapshotGroupRow{
			GroupKey:    g.GroupKey,
			Name:        name,
			RatioMicros: FormatInt64Grouped(g.RatioMicros),
			RatioStr:    FormatRatioMicros(g.RatioMicros),
			ValClass:    valCls,
		})
	}
	preview := rows
	if len(preview) > 4 {
		preview = preview[:4]
	}

	probedCST := FormatCST(snap.ProbedAt)
	rangeText := fmt.Sprintf("%s – %s", FormatRatioMicros(snap.MinRatioMicros), FormatRatioMicros(snap.MaxRatioMicros))
	shortDisplay := stripURLScheme(meta.Canonical)
	exportJSON := marshalShareCardPayload(snap.Host, snap.Protocol, snap.RatioPath, probedCST, meta.Canonical, snap.Groups)

	if isEN {
		statusBadge := fmt.Sprintf("Verified · %s", PluralizeEN(snap.GroupCount, "Group", "Groups"))
		statusCls := "badge badge-down"
		if snap.Status != PublicSnapshotStatusSuccess || snap.GroupCount < 1 {
			statusBadge = "Empty / Unindexed"
			statusCls = "badge badge-warn"
		}
		return &SnapshotPageData{
			IsEN:              true,
			ShortID:           snap.ShortID,
			Host:              snap.Host,
			Protocol:          snap.Protocol,
			ProtocolLabel:     FormatProtocolDisplay(snap.Protocol),
			RatioPath:         snap.RatioPath,
			ProbedAtCST:       probedCST,
			GroupCount:        snap.GroupCount,
			RangeText:         rangeText,
			BreadcrumbAria:    "Breadcrumb",
			BreadcrumbHome:    "Home",
			BreadcrumbSnap:    "Snapshots",
			H1Prefix:          "Public Ratio Snapshot · ",
			AnswerCapsule:     fmt.Sprintf("Immutable keyless multiplier record sampled at %s from public endpoint %s — zero API keys collected, ready to cite or share.", probedCST, snap.RatioPath),
			ShortLinkBadge:    "Permalink /en/r/" + snap.ShortID,
			StatusBadge:       statusBadge,
			StatusBadgeClass:  statusCls,
			OGPathBadge:       "OG PNG /og/r/" + snap.ShortID + ".png",
			CopyLinkLabel:     "Copy Permalink",
			ExportCardLabel:   "Export 2x Share PNG",
			CanonicalURL:      meta.Canonical,
			ShortDisplayURL:   shortDisplay,
			OGImageURL:        meta.OGImage,
			CardStageHeading:  "Share Card & Social OG Preview (1200×630)",
			CardStageSub:      fmt.Sprintf("Server-rendered in pure Go at /og/r/%s.png (zero CGO), plus instant 2x watermarked PNG export via browser Canvas.", snap.ShortID),
			CardDownloadLabel: "Download 2x PNG",
			CardBrandText:     "RatioWatch · Public Ratio Snapshot",
			CardStampText:     "Zero API Key Verified",
			CardFootSummary:   fmt.Sprintf("%s · Range %s · Objective MIT Open Source", PluralizeEN(snap.GroupCount, "public group", "public groups"), rangeText),
			PreviewCards:      preview,
			TableHeading:      "Full Group Multipliers at Sample Time (Immutable)",
			TableAria:         "Snapshot group multipliers table",
			ColGroupName:      "Group Name",
			ColGroupKey:       "Group Key",
			ColMicros:         "Raw Micro-Ratio (int64)",
			ColDisplayRatio:   "Display Ratio",
			Groups:            rows,
			CTATitle:          "Want continuous alerts if this relay quietly raises multipliers?",
			CTASub:            "Inspect the 30-day public archive or register free for private 5-minute baseline diffs and upper-threshold webhooks.",
			ProfileHref:       profileHref,
			ProfileBtnLabel:   "View 30-Day Site Archive",
			WatchHref:         watchHref,
			WatchBtnLabel:     "Enable 5-Min Private Alerts",
			WatchAuthedHref:   watchAuthedHref,
			WatchAuthedLabel:  "Open Console & Watch",
			ExportJSON:        exportJSON,
		}
	}

	statusBadge := fmt.Sprintf("成功采样 · %d 个分组", snap.GroupCount)
	statusCls := "badge badge-down"
	if snap.Status != PublicSnapshotStatusSuccess || snap.GroupCount < 1 {
		statusBadge = "空结果 · 不入索引"
		statusCls = "badge badge-warn"
	}
	return &SnapshotPageData{
		IsEN:              false,
		ShortID:           snap.ShortID,
		Host:              snap.Host,
		Protocol:          snap.Protocol,
		ProtocolLabel:     FormatProtocolDisplay(snap.Protocol),
		RatioPath:         snap.RatioPath,
		ProbedAtCST:       probedCST,
		GroupCount:        snap.GroupCount,
		RangeText:         rangeText,
		BreadcrumbAria:    "面包屑导航",
		BreadcrumbHome:    "首页",
		BreadcrumbSnap:    "查价快照",
		H1Prefix:          "公开查价快照 · ",
		AnswerCapsule:     fmt.Sprintf("本页为 %s 通过公开接口 %s 实时采样并固化的不可变查价记录，全程零 API Key，适合在技术社区或群聊中作为客观价格凭证分享。", probedCST, snap.RatioPath),
		ShortLinkBadge:    "永久链接 /r/" + snap.ShortID,
		StatusBadge:       statusBadge,
		StatusBadgeClass:  statusCls,
		OGPathBadge:       "OG 卡片 /og/r/" + snap.ShortID + ".png",
		CopyLinkLabel:     "复制永久链接",
		ExportCardLabel:   "导出 2x 高清分享图",
		CanonicalURL:      meta.Canonical,
		ShortDisplayURL:   shortDisplay,
		OGImageURL:        meta.OGImage,
		CardStageHeading:  "分享卡片 / 社交 OG 预览图（1200×630 比例）",
		CardStageSub:      fmt.Sprintf("服务端纯 Go 生成 /og/r/%s.png（零 CGO/外部进程），前端支持 Canvas 一键导出 2x 带水印高清 PNG。", snap.ShortID),
		CardDownloadLabel: "一键生成并下载 PNG",
		CardBrandText:     "倍率监控服务 RatioWatch · 公开查价快照",
		CardStampText:     "零 API Key 公开接口验证",
		CardFootSummary:   fmt.Sprintf("共 %d 个公开分组 · 倍率区间 %s · 客观留痕 · MIT 开源", snap.GroupCount, rangeText),
		PreviewCards:      preview,
		TableHeading:      "采样时刻全部分组明细（不可变快照）",
		TableAria:         "快照全部分组倍率明细",
		ColGroupName:      "分组名",
		ColGroupKey:       "分组标识键",
		ColMicros:         "微倍率原值（int64）",
		ColDisplayRatio:   "展示倍率",
		Groups:            rows,
		CTATitle:          "想持续盯住这家站有没有悄悄涨价？",
		CTASub:            "可先浏览该站近 30 天公开历史档案，或免费注册开启每 5 分钟私有上限阈值告警。",
		ProfileHref:       profileHref,
		ProfileBtnLabel:   "查看 30 天历史档案",
		WatchHref:         watchHref,
		WatchBtnLabel:     "注册开启 5 分钟自动告警",
		WatchAuthedHref:   watchAuthedHref,
		WatchAuthedLabel:  "前往控制台开启监控",
		ExportJSON:        exportJSON,
	}
}

// CompareRow defines one objective comparison dimension between Veridrop and RatioWatch
// (Veridrop 与 RatioWatch 客观维度对照单行)
type CompareRow struct {
	Dimension      string
	VeridropText   string
	VeridropBadge  string
	VeridropClass  string
	RatioWatchText string
	RWBadge        string
	RWClass        string
}

// CompareStep describes one step in the 2-step relay selection workflow
// (先验真假、再盯倍率两步选站工作流单步卡片)
type CompareStep struct {
	Badge       string
	Title       string
	Description string
	Highlight   bool
}

// CompareContent drives templates/compare.html for /compare/veridrop-vs-ratiowatch and /en/...
// (Veridrop vs RatioWatch 互补对比页完整静态双语内容)
type CompareContent struct {
	BreadcrumbAria    string
	BreadcrumbHome    string
	BreadcrumbGroup   string
	BreadcrumbCurrent string
	H1                string
	AnswerCapsule     string
	MetaBadges        []BadgeItem
	TableHeading      string
	TableAria         string
	ColDimension      string
	ColVeridrop       string
	ColRatioWatch     string
	Rows              []CompareRow
	WorkflowHeading   string
	WorkflowLead      string
	Steps             []CompareStep
	FAQHeading        string
	FAQLead           string
	FAQs              []FAQItem
	CTATitle          string
	CTASub            string
	PrimaryCTALabel   string
	PrimaryCTAHref    string
	SecondaryCTALabel string
	SecondaryCTAHref  string
}

var compareContentZH = CompareContent{
	BreadcrumbAria:    "面包屑导航",
	BreadcrumbHome:    "首页",
	BreadcrumbGroup:   "生态对比",
	BreadcrumbCurrent: "Veridrop vs RatioWatch",
	H1:                "Veridrop vs RatioWatch：模型验真与倍率留痕如何互补？",
	AnswerCapsule:     "选购与长期使用 AI API 中转站面临两类独立风险：「模型是不是真的 / 有没有掺水」与「倍率是不是透明 / 有没有暗中涨价」。Veridrop 专注前者（需提供 API Key 实测推理），倍率监控服务 RatioWatch 专注后者（零 API Key 持续追踪公开倍率），两者天然构成上下游互补工作流。",
	MetaBadges: []BadgeItem{
		{Label: "客观互补 · 非替代竞争", Class: "badge-down"},
		{Label: "先验真假 · 再盯倍率", Class: "badge-pri"},
		{Label: "零 API Key 价格留痕"},
	},
	TableHeading:  "核心维度客观对照表",
	TableAria:     "Veridrop 与 RatioWatch 维度对照表",
	ColDimension:  "对比维度",
	ColVeridrop:   "Veridrop（模型验真）",
	ColRatioWatch: "倍率监控服务 RatioWatch（倍率留痕）",
	Rows: []CompareRow{
		{
			Dimension:      "解决的核心问题",
			VeridropText:   "验证中转站返回的模型真伪、是否存在降智或掺水",
			RatioWatchText: "追踪 Sub2API / New API 分组倍率是否暗中涨价、改名或下架",
		},
		{
			Dimension:      "是否需要 API Key",
			VeridropBadge:  "需要提供 API Key",
			VeridropClass:  "badge badge-warn",
			VeridropText:   "（发起真实推理探针）",
			RWBadge:        "零 API Key / 零 Token",
			RWClass:        "badge badge-down",
			RatioWatchText: "（只填公开网址）",
		},
		{
			Dimension:      "检测与记录维度",
			VeridropText:   "响应指纹、推理能力基准、首字延迟与可用性",
			RatioWatchText: "整数微倍率（int64）、日级基线涨跌（bps）、单分组上限阈值、改名/下架留痕",
		},
		{
			Dimension:      "时效性与通知",
			VeridropText:   "按需发起单次或定期推理探针检测",
			RatioWatchText: "私域每 5 分钟覆盖刷价并推企微/钉钉/Telegram；公开池每 6 小时低频留痕",
		},
		{
			Dimension:      "沉淀的公开资产",
			VeridropText:   "模型真伪检测报告与公开分享链接",
			RatioWatchText: "永久查价快照 /r/{id}、30 天单站透明度档案 /site/{host}、月度调价观察报告 /reports",
		},
		{
			Dimension:      "开源协议与部署",
			VeridropText:   "在线检测平台形态",
			RatioWatchText: "MIT 完全开源，Go 单二进制 + Docker Compose / Kubernetes 2 分钟私有自托管",
		},
	},
	WorkflowHeading: "推荐两步选站工作流：先验真假，再盯倍率",
	WorkflowLead:    "模型真伪与计费倍率彼此独立——一家真模型中转站也可能在热门时段悄悄调高分组倍率，组合使用能同时守住质量与预算。",
	Steps: []CompareStep{
		{
			Badge:       "第 1 步 · 入手前验真假",
			Title:       "先用 Veridrop 检测模型是否掺水",
			Description: "准备大额充值前，先申请一枚小额测试 Key 通过 Veridrop 核验主力模型（如 Claude / GPT）的推理真实性与稳定性，确认底层通道可靠。",
			Highlight:   false,
		},
		{
			Badge:       "第 2 步 · 使用中盯倍率",
			Title:       "再用 RatioWatch 零 Key 盯紧长期价格",
			Description: "无需交出任何 API Key，先在倍率监控服务 RatioWatch 查该站近 30 天公开档案，再加入私域 5 分钟监控并设好上限阈值，一旦暗中涨价或改名下架秒级告警。",
			Highlight:   true,
		},
	},
	FAQHeading: "关于 Veridrop 与 RatioWatch 配合使用的常见问题",
	FAQLead:    "直接说明两者的能力边界、零 Key 隐私原则与适用场景。",
	FAQs: []FAQItem{
		{
			Question: "RatioWatch 能像 Veridrop 一样检测中转站有没有给模型掺水或降智吗？",
			Answer:   "不能，也不计划加入该功能。检测模型真伪必须携带用户 API Key 发起真实对话推理，而倍率监控服务 RatioWatch 坚守「零 API Key、零 Token、零推理代理」的安全边界，专注把公开分组倍率追踪、永久快照、改名续链与多渠道阈值告警做到极致。",
		},
		{
			Question: "既然已经用 Veridrop 验过模型是真的，为什么还需要 RatioWatch？",
			Answer:   "模型真实只代表底层没有掺水，并不保证价格长期不变。很多中转站会在大促后或高负载期将主力分组从 1.00× 上调至 1.50×，或重命名分组导致用户无感知多花钱。RatioWatch 每 5 分钟自动比对昨日基线并在突破心理上限时立即告警。",
		},
		{
			Question: "RatioWatch 的公开档案和查价快照会泄露我的私有中转站或 Key 吗？",
			Answer:   "绝不会。登录用户在控制台添加的私有监控站点（monitored_sites）与公开观察池物理分表隔离，永不自动公开；首页试测也仅在访客明确勾选「生成可分享公开快照」时才落库，且全程不接收任何 API Key。",
		},
	},
	CTATitle:          "立即免 Key 查询任意中转站倍率，或浏览公开观察榜",
	CTASub:            "无需 API Key，无需注册即可生成永久分享快照，并对比该站近 30 天公开历史走势。",
	PrimaryCTALabel:   "去首页免 Key 试测",
	PrimaryCTAHref:    RouteHomeZH + "#quick-check",
	SecondaryCTALabel: "浏览公开观察榜",
	SecondaryCTAHref:  RouteSitesZH,
}

var compareContentEN = CompareContent{
	BreadcrumbAria:    "Breadcrumb",
	BreadcrumbHome:    "Home",
	BreadcrumbGroup:   "Ecosystem Comparison",
	BreadcrumbCurrent: "Veridrop vs RatioWatch",
	H1:                "Veridrop vs RatioWatch: Model Verification & Keyless Ratio Tracking",
	AnswerCapsule:     "Evaluating an AI API relay involves two separate risks: whether the models are genuine (not downgraded) and whether billing multipliers stay transparent over time. Veridrop tests model authenticity using an API key, while RatioWatch tracks public Sub2API and New API group multipliers with zero API keys — forming a natural two-step workflow.",
	MetaBadges: []BadgeItem{
		{Label: "Complementary Tools", Class: "badge-down"},
		{Label: "Verify Quality, Then Track Price", Class: "badge-pri"},
		{Label: "Zero API Key Price Records"},
	},
	TableHeading:  "Objective Side-by-Side Comparison",
	TableAria:     "Veridrop vs RatioWatch comparison table",
	ColDimension:  "Dimension",
	ColVeridrop:   "Veridrop (Model Verification)",
	ColRatioWatch: "RatioWatch (Keyless Ratio Archive)",
	Rows: []CompareRow{
		{
			Dimension:      "Primary Problem Solved",
			VeridropText:   "Verifies whether a relay serves genuine models without silent downgrading",
			RatioWatchText: "Tracks whether Sub2API / New API group multipliers silently hike, rename, or disappear",
		},
		{
			Dimension:      "API Key Required?",
			VeridropBadge:  "API Key Required",
			VeridropClass:  "badge badge-warn",
			VeridropText:   " (sends live inference probes)",
			RWBadge:        "Zero API Key / Zero Token",
			RWClass:        "badge badge-down",
			RatioWatchText: " (public domain URL only)",
		},
		{
			Dimension:      "Metrics & Evidence",
			VeridropText:   "Model fingerprints, reasoning benchmarks, latency, and uptime",
			RatioWatchText: "Exact int64 micro-ratios, daily basis-point deltas, upper cap thresholds, rename/removal logs",
		},
		{
			Dimension:      "Cadence & Alerts",
			VeridropText:   "On-demand or periodic model authenticity checks",
			RatioWatchText: "5-min private baseline diff alerts (WeCom, DingTalk, Telegram) + 6h public archive polling",
		},
		{
			Dimension:      "Public Artifacts",
			VeridropText:   "Shareable model verification reports",
			RatioWatchText: "Immutable snapshots (/en/r/{id}), 30-day site archives (/en/site/{host}), monthly reports (/en/reports)",
		},
		{
			Dimension:      "License & Hosting",
			VeridropText:   "Hosted online verification service",
			RatioWatchText: "MIT open source; single Go binary with Docker Compose, Kubernetes, or bare-metal self-hosting",
		},
	},
	WorkflowHeading: "Two-Step Relay Selection Workflow",
	WorkflowLead:    "Model authenticity and billing transparency are orthogonal — pairing both tools protects inference quality and spend at the same time.",
	Steps: []CompareStep{
		{
			Badge:       "Step 1 · Before Funding",
			Title:       "Verify Model Authenticity with Veridrop",
			Description: "Before depositing a large balance, use a small test key with Veridrop to confirm your target Claude or GPT models return genuine, undiluted responses.",
			Highlight:   false,
		},
		{
			Badge:       "Step 2 · Ongoing Spend Protection",
			Title:       "Track Multipliers Keyless with RatioWatch",
			Description: "Inspect the relay's 30-day public archive on RatioWatch without sharing any API key, then add it to your private 5-minute watchlist with per-group upper caps.",
			Highlight:   true,
		},
	},
	FAQHeading: "Frequently Asked Questions",
	FAQLead:    "Clear boundaries between model verification and keyless multiplier monitoring.",
	FAQs: []FAQItem{
		{
			Question: "Does RatioWatch test whether a relay serves downgraded or fake models like Veridrop?",
			Answer:   "No, by design. Testing inference authenticity requires sending real prompts with an API key. RatioWatch strictly enforces a zero-API-key, zero-token boundary and focuses exclusively on public multiplier accuracy, permanent snapshots, rename continuity, and multi-channel price alerts.",
		},
		{
			Question: "If Veridrop confirms a relay serves genuine models, why still use RatioWatch?",
			Answer:   "Genuine models do not guarantee fixed pricing. Relays frequently adjust popular group multipliers upward (for example from 1.00x to 1.50x) or rename groups. RatioWatch watches public pricing endpoints every 5 minutes and alerts immediately when multipliers rise or exceed your cap.",
		},
		{
			Question: "Will RatioWatch ever leak my private watched relays into the public directory?",
			Answer:   "Never. Logged-in user watchlists (monitored_sites) are physically isolated from public_sites and are never exposed publicly. Homepage checks only save a public snapshot when the opt-in checkbox is enabled, and no API keys are ever accepted.",
		},
	},
	CTATitle:          "Inspect Any Relay Keyless or Browse the Public Directory",
	CTASub:            "Generate a shareable snapshot without logging in, or explore 30-day public multiplier archives.",
	PrimaryCTALabel:   "Try Keyless Checker",
	PrimaryCTAHref:    RouteHomeEN + "#quick-check",
	SecondaryCTALabel: "Browse Public Directory",
	SecondaryCTAHref:  RouteSitesEN,
}

// ReportCardView renders one monthly report summary card on /reports
// (月度观察报告列表页的单期报告卡片)
type ReportCardView struct {
	MonthKey      string
	Title         string
	DetailHref    string
	Summary       string
	PublishedDate string
	SitesCount    int
	ZeroHikePct   string
	EventsTotal   int
	MaxHikeText   string
}

// ReportMethodologyCard documents one statistical standard or metric rule on /reports
// (月度报告页的单项统计口径与指标说明卡片)
type ReportMethodologyCard struct {
	Badge string
	Title string
	Body  string
}

// ReportsPageData drives templates/reports.html
// (月度调价观察报告列表页渲染数据)
type ReportsPageData struct {
	IsEN                 bool
	BreadcrumbAria       string
	BreadcrumbHome       string
	BreadcrumbCurrent    string
	H1                   string
	AnswerCapsule        string
	MetaBadges           []BadgeItem
	EmptyTitle           string
	EmptyBody            string
	EmptyCTALabel        string
	EmptyCTAHref         string
	ReadMoreLabel        string
	SitesMetricLabel     string
	ZeroMetricLabel      string
	EventsMetricLabel    string
	Reports              []ReportCardView
	MethodologyHeading   string
	MethodologyLead      string
	MethodologyCards     []ReportMethodologyCard
	MethodologyNoteTitle string
	MethodologyNoteBody  string
}

func buildReportsPageData(reports []PublicReportSummary, isEN bool) *ReportsPageData {
	prefix := "/reports/"
	sitesHref := RouteSitesZH
	if isEN {
		prefix = "/en/reports/"
		sitesHref = RouteSitesEN
	}

	cards := make([]ReportCardView, 0, len(reports))
	for _, r := range reports {
		title := fmt.Sprintf("%s 全网中转站调价观察报告", r.MonthKey)
		summary := r.SummaryZH
		if isEN {
			title = fmt.Sprintf("%s Monthly Relay Ratio Report", r.MonthKey)
			summary = r.SummaryEN
		}
		if strings.TrimSpace(summary) == "" {
			totalEvents := r.HikeEventCount + r.DropEventCount + r.RenameEventCount + r.RemoveEventCount
			if isEN {
				summary = fmt.Sprintf(
					"Observed %s with %s and %s.",
					PluralizeEN(r.ObservedSiteCount, "public relay", "public relays"),
					PluralizeEN(r.ZeroHikeSiteCount, "zero-hike site", "zero-hike sites"),
					PluralizeEN(totalEvents, "recorded change event", "recorded change events"),
				)
			} else {
				summary = fmt.Sprintf("当月有效观测 %d 家公开站，其中 %d 家零涨价，共记录 %d 次倍率变动或改名下架事件。", r.ObservedSiteCount, r.ZeroHikeSiteCount, totalEvents)
			}
		}
		cards = append(cards, ReportCardView{
			MonthKey:      r.MonthKey,
			Title:         title,
			DetailHref:    prefix + url.PathEscape(r.MonthKey),
			Summary:       summary,
			PublishedDate: FormatDateUTC(r.PublishedAt, FormatDateUTC(r.UpdatedAt, LastModifiedDate)),
			SitesCount:    r.ObservedSiteCount,
			ZeroHikePct:   FormatPercentRatio(r.ZeroHikeSiteCount, r.ObservedSiteCount),
			EventsTotal:   r.HikeEventCount + r.DropEventCount + r.RenameEventCount + r.RemoveEventCount,
			MaxHikeText:   FormatDeltaBps(r.MaxHikeBps),
		})
	}

	if isEN {
		return &ReportsPageData{
			IsEN:              true,
			BreadcrumbAria:    "Breadcrumb",
			BreadcrumbHome:    "Home",
			BreadcrumbCurrent: "Monthly Reports",
			H1:                "Monthly AI Relay Ratio Observation Reports",
			AnswerCapsule:     "Anonymized monthly datasets aggregating genuine public pool observations across Sub2API and New API relays — measuring zero-hike stability, price change magnitudes, and rename/removal events.",
			MetaBadges: []BadgeItem{
				{Label: "Anonymized First-Party Data", Class: "badge-pri"},
				{Label: "Exact int64 & bps Math", Class: "badge-down"},
				{Label: "Asia/Shanghai Cutover"},
			},
			EmptyTitle:         "No published monthly reports yet",
			EmptyBody:          "Monthly reports are published once the public observation pool completes a billing period. You can explore live public archives in the directory now.",
			EmptyCTALabel:      "Explore Public Directory",
			EmptyCTAHref:       sitesHref,
			ReadMoreLabel:      "Read Full Report",
			SitesMetricLabel:   "Observed Sites",
			ZeroMetricLabel:    "Zero-Hike Rate",
			EventsMetricLabel:  "Recorded Events",
			Reports:            cards,
			MethodologyHeading: "Monthly Observation Methodology & Metric Definitions",
			MethodologyLead:    "Every monthly report is computed strictly from verifiable keyless records in the public observation pool using deterministic integer math, with zero subjective scores or paid rankings.",
			MethodologyCards: []ReportMethodologyCard{
				{
					Badge: "01 · Reporting Period",
					Title: "Calendar Month & Asia/Shanghai Cutover",
					Body:  "Each issue covers one complete natural calendar month aligned to Asia/Shanghai (UTC+8, 00:00 CST daily cutover). The public observation pool probes eligible relays on an isolated 6-hour low-frequency schedule, strictly separated from private monitored accounts.",
				},
				{
					Badge: "02 · Core Metrics",
					Title: "Hikes, Drops, Renames & Group Removals",
					Body:  "All ratios use exact int64 micro-ratios (1.00× = 1,000,000) and basis-point deltas (+1.00% = +100 bps) with zero floating-point drift. Reports track zero-hike stability rates, upward magnitude bands (< +15%, +15%–+50%, ≥ +50%), price drops, Sub2API group_id renames, and New API group disappearances.",
				},
				{
					Badge: "03 · 3-Day Gate",
					Title: "Public Pool Inclusion & Noise Filtering",
					Body:  "To prevent thin records and one-off test hosts from distorting statistics, relays enter indexable public archives and monthly aggregation only after reaching at least 3 observed days (or official self-verification). Appealed or takedown hosts return HTTP 410 Gone and are excluded.",
				},
				{
					Badge: "04 · Provenance",
					Title: "Immutable Daily Snapshots & Keyless Audit",
					Body:  "Every recorded adjustment traces back to timestamped keyless daily snapshots on /en/site/{host} and immutable check proofs on /en/r/{id} (with 10-minute content-hash deduplication). Zero API keys, tokens, or cookies are ever collected.",
				},
			},
			MethodologyNoteTitle: "Neutrality & Verification: ",
			MethodologyNoteBody:  "Monthly aggregates are anonymized across the public pool without individual brand rankings. You can inspect live group multipliers or trigger an on-demand keyless recheck anytime in the Public Directory.",
		}
	}

	return &ReportsPageData{
		IsEN:              false,
		BreadcrumbAria:    "面包屑导航",
		BreadcrumbHome:    "首页",
		BreadcrumbCurrent: "月度观察报告",
		H1:                "全网中转站月度调价观察报告",
		AnswerCapsule:     "基于公开观察池真实采集记录按月脱敏聚合：客观统计全网公开站零涨价比例、调价幅度分布与分组改名/下架事件，全部数据可溯源复核，供开发者与搜索引擎引用。",
		MetaBadges: []BadgeItem{
			{Label: "全网脱敏聚合 · 一手数据", Class: "badge-pri"},
			{Label: "整数微倍率与万分比核算", Class: "badge-down"},
			{Label: "北京时间切日口径"},
		},
		EmptyTitle:         "暂未发布月度观察报告",
		EmptyBody:          "公开观察池正在持续采集首个完整自然月的数据；你现在可以直接前往公开观察榜查看实时留痕档案。",
		EmptyCTALabel:      "浏览公开观察榜",
		EmptyCTAHref:       sitesHref,
		ReadMoreLabel:      "阅读完整报告",
		SitesMetricLabel:   "有效观测站",
		ZeroMetricLabel:    "零涨价占比",
		EventsMetricLabel:  "有效变动事件",
		Reports:            cards,
		MethodologyHeading: "月度观察报告统计口径与指标说明",
		MethodologyLead:    "全部月度报告均由公开观察池的真实免 Key 采样记录自动汇总生成，坚持全整数精确核算与中立客观留痕，不做主观打分或付费排序。",
		MethodologyCards: []ReportMethodologyCard{
			{
				Badge: "01 · 统计周期",
				Title: "完整自然月与北京时间切日口径",
				Body:  "每期报告按北京时间（Asia/Shanghai，UTC+8）00:00 切日统计一个完整自然月。公开观察池采用独立的 6 小时低频巡检队列，与个人私域监控表完全物理隔离，绝不泄露任何用户关注清单。",
			},
			{
				Badge: "02 · 核心观测指标",
				Title: "涨跌幅、分组改名与下架判定口径",
				Body:  "全程采用 int64 微倍率（1.00× = 1,000,000）与万分比（+1.00% = +100 bps）精确计算，杜绝浮点误差。涵盖当月零涨价站点占比、调价幅度分档（小幅 < +15%、中幅 +15%–+50%、大幅 ≥ +50% 及下调）、Sub2API 按 group_id 追踪的改名事件与 New API 分组消失/下架事件。",
			},
			{
				Badge: "03 · 准入机制",
				Title: "公开池满 3 天准入与去噪过滤",
				Body:  "为避免临时测试站点或偶发试测污染样本，公开站需累计公开观测满 3 天（或完成官方自证）才纳入可索引公开档案与月报有效统计口径；应权益方合规申诉下架的站点统一返回 HTTP 410 Gone 并移出统计。",
			},
			{
				Badge: "04 · 溯源复核",
				Title: "不可篡改每日快照与零凭据留痕",
				Body:  "报告中的每一次调价与状态变更均可回溯至单站档案页（/site/{host}）的每日巡检点阵与免 Key 永久查价快照（/r/{id}，10 分钟内容哈希去重），全程不采集、不保存任何 API Key 或登录凭据。",
			},
		},
		MethodologyNoteTitle: "中立与复核声明：",
		MethodologyNoteBody:  "月度报告仅发布全网脱敏聚合数据，不对单一站点做红黑榜排名。首期自然月结账发布前，开发者可随时前往公开观察榜查看实时留痕记录并触发免 Key 复测。",
	}
}

// ReportDistBar represents one horizontal bar in the monthly report SVG chart
// (月度报告调价幅度分布柱状图单行)
type ReportDistBar struct {
	Label   string
	Count   int
	CountTx string
	Width   int
	YRect   int
	YText   int
	ValX    int
	FillVar string
}

// ReportDetailPageData drives templates/report_detail.html
// (单期月度调价观察报告详情页渲染数据)
type ReportDetailPageData struct {
	IsEN              bool
	MonthKey          string
	BreadcrumbAria    string
	BreadcrumbHome    string
	BreadcrumbReports string
	ReportsHref       string
	SitesHref         string
	H1                string
	AnswerCapsule     string
	PublishedBadge    string
	BrowseSitesLabel  string
	KPISitesLabel     string
	KPISitesVal       string
	KPISitesSub       string
	KPISnapsLabel     string
	KPISnapsVal       string
	KPISnapsSub       string
	KPIZeroLabel      string
	KPIZeroVal        string
	KPIZeroSub        string
	KPIEventsLabel    string
	KPIEventsVal      string
	KPIEventsSub      string
	FindingsHeading   string
	Findings          []string
	DistHeading       string
	DistAria          string
	DistBars          []ReportDistBar
	MethodologyTitle  string
	MethodologyBody   string
}

func buildReportDetailPageData(report *PublicReportDetail, isEN bool) *ReportDetailPageData {
	s := report.Summary
	d := report.Distribution
	totalEvents := s.HikeEventCount + s.DropEventCount + s.RenameEventCount + s.RemoveEventCount
	zeroPct := FormatPercentRatio(s.ZeroHikeSiteCount, s.ObservedSiteCount)

	// Normalize distribution bar widths cleanly in [16, 260] px using pure integer scaling (纯整数柱宽缩放)
	rawBars := []struct {
		zh    string
		en    string
		count int
		fill  string
	}{
		{"降价回调", "Price Drops", d.Drops, "var(--ok)"},
		{"小幅上调 <=20%", "Small Hikes <=20%", d.SmallHikes, "var(--pri)"},
		{"中幅上调 20-50%", "Medium 20-50%", d.MediumHikes, "var(--warn)"},
		{"大幅上调 >50%", "Large Hikes >50%", d.LargeHikes, "var(--bad)"},
		{"分组改名/下架", "Rename / Removal", d.RenameOrRemove, "var(--ink-muted)"},
	}
	maxCount := 1
	for _, b := range rawBars {
		if b.count > maxCount {
			maxCount = b.count
		}
	}
	bars := make([]ReportDistBar, 0, len(rawBars))
	for i, b := range rawBars {
		width := 8
		if b.count > 0 {
			width = 24 + (b.count*236)/maxCount
		}
		yRect := 27 + i*43
		yText := 45 + i*43
		lbl := b.zh
		cntTx := fmt.Sprintf("%d 次", b.count)
		if isEN {
			lbl = b.en
			cntTx = fmt.Sprintf("%d", b.count)
		}
		bars = append(bars, ReportDistBar{
			Label:   lbl,
			Count:   b.count,
			CountTx: cntTx,
			Width:   width,
			YRect:   yRect,
			YText:   yText,
			ValX:    156 + width,
			FillVar: b.fill,
		})
	}

	findings := report.FindingsZH
	if isEN {
		findings = report.FindingsEN
	}
	if len(findings) == 0 {
		if isEN {
			findings = []string{
				fmt.Sprintf("%s of observed public sites (%d of %d) recorded zero multiplier hikes throughout %s.", zeroPct, s.ZeroHikeSiteCount, s.ObservedSiteCount, s.MonthKey),
				fmt.Sprintf("Recorded %s (max %s) alongside %s across public groups.", PluralizeEN(s.HikeEventCount, "upward adjustment", "upward adjustments"), FormatDeltaBps(s.MaxHikeBps), PluralizeEN(s.DropEventCount, "downward reduction", "downward reductions")),
				fmt.Sprintf("Observed %s and %s, underscoring why stable group_id tracking and one-click rebinding matter.", PluralizeEN(s.RenameEventCount, "group rename", "group renames"), PluralizeEN(s.RemoveEventCount, "group removal", "group removals")),
			}
		} else {
			findings = []string{
				fmt.Sprintf("%s 持续观测的 %d 家公开站中，%d 家（%s）全月保持零涨价或下调。", s.MonthKey, s.ObservedSiteCount, s.ZeroHikeSiteCount, zeroPct),
				fmt.Sprintf("全月共记录 %d 次倍率上调（最大单次涨幅 %s）与 %d 次降价回调。", s.HikeEventCount, FormatDeltaBps(s.MaxHikeBps), s.DropEventCount),
				fmt.Sprintf("同期共观测到 %d 次分组改名与 %d 次分组下架，验证了稳定 group_id 跟踪与一键改绑的必要性。", s.RenameEventCount, s.RemoveEventCount),
			}
		}
	}

	pubDate := FormatDateUTC(s.PublishedAt, FormatDateUTC(s.UpdatedAt, LastModifiedDate))
	if isEN {
		summary := strings.TrimSpace(s.SummaryEN)
		if summary == "" {
			summary = fmt.Sprintf("Aggregated from genuine public pool observations for %s using Asia/Shanghai daily cutover and exact int64 micro-ratio math.", s.MonthKey)
		}
		return &ReportDetailPageData{
			IsEN:              true,
			MonthKey:          s.MonthKey,
			BreadcrumbAria:    "Breadcrumb",
			BreadcrumbHome:    "Home",
			BreadcrumbReports: "Monthly Reports",
			ReportsHref:       RouteReportsEN,
			SitesHref:         RouteSitesEN,
			H1:                fmt.Sprintf("%s Monthly AI Relay Ratio Observation Report", s.MonthKey),
			AnswerCapsule:     summary,
			PublishedBadge:    "Published " + pubDate,
			BrowseSitesLabel:  "Browse Public Directory",
			KPISitesLabel:     "Observed Public Sites",
			KPISitesVal:       fmt.Sprintf("%d", s.ObservedSiteCount),
			KPISitesSub:       fmt.Sprintf("Sub2API %d · New API %d", report.Sub2APISiteCount, report.NewAPISiteCount),
			KPISnapsLabel:     "Keyless Snapshots",
			KPISnapsVal:       FormatInt64Grouped(int64(s.TotalSnapshotCount)),
			KPISnapsSub:       "Opt-in public checks (10-min deduped)",
			KPIZeroLabel:      "Zero-Hike Site Ratio",
			KPIZeroVal:        zeroPct,
			KPIZeroSub:        fmt.Sprintf("%d / %s had zero hikes", s.ZeroHikeSiteCount, PluralizeEN(s.ObservedSiteCount, "site", "sites")),
			KPIEventsLabel:    "Recorded Change Events",
			KPIEventsVal:      fmt.Sprintf("%d", totalEvents),
			KPIEventsSub:      fmt.Sprintf("%s · %s · %d rename/rm", PluralizeEN(s.HikeEventCount, "hike", "hikes"), PluralizeEN(s.DropEventCount, "drop", "drops"), s.RenameEventCount+s.RemoveEventCount),
			FindingsHeading:   "Key Objective Findings",
			Findings:          findings,
			DistHeading:       "Change Magnitude Distribution",
			DistAria:          fmt.Sprintf("%s monthly relay price change distribution bar chart", s.MonthKey),
			DistBars:          bars,
			MethodologyTitle:  "Methodology & Neutrality Statement: ",
			MethodologyBody:   "All figures are strictly aggregated from public observation tables without touching private user watchlists. No individual provider is ranked or scored; raw timestamps and int64 micro-ratios remain verifiable in each site's public archive.",
		}
	}

	summary := strings.TrimSpace(s.SummaryZH)
	if summary == "" {
		summary = fmt.Sprintf("基于 %s 期间公开观察池真实采集记录自动脱敏聚合，统计周期按北京时间切日，全部数值以整数微倍率与万分比核算。", s.MonthKey)
	}
	return &ReportDetailPageData{
		IsEN:              false,
		MonthKey:          s.MonthKey,
		BreadcrumbAria:    "面包屑导航",
		BreadcrumbHome:    "首页",
		BreadcrumbReports: "月度观察报告",
		ReportsHref:       RouteReportsZH,
		SitesHref:         RouteSitesZH,
		H1:                fmt.Sprintf("%s 全网中转站调价观察报告", s.MonthKey),
		AnswerCapsule:     summary,
		PublishedBadge:    "发布于 " + pubDate,
		BrowseSitesLabel:  "浏览对应公开观察榜",
		KPISitesLabel:     "当月有效观测公开站",
		KPISitesVal:       fmt.Sprintf("%d 家", s.ObservedSiteCount),
		KPISitesSub:       fmt.Sprintf("Sub2API %d · New API %d", report.Sub2APISiteCount, report.NewAPISiteCount),
		KPISnapsLabel:     "社区免 Key 查价快照",
		KPISnapsVal:       FormatInt64Grouped(int64(s.TotalSnapshotCount)) + " 次",
		KPISnapsSub:       "访客自愿勾选公开（含 10 分钟去重）",
		KPIZeroLabel:      "当月零涨价站点占比",
		KPIZeroVal:        zeroPct,
		KPIZeroSub:        fmt.Sprintf("%d / %d 家维持稳定或降价", s.ZeroHikeSiteCount, s.ObservedSiteCount),
		KPIEventsLabel:    "记录有效变动事件",
		KPIEventsVal:      fmt.Sprintf("%d 次", totalEvents),
		KPIEventsSub:      fmt.Sprintf("涨价 %d · 降价 %d · 改名/下架 %d", s.HikeEventCount, s.DropEventCount, s.RenameEventCount+s.RemoveEventCount),
		FindingsHeading:   "本期客观观测发现",
		Findings:          findings,
		DistHeading:       "当月调价幅度分布（按事件数）",
		DistAria:          fmt.Sprintf("%s 月度调价幅度分布柱状图", s.MonthKey),
		DistBars:          bars,
		MethodologyTitle:  "统计口径与客观中立声明：",
		MethodologyBody:   "本报告完全基于公开观察池聚合，绝不触碰任何登录用户的私域关注表；不对任何单一中转站作主观优劣评判，所有事件均可在公开观察榜与对应单站档案中复核原始时间戳与微倍率。",
	}
}

// GonePageData drives templates/gone.html for HTTP 410 Gone soft-blocked sites and snapshots
// (软屏蔽返回 HTTP 410 Gone 的下架说明页渲染数据)
type GonePageData struct {
	IsEN          bool
	Host          string
	CodeBadge     string
	H1            string
	Lead          string
	Detail        string
	SitesHref     string
	SitesBtnLabel string
	HomeHref      string
	HomeBtnLabel  string
}

func buildGonePageData(host string, isEN bool) *GonePageData {
	if isEN {
		return &GonePageData{
			IsEN:          true,
			Host:          host,
			CodeBadge:     "HTTP 410 Gone · noindex, nofollow",
			H1:            "Public Archive Removed Upon Request",
			Lead:          fmt.Sprintf("The public multiplier archive and associated shareable snapshots for %s have been soft-blocked following a verified operator takedown request.", host),
			Detail:        "This URL has been excluded from the public directory and sitemap.xml, and carries X-Robots-Tag: noindex, nofollow so search engines drop it cleanly.",
			SitesHref:     RouteSitesEN,
			SitesBtnLabel: "Back to Public Directory",
			HomeHref:      RouteHomeEN,
			HomeBtnLabel:  "Return Home",
		}
	}
	return &GonePageData{
		IsEN:          false,
		Host:          host,
		CodeBadge:     "HTTP 410 Gone · noindex, nofollow",
		H1:            "该站点公开档案已应申诉下架",
		Lead:          fmt.Sprintf("站点 %s 的公开倍率档案及其关联的历史查价快照，已根据核实后的合规下架申诉执行软屏蔽。", host),
		Detail:        "该页面已从公开观察榜与动态 /sitemap.xml 中移出，并返回 HTTP 410 Gone 与 X-Robots-Tag: noindex, nofollow 通知搜索引擎及时清理索引。",
		SitesHref:     RouteSitesZH,
		SitesBtnLabel: "返回公开观察榜",
		HomeHref:      RouteHomeZH,
		HomeBtnLabel:  "返回首页",
	}
}

type shareCardExportGroup struct {
	Name        string `json:"name"`
	RatioMicros int64  `json:"ratio_micros"`
}

type shareCardExportPayload struct {
	Host      string                 `json:"host"`
	Protocol  string                 `json:"protocol"`
	RatioPath string                 `json:"ratio_path"`
	TimeCST   string                 `json:"time_cst"`
	URL       string                 `json:"url"`
	Groups    []shareCardExportGroup `json:"groups"`
}

func marshalShareCardPayload(host, protocol, ratioPath, timeCST, canonicalURL string, groups []PublicGroupItem) string {
	limit := len(groups)
	if limit > 4 {
		limit = 4
	}
	items := make([]shareCardExportGroup, 0, limit)
	for i := 0; i < limit; i++ {
		name := groups[i].Name
		if name == "" {
			name = groups[i].GroupKey
		}
		items = append(items, shareCardExportGroup{
			Name:        name,
			RatioMicros: groups[i].RatioMicros,
		})
	}
	payload := shareCardExportPayload{
		Host:      host,
		Protocol:  FormatProtocolDisplay(protocol),
		RatioPath: ratioPath,
		TimeCST:   timeCST,
		URL:       stripURLScheme(canonicalURL),
		Groups:    items,
	}
	raw, err := sonicMarshalNoEscape(payload)
	if err != nil {
		return "{}"
	}
	return raw
}
