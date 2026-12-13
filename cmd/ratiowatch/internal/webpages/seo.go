package webpages

import (
	"fmt"
	"html/template"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/shared/buildinfo"
)

const (
	// DefaultPublicURL is used when neither site.public_url nor a valid request host is present
	// (当未配置 site.public_url 且请求无有效 Host 时使用的回退规范域名)
	DefaultPublicURL = "https://ratiowatch.org"

	// RepoURL is the canonical open-source repository URL for citations and badges
	// (规范开源仓库地址，用于 JSON-LD、页脚与 llms.txt 消歧引用)
	RepoURL = "https://github.com/origincoder-org/ratiowatch"

	// LicenseURL is the MIT license identifier used in Schema.org metadata
	// (Schema.org 结构化数据引用的 MIT 协议链接)
	LicenseURL = "https://opensource.org/licenses/MIT"

	// LastModifiedDate records the static content revision date used as the baseline floor for sitemap and TechArticle
	// (静态公开页与文档内容的修订基线日期，动态档案与月报优先使用真实更新时间)
	LastModifiedDate = "2026-12-12"

	// DefaultRobotsIndex marks indexable public pages
	// (允许搜索引擎与 AI 爬虫索引的默认指令)
	DefaultRobotsIndex = "index, follow"

	// RobotsNoindexFollow marks thin-content or filtered parameter pages that stay readable without bloating indexes
	// (薄内容或带筛选参数页面的隔离指令：可读可跟链但不入索引)
	RobotsNoindexFollow = "noindex, follow"

	// RobotsNoindexNofollow marks soft-blocked (410 Gone) pages
	// (软屏蔽下架页面的彻底隔离指令)
	RobotsNoindexNofollow = "noindex, nofollow"

	maxSEOTitleRunes       = 72
	maxSEODescRunes        = 158
	defaultSoftwareVersion = "1.0.0"

	RouteHomeZH            = "/"
	RouteGuideZH           = "/guide"
	RouteDeployZH          = "/deploy"
	RouteSitesZH           = "/sites"
	RouteCompareVeridropZH = "/compare/veridrop-vs-ratiowatch"
	RouteReportsZH         = "/reports"

	RouteHomeEN            = "/en"
	RouteGuideEN           = "/en/guide"
	RouteDeployEN          = "/en/deploy"
	RouteSitesEN           = "/en/sites"
	RouteCompareVeridropEN = "/en/compare/veridrop-vs-ratiowatch"
	RouteReportsEN         = "/en/reports"
)

// PublicPageRoutes enumerates all 12 static public SSR HTML routes in canonical sitemap order
// (按规范顺序列出全部 12 个静态公开 SSR 页面路由)
var PublicPageRoutes = []string{
	RouteHomeZH,
	RouteSitesZH,
	RouteCompareVeridropZH,
	RouteReportsZH,
	RouteGuideZH,
	RouteDeployZH,
	RouteHomeEN,
	RouteSitesEN,
	RouteCompareVeridropEN,
	RouteReportsEN,
	RouteGuideEN,
	RouteDeployEN,
}

// SEOMeta holds all per-route head metadata so uniqueness and bounds can be unit-tested directly
// (保存单页全部 SEO/OG/hreflang/robots 元数据，便于表驱动单测集中守卫唯一性与长度上限)
type SEOMeta struct {
	Route           string
	Lang            string
	Robots          string
	Title           string
	Description     string
	Canonical       string
	HreflangZH      string
	HreflangEN      string
	HreflangDefault string
	OGTitle         string
	OGDescription   string
	OGImage         string
	OGImageAlt      string
	OGType          string
	OGLocale        string
	SiteName        string
	TwitterCard     string
}

type routeSEOSpec struct {
	lang        string
	zhRoute     string
	enRoute     string
	title       string
	description string
	ogType      string
	ogLocale    string
	siteName    string
	ogImageAlt  string
}

var routeSEOSpecs = map[string]routeSEOSpec{
	RouteHomeZH: {
		lang:        "zh-CN",
		zhRoute:     RouteHomeZH,
		enRoute:     RouteHomeEN,
		title:       "倍率监控服务 RatioWatch - 免 Key 查中转站涨跌",
		description: "倍率监控服务 RatioWatch 是 MIT 开源的 AI 中转站追踪工具，无需 API Key，只填官网地址免登录查 Sub2API 与 New API 分组倍率，生成永久快照并推送企微/钉钉/Telegram。",
		ogType:      "website",
		ogLocale:    "zh_CN",
		siteName:    "倍率监控服务 RatioWatch",
		ogImageAlt:  "倍率监控服务 RatioWatch - 免 Key 查 Sub2API 与 New API 中转站分组倍率、公开透明度档案与阈值告警",
	},
	RouteSitesZH: {
		lang:        "zh-CN",
		zhRoute:     RouteSitesZH,
		enRoute:     RouteSitesEN,
		title:       "公开观察榜 - 中转站倍率留痕 | 倍率监控服务 RatioWatch",
		description: "免 API Key 浏览全网 Sub2API 与 New API 公开中转站倍率公开榜：按协议、30 天零涨价、近期调价与官方自证公开筛选，仅呈现可复核客观数据，不做主观评分。",
		ogType:      "website",
		ogLocale:    "zh_CN",
		siteName:    "倍率监控服务 RatioWatch",
		ogImageAlt:  "倍率监控服务 RatioWatch 公开观察榜：全网 Sub2API 与 New API 中转站客观倍率留痕目录",
	},
	RouteCompareVeridropZH: {
		lang:        "zh-CN",
		zhRoute:     RouteCompareVeridropZH,
		enRoute:     RouteCompareVeridropEN,
		title:       "Veridrop vs RatioWatch：验真与倍率留痕互补指南",
		description: "客观对比 Veridrop 与倍率监控服务 RatioWatch：Veridrop 用 API Key 验模型真伪与降智，RatioWatch 零 API Key 盯紧分组倍率涨跌与改名，两步互补选站工作流。",
		ogType:      "article",
		ogLocale:    "zh_CN",
		siteName:    "倍率监控服务 RatioWatch",
		ogImageAlt:  "Veridrop 与倍率监控服务 RatioWatch 客观维度对照与先验真假再盯倍率两步选站工作流",
	},
	RouteReportsZH: {
		lang:        "zh-CN",
		zhRoute:     RouteReportsZH,
		enRoute:     RouteReportsEN,
		title:       "月度调价观察报告 | 倍率监控服务 RatioWatch",
		description: "浏览倍率监控服务 RatioWatch 按月聚合的全网公开中转站调价观察报告：真实统计零涨价比例、调价幅度分布与分组改名下架事件，全部脱敏可复核。",
		ogType:      "website",
		ogLocale:    "zh_CN",
		siteName:    "倍率监控服务 RatioWatch",
		ogImageAlt:  "倍率监控服务 RatioWatch 月度全网中转站调价观察报告归档列表",
	},
	RouteGuideZH: {
		lang:        "zh-CN",
		zhRoute:     RouteGuideZH,
		enRoute:     RouteGuideEN,
		title:       "使用文档 - 阈值与告警 | 倍率监控服务 RatioWatch",
		description: "倍率监控服务 RatioWatch 完整使用指南：免 API Key 试测 Sub2API 与 New API 分组倍率、生成永久快照、按分组设上限阈值、解读近 30 天曲线与绑定多渠道告警。",
		ogType:      "article",
		ogLocale:    "zh_CN",
		siteName:    "倍率监控服务 RatioWatch",
		ogImageAlt:  "倍率监控服务 RatioWatch 使用文档：Sub2API 与 New API 接入、上限阈值与多渠道告警",
	},
	RouteDeployZH: {
		lang:        "zh-CN",
		zhRoute:     RouteDeployZH,
		enRoute:     RouteDeployEN,
		title:       "开源部署手册 | 倍率监控服务 RatioWatch",
		description: "倍率监控服务 RatioWatch 开源部署手册：Go 单二进制零私有依赖，支持 Docker Compose、Kubernetes、预编译可执行文件与本地源码四种部署方式，内置国内 socks5h 代理与 HTTPS 指南。",
		ogType:      "article",
		ogLocale:    "zh_CN",
		siteName:    "倍率监控服务 RatioWatch",
		ogImageAlt:  "倍率监控服务 RatioWatch 开源部署手册：支持 Docker Compose、Kubernetes、预编译可执行文件与本地源码四种自托管方式",
	},
	RouteHomeEN: {
		lang:        "en",
		zhRoute:     RouteHomeZH,
		enRoute:     RouteHomeEN,
		title:       "RatioWatch - Keyless Sub2API & New API Group Ratio Monitor",
		description: "MIT open-source monitor for Sub2API and New API AI relay ratios. Check group multipliers with zero API keys, save shareable snapshots, and get alerts.",
		ogType:      "website",
		ogLocale:    "en_US",
		siteName:    "RatioWatch",
		ogImageAlt:  "RatioWatch keyless Sub2API and New API group ratio monitor with public transparency archives and threshold alerts",
	},
	RouteSitesEN: {
		lang:        "en",
		zhRoute:     RouteSitesZH,
		enRoute:     RouteSitesEN,
		title:       "Public Relay Ratio Directory | RatioWatch",
		description: "Browse verifiable Sub2API and New API public group multipliers tracked without API keys. Filter by protocol, 30-day zero hikes, or official verification.",
		ogType:      "website",
		ogLocale:    "en_US",
		siteName:    "RatioWatch",
		ogImageAlt:  "RatioWatch public AI relay ratio directory showing verifiable multipliers and 30-day change records",
	},
	RouteCompareVeridropEN: {
		lang:        "en",
		zhRoute:     RouteCompareVeridropZH,
		enRoute:     RouteCompareVeridropEN,
		title:       "Veridrop vs RatioWatch: Model Verification & Ratio Tracking",
		description: "Compare Veridrop and RatioWatch: verify real model quality with Veridrop, then track Sub2API and New API multiplier hikes keyless with RatioWatch.",
		ogType:      "article",
		ogLocale:    "en_US",
		siteName:    "RatioWatch",
		ogImageAlt:  "Objective comparison table and two-step workflow pairing Veridrop model verification with RatioWatch keyless multiplier tracking",
	},
	RouteReportsEN: {
		lang:        "en",
		zhRoute:     RouteReportsZH,
		enRoute:     RouteReportsEN,
		title:       "Monthly Relay Ratio Reports | RatioWatch",
		description: "Explore monthly anonymized reports aggregating Sub2API and New API multiplier hikes, zero-hike stability rates, and group rename or removal events.",
		ogType:      "website",
		ogLocale:    "en_US",
		siteName:    "RatioWatch",
		ogImageAlt:  "RatioWatch monthly anonymized AI relay multiplier observation reports archive",
	},
	RouteGuideEN: {
		lang:        "en",
		zhRoute:     RouteGuideZH,
		enRoute:     RouteGuideEN,
		title:       "User Guide - Relay Ratios, Trends & Alerts | RatioWatch",
		description: "Step-by-step RatioWatch guide: inspect Sub2API and New API ratios without API keys, set group thresholds, read 30-day step charts, and configure webhooks.",
		ogType:      "article",
		ogLocale:    "en_US",
		siteName:    "RatioWatch",
		ogImageAlt:  "RatioWatch User Guide for Sub2API, New API, upper thresholds, and webhook alerts",
	},
	RouteDeployEN: {
		lang:        "en",
		zhRoute:     RouteDeployZH,
		enRoute:     RouteDeployEN,
		title:       "Self-Hosting Guide - Docker, K8s & Binary | RatioWatch",
		description: "Deploy RatioWatch via Docker Compose, Kubernetes, prebuilt single binary, or local build. Zero private deps, PostgreSQL, Redis, HTTPS, and socks5h proxy.",
		ogType:      "article",
		ogLocale:    "en_US",
		siteName:    "RatioWatch",
		ogImageAlt:  "RatioWatch self-hosting guide covering Docker Compose, Kubernetes, prebuilt single binaries, local source builds, and socks5h proxy setup",
	},
}

// BuildSEOMeta constructs complete, absolute-URL SEO metadata for a static public SSR route
// (为指定静态公开 SSR 路由组装完整的绝对 URL SEO/OG/hreflang 元数据)
func BuildSEOMeta(route, baseURL string) SEOMeta {
	base := normalizeBaseURL(baseURL)
	spec, ok := routeSEOSpecs[route]
	if !ok {
		route = RouteHomeZH
		spec = routeSEOSpecs[RouteHomeZH]
	}
	zhURL := joinRouteURL(base, spec.zhRoute)
	enURL := joinRouteURL(base, spec.enRoute)
	canonical := joinRouteURL(base, route)

	return SEOMeta{
		Route:           route,
		Lang:            spec.lang,
		Robots:          DefaultRobotsIndex,
		Title:           cleanMetaText(spec.title, maxSEOTitleRunes),
		Description:     cleanMetaText(spec.description, maxSEODescRunes),
		Canonical:       canonical,
		HreflangZH:      zhURL,
		HreflangEN:      enURL,
		HreflangDefault: enURL,
		OGTitle:         cleanMetaText(spec.title, maxSEOTitleRunes),
		OGDescription:   cleanMetaText(spec.description, maxSEODescRunes),
		OGImage:         base + "/og-cover.png",
		OGImageAlt:      spec.ogImageAlt,
		OGType:          spec.ogType,
		OGLocale:        spec.ogLocale,
		SiteName:        spec.siteName,
		TwitterCard:     "summary_large_image",
	}
}

// BuildSiteSEOMeta builds bounded, unique metadata for /site/{host} and /en/site/{host}
// (为单站倍率透明度档案页构建唯一且受长度守卫保护的 SEO/OG/robots 元数据)
func BuildSiteSEOMeta(host, baseURL string, profile *PublicSiteProfile, isEN, indexable bool) SEOMeta {
	base := normalizeBaseURL(baseURL)
	escapedHost := url.PathEscape(host)
	zhRoute := "/site/" + escapedHost
	enRoute := "/en/site/" + escapedHost
	route := zhRoute
	if isEN {
		route = enRoute
	}

	robots := DefaultRobotsIndex
	if !indexable {
		robots = RobotsNoindexFollow
	}

	shortHost := truncateRunes(host, 28)
	var (
		title      string
		desc       string
		ogImageAlt string
		lang       string
		ogLocale   string
		siteName   string
	)
	if isEN {
		lang = "en"
		ogLocale = "en_US"
		siteName = "RatioWatch"
		title = cleanMetaText(fmt.Sprintf("%s Multiplier Archive | RatioWatch", shortHost), maxSEOTitleRunes)
		if profile != nil {
			desc = cleanMetaText(fmt.Sprintf(
				"Objective %s public multiplier archive for %s: %s (%s to %s), %s, %s in 30d. Verified with zero API keys.",
				FormatProtocolDisplay(profile.Site.Protocol),
				host,
				PluralizeEN(profile.Site.GroupCount, "group", "groups"),
				FormatRatioMicros(profile.Site.MinRatioMicros),
				FormatRatioMicros(profile.Site.MaxRatioMicros),
				PluralizeEN(profile.Site.ObservedDays, "observed day", "observed days"),
				PluralizeEN(profile.Site.Changes30d, "change", "changes"),
			), maxSEODescRunes)
		} else {
			desc = cleanMetaText(fmt.Sprintf("Objective public group multiplier archive and 30-day change history for %s tracked keyless by RatioWatch.", host), maxSEODescRunes)
		}
		ogImageAlt = fmt.Sprintf("RatioWatch transparency archive card for %s", host)
	} else {
		lang = "zh-CN"
		ogLocale = "zh_CN"
		siteName = "倍率监控服务 RatioWatch"
		title = cleanMetaText(fmt.Sprintf("%s 倍率档案 | 倍率监控服务 RatioWatch", shortHost), maxSEOTitleRunes)
		if profile != nil {
			desc = cleanMetaText(fmt.Sprintf(
				"%s（%s）免 Key 公开倍率透明度档案：当前 %d 个分组（%s 至 %s），累计公开观测 %d 天，近 30 天变动 %d 次，支持实时复测。",
				host,
				FormatProtocolDisplay(profile.Site.Protocol),
				profile.Site.GroupCount,
				FormatRatioMicros(profile.Site.MinRatioMicros),
				FormatRatioMicros(profile.Site.MaxRatioMicros),
				profile.Site.ObservedDays,
				profile.Site.Changes30d,
			), maxSEODescRunes)
		} else {
			desc = cleanMetaText(fmt.Sprintf("%s 免 API Key 公开倍率透明度档案与近 30 天调价留痕记录。", host), maxSEODescRunes)
		}
		ogImageAlt = fmt.Sprintf("%s 倍率监控服务 RatioWatch 公开透明度档案卡片", host)
	}

	zhURL := joinRouteURL(base, zhRoute)
	enURL := joinRouteURL(base, enRoute)
	canonical := joinRouteURL(base, route)

	return SEOMeta{
		Route:           route,
		Lang:            lang,
		Robots:          robots,
		Title:           title,
		Description:     desc,
		Canonical:       canonical,
		HreflangZH:      zhURL,
		HreflangEN:      enURL,
		HreflangDefault: enURL,
		OGTitle:         title,
		OGDescription:   desc,
		OGImage:         base + "/og/site/" + escapedHost + ".png",
		OGImageAlt:      ogImageAlt,
		OGType:          "article",
		OGLocale:        ogLocale,
		SiteName:        siteName,
		TwitterCard:     "summary_large_image",
	}
}

// BuildSnapshotSEOMeta builds bounded, unique metadata for /r/{id} and /en/r/{id}
// (为单次免 Key 查价永久快照页构建唯一且受长度守卫保护的 SEO/OG/robots 元数据)
func BuildSnapshotSEOMeta(shortID, baseURL string, snap *PublicSnapshotDetail, isEN, indexable bool) SEOMeta {
	base := normalizeBaseURL(baseURL)
	escapedID := url.PathEscape(shortID)
	zhRoute := "/r/" + escapedID
	enRoute := "/en/r/" + escapedID
	route := zhRoute
	if isEN {
		route = enRoute
	}

	robots := DefaultRobotsIndex
	if !indexable {
		robots = RobotsNoindexFollow
	}

	host := ""
	if snap != nil {
		host = snap.Host
	}
	shortHost := truncateRunes(host, 22)
	var (
		title      string
		desc       string
		ogImageAlt string
		lang       string
		ogLocale   string
		siteName   string
	)
	if isEN {
		lang = "en"
		ogLocale = "en_US"
		siteName = "RatioWatch"
		if shortHost != "" {
			title = cleanMetaText(fmt.Sprintf("%s Snapshot %s | RatioWatch", shortHost, shortID), maxSEOTitleRunes)
		} else {
			title = cleanMetaText(fmt.Sprintf("Ratio Snapshot %s | RatioWatch", shortID), maxSEOTitleRunes)
		}
		if snap != nil {
			desc = cleanMetaText(fmt.Sprintf(
				"Immutable keyless %s ratio snapshot (%s) for %s at %s: %s ranging %s to %s.",
				FormatProtocolDisplay(snap.Protocol),
				shortID,
				snap.Host,
				FormatCST(snap.ProbedAt),
				PluralizeEN(snap.GroupCount, "group", "groups"),
				FormatRatioMicros(snap.MinRatioMicros),
				FormatRatioMicros(snap.MaxRatioMicros),
			), maxSEODescRunes)
		} else {
			desc = cleanMetaText(fmt.Sprintf("Immutable keyless public multiplier snapshot %s recorded by RatioWatch.", shortID), maxSEODescRunes)
		}
		ogImageAlt = fmt.Sprintf("RatioWatch public multiplier snapshot %s for %s", shortID, host)
	} else {
		lang = "zh-CN"
		ogLocale = "zh_CN"
		siteName = "倍率监控服务 RatioWatch"
		if shortHost != "" {
			title = cleanMetaText(fmt.Sprintf("%s 查价快照 %s | 倍率监控服务 RatioWatch", shortHost, shortID), maxSEOTitleRunes)
		} else {
			title = cleanMetaText(fmt.Sprintf("公开查价快照 %s | 倍率监控服务 RatioWatch", shortID), maxSEOTitleRunes)
		}
		if snap != nil {
			desc = cleanMetaText(fmt.Sprintf(
				"%s（%s）于 %s 采样的免 Key 永久查价快照 %s：共 %d 个公开分组，倍率区间 %s 至 %s。",
				snap.Host,
				FormatProtocolDisplay(snap.Protocol),
				FormatCST(snap.ProbedAt),
				shortID,
				snap.GroupCount,
				FormatRatioMicros(snap.MinRatioMicros),
				FormatRatioMicros(snap.MaxRatioMicros),
			), maxSEODescRunes)
		} else {
			desc = cleanMetaText(fmt.Sprintf("免 API Key 公开查价快照 %s，可复核的不可变分组倍率留痕凭证。", shortID), maxSEODescRunes)
		}
		ogImageAlt = fmt.Sprintf("%s 查价快照 %s 分享卡片", host, shortID)
	}

	zhURL := joinRouteURL(base, zhRoute)
	enURL := joinRouteURL(base, enRoute)
	canonical := joinRouteURL(base, route)

	return SEOMeta{
		Route:           route,
		Lang:            lang,
		Robots:          robots,
		Title:           title,
		Description:     desc,
		Canonical:       canonical,
		HreflangZH:      zhURL,
		HreflangEN:      enURL,
		HreflangDefault: enURL,
		OGTitle:         title,
		OGDescription:   desc,
		OGImage:         base + "/og/r/" + escapedID + ".png",
		OGImageAlt:      ogImageAlt,
		OGType:          "article",
		OGLocale:        ogLocale,
		SiteName:        siteName,
		TwitterCard:     "summary_large_image",
	}
}

// BuildReportSEOMeta builds bounded, unique metadata for /reports/{yyyy-mm} and /en/reports/{yyyy-mm}
// (为月度调价观察报告详情页构建唯一且受长度守卫保护的 SEO/OG 元数据)
func BuildReportSEOMeta(month, baseURL string, report *PublicReportDetail, isEN bool) SEOMeta {
	base := normalizeBaseURL(baseURL)
	escapedMonth := url.PathEscape(month)
	zhRoute := "/reports/" + escapedMonth
	enRoute := "/en/reports/" + escapedMonth
	route := zhRoute
	if isEN {
		route = enRoute
	}

	var (
		title      string
		desc       string
		ogImageAlt string
		lang       string
		ogLocale   string
		siteName   string
	)
	if isEN {
		lang = "en"
		ogLocale = "en_US"
		siteName = "RatioWatch"
		title = cleanMetaText(fmt.Sprintf("%s Monthly Relay Ratio Report | RatioWatch", month), maxSEOTitleRunes)
		if report != nil {
			desc = cleanMetaText(fmt.Sprintf(
				"Anonymized %s AI relay ratio report: %s observed, %s, %s, %s, %s.",
				month,
				PluralizeEN(report.Summary.ObservedSiteCount, "public site", "public sites"),
				PluralizeEN(report.Summary.ZeroHikeSiteCount, "zero-hike site", "zero-hike sites"),
				PluralizeEN(report.Summary.HikeEventCount, "hike", "hikes"),
				PluralizeEN(report.Summary.DropEventCount, "drop", "drops"),
				PluralizeEN(report.Summary.RenameEventCount+report.Summary.RemoveEventCount, "rename or removal", "renames or removals"),
			), maxSEODescRunes)
		} else {
			desc = cleanMetaText(fmt.Sprintf("Monthly anonymized Sub2API and New API relay multiplier observation report for %s.", month), maxSEODescRunes)
		}
		ogImageAlt = fmt.Sprintf("RatioWatch %s monthly relay multiplier observation report", month)
	} else {
		lang = "zh-CN"
		ogLocale = "zh_CN"
		siteName = "倍率监控服务 RatioWatch"
		title = cleanMetaText(fmt.Sprintf("%s 中转站调价观察报告 | 倍率监控服务 RatioWatch", month), maxSEOTitleRunes)
		if report != nil {
			desc = cleanMetaText(fmt.Sprintf(
				"%s 全网公开中转站调价观察报告：累计观测 %d 家公开站，%d 家当月零涨价，记录上调 %d 次、下调 %d 次、改名或下架 %d 次。",
				month,
				report.Summary.ObservedSiteCount,
				report.Summary.ZeroHikeSiteCount,
				report.Summary.HikeEventCount,
				report.Summary.DropEventCount,
				report.Summary.RenameEventCount+report.Summary.RemoveEventCount,
			), maxSEODescRunes)
		} else {
			desc = cleanMetaText(fmt.Sprintf("%s 全网 Sub2API 与 New API 公开中转站调价与改名下架客观统计报告。", month), maxSEODescRunes)
		}
		ogImageAlt = fmt.Sprintf("%s 倍率监控服务 RatioWatch 月度中转站调价观察报告", month)
	}

	zhURL := joinRouteURL(base, zhRoute)
	enURL := joinRouteURL(base, enRoute)
	canonical := joinRouteURL(base, route)

	return SEOMeta{
		Route:           route,
		Lang:            lang,
		Robots:          DefaultRobotsIndex,
		Title:           title,
		Description:     desc,
		Canonical:       canonical,
		HreflangZH:      zhURL,
		HreflangEN:      enURL,
		HreflangDefault: enURL,
		OGTitle:         title,
		OGDescription:   desc,
		OGImage:         base + "/og-cover.png",
		OGImageAlt:      ogImageAlt,
		OGType:          "article",
		OGLocale:        ogLocale,
		SiteName:        siteName,
		TwitterCard:     "summary_large_image",
	}
}

// BuildGoneSEOMeta builds noindex, nofollow metadata for HTTP 410 Gone soft-blocked archives or snapshots
// (为软屏蔽返回 410 Gone 的站点档案或关联快照构建 noindex, nofollow 元数据)
func BuildGoneSEOMeta(route, host, baseURL string, isEN bool) SEOMeta {
	base := normalizeBaseURL(baseURL)
	canonical := joinRouteURL(base, route)
	zhURL := joinRouteURL(base, RouteSitesZH)
	enURL := joinRouteURL(base, RouteSitesEN)
	if isEN {
		title := cleanMetaText("Archive Removed (410 Gone) | RatioWatch", maxSEOTitleRunes)
		desc := cleanMetaText(fmt.Sprintf("The public archive for %s has been removed from public display upon verified takedown request.", host), maxSEODescRunes)
		return SEOMeta{
			Route:           route,
			Lang:            "en",
			Robots:          RobotsNoindexNofollow,
			Title:           title,
			Description:     desc,
			Canonical:       canonical,
			HreflangZH:      zhURL,
			HreflangEN:      enURL,
			HreflangDefault: enURL,
			OGTitle:         title,
			OGDescription:   desc,
			OGImage:         base + "/og-cover.png",
			OGImageAlt:      "RatioWatch Archive Removed Notice",
			OGType:          "website",
			OGLocale:        "en_US",
			SiteName:        "RatioWatch",
			TwitterCard:     "summary",
		}
	}
	title := cleanMetaText("档案已应申诉下架 (410) | 倍率监控服务 RatioWatch", maxSEOTitleRunes)
	desc := cleanMetaText(fmt.Sprintf("站点 %s 的公开档案及关联查价快照已应权益方合规申诉下架并移出搜索引擎索引。", host), maxSEODescRunes)
	return SEOMeta{
		Route:           route,
		Lang:            "zh-CN",
		Robots:          RobotsNoindexNofollow,
		Title:           title,
		Description:     desc,
		Canonical:       canonical,
		HreflangZH:      zhURL,
		HreflangEN:      enURL,
		HreflangDefault: enURL,
		OGTitle:         title,
		OGDescription:   desc,
		OGImage:         base + "/og-cover.png",
		OGImageAlt:      "倍率监控服务 RatioWatch 档案已下架说明",
		OGType:          "website",
		OGLocale:        "zh_CN",
		SiteName:        "倍率监控服务 RatioWatch",
		TwitterCard:     "summary",
	}
}

func cleanMetaText(raw string, maxRunes int) string {
	collapsed := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	return truncateRunes(collapsed, maxRunes)
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	if maxRunes <= 1 {
		return string(runes[:maxRunes])
	}
	cut := maxRunes - 1
	// Backtrack to the nearest word boundary for Latin/ASCII words so English prose is never sliced mid-word
	// (对英文/拉丁词在单词边界回退截断，避免在单词中间切碎)
	if cut > 0 && isLatinWordRune(runes[cut-1]) && isLatinWordRune(runes[cut]) {
		for i := cut - 1; i >= cut/2; i-- {
			if !isLatinWordRune(runes[i]) {
				cut = i
				break
			}
		}
	}
	return strings.TrimRight(string(runes[:cut]), " |-,·—:;.") + "…"
}

func isLatinWordRune(r rune) bool {
	if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '\'' {
		return true
	}
	return unicode.Is(unicode.Latin, r)
}

func normalizeBaseURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" || (!strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://")) {
		return DefaultPublicURL
	}
	return trimmed
}

func joinRouteURL(base, route string) string {
	if route == "" || route == "/" {
		return base + "/"
	}
	return base + route
}

// JSON-LD schema structs marshaled strictly via sonic.ConfigStd (zero string concatenation, zero fabricated ratings)
// (JSON-LD 结构体定义，严格经 sonic.ConfigStd 序列化，严禁手拼 JSON 或虚构评分)
type ldImageObject struct {
	Type   string `json:"@type"`
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type ldOrganization struct {
	Type string         `json:"@type"`
	Name string         `json:"name"`
	URL  string         `json:"url"`
	Logo *ldImageObject `json:"logo,omitempty"`
}

type ldOffer struct {
	Type          string `json:"@type"`
	Price         string `json:"price"`
	PriceCurrency string `json:"priceCurrency"`
	Availability  string `json:"availability"`
}

type ldSoftwareApplication struct {
	Context             string         `json:"@context"`
	Type                string         `json:"@type"`
	Name                string         `json:"name"`
	AlternateName       []string       `json:"alternateName"`
	ApplicationCategory string         `json:"applicationCategory"`
	OperatingSystem     string         `json:"operatingSystem"`
	SoftwareVersion     string         `json:"softwareVersion"`
	URL                 string         `json:"url"`
	Image               string         `json:"image"`
	SameAs              []string       `json:"sameAs"`
	License             string         `json:"license"`
	CodeRepository      string         `json:"codeRepository"`
	InLanguage          string         `json:"inLanguage"`
	Offers              ldOffer        `json:"offers"`
	FeatureList         []string       `json:"featureList"`
	Publisher           ldOrganization `json:"publisher"`
	Description         string         `json:"description"`
}

type ldWebSite struct {
	Context     string         `json:"@context"`
	Type        string         `json:"@type"`
	Name        string         `json:"name"`
	Alternate   []string       `json:"alternateName"`
	URL         string         `json:"url"`
	InLanguage  []string       `json:"inLanguage"`
	Description string         `json:"description"`
	Publisher   ldOrganization `json:"publisher"`
}

type ldWebPage struct {
	Context      string         `json:"@context"`
	Type         string         `json:"@type"`
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	URL          string         `json:"url"`
	InLanguage   string         `json:"inLanguage"`
	DateModified string         `json:"dateModified,omitempty"`
	IsPartOf     string         `json:"isPartOf,omitempty"`
	Publisher    ldOrganization `json:"publisher"`
}

type ldCollectionPage struct {
	Context     string         `json:"@context"`
	Type        string         `json:"@type"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	URL         string         `json:"url"`
	InLanguage  string         `json:"inLanguage"`
	Publisher   ldOrganization `json:"publisher"`
}

type ldItemListEntry struct {
	Type     string `json:"@type"`
	Position int    `json:"position"`
	Name     string `json:"name"`
	URL      string `json:"url"`
}

type ldItemList struct {
	Context         string            `json:"@context"`
	Type            string            `json:"@type"`
	Name            string            `json:"name"`
	NumberOfItems   int               `json:"numberOfItems"`
	ItemListElement []ldItemListEntry `json:"itemListElement"`
}

type ldDataset struct {
	Context          string         `json:"@context"`
	Type             string         `json:"@type"`
	Name             string         `json:"name"`
	Description      string         `json:"description"`
	URL              string         `json:"url"`
	InLanguage       string         `json:"inLanguage"`
	License          string         `json:"license"`
	IsAccessibleFree bool           `json:"isAccessibleForFree"`
	DateModified     string         `json:"dateModified,omitempty"`
	Creator          ldOrganization `json:"creator"`
	VariableMeasured []string       `json:"variableMeasured,omitempty"`
}

type ldAnswer struct {
	Type string `json:"@type"`
	Text string `json:"text"`
}

type ldQuestion struct {
	Type           string   `json:"@type"`
	Name           string   `json:"name"`
	AcceptedAnswer ldAnswer `json:"acceptedAnswer"`
}

type ldFAQPage struct {
	Context    string       `json:"@context"`
	Type       string       `json:"@type"`
	InLanguage string       `json:"inLanguage"`
	MainEntity []ldQuestion `json:"mainEntity"`
}

type ldHowToStep struct {
	Type     string `json:"@type"`
	Position int    `json:"position"`
	Name     string `json:"name"`
	Text     string `json:"text"`
	URL      string `json:"url"`
}

type ldHowTo struct {
	Context     string        `json:"@context"`
	Type        string        `json:"@type"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	InLanguage  string        `json:"inLanguage"`
	TotalTime   string        `json:"totalTime"`
	Step        []ldHowToStep `json:"step"`
}

type ldArticle struct {
	Context       string         `json:"@context"`
	Type          string         `json:"@type"`
	Headline      string         `json:"headline"`
	Description   string         `json:"description"`
	InLanguage    string         `json:"inLanguage"`
	URL           string         `json:"url"`
	Image         string         `json:"image"`
	DatePublished string         `json:"datePublished"`
	DateModified  string         `json:"dateModified"`
	Author        ldOrganization `json:"author"`
	Publisher     ldOrganization `json:"publisher"`
}

type ldBreadcrumbItem struct {
	Type     string `json:"@type"`
	Position int    `json:"position"`
	Name     string `json:"name"`
	Item     string `json:"item"`
}

type ldBreadcrumbList struct {
	Context         string             `json:"@context"`
	Type            string             `json:"@type"`
	ItemListElement []ldBreadcrumbItem `json:"itemListElement"`
}

func defaultLDOrg(baseURL string) ldOrganization {
	base := normalizeBaseURL(baseURL)
	return ldOrganization{
		Type: "Organization",
		Name: "origincoder-org",
		URL:  RepoURL,
		Logo: &ldImageObject{
			Type:   "ImageObject",
			URL:    base + "/favicon-192x192.png",
			Width:  192,
			Height: 192,
		},
	}
}

func resolveSoftwareVersion() string {
	v := strings.TrimSpace(buildinfo.Get().Version)
	if v == "" || strings.EqualFold(v, "dev") || strings.EqualFold(v, "unknown") {
		return defaultSoftwareVersion
	}
	return v
}

func buildHomeJSONLD(meta SEOMeta, baseURL string, home HomeContent) ([]template.HTML, error) {
	base := normalizeBaseURL(baseURL)
	org := defaultLDOrg(base)

	app := ldSoftwareApplication{
		Context:             "https://schema.org",
		Type:                "SoftwareApplication",
		Name:                meta.SiteName,
		AlternateName:       []string{"倍率监控服务 RatioWatch", "RatioWatch", "RatioWatch (AI API Relay Ratio Monitor)", "origincoder-org/ratiowatch"},
		ApplicationCategory: "DeveloperApplication",
		OperatingSystem:     "Web, Linux, macOS, Windows, Docker, Kubernetes",
		SoftwareVersion:     resolveSoftwareVersion(),
		URL:                 meta.Canonical,
		Image:               base + "/og-cover.png",
		SameAs:              []string{RepoURL},
		License:             LicenseURL,
		CodeRepository:      RepoURL,
		InLanguage:          meta.Lang,
		Offers: ldOffer{
			Type:          "Offer",
			Price:         "0",
			PriceCurrency: "USD",
			Availability:  "https://schema.org/InStock",
		},
		FeatureList: home.SchemaFeatures,
		Publisher:   org,
		Description: meta.Description,
	}

	site := ldWebSite{
		Context:     "https://schema.org",
		Type:        "WebSite",
		Name:        meta.SiteName,
		Alternate:   []string{"倍率监控服务 RatioWatch", "RatioWatch"},
		URL:         base + "/",
		InLanguage:  []string{"zh-CN", "en"},
		Description: meta.Description,
		Publisher:   org,
	}

	questions := make([]ldQuestion, 0, len(home.FAQs))
	for _, item := range home.FAQs {
		questions = append(questions, ldQuestion{
			Type: "Question",
			Name: item.Question,
			AcceptedAnswer: ldAnswer{
				Type: "Answer",
				Text: item.Answer,
			},
		})
	}
	faq := ldFAQPage{
		Context:    "https://schema.org",
		Type:       "FAQPage",
		InLanguage: meta.Lang,
		MainEntity: questions,
	}

	return marshalJSONLDBlocks(app, faq, site)
}

func buildDocJSONLD(meta SEOMeta, baseURL string, doc DocContent) ([]template.HTML, error) {
	org := defaultLDOrg(baseURL)

	steps := make([]ldHowToStep, 0, len(doc.Sections))
	for idx, sec := range doc.Sections {
		summary := sec.Title
		if len(sec.Paragraphs) > 0 {
			summary = sec.Paragraphs[0]
		}
		steps = append(steps, ldHowToStep{
			Type:     "HowToStep",
			Position: idx + 1,
			Name:     sec.Title,
			Text:     summary,
			URL:      meta.Canonical + "#" + sec.ID,
		})
	}

	howTo := ldHowTo{
		Context:     "https://schema.org",
		Type:        "HowTo",
		Name:        doc.H1,
		Description: meta.Description,
		InLanguage:  meta.Lang,
		TotalTime:   doc.HowToDuration,
		Step:        steps,
	}

	article := ldArticle{
		Context:       "https://schema.org",
		Type:          "TechArticle",
		Headline:      doc.H1,
		Description:   meta.Description,
		InLanguage:    meta.Lang,
		URL:           meta.Canonical,
		Image:         meta.OGImage,
		DatePublished: LastModifiedDate,
		DateModified:  LastModifiedDate,
		Author:        org,
		Publisher:     org,
	}

	homeURL := joinRouteURL(normalizeBaseURL(baseURL), doc.HomeRoute)
	breadcrumb := ldBreadcrumbList{
		Context: "https://schema.org",
		Type:    "BreadcrumbList",
		ItemListElement: []ldBreadcrumbItem{
			{
				Type:     "ListItem",
				Position: 1,
				Name:     doc.BreadcrumbHome,
				Item:     homeURL,
			},
			{
				Type:     "ListItem",
				Position: 2,
				Name:     doc.BreadcrumbCurrent,
				Item:     meta.Canonical,
			},
		},
	}

	return marshalJSONLDBlocks(howTo, article, breadcrumb)
}

func buildSitesJSONLD(meta SEOMeta, baseURL string, items []PublicSiteSummary, isEN bool) ([]template.HTML, error) {
	org := defaultLDOrg(baseURL)
	base := normalizeBaseURL(baseURL)

	collection := ldCollectionPage{
		Context:     "https://schema.org",
		Type:        "CollectionPage",
		Name:        meta.Title,
		Description: meta.Description,
		URL:         meta.Canonical,
		InLanguage:  meta.Lang,
		Publisher:   org,
	}

	listElems := make([]ldItemListEntry, 0, len(items))
	sitePrefix := "/site/"
	homeRoute := RouteHomeZH
	homeLabel := "首页"
	currLabel := "公开观察榜"
	if isEN {
		sitePrefix = "/en/site/"
		homeRoute = RouteHomeEN
		homeLabel = "Home"
		currLabel = "Public Directory"
	}
	for idx, item := range items {
		listElems = append(listElems, ldItemListEntry{
			Type:     "ListItem",
			Position: idx + 1,
			Name:     item.Host,
			URL:      joinRouteURL(base, sitePrefix+url.PathEscape(item.Host)),
		})
	}
	itemList := ldItemList{
		Context:         "https://schema.org",
		Type:            "ItemList",
		Name:            currLabel,
		NumberOfItems:   len(listElems),
		ItemListElement: listElems,
	}

	breadcrumb := ldBreadcrumbList{
		Context: "https://schema.org",
		Type:    "BreadcrumbList",
		ItemListElement: []ldBreadcrumbItem{
			{
				Type:     "ListItem",
				Position: 1,
				Name:     homeLabel,
				Item:     joinRouteURL(base, homeRoute),
			},
			{
				Type:     "ListItem",
				Position: 2,
				Name:     currLabel,
				Item:     meta.Canonical,
			},
		},
	}

	return marshalJSONLDBlocks(collection, itemList, breadcrumb)
}

func buildSiteProfileJSONLD(meta SEOMeta, baseURL string, profile *PublicSiteProfile, isEN bool) ([]template.HTML, error) {
	org := defaultLDOrg(baseURL)
	base := normalizeBaseURL(baseURL)

	modDate := FormatDateUTC(profile.Site.UpdatedAt, LastModifiedDate)
	if modDate == LastModifiedDate && !profile.Site.LastOKAt.IsZero() {
		modDate = FormatDateUTC(profile.Site.LastOKAt, LastModifiedDate)
	}

	dataset := ldDataset{
		Context:          "https://schema.org",
		Type:             "Dataset",
		Name:             meta.Title,
		Description:      meta.Description,
		URL:              meta.Canonical,
		InLanguage:       meta.Lang,
		License:          LicenseURL,
		IsAccessibleFree: true,
		DateModified:     modDate,
		Creator:          org,
		VariableMeasured: []string{
			"group_ratio_micros",
			"delta_bps_30d",
			"observed_days",
			"group_rename_or_removal_events",
		},
	}

	webPage := ldWebPage{
		Context:      "https://schema.org",
		Type:         "WebPage",
		Name:         meta.Title,
		Description:  meta.Description,
		URL:          meta.Canonical,
		InLanguage:   meta.Lang,
		DateModified: modDate,
		IsPartOf:     base + "/",
		Publisher:    org,
	}

	homeRoute := RouteHomeZH
	sitesRoute := RouteSitesZH
	homeLabel := "首页"
	sitesLabel := "公开观察榜"
	if isEN {
		homeRoute = RouteHomeEN
		sitesRoute = RouteSitesEN
		homeLabel = "Home"
		sitesLabel = "Public Directory"
	}
	breadcrumb := ldBreadcrumbList{
		Context: "https://schema.org",
		Type:    "BreadcrumbList",
		ItemListElement: []ldBreadcrumbItem{
			{
				Type:     "ListItem",
				Position: 1,
				Name:     homeLabel,
				Item:     joinRouteURL(base, homeRoute),
			},
			{
				Type:     "ListItem",
				Position: 2,
				Name:     sitesLabel,
				Item:     joinRouteURL(base, sitesRoute),
			},
			{
				Type:     "ListItem",
				Position: 3,
				Name:     profile.Site.Host,
				Item:     meta.Canonical,
			},
		},
	}

	return marshalJSONLDBlocks(dataset, webPage, breadcrumb)
}

func buildSnapshotJSONLD(meta SEOMeta, baseURL string, snap *PublicSnapshotDetail, isEN bool) ([]template.HTML, error) {
	org := defaultLDOrg(baseURL)
	base := normalizeBaseURL(baseURL)

	dataset := ldDataset{
		Context:          "https://schema.org",
		Type:             "Dataset",
		Name:             meta.Title,
		Description:      meta.Description,
		URL:              meta.Canonical,
		InLanguage:       meta.Lang,
		License:          LicenseURL,
		IsAccessibleFree: true,
		DateModified:     FormatDateUTC(snap.ProbedAt, LastModifiedDate),
		Creator:          org,
		VariableMeasured: []string{
			"group_ratio_micros",
			"public_group_count",
		},
	}

	homeRoute := RouteHomeZH
	sitesRoute := RouteSitesZH
	homeLabel := "首页"
	sitesLabel := "公开观察榜"
	if isEN {
		homeRoute = RouteHomeEN
		sitesRoute = RouteSitesEN
		homeLabel = "Home"
		sitesLabel = "Public Directory"
	}
	breadcrumb := ldBreadcrumbList{
		Context: "https://schema.org",
		Type:    "BreadcrumbList",
		ItemListElement: []ldBreadcrumbItem{
			{
				Type:     "ListItem",
				Position: 1,
				Name:     homeLabel,
				Item:     joinRouteURL(base, homeRoute),
			},
			{
				Type:     "ListItem",
				Position: 2,
				Name:     sitesLabel,
				Item:     joinRouteURL(base, sitesRoute),
			},
			{
				Type:     "ListItem",
				Position: 3,
				Name:     snap.ShortID,
				Item:     meta.Canonical,
			},
		},
	}

	return marshalJSONLDBlocks(dataset, breadcrumb)
}

func buildCompareJSONLD(meta SEOMeta, baseURL string, content CompareContent, isEN bool) ([]template.HTML, error) {
	org := defaultLDOrg(baseURL)
	base := normalizeBaseURL(baseURL)

	article := ldArticle{
		Context:       "https://schema.org",
		Type:          "Article",
		Headline:      content.H1,
		Description:   meta.Description,
		InLanguage:    meta.Lang,
		URL:           meta.Canonical,
		Image:         meta.OGImage,
		DatePublished: LastModifiedDate,
		DateModified:  LastModifiedDate,
		Author:        org,
		Publisher:     org,
	}

	questions := make([]ldQuestion, 0, len(content.FAQs))
	for _, item := range content.FAQs {
		questions = append(questions, ldQuestion{
			Type: "Question",
			Name: item.Question,
			AcceptedAnswer: ldAnswer{
				Type: "Answer",
				Text: item.Answer,
			},
		})
	}
	faq := ldFAQPage{
		Context:    "https://schema.org",
		Type:       "FAQPage",
		InLanguage: meta.Lang,
		MainEntity: questions,
	}

	homeRoute := RouteHomeZH
	homeLabel := "首页"
	if isEN {
		homeRoute = RouteHomeEN
		homeLabel = "Home"
	}
	breadcrumb := ldBreadcrumbList{
		Context: "https://schema.org",
		Type:    "BreadcrumbList",
		ItemListElement: []ldBreadcrumbItem{
			{
				Type:     "ListItem",
				Position: 1,
				Name:     homeLabel,
				Item:     joinRouteURL(base, homeRoute),
			},
			{
				Type:     "ListItem",
				Position: 2,
				Name:     "Veridrop vs RatioWatch",
				Item:     meta.Canonical,
			},
		},
	}

	return marshalJSONLDBlocks(article, faq, breadcrumb)
}

func buildReportsIndexJSONLD(meta SEOMeta, baseURL string, reports []PublicReportSummary, isEN bool) ([]template.HTML, error) {
	org := defaultLDOrg(baseURL)
	base := normalizeBaseURL(baseURL)

	collection := ldCollectionPage{
		Context:     "https://schema.org",
		Type:        "CollectionPage",
		Name:        meta.Title,
		Description: meta.Description,
		URL:         meta.Canonical,
		InLanguage:  meta.Lang,
		Publisher:   org,
	}

	prefix := "/reports/"
	homeRoute := RouteHomeZH
	homeLabel := "首页"
	currLabel := "月度观察报告"
	if isEN {
		prefix = "/en/reports/"
		homeRoute = RouteHomeEN
		homeLabel = "Home"
		currLabel = "Monthly Reports"
	}
	elems := make([]ldItemListEntry, 0, len(reports))
	for idx, r := range reports {
		elems = append(elems, ldItemListEntry{
			Type:     "ListItem",
			Position: idx + 1,
			Name:     r.MonthKey,
			URL:      joinRouteURL(base, prefix+url.PathEscape(r.MonthKey)),
		})
	}
	itemList := ldItemList{
		Context:         "https://schema.org",
		Type:            "ItemList",
		Name:            currLabel,
		NumberOfItems:   len(elems),
		ItemListElement: elems,
	}

	breadcrumb := ldBreadcrumbList{
		Context: "https://schema.org",
		Type:    "BreadcrumbList",
		ItemListElement: []ldBreadcrumbItem{
			{
				Type:     "ListItem",
				Position: 1,
				Name:     homeLabel,
				Item:     joinRouteURL(base, homeRoute),
			},
			{
				Type:     "ListItem",
				Position: 2,
				Name:     currLabel,
				Item:     meta.Canonical,
			},
		},
	}

	return marshalJSONLDBlocks(collection, itemList, breadcrumb)
}

func buildReportDetailJSONLD(meta SEOMeta, baseURL string, report *PublicReportDetail, isEN bool) ([]template.HTML, error) {
	org := defaultLDOrg(baseURL)
	base := normalizeBaseURL(baseURL)

	pubDate := FormatDateUTC(report.Summary.PublishedAt, LastModifiedDate)
	modDate := FormatDateUTC(report.Summary.UpdatedAt, pubDate)

	article := ldArticle{
		Context:       "https://schema.org",
		Type:          "Article",
		Headline:      meta.Title,
		Description:   meta.Description,
		InLanguage:    meta.Lang,
		URL:           meta.Canonical,
		Image:         meta.OGImage,
		DatePublished: pubDate,
		DateModified:  modDate,
		Author:        org,
		Publisher:     org,
	}

	dataset := ldDataset{
		Context:          "https://schema.org",
		Type:             "Dataset",
		Name:             meta.Title,
		Description:      meta.Description,
		URL:              meta.Canonical,
		InLanguage:       meta.Lang,
		License:          LicenseURL,
		IsAccessibleFree: true,
		DateModified:     modDate,
		Creator:          org,
		VariableMeasured: []string{
			"observed_site_count",
			"zero_hike_site_count",
			"hike_event_count",
			"drop_event_count",
			"rename_or_remove_event_count",
		},
	}

	homeRoute := RouteHomeZH
	reportsRoute := RouteReportsZH
	homeLabel := "首页"
	reportsLabel := "月度观察报告"
	if isEN {
		homeRoute = RouteHomeEN
		reportsRoute = RouteReportsEN
		homeLabel = "Home"
		reportsLabel = "Monthly Reports"
	}
	breadcrumb := ldBreadcrumbList{
		Context: "https://schema.org",
		Type:    "BreadcrumbList",
		ItemListElement: []ldBreadcrumbItem{
			{
				Type:     "ListItem",
				Position: 1,
				Name:     homeLabel,
				Item:     joinRouteURL(base, homeRoute),
			},
			{
				Type:     "ListItem",
				Position: 2,
				Name:     reportsLabel,
				Item:     joinRouteURL(base, reportsRoute),
			},
			{
				Type:     "ListItem",
				Position: 3,
				Name:     report.Summary.MonthKey,
				Item:     meta.Canonical,
			},
		},
	}

	return marshalJSONLDBlocks(article, dataset, breadcrumb)
}

func resolveStaticLastMod(ts time.Time) string {
	if ts.IsZero() {
		return LastModifiedDate
	}
	formatted := ts.UTC().Format("2006-01-02")
	if formatted > LastModifiedDate {
		return formatted
	}
	return LastModifiedDate
}

func marshalJSONLDBlocks(values ...any) ([]template.HTML, error) {
	out := make([]template.HTML, 0, len(values))
	for _, val := range values {
		raw, err := sonic.ConfigStd.Marshal(val)
		if err != nil {
			return nil, fmt.Errorf("webpages: marshal json-ld: %w", err)
		}
		safe := escapeJSONForScript(string(raw))
		out = append(out, template.HTML("<script type=\"application/ld+json\">"+safe+"</script>"))
	}
	return out, nil
}

// escapeJSONForScript replaces HTML-significant bytes with standard RFC 8259 Unicode escapes so
// embedded JSON-LD can never break out of a <script> tag while remaining strictly valid JSON
// (用标准 JSON Unicode 转义替换 < > & 及行分隔符，防止破坏 script 标签且保持合法 JSON)
var jsonScriptEscaper = strings.NewReplacer(
	"<", `\u003c`,
	">", `\u003e`,
	"&", `\u0026`,
	"\u2028", `\u2028`,
	"\u2029", `\u2029`,
)

func escapeJSONForScript(raw string) string {
	return jsonScriptEscaper.Replace(raw)
}
