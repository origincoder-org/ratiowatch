package webpages

// NavData holds localized top-navigation text and links for the shared layout
// (保存共享顶栏与语言/主题切换所需的本地化文案和路径)
type NavData struct {
	SkipToContent   string
	HomeHref        string
	BrandAria       string
	BrandPrimary    string
	BrandSecondary  string
	LicenseBadge    string
	MainNavAria     string
	MobileNavAria   string
	SitesHref       string
	SitesLabel      string
	ReportsHref     string
	ReportsLabel    string
	GuideHref       string
	GuideLabel      string
	DeployHref      string
	DeployLabel     string
	GitHubHref      string
	LangSwitchHref  string
	LangSwitchCode  string
	LangSwitchLabel string
	LangSwitchAria  string
	ThemeToDark     string
	ThemeToLight    string
	LoginLabel      string
	RegisterLabel   string
	ConsoleLabel    string
	ConsoleAria     string
	LogoutLabel     string
	LogoutAria      string
	LoggingOutLabel string
}

// FooterLink represents a single link item inside the 4-column open-source footer
// (4 栏权威开源页脚中的单条导航链接)
type FooterLink struct {
	Label    string
	Href     string
	External bool
	Hreflang string
}

// FooterColumn groups links under one heading in the shared footer
// (页脚右侧三栏中的单栏标题与链接集合)
type FooterColumn struct {
	Title string
	Links []FooterLink
}

// FooterData drives the shared 4-column footer and bottom trust bar across all public SSR pages
// (驱动全部公开 SSR 页共用的 4 栏开源页脚与底栏信任条)
type FooterData struct {
	AriaLabel    string
	Tagline      string
	Statement    string
	Columns      []FooterColumn
	MirrorLabel  string
	Copyright    string
	LicenseLabel string
	TrustLine    string
	StarCTA      string
}

// AuthModalData holds localized copy for the shared Scheme B split telemetry auth modal dialog
// (保存全站共用的方案 B 双栏信号预览登录/注册弹框本地化文案)
type AuthModalData struct {
	AsideHeadline               string
	MiniGroup                   string
	MiniDelta                   string
	MiniOldRatio                string
	MiniNewRatio                string
	MiniHost                    string
	MiniStatus                  string
	Facts                       []string
	CloseAria                   string
	LoginTitle                  string
	LoginSub                    string
	RegisterTitle               string
	RegisterSub                 string
	EmailLabel                  string
	EmailPlaceholder            string
	PasswordLabel               string
	LoginPasswordPlaceholder    string
	RegisterPasswordPlaceholder string
	PasswordHint                string
	ShowPasswordAria            string
	HidePasswordAria            string
	NicknameLabel               string
	OptionalLabel               string
	NicknamePlaceholder         string
	LoginSubmit                 string
	LoginSubmitting             string
	RegisterSubmit              string
	RegisterSubmitting          string
	SwitchToRegisterHint        string
	SwitchToRegisterBtn         string
	SwitchToLoginHint           string
	SwitchToLoginBtn            string
	PrefillLoginTpl             string
	PrefillRegisterTpl          string
	EmailInvalid                string
	PasswordRequired            string
	PasswordInvalid             string
	NetworkError                string
	TurnstileLabel              string
	TurnstileLoading            string
	TurnstileRequired           string
	TurnstileExpired            string
	TurnstileLoadFailed         string
	TurnstileMisconfigured      string
	TurnstileRetry              string
	RegisterDisabledNotice      string
}

// BadgeItem pairs a short label with a semantic CSS class (badge-pri, badge-up, badge-down, badge-warn)
// (徽章文案与语义样式类配对)
type BadgeItem struct {
	Label string
	Class string
}

// AlertTextSpan represents one strongly typed inline text run inside a home alert bubble
// (首页告警气泡中的单段强类型行内文本，避免裸 template.HTML 拼接)
type AlertTextSpan struct {
	Text string
	Kind string
	Tone string
}

// AlertBubbleItem renders one bullet detail line inside an alert bubble section
// (告警气泡小节内的单条键值明细行)
type AlertBubbleItem struct {
	Label string
	Spans []AlertTextSpan
}

// AlertBubbleSection renders one vertical section inside an alert bubble
// (告警气泡内的单个纵向结构化小节，与真实手机端上下单列排布 1:1 一致)
type AlertBubbleSection struct {
	Heading string
	Items   []AlertBubbleItem
}

// AlertBubbleSample renders one channel switcher button and its SSR push bubble in #panel-alert
// (首屏 #panel-alert 中单个渠道切换按钮及其服务端预渲染的真实推送气泡)
type AlertBubbleSample struct {
	ID               string
	SwitchLabel      string
	ChannelName      string
	ChannelMeta      string
	BotName          string
	StatusBadge      string
	StatusBadgeClass string
	Emoji            string
	Title            string
	TitleClass       string
	QuoteClass       string
	Summary          []AlertTextSpan
	Sections         []AlertBubbleSection
	Tip              string
	FootLeft         string
	FootRight        string
}

// FeatureCard renders one engineering capability block inside #features
// (#features 区块中的单个核心工程能力卡片)
type FeatureCard struct {
	ID    string
	Icon  string
	Title string
	Desc  string
	Specs []BadgeItem
}

// StepCard renders one onboarding step inside #how-it-works
// (#how-it-works 三步接入区块中的单步说明卡片)
type StepCard struct {
	Num   string
	Title string
	Desc  string
}

// BulletItem pairs a bold lead phrase with its body description
// (加粗导语与正文配对的列表条目)
type BulletItem struct {
	Lead string
	Body string
}

// FAQItem holds one question and answer shared 1:1 between visible <details> and FAQPage JSON-LD.
// Optional Link* fields render a safe inline external link in HTML while Answer stays plain text for JSON-LD.
// (供首页可见 FAQ 折叠列表与 FAQPage JSON-LD 严格 1:1 共用的问答对；可选 Link 字段在页面安全渲染外链，JSON-LD 始终保持纯文本)
type FAQItem struct {
	Question     string
	Answer       string
	AnswerPrefix string
	LinkText     string
	LinkHref     string
	AnswerSuffix string
}

// DeployTab renders one self-hosting deployment method mode button, tab, and code panel inside #self-host
// (#self-host 区块中单个自托管部署方式的左侧模式按钮、右侧 Tab 标签与代码面板)
type DeployTab struct {
	ID        string
	ModeLabel string
	TabLabel  string
	CodeLabel string
	CopyAria  string
	Code      string
	Foot      string
}

// HomeContent holds all localized copy for / and /en
// (首页 / 与 /en 的全部本地化结构化内容)
type HomeContent struct {
	HeroLine1                 string
	HeroLine2                 string
	AnswerCapsule             string
	QuickTitle                string
	QuickNote                 string
	QuickInputLabel           string
	QuickPlaceholder          string
	QuickSubmit               string
	ProtoGroupAria            string
	ProtoAuto                 string
	CustomPathToggle          string
	CustomPathLabel           string
	CustomPathPlaceholder     string
	OptInLabelStrong          string
	OptInLabelTail            string
	ShowPublishOption         bool
	DefaultPublishSnapshot    bool
	SamplePrefix              string
	FeaturedSites             []PublicSiteSummary
	RadarRows                 []RadarRowView
	PublicRadarHeading        string
	PublicRadarLead           string
	PublicRadarCTA            string
	PublicRadarCompareCTA     string
	PublicRadarEmpty          string
	PublicRadarBoardTitle     string
	PublicRadarBoardNote      string
	PublicRadarLegendAria     string
	PublicRadarLegendOK       string
	PublicRadarLegendWarn     string
	PublicRadarLegendEmpty    string
	PublicRadarDaysUnit       string
	PublicRadarGroupsUnit     string
	PublicRadarZeroHike       string
	PublicRadarPartner        string
	PublicRadarVerified       string
	PublicRadarViewProfile    string
	PublicRadarVisitOfficial  string
	QuickDlgVisitSite         string
	QuickDlgClose             string
	QuickDlgKPIGroups         string
	QuickDlgKPIMin            string
	QuickDlgKPIMedian         string
	QuickDlgKPIMax            string
	QuickDlgSearchAria        string
	QuickDlgSearchPlaceholder string
	QuickDlgSortAria          string
	QuickDlgSortDefault       string
	QuickDlgSortAsc           string
	QuickDlgSortDesc          string
	HeroPrimaryCTA            string
	HeroSecondaryCTA          string
	HeroConsoleCTA            string
	HeroFacts                 []string
	PreviewAria               string
	PreviewTopTitle           string
	PreviewCadence            string
	PreviewTabsAria           string
	TabToday                  string
	TabTrend                  string
	TabAlert                  string
	FeedBaselineLabel         string
	BadgeChanged              string
	BadgeExceeded             string
	BadgeMissing              string
	Row1AlertBadge            string
	Row1PrevName              string
	Row2CapBadge              string
	Row3CapBadge              string
	Row3CustomPath            string
	Row3FlatBadge             string
	Row4MissingBadge          string
	Row4Candidate             string
	Row4RebindAction          string
	Row4RebindBadge           string
	ChartExceededBadge        string
	ChartSubtitle             string
	ChartPeriodDelta          string
	KPILatest                 string
	KPICap                    string
	KPIMin                    string
	KPIMax                    string
	ChartAria                 string
	ChartThresholdTag         string
	ChartLegendCurve          string
	ChartLegendThreshold      string
	ChartLegendNote           string
	AlertSwitcherAria         string
	AlertBubbles              []AlertBubbleSample
	AlertStripSummary         string
	AlertStripSecurity        string
	FeaturesHeading           string
	FeaturesLead              string
	Features                  []FeatureCard
	StepsHeading              string
	StepsLead                 string
	Steps                     []StepCard
	SelfHostHeading           string
	SelfHostLead              string
	SelfHostBullets           []BulletItem
	SelfHostDeployCTA         string
	SelfHostGuideCTA          string
	SelfHostTabsAria          string
	SelfHostTabs              []DeployTab
	CopyLabel                 string
	CopiedLabel               string
	CopyFailedLabel           string
	FAQHeading                string
	FAQLead                   string
	FAQs                      []FAQItem
	SchemaFeatures            []string
}

// DocTable renders a responsive semantic data table inside /guide or /deploy
// (文档页中的响应式语义数据表格)
type DocTable struct {
	Caption string
	Headers []string
	Rows    [][]string
}

// DocCodeBlock renders a dark code block with an accessible copy button
// (文档页中带一键复制按钮的代码卡片)
type DocCodeBlock struct {
	Label    string
	CopyAria string
	Body     string
	Foot     string
}

// DocCallout renders a highlighted informational or warning callout box
// (文档页中的重点提示或安全提醒卡片)
type DocCallout struct {
	Warn  bool
	Title string
	Body  string
}

// DocSection represents one anchored section in /guide or /deploy (also feeds HowToStep JSON-LD)
// (文档页单个带真实 #anchor 的章节，同时驱动 HowToStep JSON-LD)
type DocSection struct {
	ID         string
	TOCLabel   string
	Title      string
	Paragraphs []string
	Bullets    []BulletItem
	Table      *DocTable
	Code       *DocCodeBlock
	Callout    *DocCallout
}

// DocContent holds all localized copy for /guide, /en/guide, /deploy, and /en/deploy
// (使用文档页与开源部署手册页的全部本地化内容)
type DocContent struct {
	HomeRoute           string
	HowToDuration       string
	BreadcrumbAria      string
	BreadcrumbHome      string
	BreadcrumbCurrent   string
	H1                  string
	AnswerCapsule       string
	MetaBadges          []BadgeItem
	TOCAria             string
	TOCTitle            string
	SidePrimaryCTA      string
	CrossDocHref        string
	CrossDocLabel       string
	CopyLabel           string
	CopiedLabel         string
	CopyFailedLabel     string
	Sections            []DocSection
	NextTitle           string
	NextDesc            string
	BackQuickCheckLabel string
}

func buildNav(isEN bool, switchHref string) NavData {
	if isEN {
		if switchHref == "" {
			switchHref = RouteHomeZH
		}
		return NavData{
			SkipToContent:   "Skip to main content",
			HomeHref:        RouteHomeEN,
			BrandAria:       "RatioWatch Home",
			BrandPrimary:    "RatioWatch",
			BrandSecondary:  "",
			LicenseBadge:    "MIT",
			MainNavAria:     "Primary navigation",
			MobileNavAria:   "Mobile navigation",
			SitesHref:       RouteSitesEN,
			SitesLabel:      "Directory",
			ReportsHref:     RouteReportsEN,
			ReportsLabel:    "Reports",
			GuideHref:       RouteGuideEN,
			GuideLabel:      "User Guide",
			DeployHref:      RouteDeployEN,
			DeployLabel:     "Deploy",
			GitHubHref:      RepoURL,
			LangSwitchHref:  switchHref,
			LangSwitchCode:  "zh-CN",
			LangSwitchLabel: "中文",
			LangSwitchAria:  "切换到简体中文",
			ThemeToDark:     "Switch to dark theme",
			ThemeToLight:    "Switch to light theme",
			LoginLabel:      "Sign in",
			RegisterLabel:   "Sign up",
			ConsoleLabel:    "Open Console",
			ConsoleAria:     "Open RatioWatch Console",
			LogoutLabel:     "Sign out",
			LogoutAria:      "Sign out of your account",
			LoggingOutLabel: "Signing out…",
		}
	}

	if switchHref == "" {
		switchHref = RouteHomeEN
	}
	return NavData{
		SkipToContent:   "跳至正文内容",
		HomeHref:        RouteHomeZH,
		BrandAria:       "倍率监控服务 RatioWatch 首页",
		BrandPrimary:    "倍率监控服务",
		BrandSecondary:  "RatioWatch",
		LicenseBadge:    "MIT 开源",
		MainNavAria:     "主导航",
		MobileNavAria:   "移动端导航",
		SitesHref:       RouteSitesZH,
		SitesLabel:      "公开榜",
		ReportsHref:     RouteReportsZH,
		ReportsLabel:    "月报",
		GuideHref:       RouteGuideZH,
		GuideLabel:      "使用文档",
		DeployHref:      RouteDeployZH,
		DeployLabel:     "部署手册",
		GitHubHref:      RepoURL,
		LangSwitchHref:  switchHref,
		LangSwitchCode:  "en",
		LangSwitchLabel: "EN",
		LangSwitchAria:  "Switch to English",
		ThemeToDark:     "切换到深色主题",
		ThemeToLight:    "切换到浅色主题",
		LoginLabel:      "登录",
		RegisterLabel:   "免费注册",
		ConsoleLabel:    "进入控制台",
		ConsoleAria:     "进入倍率监控服务控制台",
		LogoutLabel:     "退出登录",
		LogoutAria:      "退出当前账号登录",
		LoggingOutLabel: "退出中…",
	}
}

func buildFooter(isEN bool) FooterData {
	if isEN {
		return FooterData{
			AriaLabel: "Site navigation and open-source notice",
			Tagline:   "Open-Source AI API Relay Group Ratio Monitor & Public Transparency Archive",
			Statement: "Reads public group multiplier endpoints for Sub2API and New API only. Strictly neutral, MIT open source, zero user API keys collected or stored.",
			Columns: []FooterColumn{
				{
					Title: "Project",
					Links: []FooterLink{
						{Label: "GitHub Repository", Href: RepoURL, External: true},
						{Label: "MIT License", Href: RepoURL + "/blob/main/LICENSE", External: true},
						{Label: "Security Policy", Href: RouteDeployEN + "#security"},
						{Label: "Issues & Contributing", Href: RepoURL + "/issues", External: true},
						{Label: "简体中文首页", Href: RouteHomeZH, Hreflang: "zh-CN"},
					},
				},
				{
					Title: "Public Archives & Features",
					Links: []FooterLink{
						{Label: "Keyless Instant Check", Href: RouteHomeEN + "#quick-check"},
						{Label: "Public Relay Directory", Href: RouteSitesEN},
						{Label: "Veridrop vs RatioWatch", Href: RouteCompareVeridropEN},
						{Label: "Monthly Ratio Reports", Href: RouteReportsEN},
						{Label: "Sub2API Ratio Monitor", Href: RouteGuideEN + "#sub2api"},
						{Label: "New API Ratio Monitor", Href: RouteGuideEN + "#newapi"},
						{Label: "Threshold & Rename Alerts", Href: RouteHomeEN + "#threshold-alert"},
					},
				},
				{
					Title: "Resources",
					Links: []FooterLink{
						{Label: "Usage Guide", Href: RouteGuideEN},
						{Label: "Self-Hosting Guide", Href: RouteDeployEN},
						{Label: "FAQ", Href: RouteHomeEN + "#faq"},
					},
				},
			},
			MirrorLabel:  "Regional Access Mirror:",
			Copyright:    "© 2026 RatioWatch",
			LicenseLabel: "MIT License",
			TrustLine:    "Objective records · Public endpoints only · Zero API key storage",
			StarCTA:      "Star on GitHub",
		}
	}

	return FooterData{
		AriaLabel: "站点导航与开源声明",
		Tagline:   "AI API 中转站分组倍率监控与公开透明度留痕服务",
		Statement: "仅读取 Sub2API 与 New API 公开分组倍率接口，客观留痕不做主观评分。代码完全 MIT 开源可审计，不采集不保存任何用户 API Key。",
		Columns: []FooterColumn{
			{
				Title: "项目",
				Links: []FooterLink{
					{Label: "GitHub 源码", Href: RepoURL, External: true},
					{Label: "开源协议 (MIT)", Href: RepoURL + "/blob/main/LICENSE", External: true},
					{Label: "安全边界", Href: RouteDeployZH + "#security"},
					{Label: "问题反馈与贡献", Href: RepoURL + "/issues", External: true},
					{Label: "English Home", Href: RouteHomeEN, Hreflang: "en"},
				},
			},
			{
				Title: "公开档案与功能",
				Links: []FooterLink{
					{Label: "免 Key 即刻试测", Href: RouteHomeZH + "#quick-check"},
					{Label: "公开观察榜 (/sites)", Href: RouteSitesZH},
					{Label: "Veridrop vs RatioWatch", Href: RouteCompareVeridropZH},
					{Label: "月度调价观察报告", Href: RouteReportsZH},
					{Label: "Sub2API 分组倍率监控", Href: RouteGuideZH + "#sub2api"},
					{Label: "New API 分组倍率监控", Href: RouteGuideZH + "#newapi"},
					{Label: "上限阈值与改名下架提醒", Href: RouteHomeZH + "#threshold-alert"},
				},
			},
			{
				Title: "资源与文档",
				Links: []FooterLink{
					{Label: "使用指南", Href: RouteGuideZH},
					{Label: "开源部署手册", Href: RouteDeployZH},
					{Label: "常见问题", Href: RouteHomeZH + "#faq"},
				},
			},
		},
		MirrorLabel:  "国内访问镜像：",
		Copyright:    "© 2026 倍率监控服务 RatioWatch",
		LicenseLabel: "MIT 开源",
		TrustLine:    "客观留痕 · 仅读公开接口 · 零 API Key 留存",
		StarCTA:      "GitHub 加星支持",
	}
}

func buildAuthModal(isEN bool) AuthModalData {
	if isEN {
		return AuthModalData{
			AsideHeadline: "Never miss a relay multiplier hike",
			MiniGroup:     "claude-max",
			MiniDelta:     "+50.0%",
			MiniOldRatio:  "1.00×",
			MiniNewRatio:  "1.50×",
			MiniHost:      "relay-alpha.example.ai",
			MiniStatus:    "Alert delivered",
			Facts: []string{
				"Auto-samples public ratio endpoints every 5 min",
				"Instant alerts via WeCom, DingTalk & Telegram",
				"Zero API keys required, isolated per account",
			},
			CloseAria:                   "Close dialog",
			LoginTitle:                  "Sign in to Console",
			LoginSub:                    "Sign in with your email and password to manage watched sites",
			RegisterTitle:               "Create free account",
			RegisterSub:                 "Start 5-minute ratio tracking and upper cap alerts",
			EmailLabel:                  "Email",
			EmailPlaceholder:            "name@example.com",
			PasswordLabel:               "Password",
			LoginPasswordPlaceholder:    "Enter your password",
			RegisterPasswordPlaceholder: "8–72 characters",
			PasswordHint:                "Use 8–72 characters (bytes)",
			ShowPasswordAria:            "Show password",
			HidePasswordAria:            "Hide password",
			NicknameLabel:               "Nickname",
			OptionalLabel:               "Optional",
			NicknamePlaceholder:         "e.g. Alex",
			LoginSubmit:                 "Sign in",
			LoginSubmitting:             "Signing in…",
			RegisterSubmit:              "Create account",
			RegisterSubmitting:          "Creating account…",
			SwitchToRegisterHint:        "Don’t have an account?",
			SwitchToRegisterBtn:         "Sign up",
			SwitchToLoginHint:           "Already have an account?",
			SwitchToLoginBtn:            "Sign in",
			PrefillLoginTpl:             "After sign-in, {host} will be prefilled so you can start watching right away.",
			PrefillRegisterTpl:          "After sign-up, {host} will be prefilled to add to your watchlist.",
			EmailInvalid:                "Enter a valid email address",
			PasswordRequired:            "Enter your password",
			PasswordInvalid:             "Password must be between 8 and 72 bytes",
			NetworkError:                "Network error. Try again in a moment.",
			TurnstileLabel:              "Human verification",
			TurnstileLoading:            "Loading human verification…",
			TurnstileRequired:           "Complete the human verification check before submitting",
			TurnstileExpired:            "Verification expired. Complete the check again",
			TurnstileLoadFailed:         "Unable to load verification widget. Check your network and retry",
			TurnstileMisconfigured:      "Server human verification is misconfigured. Contact an administrator",
			TurnstileRetry:              "Retry",
			RegisterDisabledNotice:      "New account registration is currently disabled. Sign in with an existing account.",
		}
	}

	return AuthModalData{
		AsideHeadline: "不错过任何一次中转站倍率异动",
		MiniGroup:     "claude-max",
		MiniDelta:     "+50.0%",
		MiniOldRatio:  "1.00×",
		MiniNewRatio:  "1.50×",
		MiniHost:      "relay-alpha.example.ai",
		MiniStatus:    "已触达告警",
		Facts: []string{
			"每 5 分钟自动采样公开倍率接口",
			"企微、钉钉、Telegram 即时推送",
			"全程免 API Key，多账号数据隔离",
		},
		CloseAria:                   "关闭弹窗",
		LoginTitle:                  "登录控制台",
		LoginSub:                    "使用邮箱和密码继续管理你的关注站点",
		RegisterTitle:               "创建免费账号",
		RegisterSub:                 "开启 5 分钟级倍率追踪与上限阈值告警",
		EmailLabel:                  "邮箱",
		EmailPlaceholder:            "name@example.com",
		PasswordLabel:               "密码",
		LoginPasswordPlaceholder:    "请输入密码",
		RegisterPasswordPlaceholder: "8–72 位密码",
		PasswordHint:                "长度需在 8–72 位之间",
		ShowPasswordAria:            "显示密码",
		HidePasswordAria:            "隐藏密码",
		NicknameLabel:               "昵称",
		OptionalLabel:               "选填",
		NicknamePlaceholder:         "例如：运维小王",
		LoginSubmit:                 "登录控制台",
		LoginSubmitting:             "登录中…",
		RegisterSubmit:              "免费注册并进入",
		RegisterSubmitting:          "创建中…",
		SwitchToRegisterHint:        "还没有账号？",
		SwitchToRegisterBtn:         "立即注册",
		SwitchToLoginHint:           "已有账号？",
		SwitchToLoginBtn:            "前往登录",
		PrefillLoginTpl:             "登录后将自动预填站点 {host} 以便快速添加关注",
		PrefillRegisterTpl:          "注册完成后将自动预填站点 {host}，一键开启持续监控",
		EmailInvalid:                "请输入有效的邮箱地址",
		PasswordRequired:            "请输入登录密码",
		PasswordInvalid:             "密码长度需在 8–72 位（字节）之间",
		NetworkError:                "网络异常，请稍后重试",
		TurnstileLabel:              "安全验证",
		TurnstileLoading:            "正在加载人机验证…",
		TurnstileRequired:           "请先完成人机验证后再提交",
		TurnstileExpired:            "人机验证已过期，请重新完成验证",
		TurnstileLoadFailed:         "人机验证组件加载失败，请检查网络或代理后重试",
		TurnstileMisconfigured:      "服务端人机验证配置不完整，请联系管理员检查配置",
		TurnstileRetry:              "重新加载",
		RegisterDisabledNotice:      "当前已关闭新用户注册，请使用已有账号登录。",
	}
}

var homeContentZH = HomeContent{
	HeroLine1:                 "不用 API Key，只填官网地址",
	HeroLine2:                 "盯紧中转站分组倍率变化",
	AnswerCapsule:             "开源追踪 Sub2API / New API 分组倍率：免登录即查，每 5 分钟对比昨日，涨跌与超限实时推送企微、钉钉与 Telegram。",
	QuickTitle:                "免登录即刻试测倍率",
	QuickNote:                 "自动提取完整网址中的域名，零凭据直查",
	QuickInputLabel:           "中转站官网地址",
	QuickPlaceholder:          "贴入任意中转站官网地址，如 https://relay.example.com/",
	QuickSubmit:               "立即查倍率",
	ProtoGroupAria:            "协议选择",
	ProtoAuto:                 "自动识别",
	CustomPathToggle:          "自定义接口路径",
	CustomPathLabel:           "相对路径",
	CustomPathPlaceholder:     "留空用默认路径，如 /api/v1/model-plaza",
	OptInLabelStrong:          "生成可分享公开快照",
	OptInLabelTail:            "（仅含公开网址与分组倍率，零 API Key / 隐私）",
	ShowPublishOption:         true,
	DefaultPublishSnapshot:    true,
	SamplePrefix:              "公开观察站示例：",
	PublicRadarHeading:        "全网公开观察站速览",
	PublicRadarLead:           "来自社区公开查价快照与合规收录的真实客观观测样本，每 6 小时低频巡检留痕，绝不评价站点、不做主观评分。",
	PublicRadarCTA:            "查看完整公开观察榜",
	PublicRadarCompareCTA:     "Veridrop vs RatioWatch 互补指南",
	PublicRadarEmpty:          "公开观察池正在积累首批观测样本，现在就可以在上方贴入任意中转站网址生成首条永久查价快照。",
	PublicRadarBoardTitle:     "最新公开观察样本",
	PublicRadarBoardNote:      "官方推荐合作站单独标注，所有倍率与 30 天留痕均来自真实自动探测，不做主观评分与数据美化。",
	PublicRadarLegendAria:     "近 30 天点阵图例",
	PublicRadarLegendOK:       "无涨价",
	PublicRadarLegendWarn:     "当日调价",
	PublicRadarLegendEmpty:    "未观测",
	PublicRadarDaysUnit:       "天观测",
	PublicRadarGroupsUnit:     "个分组",
	PublicRadarZeroHike:       "30 天零涨价",
	PublicRadarPartner:        "官方推荐",
	PublicRadarVerified:       "官方自证公开",
	PublicRadarViewProfile:    "查看档案",
	PublicRadarVisitOfficial:  "直达官网",
	QuickDlgVisitSite:         "访问站点",
	QuickDlgClose:             "关闭",
	QuickDlgKPIGroups:         "解析分组数",
	QuickDlgKPIMin:            "最低倍率",
	QuickDlgKPIMedian:         "中位倍率",
	QuickDlgKPIMax:            "最高倍率",
	QuickDlgSearchAria:        "筛选分组名称",
	QuickDlgSearchPlaceholder: "搜索分组名（如 Claude / GPT / Gemini）…",
	QuickDlgSortAria:          "分组排序方式",
	QuickDlgSortDefault:       "默认顺序",
	QuickDlgSortAsc:           "低→高",
	QuickDlgSortDesc:          "高→低",
	HeroPrimaryCTA:            "注册账号开始监控",
	HeroSecondaryCTA:          "私有自托管",
	HeroConsoleCTA:            "进入控制台",
	HeroFacts: []string{
		"零 API Key / Token 留存",
		"不评价站点、不做排名",
		"Go 单二进制零私有依赖",
	},
	PreviewAria:          "倍率监控服务 RatioWatch 控制台实景预览",
	PreviewTopTitle:      "控制台实景预览",
	PreviewCadence:       "每 5 分钟覆盖 · 14:25 CST",
	PreviewTabsAria:      "功能演示视图",
	TabToday:             "今日涨跌对比",
	TabTrend:             "30 天波动曲线",
	TabAlert:             "多渠道告警",
	FeedBaselineLabel:    "对比基准：12-10 昨日最终值",
	BadgeChanged:         "变动 2",
	BadgeExceeded:        "超限 1",
	BadgeMissing:         "消失 1",
	Row1AlertBadge:       "超限 > 1.20×",
	Row1PrevName:         "原名 claude-pro",
	Row2CapBadge:         "上限 1.20×",
	Row3CapBadge:         "上限 1.00×",
	Row3CustomPath:       "自定义路径",
	Row3FlatBadge:        "持平",
	Row4MissingBadge:     "已消失",
	Row4Candidate:        "发现候选 vip-claude",
	Row4RebindAction:     "一键改绑",
	Row4RebindBadge:      "承接 30 天",
	ChartExceededBadge:   "已超上限",
	ChartSubtitle:        "relay-alpha.example.ai · 近 30 天真实采集日",
	ChartPeriodDelta:     "区间 +50.0%",
	KPILatest:            "最新倍率",
	KPICap:               "设定上限",
	KPIMin:               "30 日最低",
	KPIMax:               "30 日最高",
	ChartAria:            "claude-max 近 30 天倍率阶梯波动曲线，倍率由 1.00 倍升至 1.50 倍并突破 1.20 倍上限阈值参考线",
	ChartThresholdTag:    "上限 1.20×",
	ChartLegendCurve:     "分组日级倍率",
	ChartLegendThreshold: "上限阈值参考线",
	ChartLegendNote:      "仅绘真实采集日，不伪造 0× 点",
	AlertSwitcherAria:    "切换告警渠道样例",
	AlertBubbles: []AlertBubbleSample{
		{
			ID:               "wecom",
			SwitchLabel:      "企微 · 超限",
			ChannelName:      "企业微信群机器人",
			ChannelMeta:      "Markdown · 分段合并",
			BotName:          "倍率监控服务 RatioWatch",
			StatusBadge:      "超限 +0.30×",
			StatusBadgeClass: "badge-up mono",
			Emoji:            "🚨",
			Title:            "分组倍率超过设定上限",
			TitleClass:       "c-warn",
			QuoteClass:       "msg-quote--bad",
			Summary: []AlertTextSpan{
				{
					Text: "claude-max",
					Kind: "strong",
				},
				{Text: " · "},
				{
					Text: "1.00×",
					Kind: "code",
				},
				{Text: " → "},
				{
					Text: "1.50×",
					Kind: "strong",
					Tone: "c-warn",
				},
				{Text: "（上涨 +50.0% · 上限 1.20×）"},
			},
			Sections: []AlertBubbleSection{
				{
					Heading: "监控目标",
					Items: []AlertBubbleItem{
						{
							Label: "站点：",
							Spans: []AlertTextSpan{
								{
									Text: "relay-alpha.example.ai",
									Kind: "code",
								},
								{Text: "（Sub2API）"},
							},
						},
						{
							Label: "分组：",
							Spans: []AlertTextSpan{
								{
									Text: "claude-max",
									Kind: "code",
								},
								{Text: "（原 claude-pro）"},
							},
						},
					},
				},
				{
					Heading: "倍率明细",
					Items: []AlertBubbleItem{
						{
							Label: "昨日基线：",
							Spans: []AlertTextSpan{
								{
									Text: "1.00×",
									Kind: "code",
								},
							},
						},
						{
							Label: "今日最新：",
							Spans: []AlertTextSpan{
								{
									Text: "1.50×",
									Kind: "strong",
									Tone: "c-warn",
								},
								{Text: "（+50.0%）"},
							},
						},
						{
							Label: "设定上限：",
							Spans: []AlertTextSpan{
								{
									Text: "1.20×",
									Kind: "code",
								},
								{Text: "（已超限 +0.30×）"},
							},
						},
					},
				},
			},
			Tip:       "💡 同轮涨价与超限已合并为 1 条推送；回落至 1.20× 内前同倍率不重发",
			FootLeft:  "倍率监控服务 RatioWatch",
			FootRight: "2026-12-11 14:25:00 CST",
		},
		{
			ID:               "tg",
			SwitchLabel:      "TG · 改名下架",
			ChannelName:      "Telegram Bot",
			ChannelMeta:      "HTML · socks5h:// 代理",
			BotName:          "RatioWatch Bot",
			StatusBadge:      "发现候选分组",
			StatusBadgeClass: "badge-warn",
			Emoji:            "⚠️",
			Title:            "已关注分组下架或改名",
			TitleClass:       "",
			QuoteClass:       "msg-quote--warn",
			Summary: []AlertTextSpan{
				{Text: "消失分组 "},
				{
					Text: "svip-claude",
					Kind: "code",
				},
				{Text: " · 同期候选 "},
				{
					Text: "vip-claude（1.00×）",
					Kind: "strong",
				},
			},
			Sections: []AlertBubbleSection{
				{
					Heading: "监控目标",
					Items: []AlertBubbleItem{
						{
							Label: "站点：",
							Spans: []AlertTextSpan{
								{
									Text: "relay-beta.example.ai",
									Kind: "code",
								},
								{Text: "（New API）"},
							},
						},
						{
							Label: "消失分组：",
							Spans: []AlertTextSpan{
								{
									Text: "svip-claude",
									Kind: "code",
								},
							},
						},
					},
				},
				{
					Heading: "异常详情",
					Items: []AlertBubbleItem{
						{
							Label: "原因：",
							Spans: []AlertTextSpan{
								{Text: "公开接口未找到该分组"},
							},
						},
						{
							Label: "同期候选：",
							Spans: []AlertTextSpan{
								{
									Text: "vip-claude（1.00×）",
									Kind: "strong",
								},
							},
						},
						{
							Label: "全协议覆盖：",
							Spans: []AlertTextSpan{
								{Text: "Sub2API 改名与下架同样实时推送"},
							},
						},
					},
				},
			},
			Tip:       "💡 前往控制台执行「一键改绑」，自动承接近 30 天历史曲线与原上限阈值",
			FootLeft:  "倍率监控服务 RatioWatch",
			FootRight: "2026-12-11 14:25:00 CST",
		},
		{
			ID:               "ding",
			SwitchLabel:      "钉钉 · 降价",
			ChannelName:      "钉钉自定义机器人",
			ChannelMeta:      "HMAC-SHA256 加签 · 纯 Markdown",
			BotName:          "倍率监控服务 RatioWatch",
			StatusBadge:      "降价 -15.0%",
			StatusBadgeClass: "badge-down mono",
			Emoji:            "📉",
			Title:            "分组倍率下调提醒",
			TitleClass:       "",
			QuoteClass:       "msg-quote--ok",
			Summary: []AlertTextSpan{
				{
					Text: "claude-sonnet",
					Kind: "strong",
				},
				{Text: " · "},
				{
					Text: "1.00×",
					Kind: "code",
				},
				{Text: " → "},
				{
					Text: "0.85×",
					Kind: "strong",
					Tone: "c-info",
				},
				{Text: "（下跌 -15.0%）"},
			},
			Sections: []AlertBubbleSection{
				{
					Heading: "监控目标",
					Items: []AlertBubbleItem{
						{
							Label: "站点：",
							Spans: []AlertTextSpan{
								{
									Text: "relay-steady.example",
									Kind: "code",
								},
								{Text: "（Sub2API）"},
							},
						},
						{
							Label: "分组：",
							Spans: []AlertTextSpan{
								{
									Text: "claude-sonnet",
									Kind: "code",
								},
							},
						},
					},
				},
				{
					Heading: "倍率变化",
					Items: []AlertBubbleItem{
						{
							Label: "昨日基线：",
							Spans: []AlertTextSpan{
								{
									Text: "1.00×",
									Kind: "code",
								},
							},
						},
						{
							Label: "今日最新：",
							Spans: []AlertTextSpan{
								{
									Text: "0.85×",
									Kind: "strong",
									Tone: "c-info",
								},
								{Text: "（下跌 -15.0%）"},
							},
						},
						{
							Label: "设定上限：",
							Spans: []AlertTextSpan{
								{
									Text: "1.20×",
									Kind: "code",
								},
								{Text: "（安全区间）"},
							},
						},
					},
				},
			},
			Tip:       "💡 分组已降价，可按需切回主路由以降低调用成本；自动剥离企微私有标签",
			FootLeft:  "倍率监控服务 RatioWatch",
			FootRight: "2026-12-11 14:25:00 CST",
		},
	},
	AlertStripSummary:  "同轮合并防刷 · 同倍率不重发",
	AlertStripSecurity: "AES-256-GCM 密文",
	FeaturesHeading:    "面向真实监控场景的 6 项工程机制",
	FeaturesLead:       "不做浮夸的跑分与榜单，把双协议解析、整数精度、阈值防刷、多渠道加密、国内代理与安全隔离打磨到位。",
	Features: []FeatureCard{
		{
			ID:    "protocols",
			Icon:  "protocol",
			Title: "双协议原生适配，改名与下架全覆盖",
			Desc:  "直接解析 Sub2API（/api/v1/model-plaza）与 New API（/api/pricing）公开接口，支持自定义相对路径。Sub2API 按稳定 group_id 绑定，改名与下架立刻推送分段提醒且改名不断链；New API 改名或下架即时告警并支持一键改绑承接 30 天历史。",
			Specs: []BadgeItem{
				{Label: "自动识别协议", Class: "badge-pri"},
				{Label: "完整 URL 提取域名"},
				{Label: "改绑承接 30 天历史"},
			},
		},
		{
			ID:    "trend-30d",
			Icon:  "trend",
			Title: "每 5 分钟覆盖基线与近 30 天波动曲线",
			Desc:  "全链路使用 int64 整数微倍率（1.00× = 1,000,000）与万分比计算涨跌，杜绝浮点误差。按北京时间 00:00 切日，日内每 5 分钟原地覆盖最新倍率不堆积分钟流水，支持查看 7 / 30 / 90 天真实采集日走势与区间极值。",
			Specs: []BadgeItem{
				{Label: "全整数微倍率"},
				{Label: "北京时间切日"},
				{Label: "不伪造接入前 0× 点"},
			},
		},
		{
			ID:    "threshold-alert",
			Icon:  "threshold",
			Title: "分组上限阈值告警与合并防刷",
			Desc:  "可为任意关注分组单独设置心理上限（如 1.20×），只要当前倍率严格超过上限即刻推送，哪怕今日相对昨日持平或首日接入也不漏报。同轮既涨价又超限时自动合并为 1 条消息，30 天波动曲线同步绘制水平阈值参考虚线。",
			Specs: []BadgeItem{
				{Label: "单分组独立上限", Class: "badge-up"},
				{Label: "同轮合并防刷"},
				{Label: "曲线绘制参考虚线"},
			},
		},
		{
			ID:    "alert-channels",
			Icon:  "alerts",
			Title: "企微 / 钉钉 / Telegram 分段告警推送",
			Desc:  "支持企业微信 Webhook、钉钉机器人（可选 HMAC-SHA256 加签）与 Telegram Bot。采用独立 .tmpl 结构化模板，企微保留 Markdown 语义高亮、钉钉自动剥离企微私有标签输出纯净 Markdown、Telegram 启用原生 HTML 精排版，全部凭据 AES-256-GCM 密文落库。",
			Specs: []BadgeItem{
				{Label: "企微 / 钉钉 / TG", Class: "badge-pri"},
				{Label: "AES-256-GCM 密文", Class: "badge-down"},
				{Label: "一键测试验通"},
			},
		},
		{
			ID:    "domestic-proxy",
			Icon:  "proxy",
			Title: "国内服务器出站代理与单站灵活切换",
			Desc:  "面向部署在国内云主机的自托管用户，管理员可通过环境变量或系统设置统一配置 http / https / socks5 / socks5h 出站代理（推荐 socks5h:// 远端解析防 DNS 污染）。默认探测与 Telegram 走代理、国内企微与钉钉直连，单站可按需覆盖。",
			Specs: []BadgeItem{
				{Label: "支持 socks5h://", Class: "badge-pri"},
				{Label: "单站自动/代理/直连"},
				{Label: "管理员统一托管"},
			},
		},
		{
			ID:    "security",
			Icon:  "security",
			Title: "零 API Key 留存、SSRF 拦截与租户隔离",
			Desc:  "严禁采集或存储中转站 API Key、Cookie 或 Token。探测强制 HTTPS、4 MiB 响应上限、禁跨站重定向，直连路径启用 SafeDialContext 全量拦截私网与回环 IP；多用户账号采用 Argon2id 哈希与严格 user_id 隔离，跨用户按 ID 访问统一返回 404。",
			Specs: []BadgeItem{
				{Label: "零 API Key 留存", Class: "badge-down"},
				{Label: "SSRF 私网硬拦截"},
				{Label: "多用户严格隔离"},
			},
		},
	},
	StepsHeading: "三步开启全天候倍率监控",
	StepsLead:    "免登录即可先核对任意站点的公开分组倍率；注册账号或自托管后，全程无需配置中转站密钥。",
	Steps: []StepCard{
		{
			Num:   "1",
			Title: "先试测，再免 SMTP 注册",
			Desc:  "在首屏直接粘贴中转站网址验证公开倍率接口是否可达；需要持续盯盘时，用邮箱与密码直接注册独立账号，多用户数据严格隔离。",
		},
		{
			Num:   "2",
			Title: "勾选分组并设置上限阈值",
			Desc:  "粘贴站点网址自动提取域名并拉取全部分组，勾选关心的高频分组，按需填写单分组上限倍率（如 1.20×）与单站代理访问方式。",
		},
		{
			Num:   "3",
			Title: "绑定渠道静默值守",
			Desc:  "添加企微、钉钉或 Telegram 渠道并发送测试消息验通。后台每 5 分钟自动覆盖当日快照，无变化不打扰，一变或超限立即送达。",
		},
	},
	SelfHostHeading: "四种方式，2 分钟完成私有自托管",
	SelfHostLead:    "完全移除私有依赖，单二进制内嵌前端静态资源，仅依赖 PostgreSQL 与 Redis。支持 Docker Compose、Kubernetes、预编译可执行文件与本地源码四种方式，按需部署到 VPS、集群或本机。",
	SelfHostBullets: []BulletItem{
		{
			Lead: "零私有库依赖：",
			Body: "标准 Go 1.27 + Vue 3 开源构建，支持多架构容器镜像、预编译单二进制与干净公网环境直接编译。",
		},
		{
			Lead: "国内服务器友好：",
			Body: "无论容器、K8s Secret 还是本机环境变量，填入 RATIOWATCH_PROXY_URL 即可初始化 socks5h:// 出站代理，海外站与 Telegram 稳定可达。",
		},
		{
			Lead: "生产级运行默认：",
			Body: "非 root 运行、内置 /api/health 探活、Asia/Shanghai 时区齐全、Redis 分布式锁支持 K8s 多副本平滑扩展。",
		},
	},
	SelfHostDeployCTA: "阅读完整部署手册",
	SelfHostGuideCTA:  "查看使用文档",
	SelfHostTabsAria:  "部署方式切换",
	SelfHostTabs: []DeployTab{
		{
			ID:        "docker",
			ModeLabel: "Docker Compose",
			TabLabel:  "Docker Compose",
			CodeLabel: "docker-compose.yml · 快速启动",
			CopyAria:  "复制 Docker Compose 启动命令",
			Code: `# 1. 拉取开源仓库并生成环境变量
git clone https://github.com/origincoder-org/ratiowatch.git
cd ratiowatch && cp .env.example .env

# 2. 生成随机 32 字节密钥写入 RATIOWATCH_SECRET_K1
openssl rand -base64 32

# 3. 一键拉起 ratiowatch + PostgreSQL 17 + Redis 8
docker compose up -d`,
			Foot: "国内服务器按需在 .env 启用：RATIOWATCH_PROXY_ENABLED=true 与 RATIOWATCH_PROXY_URL=socks5h://host.docker.internal:7890",
		},
		{
			ID:        "k8s",
			ModeLabel: "Kubernetes",
			TabLabel:  "Kubernetes",
			CodeLabel: "deploy/k8s · Kustomize 集群部署",
			CopyAria:  "复制 Kubernetes 部署命令",
			Code: `# 1. 克隆仓库并创建命名空间与密钥 Secret
git clone https://github.com/origincoder-org/ratiowatch.git
cd ratiowatch && kubectl create namespace ratiowatch
kubectl -n ratiowatch create secret generic ratiowatch-secret \
  --from-literal=POSTGRES_PASSWORD='<pg-pass>' \
  --from-literal=RATIOWATCH_SECRET_K1="$(openssl rand -base64 32)"

# 2. 应用 Kustomize 清单并等待就绪
kubectl apply -k deploy/k8s
kubectl -n ratiowatch rollout status deploy/ratiowatch`,
			Foot: "内置 /api/health 就绪与存活探针，支持对接外部托管 RDS/Redis 与 Secret 注入 socks5h:// 代理，Redis 分布式锁保障多副本安全扩展。",
		},
		{
			ID:        "binary",
			ModeLabel: "可执行文件",
			TabLabel:  "可执行文件",
			CodeLabel: "GitHub Releases · 预编译单二进制",
			CopyAria:  "复制预编译可执行文件运行命令",
			Code: `# 1. 下载最新 Linux amd64 静态单二进制并解压
REPO=https://github.com/origincoder-org/ratiowatch
curl -fsSLO "$REPO/releases/latest/download/ratiowatch_linux_amd64.tar.gz"
tar -xzf ratiowatch_linux_amd64.tar.gz

# 2. 复制配置模板并填入 PostgreSQL、Redis 与主密钥
cp config.example.yaml config.yaml

# 3. 直接启动（前端与官网 SSR 已内嵌）
./ratiowatch -f config.yaml`,
			Foot: "提供 Linux/macOS (amd64/arm64) 预编译包，零运行时依赖；生产环境可配合 deploy/systemd/ratiowatch.service 实现开机守护。",
		},
		{
			ID:        "local",
			ModeLabel: "本地源码",
			TabLabel:  "本地部署",
			CodeLabel: "源码构建 · pnpm + Go",
			CopyAria:  "复制本地源码部署命令",
			Code: `# 1. 克隆仓库并构建内嵌前端与 Go 单二进制
git clone https://github.com/origincoder-org/ratiowatch.git
cd ratiowatch
(cd cmd/ratiowatch/web && pnpm install --frozen-lockfile && pnpm build)
go build -o bin/ratiowatch ./cmd/ratiowatch

# 2. 复制配置文件并填入本机 PG / Redis 与主密钥
cp cmd/ratiowatch/etc/config.example.yaml \
  cmd/ratiowatch/etc/config.yaml

# 3. 启动本地服务（默认监听 :8800）
./bin/ratiowatch -f cmd/ratiowatch/etc/config.yaml`,
			Foot: "本机未装数据库可执行 docker compose up -d postgres redis 仅起依赖，并按需通过环境变量注入 RATIOWATCH_PROXY_URL 代理。",
		},
	},
	CopyLabel:       "复制命令",
	CopiedLabel:     "已复制",
	CopyFailedLabel: "复制失败",
	FAQHeading:      "常见问题",
	FAQLead:         "关于开源中立边界、免 Key 探测、公开快照与档案索引、协议兼容、改名续链与国内自托管代理的直接说明。",
	FAQs: []FAQItem{
		{
			Question: "RatioWatch 是商业榜单还是中立开源工具？会收钱改排名或删历史吗？",
			Answer:   "倍率监控服务 RatioWatch 基于 MIT 协议完全开源且保持客观中立，绝不做星级打分或红黑榜排名，也不接受任何影响排序或隐藏历史调价记录的付费合作。公开观察榜仅呈现可由公开接口复测验证的量化事实；你也可以随时按部署手册在 2 分钟内私有自托管。",
		},
		{
			Question: "使用倍率监控服务 RatioWatch 需要提供中转站 API Key 或登录 Cookie 吗？",
			Answer:   "完全不需要。倍率监控服务 RatioWatch 只读取中转站对外公开的分组倍率接口，贴入官网地址即可免登录查询当前倍率，不转发推理请求，也绝不采集、传输或保存任何 API Key、Token 或 Cookie。",
		},
		{
			Question: "目前支持哪些中转站协议？接口路径被站长改过怎么办？",
			Answer:   "原生适配 Sub2API（默认 /api/v1/model-plaza）与 New API（默认 /api/pricing，同时兼容标准响应与 data 嵌套格式）。首页支持自动识别协议与智能提取完整网址中的域名；若站点更换了公开倍率路径，也可手动填写以斜杠开头的自定义相对路径覆盖。",
		},
		{
			Question: "站长改了分组名或下架分组，会及时提醒吗？近 30 天历史曲线还在吗？",
			Answer:   "两种协议都会及时推送结构化告警。Sub2API 按稳定数字 group_id 绑定，站长改名会立刻发送改名提醒并保留原名、历史完全不断链，分组下架也会立即告警；New API 改名或下架会触发单次分组消失告警并列出同期新分组，一键改绑即可承接过去 30 天历史快照与已设上限阈值。",
		},
		{
			Question: "分组上限阈值告警和昨日涨跌告警会同时连发两条刷屏吗？",
			Answer:   "不会。同一轮探测如果既偏离昨日基线又超过设定的上限倍率，会自动合并为一条同时包含昨日基线、今日最新倍率、涨跌幅与上限阈值的超限告警；同一倍率后续每 5 分钟刷库绝不重复推送，继续冲高才补发，回落至阈值以内后自动重置。",
		},
		{
			Question: "部署在国内服务器访问不了海外站或 Telegram 怎么解决？支持哪些自托管方式？",
			Answer:   "项目基于 MIT 协议完全开源且零私有依赖，支持 Docker Compose、Kubernetes (Kustomize)、GitHub Releases 预编译单二进制与本地源码四种自托管方式。部署在国内服务器时，管理员可在环境变量、K8s Secret 或系统设置中配置 http / https / socks5 / socks5h 出站代理（推荐 socks5h:// 远端解析防 DNS 污染），默认让探测和 Telegram 走代理、企微与钉钉直连，并支持单站切换跟随全局、强制走代理或强制直连。",
		},
	},
	SchemaFeatures: []string{
		"无需 API Key 或 Token，仅填官网地址免登录查分组倍率",
		"原生适配 Sub2API 与 New API 公开接口及自定义相对路径",
		"每 5 分钟覆盖对比昨日基线与近 30 天倍率波动曲线",
		"按分组设置上限倍率阈值，超限即时推送并与基线告警智能合并",
		"支持企业微信、钉钉加签、Telegram 告警与国内 socks5h 出站代理",
		"Go 单二进制内嵌前端，支持 Docker Compose、Kubernetes、预编译可执行文件与本地源码四种自托管方式",
	},
}

var homeContentEN = HomeContent{
	HeroLine1:                 "No API Key Needed — Paste a Relay URL",
	HeroLine2:                 "Track Group Ratio Changes Automatically",
	AnswerCapsule:             "RatioWatch (AI API Relay Ratio Monitor, origincoder-org/ratiowatch) is an open-source monitor for Sub2API & New API: keyless lookup, 5-min daily diffs, and WeCom, DingTalk & Telegram alerts.",
	QuickTitle:                "Keyless Instant Ratio Check",
	QuickNote:                 "Auto-extracts clean host from any full URL, zero credentials",
	QuickInputLabel:           "AI relay site URL",
	QuickPlaceholder:          "Paste any relay URL, e.g. https://relay.example.com/",
	QuickSubmit:               "Check Ratios",
	ProtoGroupAria:            "Protocol selector",
	ProtoAuto:                 "Auto-detect",
	CustomPathToggle:          "Custom endpoint path",
	CustomPathLabel:           "Relative path",
	CustomPathPlaceholder:     "Leave blank for default, e.g. /api/v1/model-plaza",
	OptInLabelStrong:          "Create shareable public snapshot",
	OptInLabelTail:            " (public domain & multipliers only, zero API keys)",
	ShowPublishOption:         true,
	DefaultPublishSnapshot:    true,
	SamplePrefix:              "Public examples:",
	PublicRadarHeading:        "Public Relay Observation Radar",
	PublicRadarLead:           "Live objective records collected from opt-in keyless snapshots and verified public relays on a 6-hour schedule — zero ratings, zero rankings.",
	PublicRadarCTA:            "Explore Public Directory",
	PublicRadarCompareCTA:     "Veridrop vs RatioWatch Guide",
	PublicRadarEmpty:          "The public observation pool is collecting its first records. Paste any public relay URL above to create the first permanent snapshot.",
	PublicRadarBoardTitle:     "Latest public observation samples",
	PublicRadarBoardNote:      "Featured partner is clearly labeled; all multipliers and 30-day traces are collected via automated probing with zero manual alteration.",
	PublicRadarLegendAria:     "30-day dot matrix legend",
	PublicRadarLegendOK:       "No hike",
	PublicRadarLegendWarn:     "Changed",
	PublicRadarLegendEmpty:    "Unobserved",
	PublicRadarDaysUnit:       "d observed",
	PublicRadarGroupsUnit:     "groups",
	PublicRadarZeroHike:       "30d zero hike",
	PublicRadarPartner:        "Featured Partner",
	PublicRadarVerified:       "Official verified",
	PublicRadarViewProfile:    "View archive",
	PublicRadarVisitOfficial:  "Visit site",
	QuickDlgVisitSite:         "Visit site",
	QuickDlgClose:             "Close",
	QuickDlgKPIGroups:         "Groups",
	QuickDlgKPIMin:            "Min Ratio",
	QuickDlgKPIMedian:         "Median Ratio",
	QuickDlgKPIMax:            "Max Ratio",
	QuickDlgSearchAria:        "Filter group names",
	QuickDlgSearchPlaceholder: "Filter groups (e.g. Claude / GPT / Gemini)…",
	QuickDlgSortAria:          "Sort groups",
	QuickDlgSortDefault:       "Default",
	QuickDlgSortAsc:           "Low → High",
	QuickDlgSortDesc:          "High → Low",
	HeroPrimaryCTA:            "Create Free Account",
	HeroSecondaryCTA:          "Self-Host",
	HeroConsoleCTA:            "Open Console",
	HeroFacts: []string{
		"Zero API keys or cookies stored",
		"Neutral tracking, no rankings",
		"Single Go binary, zero private deps",
	},
	PreviewAria:          "RatioWatch live console preview",
	PreviewTopTitle:      "Live Console Preview",
	PreviewCadence:       "5-min overwrite · 14:25 CST",
	PreviewTabsAria:      "Console feature views",
	TabToday:             "Daily Diffs",
	TabTrend:             "30-Day Curve",
	TabAlert:             "Alert Channels",
	FeedBaselineLabel:    "Baseline: 12-10 final snapshot",
	BadgeChanged:         "2 Changed",
	BadgeExceeded:        "1 Over Cap",
	BadgeMissing:         "1 Missing",
	Row1AlertBadge:       "Over > 1.20×",
	Row1PrevName:         "was claude-pro",
	Row2CapBadge:         "Cap 1.20×",
	Row3CapBadge:         "Cap 1.00×",
	Row3CustomPath:       "custom path",
	Row3FlatBadge:        "Flat",
	Row4MissingBadge:     "Missing",
	Row4Candidate:        "candidate vip-claude",
	Row4RebindAction:     "1-Click Rebind",
	Row4RebindBadge:      "Keep 30d history",
	ChartExceededBadge:   "Over Limit",
	ChartSubtitle:        "relay-alpha.example.ai · 30-day real collection days",
	ChartPeriodDelta:     "Period +50.0%",
	KPILatest:            "Latest",
	KPICap:               "Upper Cap",
	KPIMin:               "30d Min",
	KPIMax:               "30d Max",
	ChartAria:            "30-day step ratio curve for claude-max rising from 1.00x to 1.50x above the 1.20x upper threshold reference line",
	ChartThresholdTag:    "Cap 1.20×",
	ChartLegendCurve:     "Daily group multiplier",
	ChartLegendThreshold: "Upper threshold line",
	ChartLegendNote:      "Real collection days only, no synthetic 0x points",
	AlertSwitcherAria:    "Switch alert channel sample",
	AlertBubbles: []AlertBubbleSample{
		{
			ID:               "wecom",
			SwitchLabel:      "WeCom · Cap",
			ChannelName:      "WeCom Group Bot",
			ChannelMeta:      "Markdown · Merged Alert",
			BotName:          "RatioWatch Alert Bot",
			StatusBadge:      "Over +0.30×",
			StatusBadgeClass: "badge-up mono",
			Emoji:            "🚨",
			Title:            "Group Ratio Exceeded Upper Cap",
			TitleClass:       "c-warn",
			QuoteClass:       "msg-quote--bad",
			Summary: []AlertTextSpan{
				{
					Text: "claude-max",
					Kind: "strong",
				},
				{Text: " · "},
				{
					Text: "1.00×",
					Kind: "code",
				},
				{Text: " → "},
				{
					Text: "1.50×",
					Kind: "strong",
					Tone: "c-warn",
				},
				{Text: " (+50.0% · Cap 1.20×)"},
			},
			Sections: []AlertBubbleSection{
				{
					Heading: "Target",
					Items: []AlertBubbleItem{
						{
							Label: "Site: ",
							Spans: []AlertTextSpan{
								{
									Text: "relay-alpha.example.ai",
									Kind: "code",
								},
								{Text: " (Sub2API)"},
							},
						},
						{
							Label: "Group: ",
							Spans: []AlertTextSpan{
								{
									Text: "claude-max",
									Kind: "code",
								},
								{Text: " (was claude-pro)"},
							},
						},
					},
				},
				{
					Heading: "Multiplier Delta",
					Items: []AlertBubbleItem{
						{
							Label: "Yesterday: ",
							Spans: []AlertTextSpan{
								{
									Text: "1.00×",
									Kind: "code",
								},
							},
						},
						{
							Label: "Latest: ",
							Spans: []AlertTextSpan{
								{
									Text: "1.50×",
									Kind: "strong",
									Tone: "c-warn",
								},
								{Text: " (+50.0%)"},
							},
						},
						{
							Label: "Upper cap: ",
							Spans: []AlertTextSpan{
								{
									Text: "1.20×",
									Kind: "code",
								},
								{Text: " (+0.30× over)"},
							},
						},
					},
				},
			},
			Tip:       "💡 Baseline diff and cap breach merged into 1 alert; silent until back ≤ 1.20×",
			FootLeft:  "RatioWatch",
			FootRight: "2026-12-11 14:25:00 CST",
		},
		{
			ID:               "tg",
			SwitchLabel:      "TG · Missing",
			ChannelName:      "Telegram Bot",
			ChannelMeta:      "HTML · via socks5h://",
			BotName:          "RatioWatch Bot",
			StatusBadge:      "Candidate found",
			StatusBadgeClass: "badge-warn",
			Emoji:            "⚠️",
			Title:            "Followed Group Renamed or Removed",
			TitleClass:       "",
			QuoteClass:       "msg-quote--warn",
			Summary: []AlertTextSpan{
				{Text: "Missing "},
				{
					Text: "svip-claude",
					Kind: "code",
				},
				{Text: " · Candidate "},
				{
					Text: "vip-claude (1.00×)",
					Kind: "strong",
				},
			},
			Sections: []AlertBubbleSection{
				{
					Heading: "Target",
					Items: []AlertBubbleItem{
						{
							Label: "Site: ",
							Spans: []AlertTextSpan{
								{
									Text: "relay-beta.example.ai",
									Kind: "code",
								},
								{Text: " (New API)"},
							},
						},
						{
							Label: "Missing: ",
							Spans: []AlertTextSpan{
								{
									Text: "svip-claude",
									Kind: "code",
								},
							},
						},
					},
				},
				{
					Heading: "Details",
					Items: []AlertBubbleItem{
						{
							Label: "Cause: ",
							Spans: []AlertTextSpan{
								{Text: "Not found in public pricing feed"},
							},
						},
						{
							Label: "Candidate: ",
							Spans: []AlertTextSpan{
								{
									Text: "vip-claude (1.00×)",
									Kind: "strong",
								},
							},
						},
						{
							Label: "Coverage: ",
							Spans: []AlertTextSpan{
								{Text: "Sub2API renames/removals alert live too"},
							},
						},
					},
				},
			},
			Tip:       "💡 One-click rebind in console carries over 30-day history & upper cap",
			FootLeft:  "RatioWatch",
			FootRight: "2026-12-11 14:25:00 CST",
		},
		{
			ID:               "ding",
			SwitchLabel:      "DingTalk · Drop",
			ChannelName:      "DingTalk Custom Bot",
			ChannelMeta:      "HMAC-SHA256 · Clean Markdown",
			BotName:          "RatioWatch Alert Bot",
			StatusBadge:      "Down -15.0%",
			StatusBadgeClass: "badge-down mono",
			Emoji:            "📉",
			Title:            "Group Ratio Decreased",
			TitleClass:       "",
			QuoteClass:       "msg-quote--ok",
			Summary: []AlertTextSpan{
				{
					Text: "claude-sonnet",
					Kind: "strong",
				},
				{Text: " · "},
				{
					Text: "1.00×",
					Kind: "code",
				},
				{Text: " → "},
				{
					Text: "0.85×",
					Kind: "strong",
					Tone: "c-info",
				},
				{Text: " (-15.0%)"},
			},
			Sections: []AlertBubbleSection{
				{
					Heading: "Target",
					Items: []AlertBubbleItem{
						{
							Label: "Site: ",
							Spans: []AlertTextSpan{
								{
									Text: "relay-steady.example",
									Kind: "code",
								},
								{Text: " (Sub2API)"},
							},
						},
						{
							Label: "Group: ",
							Spans: []AlertTextSpan{
								{
									Text: "claude-sonnet",
									Kind: "code",
								},
							},
						},
					},
				},
				{
					Heading: "Multiplier Delta",
					Items: []AlertBubbleItem{
						{
							Label: "Yesterday: ",
							Spans: []AlertTextSpan{
								{
									Text: "1.00×",
									Kind: "code",
								},
							},
						},
						{
							Label: "Latest: ",
							Spans: []AlertTextSpan{
								{
									Text: "0.85×",
									Kind: "strong",
									Tone: "c-info",
								},
								{Text: " (-15.0%)"},
							},
						},
						{
							Label: "Upper cap: ",
							Spans: []AlertTextSpan{
								{
									Text: "1.20×",
									Kind: "code",
								},
								{Text: " (within cap)"},
							},
						},
					},
				},
			},
			Tip:       "💡 Ratio dropped — consider routing traffic back to save inference cost",
			FootLeft:  "RatioWatch",
			FootRight: "2026-12-11 14:25:00 CST",
		},
	},
	AlertStripSummary:  "Merged per round · Deduplicated",
	AlertStripSecurity: "AES-256-GCM Sealed",
	FeaturesHeading:    "6 Engineering Guarantees Built for Relay Monitoring",
	FeaturesLead:       "No provider rankings or telemetry fluff — focused on dual-protocol accuracy, exact integer math, anti-spam thresholds, and hardened self-hosting.",
	Features: []FeatureCard{
		{
			ID:    "protocols",
			Icon:  "protocol",
			Title: "Native Sub2API & New API Parsing with Rename/Removal Alerts",
			Desc:  "Reads public Sub2API (/api/v1/model-plaza) and New API (/api/pricing) endpoints plus custom relative paths. Sub2API binds by stable group_id so renames trigger instant alerts without breaking history; New API removals fire a single-shot alert with one-click rebind carrying over 30-day snapshots.",
			Specs: []BadgeItem{
				{Label: "Auto-detect protocol", Class: "badge-pri"},
				{Label: "Smart URL host extraction"},
				{Label: "30-day history carry-over"},
			},
		},
		{
			ID:    "trend-30d",
			Icon:  "trend",
			Title: "5-Minute Baseline Diffs & 30-Day Step Curves",
			Desc:  "Stores every ratio as exact int64 micro-ratios (1.00x = 1,000,000) and deltas as int64 basis points (+1% = +100 bps) with zero floating-point drift. Cuts daily at Asia/Shanghai 00:00, overwrites today's snapshot in place every 5 minutes, and renders 7 / 30 / 90 day step curves.",
			Specs: []BadgeItem{
				{Label: "Exact int64 math"},
				{Label: "Asia/Shanghai daily cutover"},
				{Label: "No synthetic 0x points"},
			},
		},
		{
			ID:    "threshold-alert",
			Icon:  "threshold",
			Title: "Per-Group Upper Thresholds & Merged Anti-Spam",
			Desc:  "Assign an optional upper ratio cap (e.g. 1.20x) to any followed group. Breaching the cap fires immediately even on day one or when flat vs yesterday. When both baseline diff and cap breach happen in the same probe, they merge into a single alert and plot a dashed threshold line on the 30-day chart.",
			Specs: []BadgeItem{
				{Label: "Per-group upper cap", Class: "badge-up"},
				{Label: "Single merged alert"},
				{Label: "Dashed chart reference"},
			},
		},
		{
			ID:    "alert-channels",
			Icon:  "alerts",
			Title: "Encrypted WeCom, DingTalk & Telegram Alerts",
			Desc:  "Supports WeCom webhooks, DingTalk bots (optional HMAC-SHA256 signing), and Telegram bots. Independent .tmpl templates preserve semantic Markdown highlighting for WeCom, strip WeCom-only tags into clean Markdown for DingTalk, and enable native HTML formatting (parse_mode: HTML) for Telegram, with all credentials sealed via AES-256-GCM.",
			Specs: []BadgeItem{
				{Label: "WeCom / DingTalk / TG", Class: "badge-pri"},
				{Label: "AES-256-GCM at rest", Class: "badge-down"},
				{Label: "Built-in test send"},
			},
		},
		{
			ID:    "domestic-proxy",
			Icon:  "proxy",
			Title: "Admin Outbound Proxy (socks5h://) & Per-Site Override",
			Desc:  "For servers behind restricted networks, administrators can configure an http, https, socks5, or socks5h outbound proxy in the Admin Console (/app/admin) or seed it via environment variables. By default probes and Telegram use the proxy while domestic webhooks stay direct, with per-site auto / proxy / direct overrides.",
			Specs: []BadgeItem{
				{Label: "socks5h:// remote DNS", Class: "badge-pri"},
				{Label: "Per-site auto/proxy/direct"},
				{Label: "Admin-only proxy URL"},
			},
		},
		{
			ID:    "security",
			Icon:  "security",
			Title: "Zero API Keys, SSRF Blocking & Multi-Tenant Isolation",
			Desc:  "Never requests or stores relay API keys, tokens, or cookies. Enforces HTTPS, 4 MiB body limits, no cross-host redirects, and SafeDialContext private-IP blocking on direct paths. Multi-user auth uses Argon2id + DB sessions with strict user_id tenant isolation and cross-tenant 404 responses.",
			Specs: []BadgeItem{
				{Label: "Zero API keys stored", Class: "badge-down"},
				{Label: "SSRF dialer guard"},
				{Label: "Strict tenant isolation"},
			},
		},
	},
	StepsHeading: "Start Monitoring in Three Steps",
	StepsLead:    "Inspect any relay's public group ratios without logging in first; sign up or self-host when you want continuous alerting.",
	Steps: []StepCard{
		{
			Num:   "1",
			Title: "Preview First, Then Register",
			Desc:  "Paste any relay URL in the keyless checker above to verify public endpoint reachability, then register with email and password (no SMTP server required).",
		},
		{
			Num:   "2",
			Title: "Select Groups & Upper Caps",
			Desc:  "Paste the site URL to auto-extract the host and fetch all groups. Pick the groups you care about and optionally set per-group upper thresholds (e.g. 1.20x).",
		},
		{
			Num:   "3",
			Title: "Bind Channels & Stay Quiet",
			Desc:  "Add WeCom, DingTalk, or Telegram channels and run a live test message. The scheduler refreshes every 5 minutes — silent when stable, instant when prices jump.",
		},
	},
	SelfHostHeading: "Four Deployment Modes, Ready in 2 Minutes",
	SelfHostLead:    "Zero private Go dependencies. Single binary with embedded Vue 3 console, requiring only PostgreSQL and Redis — deploy via Docker Compose, Kubernetes, prebuilt binary, or local source.",
	SelfHostBullets: []BulletItem{
		{
			Lead: "Zero Private Modules: ",
			Body: "Standard Go 1.27 + Vue 3 open-source build — supports multi-arch images, prebuilt single binaries, and clean public-network compilation.",
		},
		{
			Lead: "Proxy-Ready Anywhere: ",
			Body: "Set RATIOWATCH_PROXY_URL via .env, Kubernetes Secret, or local env to seed a socks5h:// outbound proxy for overseas relays and Telegram.",
		},
		{
			Lead: "Production-Ready Defaults: ",
			Body: "Non-root runtime, built-in /api/health probes, full Asia/Shanghai tzdata, and Redis distributed locks for safe multi-replica Kubernetes scaling.",
		},
	},
	SelfHostDeployCTA: "Read Deployment Guide",
	SelfHostGuideCTA:  "Read User Guide",
	SelfHostTabsAria:  "Deployment methods",
	SelfHostTabs: []DeployTab{
		{
			ID:        "docker",
			ModeLabel: "Docker Compose",
			TabLabel:  "Docker Compose",
			CodeLabel: "docker-compose.yml · Quick Start",
			CopyAria:  "Copy Docker Compose quick-start commands",
			Code: `# 1. Clone the repository and create .env
git clone https://github.com/origincoder-org/ratiowatch.git
cd ratiowatch && cp .env.example .env

# 2. Generate a random 32-byte key for RATIOWATCH_SECRET_K1
openssl rand -base64 32

# 3. Start ratiowatch + PostgreSQL 17 + Redis 8
docker compose up -d`,
			Foot: "Optional outbound proxy in .env: RATIOWATCH_PROXY_ENABLED=true and RATIOWATCH_PROXY_URL=socks5h://host.docker.internal:7890",
		},
		{
			ID:        "k8s",
			ModeLabel: "Kubernetes",
			TabLabel:  "Kubernetes",
			CodeLabel: "deploy/k8s · Kustomize Manifests",
			CopyAria:  "Copy Kubernetes deployment commands",
			Code: `# 1. Clone repo and create namespace + Secret
git clone https://github.com/origincoder-org/ratiowatch.git
cd ratiowatch && kubectl create namespace ratiowatch
kubectl -n ratiowatch create secret generic ratiowatch-secret \
  --from-literal=POSTGRES_PASSWORD='<pg-pass>' \
  --from-literal=RATIOWATCH_SECRET_K1="$(openssl rand -base64 32)"

# 2. Apply Kustomize manifests and wait for rollout
kubectl apply -k deploy/k8s
kubectl -n ratiowatch rollout status deploy/ratiowatch`,
			Foot: "Includes /api/health probes, supports external managed RDS/Redis and socks5h:// proxy via Secret, with Redis locks for multi-replica scaling.",
		},
		{
			ID:        "binary",
			ModeLabel: "Prebuilt Binary",
			TabLabel:  "Binary",
			CodeLabel: "GitHub Releases · Prebuilt Single Binary",
			CopyAria:  "Copy prebuilt binary run commands",
			Code: `# 1. Download latest Linux amd64 static binary and extract
REPO=https://github.com/origincoder-org/ratiowatch
curl -fsSLO "$REPO/releases/latest/download/ratiowatch_linux_amd64.tar.gz"
tar -xzf ratiowatch_linux_amd64.tar.gz

# 2. Copy config template and set PostgreSQL, Redis & Secret
cp config.example.yaml config.yaml

# 3. Run directly (Vue UI & SSR pages embedded)
./ratiowatch -f config.yaml`,
			Foot: "Zero runtime dependencies for Linux/macOS (amd64/arm64). Pair with deploy/systemd/ratiowatch.service for production systemd supervision.",
		},
		{
			ID:        "local",
			ModeLabel: "Local Build",
			TabLabel:  "Local Build",
			CodeLabel: "Build from Source · pnpm + Go",
			CopyAria:  "Copy local source build commands",
			Code: `# 1. Clone repo and build embedded Vue UI + Go binary
git clone https://github.com/origincoder-org/ratiowatch.git
cd ratiowatch
(cd cmd/ratiowatch/web && pnpm install --frozen-lockfile && pnpm build)
go build -o bin/ratiowatch ./cmd/ratiowatch

# 2. Copy config template and set local PG, Redis & Secret
cp cmd/ratiowatch/etc/config.example.yaml \
  cmd/ratiowatch/etc/config.yaml

# 3. Start local server (listens on :8800 by default)
./bin/ratiowatch -f cmd/ratiowatch/etc/config.yaml`,
			Foot: "Need dependencies only? Run docker compose up -d postgres redis and pass RATIOWATCH_PROXY_URL via environment variables.",
		},
	},
	CopyLabel:       "Copy",
	CopiedLabel:     "Copied",
	CopyFailedLabel: "Copy failed",
	FAQHeading:      "Frequently Asked Questions",
	FAQLead:         "Direct answers on open-source neutrality, keyless security boundaries, public archives, protocol compatibility, rename continuity, and proxy self-hosting.",
	FAQs: []FAQItem{
		{
			Question: "Is RatioWatch a commercial ranking site? Can anyone pay to boost rank or erase price hikes?",
			Answer:   "No. RatioWatch is a strictly neutral, MIT-licensed open-source tool. It never publishes subjective star ratings or paid rankings, and badges never influence default sorting or hide historical price changes. You can verify every public archive live or self-host your own instance in 2 minutes.",
		},
		{
			Question: "Does RatioWatch require my AI relay API key, token, or login cookie?",
			Answer:   "No. RatioWatch only fetches publicly exposed group multiplier endpoints. You can paste a relay URL on the homepage without logging in to view live multipliers; it never proxies inference traffic and never collects or stores API keys, tokens, or cookies.",
		},
		{
			Question: "Which relay protocols are supported, and what if an operator changed the path?",
			Answer:   "RatioWatch natively supports Sub2API (default /api/v1/model-plaza) and New API (default /api/pricing, handling both flat and nested data payloads). Auto-detect and smart URL host extraction work out of the box, and you can override the relative path starting with a slash whenever a relay customizes its endpoint.",
		},
		{
			Question: "Will I get alerted if a group is renamed or removed, and is 30-day history preserved?",
			Answer:   "Yes for both protocols. Sub2API binds groups by stable numeric group_id, sending an immediate rename notice while keeping previous_name and continuous 30-day history, and alerting immediately on removal. New API triggers a single-shot missing-group alert listing new candidates so you can one-click rebind and carry over 30-day snapshots plus your upper threshold.",
		},
		{
			Question: "Will breaching an upper threshold and rising vs yesterday spam two alerts?",
			Answer:   "No. If a single probe round both deviates from yesterday's baseline and exceeds your configured upper threshold, RatioWatch merges them into one structured alert containing yesterday's baseline, today's latest ratio, percent change, and upper cap. Repeated 5-minute polls at the same ratio stay silent until it rises further or drops back within cap to reset.",
		},
		{
			Question: "What self-hosting options are supported, and how do I reach relays behind restricted networks?",
			Answer:   "RatioWatch is MIT open source with zero private dependencies and supports four deployment modes: Docker Compose, Kubernetes (Kustomize), prebuilt single binaries from GitHub Releases, and local source builds. Administrators can configure an http, https, socks5, or socks5h outbound proxy (socks5h:// recommended for remote DNS resolution) in Admin Settings (/app/admin) or seed it via environment variables / Kubernetes Secrets, routing probes and Telegram over the proxy while keeping domestic webhooks direct.",
		},
	},
	SchemaFeatures: []string{
		"Inspect Sub2API and New API group ratios without API keys or login",
		"Native Sub2API (/api/v1/model-plaza) and New API (/api/pricing) parsing with custom relative paths",
		"5-minute daily baseline diffs and 30-day step trend curves using exact int64 micro-ratios",
		"Per-group upper threshold alerts merged with baseline diffs to prevent spam",
		"AES-256-GCM encrypted WeCom, DingTalk HMAC-SHA256, and Telegram alerts",
		"Single Go binary with embedded Vue UI supporting Docker Compose, Kubernetes, prebuilt binary, and local source deployment",
	},
}

var guideContentZH = DocContent{
	HomeRoute:         RouteHomeZH,
	HowToDuration:     "PT5M",
	BreadcrumbAria:    "面包屑导航",
	BreadcrumbHome:    "首页",
	BreadcrumbCurrent: "使用文档",
	H1:                "倍率监控服务 RatioWatch 使用文档",
	AnswerCapsule:     "本指南涵盖倍率监控服务 RatioWatch 完整上手流程：无需 Key 只填官网地址试测 Sub2API / New API 分组倍率，注册后配置上限阈值、解读 30 天曲线、绑定企微/钉钉/Telegram 告警及改名一键改绑。",
	MetaBadges: []BadgeItem{
		{Label: "零 API Key 接入", Class: "badge-down"},
		{Label: "Sub2API / New API 双协议", Class: "badge-pri"},
		{Label: "每 5 分钟刷新 · CST 切日"},
	},
	TOCAria:         "使用文档目录",
	TOCTitle:        "文档目录",
	SidePrimaryCTA:  "免费注册开始监控",
	CrossDocHref:    RouteDeployZH,
	CrossDocLabel:   "开源部署手册",
	CopyLabel:       "复制示例",
	CopiedLabel:     "已复制",
	CopyFailedLabel: "复制失败",
	Sections: []DocSection{
		{
			ID:       "quick-start",
			TOCLabel: "1. 免 Key 试测与账号注册",
			Title:    "1. 免 Key 试测与免 SMTP 账号注册",
			Paragraphs: []string{
				"打开倍率监控服务 RatioWatch 首页 #quick-check 试测条，直接粘贴任意中转站的完整官网地址（哪怕带有 https://、/keys、/dashboard 或 /pricing 等后缀），前端与后端均会自动剥离尾部路径提取干净域名，无需 API Key、Token 或登录即可立即拉取公开分组倍率。",
				"需要持续盯盘与推送提醒时，前往 /register 使用邮箱与密码（8 至 72 字节）注册独立账号，无需预先配置邮件服务器。首个注册账号会自动授予管理员角色，其余账号均为普通用户，所有监控站点、分组、历史快照与告警渠道严格按 user_id 隔离。",
			},
			Bullets: []BulletItem{
				{Lead: "免登录试测限频：", Body: "公开预览接口 POST /api/sites/preview 按客户端 IP 限频 20 次/分钟，全量经过 SSRF 域名与内网 IP 安全拦截。"},
				{Lead: "一键带参注册：", Body: "首屏试测成功后点击「注册并持续监控涨跌」，会携带当前域名与识别出的协议直达注册页。"},
			},
		},
		{
			ID:       "sub2api",
			TOCLabel: "2. Sub2API 协议接入",
			Title:    "2. Sub2API 分组倍率接入指南",
			Paragraphs: []string{
				"Sub2API 中转站默认通过公开接口 /api/v1/model-plaza 暴露全部分组及其倍率。倍率监控服务 RatioWatch 以每个分组稳定的整型 group_id（内部键 id:<group_id>）建立绑定关系，因此站长修改分组展示名称不会打断历史曲线。",
			},
			Bullets: []BulletItem{
				{Lead: "站长改名即时提醒：", Body: "当上游相同 group_id 的名称变化时，系统在同事务内记录原名 previous_name、更新 display_name，并立刻推送「站长修改分组名称」结构化提醒，近 30 天趋势完全连续。"},
				{Lead: "站长下架即时告警：", Body: "若上游返回至少 1 个分组但已关注 group_id 消失，状态自动迁移为「已消失」并触发单次下架告警，附同期新增分组参考；若后续恢复上架，状态自动切回活跃。"},
				{Lead: "自定义相对路径：", Body: "若站点改动了默认广场接口，可在「自定义接口路径」填入以 / 开头的相对路径（如 /api/v2/plaza），最长 256 字符。"},
			},
			Code: &DocCodeBlock{
				Label:    "Sub2API 公开接口示例 · GET /api/v1/model-plaza",
				CopyAria: "复制 Sub2API 接口探测命令",
				Body: `# 使用 curl 验证目标站是否开放公开倍率接口（无需 Authorization 头）
curl -sS https://relay.example.com/api/v1/model-plaza | head -c 400`,
				Foot: "倍率监控服务支持标准数组与嵌套 data 结构解析，自动跳过非活跃或格式异常条目，且单次响应体严格限制在 4 MiB 以内。",
			},
		},
		{
			ID:       "newapi",
			TOCLabel: "3. New API 协议接入",
			Title:    "3. New API 分组倍率接入指南",
			Paragraphs: []string{
				"New API（及兼容 One API 公开定价结构的站点）默认通过 /api/pricing 返回 group_ratio 映射表。倍率监控服务 RatioWatch 同时兼容顶层 group_ratio 与嵌套 data.group_ratio 两种返回格式，并以分组名称（内部键 name:<group_name>）进行跟踪。",
			},
			Table: &DocTable{
				Caption: "Sub2API 与 New API 双协议对比",
				Headers: []string{"协议", "默认公开路径", "绑定主键", "站长改名表现", "站长下架表现"},
				Rows: [][]string{
					{"Sub2API", "/api/v1/model-plaza", "稳定数字 group_id", "自动续链 + 即时发改名提醒（保留原名）", "标记消失 + 发下架告警（附同期新分组）"},
					{"New API", "/api/pricing", "分组名 group_name", "标记消失 + 发候选分组提醒，支持一键改绑", "标记消失 + 发消失告警，恢复后自动转活跃"},
				},
			},
			Callout: &DocCallout{
				Title: "自动识别协议提示：",
				Body:  "不确定目标站属于哪种程序时，选择「自动识别 (auto)」即可——后端会先尝试 Sub2API 默认路径，未命中则自动尝试 New API 默认路径，并返回实际生效协议与路径。",
			},
		},
		{
			ID:       "threshold",
			TOCLabel: "4. 上限阈值与 30 天曲线",
			Title:    "4. 分组上限阈值告警与近 30 天波动曲线",
			Paragraphs: []string{
				"倍率监控服务全链路使用 int64 整数微倍率（1.00× = 1,000,000）与万分比涨跌幅（+1.00% = +100 bps），彻底杜绝浮点数精度漂移。后台调度器按北京时间（Asia/Shanghai）00:00 切日，日内每 5 分钟执行一次原地覆盖写入当日最新倍率，不产生冗余分钟流水。",
				"在「添加关注」或「编辑分组」弹窗中，可以为每个已勾选分组单独填入「心理上限倍率」（例如 1.20，留空或填 0 表示清空不限）。系统采用严格大于判定（今日最新倍率 > 设定上限），即便今日相对昨日持平或首日刚接入就超限，也会立即推送告警。",
			},
			Bullets: []BulletItem{
				{Lead: "同轮合并防刷：", Body: "如果同一轮探测既相对昨日基线涨跌、又突破设定上限，系统自动合并为 1 条携带昨日基线、今日最新倍率、涨跌幅与设定上限的超限告警，严禁连发两条刷屏。"},
				{Lead: "同倍率静默与回落重置：", Body: "维持在同一超限倍率时后续每 5 分钟探测不再重复推送；继续冲高会补发新通知；回落至上限以内后自动重置状态。"},
				{Lead: "30 天阶梯曲线与参考线：", Body: "点击任意分组可查看 7 / 30 / 90 天真实采集日阶梯曲线（绝不伪造接入前的 0× 点）；已设上限的分组会自动绘制水平红色虚线「上限阈值参考线」并高亮超限数据点。"},
			},
		},
		{
			ID:       "alerts",
			TOCLabel: "5. 企微 / 钉钉 / Telegram 告警",
			Title:    "5. 多渠道告警配置与加密存储",
			Paragraphs: []string{
				"在控制台「报警渠道」中可创建多个企业微信、钉钉或 Telegram Bot 渠道，并按站点自由绑定。所有 Webhook URL、钉钉加签密钥、Telegram Bot Token 与 Chat ID 均使用 AES-256-GCM 加密后落库，列表接口仅返回脱敏摘要，永不回传明文。",
			},
			Bullets: []BulletItem{
				{
					Lead: "企业微信（3 步获取 Webhook）：",
					Body: "在企业微信内部群右上角点「···」→「添加群机器人」→「新创建一个机器人」，输入名称确认后复制以 qyapi.weixin.qq.com/ 开头的 Webhook 地址。避坑提示：仅企业微信内部群支持群机器人，含微信联系人的外部群没有机器人入口。",
				},
				{
					Lead: "钉钉（3 步获取 Webhook 与加签 Secret）：",
					Body: "打开钉钉群「群设置」→「机器人」→「添加机器人」→ 选择「自定义」，安全设置推荐勾选「加签」并复制 SEC 开头的密钥，点完成后复制 oapi.dingtalk.com/robot/send?access_token=... 地址。避坑提示：若未启用加签而使用「自定义关键词」，请将关键词设为「倍率」或「RatioWatch」，否则钉钉会拦截推送。",
				},
				{
					Lead: "Telegram（3 步获取 Bot Token 与 Chat ID）：",
					Body: "先私聊 @BotFather 发送 /newbot 创建机器人拿到 Bot Token；再点开新机器人链接务必先点 Start（发送 /start），否则机器人无权给你发私聊；最后私聊 @userinfobot 获取个人数字 Chat ID（推送到群组时把机器人拉进群，填以 -100 开头的群组负数 ID）。避坑提示：国内服务器部署需开启出站代理（Telegram 自动走代理，企微与钉钉保持直连）。",
				},
			},
			Table: &DocTable{
				Caption: "报警渠道配置字段与特性",
				Headers: []string{"渠道类型", "必填凭据", "可选增强", "消息排版适配"},
				Rows: [][]string{
					{"wecom（企业微信）", "群机器人 Webhook URL", "—", "保留 Markdown 语义高亮（warning / info）与首行引用摘要"},
					{"dingtalk（钉钉）", "自定义机器人 Webhook URL", "HMAC-SHA256 加签 Secret（SEC...）", "自动计算 timestamp + sign 签名，剥离企微私有 <font> 标签输出纯净 Markdown"},
					{"telegram（Telegram）", "Bot Token + 目标 Chat ID", "全局 socks5h:// 代理自动转发", "启用原生 parse_mode: HTML 精排版（支持粗体、等宽代码与引用块）"},
				},
			},
			Code: &DocCodeBlock{
				Label:    "结构化超限告警样例 · alert_threshold_exceeded.tmpl",
				CopyAria: "复制告警消息模板样例",
				Body: `### 🚨 分组倍率超过设定上限
> **claude-max** · ` + "`1.00×`" + ` → **1.50×**（上涨 +50.0% · 超限 +0.30×）

**监控目标**
- 站点：` + "`relay-alpha.example.ai`" + `（Sub2API）
- 分组：` + "`claude-max`" + `（原名：claude-pro）

**倍率明细**
- 昨日基线：` + "`1.00×`" + `
- 今日最新：**1.50×**（上涨 +50.0%）
- 设定上限：` + "`1.20×`" + `（已超限 +0.30×）

> 💡 请核对调用成本或切换备用分组；回落至 1.20× 及以下前同倍率不再重复刷屏
> 倍率监控服务 RatioWatch · 2026-12-11 14:25:00 CST`,
				Foot: "创建或修改渠道后，建议直接点击「发送测试消息」验证连通性；发送记录会永久留痕于告警投递审计表。",
			},
		},
		{
			ID:       "rebind",
			TOCLabel: "6. New API 改名一键改绑",
			Title:    "6. New API 分组改名一键改绑（承接 30 天历史）",
			Paragraphs: []string{
				"由于 New API 公开接口不提供稳定数字分组 ID，当站长把 svip-claude 改名为 vip-claude 时，旧分组名会在最新列表中消失。倍率监控服务检测到上游仍正常返回至少 1 个分组后，会将旧分组标记为「已消失」，发送 1 条包含同期新增候选分组的告警（单次触发不刷屏）。",
				"收到告警后打开控制台，在「今日对比」列表或「编辑分组」弹窗中点击该消失分组的「一键改绑」，选择对应的新分组名确认即可完成迁移。",
			},
			Bullets: []BulletItem{
				{Lead: "自动承接历史曲线：", Body: "改绑会在单事务内把原分组过去 30 天的日级快照归并到新分组键下，趋势曲线无缝衔接不断层。"},
				{Lead: "保留上限阈值配置：", Body: "原分组设置的 alert_threshold_micros 上限阈值会自动继承到改绑后的新分组，无需重新填写。"},
			},
		},
		{
			ID:       "proxy",
			TOCLabel: "7. 单站代理模式选择",
			Title:    "7. 单站接口访问方式（跟随全局 / 走代理 / 直连）",
			Paragraphs: []string{
				"当管理员在部署环境或系统设置中启用了全局出站代理（proxy.enabled=true 且已配置 proxy.url）时，控制台的「添加关注」与「编辑站点」弹窗会展示可选的「接口访问方式」选项；未启用全局代理时该选项自动隐藏以保持界面极简。",
			},
			Table: &DocTable{
				Caption: "单站 proxy_mode 枚举说明",
				Headers: []string{"模式值", "界面文案", "适用场景"},
				Rows: [][]string{
					{"auto", "跟随全局（默认）", "遵循管理员设定的全局探测代理开关（proxy.for_probe）"},
					{"proxy", "强制走代理", "针对仅海外可达或易被国内网络阻断的中转站；全局未配置代理时拒绝提交"},
					{"direct", "强制直连", "针对国内低延迟直连中转站，跳过代理绕行并严格经过 SafeDialContext 私网拦截"},
				},
			},
			Callout: &DocCallout{
				Warn:  true,
				Title: "多用户安全红线：",
				Body:  "出站代理地址仅允许管理员通过环境变量或数据库配置，普通注册用户严禁传入或查看明文代理 URL，前端仅获知布尔状态 proxy_configured。",
			},
		},
	},
	NextTitle:           "准备自己部署一套私有实例？",
	NextDesc:            "支持 Docker Compose、Kubernetes、预编译可执行文件与本地源码四种部署方式，2 分钟内拉起服务并配置 socks5h 代理。",
	BackQuickCheckLabel: "返回首页试测",
}

var guideContentEN = DocContent{
	HomeRoute:         RouteHomeEN,
	HowToDuration:     "PT5M",
	BreadcrumbAria:    "Breadcrumb",
	BreadcrumbHome:    "Home",
	BreadcrumbCurrent: "User Guide",
	H1:                "RatioWatch User Guide",
	AnswerCapsule:     "Follow this step-by-step guide to inspect Sub2API and New API group ratios without API keys, register an account, set per-group upper thresholds, read 30-day step charts, bind WeCom, DingTalk, or Telegram webhooks, and rebind renamed groups without losing history.",
	MetaBadges: []BadgeItem{
		{Label: "Zero API Keys", Class: "badge-down"},
		{Label: "Sub2API & New API Native", Class: "badge-pri"},
		{Label: "5-Min Refresh · CST Cutover"},
	},
	TOCAria:         "Table of contents",
	TOCTitle:        "On This Page",
	SidePrimaryCTA:  "Sign up & Monitor",
	CrossDocHref:    RouteDeployEN,
	CrossDocLabel:   "Self-Hosting Guide",
	CopyLabel:       "Copy",
	CopiedLabel:     "Copied",
	CopyFailedLabel: "Copy failed",
	Sections: []DocSection{
		{
			ID:       "quick-start",
			TOCLabel: "1. Keyless Check & Sign-Up",
			Title:    "1. Keyless Instant Preview & Zero-SMTP Registration",
			Paragraphs: []string{
				"Start on the homepage #quick-check bar by pasting any full AI relay URL (including https://, /keys, /dashboard, or /pricing suffixes). RatioWatch automatically strips path suffixes to extract the clean domain and queries public group multipliers with zero API keys, cookies, or login.",
				"When you want automated 5-minute monitoring and alerts, register at /register using an email and password (8 to 72 bytes) — no SMTP configuration required. The first registered account is atomically promoted to admin; subsequent accounts are standard users with strict per-user tenant isolation.",
			},
			Bullets: []BulletItem{
				{Lead: "Anonymous Preview Rate Limit: ", Body: "POST /api/sites/preview allows 20 requests/minute per client IP and enforces full SSRF domain and private-IP protection."},
				{Lead: "One-Click Prefilled Sign-Up: ", Body: "Click 'Sign up & Monitor' below any preview result to prefill the detected host and protocol into /register."},
			},
		},
		{
			ID:       "sub2api",
			TOCLabel: "2. Sub2API Protocol Setup",
			Title:    "2. Monitoring Sub2API Group Multipliers",
			Paragraphs: []string{
				"Sub2API relays publish group multipliers at /api/v1/model-plaza by default. RatioWatch binds each followed group using its stable numeric group_id (keyed internally as id:<group_id>), keeping 30-day trend history completely intact even when an operator renames the group.",
			},
			Bullets: []BulletItem{
				{Lead: "Live Rename Notifications: ", Body: "When an upstream group_id changes its display name, RatioWatch preserves previous_name, updates display_name, and immediately emits a structured group-renamed alert."},
				{Lead: "Live Removal Alerts: ", Body: "If a probe returns at least one group but a followed group_id is gone, its status transitions to Missing and triggers a single-shot removal alert listing newly seen candidates."},
				{Lead: "Custom Relative Paths: ", Body: "If a relay moved its plaza endpoint, supply a custom relative path starting with / (up to 256 characters)."},
			},
			Code: &DocCodeBlock{
				Label:    "Verify a public Sub2API endpoint · GET /api/v1/model-plaza",
				CopyAria: "Copy curl check for Sub2API",
				Body: `# Verify public endpoint reachability without any Authorization header
curl -sS https://relay.example.com/api/v1/model-plaza | head -c 400`,
				Foot: "Supports both flat arrays and nested data payloads with a strict 4 MiB response cap and zero cross-host redirects.",
			},
		},
		{
			ID:       "newapi",
			TOCLabel: "3. New API Protocol Setup",
			Title:    "3. Monitoring New API Group Multipliers",
			Paragraphs: []string{
				"New API (and compatible One API relays) expose group_ratio maps at /api/pricing by default. RatioWatch natively parses both top-level group_ratio and nested data.group_ratio JSON shapes and tracks groups by name (keyed as name:<group_name>).",
			},
			Table: &DocTable{
				Caption: "Comparison of Sub2API and New API tracking behavior",
				Headers: []string{"Protocol", "Default Endpoint", "Binding Key", "On Group Rename", "On Group Removal"},
				Rows: [][]string{
					{"Sub2API", "/api/v1/model-plaza", "Stable numeric group_id", "Seamless history + instant rename alert", "Marks missing + single-shot removal alert"},
					{"New API", "/api/pricing", "Group name", "Marks missing + lists candidates for 1-click rebind", "Marks missing + auto-restores if it returns"},
				},
			},
			Callout: &DocCallout{
				Title: "Auto-detect tip: ",
				Body:  "Unsure which backend powers a relay? Leave protocol set to Auto-detect — RatioWatch probes Sub2API first, falls back to New API, and returns the exact matched protocol and path.",
			},
		},
		{
			ID:       "threshold",
			TOCLabel: "4. Upper Thresholds & 30d Trends",
			Title:    "4. Per-Group Upper Thresholds & 30-Day Step Curves",
			Paragraphs: []string{
				"All multipliers are stored as exact int64 micro-ratios (1.00x = 1,000,000) and deltas as int64 basis points (+1.00% = +100 bps) so floating-point precision drift never occurs. Daily snapshots roll over at Asia/Shanghai 00:00 and overwrite today's value in place every 5 minutes.",
				"In the Add Site or Edit Groups dialog, optionally enter an upper threshold (such as 1.20; leave blank or 0 to clear) per group. Alerts fire whenever today's ratio is strictly greater than the cap — even on day one or when flat compared to yesterday.",
			},
			Bullets: []BulletItem{
				{Lead: "Merged Anti-Spam Alerts: ", Body: "When one probe triggers both a baseline change and an upper-cap breach, RatioWatch merges them into a single alert containing baseline, current ratio, delta percent, and cap."},
				{Lead: "Deduplication & Auto-Reset: ", Body: "Subsequent 5-minute polls at the exact same breached ratio never re-alert; a further hike re-alerts, and dropping back to <= cap resets the latch."},
				{Lead: "Dashed Reference Line: ", Body: "Opening the 7 / 30 / 90 day step chart plots only genuine collection days (never synthetic 0x days) and draws a red dashed reference line at your configured threshold."},
			},
		},
		{
			ID:       "alerts",
			TOCLabel: "5. WeCom, DingTalk & Telegram",
			Title:    "5. Multi-Channel Alert Setup & Credential Encryption",
			Paragraphs: []string{
				"Configure any number of WeCom, DingTalk, or Telegram channels in the Console and bind them per monitored site. All webhook URLs, HMAC secrets, bot tokens, and chat IDs are encrypted at rest with AES-256-GCM and never returned in plaintext.",
			},
			Bullets: []BulletItem{
				{
					Lead: "WeCom (3-Step Webhook Setup): ",
					Body: "Open a WeCom internal group, tap '···' in the top right → Add Group Bot → Create a New Bot, name the bot, and copy the Webhook URL starting with qyapi.weixin.qq.com/. Pitfall: only WeCom internal groups support group bots — external groups containing personal WeChat contacts have no bot entry.",
				},
				{
					Lead: "DingTalk (3-Step Webhook & Signing Secret): ",
					Body: "Open DingTalk Group Settings → Bots → Add Bot → choose Custom. Under Security Settings, enable Additional Signature (Sign) and copy the SEC... secret, then finish and copy the oapi.dingtalk.com/robot/send?access_token=... URL. Pitfall: if you use Custom Keywords instead of Signing, add 'RatioWatch' or '倍率' as a keyword so DingTalk does not reject alerts.",
				},
				{
					Lead: "Telegram (3-Step Bot Token & Chat ID): ",
					Body: "Message @BotFather with /newbot to get your Bot Token, then open your new bot link and tap Start (send /start) before testing — bots cannot DM you until you start the chat. Finally, message @userinfobot for your numeric Chat ID (for group alerts, add the bot to the group and use its negative -100... group ID). Network note: servers in mainland China should enable an outbound proxy in Admin Settings (Telegram uses it automatically while WeCom and DingTalk stay direct).",
				},
			},
			Table: &DocTable{
				Caption: "Alert channel credentials and formatting behavior",
				Headers: []string{"Channel Kind", "Required Credentials", "Optional Security / Routing", "Template Adaptation"},
				Rows: [][]string{
					{"wecom", "Group Bot Webhook URL", "Direct by default (or global proxy)", "Preserves semantic Markdown colors (warning/info) & lead summary quote"},
					{"dingtalk", "Custom Bot Webhook URL", "Optional HMAC-SHA256 Secret", "Computes signed timestamp + signature; strips WeCom-only <font> tags into clean Markdown"},
					{"telegram", "Bot Token + Chat ID", "Routes through socks5h:// proxy if enabled", "Enables native parse_mode: HTML formatting (bold, inline code & blockquote)"},
				},
			},
			Code: &DocCodeBlock{
				Label:    "Structured threshold alert example · alert_threshold_exceeded.tmpl",
				CopyAria: "Copy alert message preview",
				Body: `### 🚨 Group Ratio Exceeded Upper Cap
> **claude-max** · ` + "`1.00×`" + ` → **1.50×** (+50.0% · +0.30× over cap)

**Target**
- Site: ` + "`relay-alpha.example.ai`" + ` (Sub2API)
- Group: ` + "`claude-max`" + ` (previous: claude-pro)

**Multiplier Delta**
- Yesterday Baseline: ` + "`1.00×`" + `
- Today Latest: **1.50×** (+50.0%)
- Upper Threshold: ` + "`1.20×`" + ` (+0.30× over cap)

> 💡 Review routing cost or switch group; same-ratio polls stay silent until <= 1.20×.
> RatioWatch · 2026-12-11 14:25:00 CST`,
				Foot: "Use the built-in Test Send button on any channel to verify end-to-end delivery before binding sites.",
			},
		},
		{
			ID:       "rebind",
			TOCLabel: "6. One-Click Group Rebind",
			Title:    "6. One-Click Rebinding for Renamed New API Groups",
			Paragraphs: []string{
				"Because New API public pricing does not expose immutable numeric IDs, renaming svip-claude to vip-claude causes the old key to disappear. RatioWatch fires a single missing-group alert with newly observed candidate groups so you can one-click rebind in the Console.",
			},
			Bullets: []BulletItem{
				{Lead: "30-Day Snapshot Continuity: ", Body: "Rebinding migrates the previous 30 days of daily snapshots to the new group key inside one atomic transaction."},
				{Lead: "Threshold Preservation: ", Body: "Any alert_threshold_micros cap set on the old group transfers automatically to the rebound group."},
			},
		},
		{
			ID:       "proxy",
			TOCLabel: "7. Per-Site Proxy Mode",
			Title:    "7. Per-Site Outbound Access Mode (Auto / Proxy / Direct)",
			Paragraphs: []string{
				"When the server administrator enables a global outbound proxy (proxy.enabled=true and proxy.url set), the Add Site and Edit Site dialogs show an optional Access Mode selector. If no global proxy is configured, the UI stays minimal and omits this field.",
			},
			Table: &DocTable{
				Caption: "Per-site proxy_mode options",
				Headers: []string{"Value", "Behavior", "When to Use"},
				Rows: [][]string{
					{"auto", "Follow global proxy setting (default)", "Best for most relays when admin enables global probe proxying"},
					{"proxy", "Force via global proxy", "Relays unreachable directly; rejected if global proxy is disabled"},
					{"direct", "Force direct connection", "Low-latency local relays; enforces full SafeDialContext private-IP blocking"},
				},
			},
			Callout: &DocCallout{
				Warn:  true,
				Title: "Multi-tenant SSRF boundary: ",
				Body:  "Only deployment administrators can configure proxy URLs in Admin Settings (/app/admin) or seed them via environment variables. End users never supply custom proxy addresses and only see a boolean proxy_configured flag.",
			},
		},
	},
	NextTitle:           "Ready to self-host your own instance?",
	NextDesc:            "Deploy RatioWatch via Docker Compose, Kubernetes, prebuilt single binary, or local source build with PostgreSQL, Redis, HTTPS, and optional socks5h proxy in under 2 minutes.",
	BackQuickCheckLabel: "Back to Instant Check",
}

var deployContentZH = DocContent{
	HomeRoute:         RouteHomeZH,
	HowToDuration:     "PT2M",
	BreadcrumbAria:    "面包屑导航",
	BreadcrumbHome:    "首页",
	BreadcrumbCurrent: "开源部署手册",
	H1:                "倍率监控服务 RatioWatch 开源部署手册",
	AnswerCapsule:     "倍率监控服务 RatioWatch 基于 Go 单二进制内嵌前端与 PostgreSQL、Redis 运行，零私有依赖。完整支持 Docker Compose、Kubernetes (Kustomize)、预编译可执行文件与本地源码四种自托管方式，内置国内服务器 socks5h:// 出站代理支持。",
	MetaBadges: []BadgeItem{
		{
			Label: "MIT 开源 · 零私有依赖",
			Class: "badge-down",
		},
		{
			Label: "Docker / K8s / 二进制 / 本地",
			Class: "badge-pri",
		},
		{
			Label: "支持 socks5h:// 出站代理",
		},
	},
	TOCAria:         "部署手册目录",
	TOCTitle:        "部署目录",
	SidePrimaryCTA:  "查看 GitHub 源码",
	CrossDocHref:    RouteGuideZH,
	CrossDocLabel:   "阅读使用文档",
	CopyLabel:       "复制代码",
	CopiedLabel:     "已复制",
	CopyFailedLabel: "复制失败",
	Sections: []DocSection{
		{
			ID:       "docker-compose",
			TOCLabel: "1. Docker Compose 一键部署",
			Title:    "1. Docker Compose 一键部署（3 步启动）",
			Paragraphs: []string{
				"仓库内置三阶段多架构 Dockerfile（Node 24 构建 Vue 3 控制台 → Go 1.27 静态编入 //go:embed 单二进制 → Alpine 3.21 非 root 镜像含 ca-certificates 与 tzdata），配套 docker-compose.yml 一键编排 ratiowatch、PostgreSQL 17 与 Redis 8。",
				"全部 Go 模块均为公网标准开源依赖，无需配置私有 GOPRIVATE 或内网凭证，在任何干净 Linux / macOS 服务器上均可直接构建或启动。",
			},
			Code: &DocCodeBlock{
				Label:    "Shell · 3 步拉起生产栈",
				CopyAria: "复制 Docker Compose 一键部署命令",
				Body: `# 1. 克隆仓库并复制环境变量模板
git clone https://github.com/origincoder-org/ratiowatch.git
cd ratiowatch
cp .env.example .env

# 2. 生成 32 字节 AES-256 密钥并写入 .env 的 RATIOWATCH_SECRET_K1
openssl rand -base64 32

# 3. 后台构建并启动服务，随后探活验证
docker compose up -d --build
curl -fsS --noproxy '*' http://127.0.0.1:8800/api/health && echo "OK"`,
				Foot: "服务默认监听 8800 端口；启动时自动初始化数据库表与只追加审计触发器，数据持久化在 Docker 命名卷中。",
			},
		},
		{
			ID:       "kubernetes",
			TOCLabel: "2. Kubernetes (K8s) 部署",
			Title:    "2. Kubernetes (K8s) 集群部署",
			Paragraphs: []string{
				"仓库提供原生 Kustomize 清单目录 deploy/k8s/（包含 Deployment、Service、ConfigMap 及可选内建 PostgreSQL / Redis 清单），使用非 root 镜像与内置 /api/health 就绪及存活探针，无第三方 Helm 图表锁定，便于直接接入现有集群或 GitOps 流水线。",
				"生产集群推荐外接托管 PostgreSQL 与 Redis，通过 Kubernetes Secret 注入 POSTGRES_PASSWORD、RATIOWATCH_SECRET_K1 及可选 RATIOWATCH_PROXY_URL；调度器基于 Redis 分布式锁协调采集任务，可安全扩展至多副本而不重复探测或重复告警。",
			},
			Bullets: []BulletItem{
				{
					Lead: "密钥与配置分离：",
					Body: "通过 kubectl create secret 或 External Secrets 注入数据库密码、AES-256 主密钥与出站代理地址，避免明文凭据进入 Git 仓库。",
				},
				{
					Lead: "无缝对接托管 PG / Redis：",
					Body: "在 Kustomize overlay 中覆盖数据库连接与 Redis 地址，即可关闭集群内数据库 Pod，直接复用云托管高可用实例。",
				},
				{
					Lead: "多副本分布式锁安全：",
					Body: "每 5 分钟探测与告警派发均受 Redis 分布式锁互斥保护，调整 Deployment replicas 可平滑高可用扩容。",
				},
			},
			Code: &DocCodeBlock{
				Label:    "Shell · 使用 Kustomize 部署至 Kubernetes",
				CopyAria: "复制 Kubernetes Kustomize 部署命令",
				Body: `# 1. 创建命名空间并注入数据库密码与 AES-256 主密钥 Secret
kubectl create namespace ratiowatch
kubectl -n ratiowatch create secret generic ratiowatch-secret \
  --from-literal=POSTGRES_PASSWORD='<strong-pg-password>' \
  --from-literal=RATIOWATCH_SECRET_K1="$(openssl rand -base64 32)"

# 2. 应用 deploy/k8s 清单并检查滚动发布与探活状态
kubectl apply -k deploy/k8s
kubectl -n ratiowatch rollout status deploy/ratiowatch`,
				Foot: "公网访问可通过集群 Ingress 或 Gateway API 转发至 ratiowatch Service 的 8800 端口，并在 Deployment 中设置 RATIOWATCH_PUBLIC_URL 指定对外规范域名。",
			},
		},
		{
			ID:       "binary",
			TOCLabel: "3. 预编译可执行文件部署",
			Title:    "3. 预编译可执行文件部署",
			Paragraphs: []string{
				"GitHub Releases 每次发版均自动提供静态单二进制压缩包，覆盖 Linux / macOS 的 amd64 与 arm64 架构。Vue 3 控制台与 6 个公开 SSR 官网页面已通过 //go:embed 完整打入单一可执行文件，目标主机无需安装 Go、Node.js 或 Docker。",
				"准备好可连通的 PostgreSQL 17+ 与 Redis 7/8 后，解压即可通过 config.yaml 直接启动；Linux 服务器可配合仓库提供的 deploy/systemd/ratiowatch.service 注册 systemd 守护进程实现非 root 开机自启。",
			},
			Bullets: []BulletItem{
				{
					Lead: "单文件零运行时依赖：",
					Body: "下载解压即含完整后端 API、定时调度器、Vue 3 控制台与 SSR 官网，并附 SHA256 校验值。",
				},
				{
					Lead: "Systemd 生产守护模板：",
					Body: "仓库 deploy/systemd/ratiowatch.service 已预设独立服务用户、环境变量文件加载、崩溃自动拉起与基础沙箱加固。",
				},
			},
			Code: &DocCodeBlock{
				Label:    "Shell · 下载预编译单二进制并启动",
				CopyAria: "复制预编译可执行文件部署命令",
				Body: `# 1. 下载最新 Linux amd64 预编译包并解压（按需替换为 arm64 / darwin）
REPO=https://github.com/origincoder-org/ratiowatch
curl -fsSLO "$REPO/releases/latest/download/ratiowatch_linux_amd64.tar.gz"
tar -xzf ratiowatch_linux_amd64.tar.gz

# 2. 复制配置模板并修改数据库连接、Redis 地址与 Secrets.Keys.k1
cp config.example.yaml config.yaml
./ratiowatch -f config.yaml

# 3. 生产主机注册 systemd 守护（可选）
# sudo cp deploy/systemd/ratiowatch.service /etc/systemd/system/
# sudo systemctl enable --now ratiowatch`,
				Foot: "首次启动会自动创建全部数据表与只追加审计触发器；执行 curl -fsS --noproxy '*' http://127.0.0.1:8800/api/health 验证探活。",
			},
		},
		{
			ID:       "local",
			TOCLabel: "4. 本地源码编译部署",
			Title:    "4. 本地源码编译部署",
			Paragraphs: []string{
				"适合二次开发、安全审计或在自有构建机上直接从源码编译。本机仅需安装 Go 1.27+、Node.js 24+（通过 corepack 启用 pnpm）以及可连接的 PostgreSQL 与 Redis 实例。",
				"先执行 (cd cmd/ratiowatch/web && pnpm install --frozen-lockfile && pnpm build) 构建前端静态产物至 cmd/ratiowatch/web/dist，再执行 go build -o bin/ratiowatch ./cmd/ratiowatch 将前端内嵌编译为单二进制；若本机尚未安装数据库，可用 Docker Compose 仅启动依赖服务。",
			},
			Bullets: []BulletItem{
				{
					Lead: "纯公网开源构建：",
					Body: "Go 模块与前端依赖均来自公网标准源，无需私有 GOPRIVATE 或内网凭据即可一次构建完成。",
				},
				{
					Lead: "按需仅起本地依赖：",
					Body: "执行 docker compose up -d postgres redis 可只拉起数据库与 Redis，在宿主机直接调试和运行 Go 二进制。",
				},
			},
			Code: &DocCodeBlock{
				Label:    "源码构建 · pnpm + Go",
				CopyAria: "复制本地源码编译部署命令",
				Body: `# 1. 克隆源码并构建内嵌前端与 Go 二进制
git clone https://github.com/origincoder-org/ratiowatch.git
cd ratiowatch
(cd cmd/ratiowatch/web && pnpm install --frozen-lockfile && pnpm build)
go build -o bin/ratiowatch ./cmd/ratiowatch

# 2. 可选：仅用 Docker 启动本地 PostgreSQL 与 Redis
docker compose up -d postgres redis

# 3. 准备配置文件并启动服务（默认监听 127.0.0.1:8800）
cp cmd/ratiowatch/etc/config.example.yaml cmd/ratiowatch/etc/config.yaml
./bin/ratiowatch -f cmd/ratiowatch/etc/config.yaml`,
				Foot: "启动前请先用 openssl rand -base64 32 替换 config.yaml 中的 Secrets.Keys.k1；需要出站代理时可在运行前注入 RATIOWATCH_PROXY_* 环境变量。",
			},
		},
		{
			ID:       "env-config",
			TOCLabel: "5. 启动项、系统设置与环境变量",
			Title:    "5. config.yaml 启动项、后台系统设置热配置与环境变量初始化",
			Paragraphs: []string{
				"config.yaml 仅保留极简启动项（监听地址与日志、PostgreSQL、Redis、密钥环 Secrets 与可选默认管理员 Admin）；全部 7 组运行配置（站点域名、登录认证、Cloudflare Turnstile 人机验证、探测采集、告警通知、出站代理与公开观察池）均存放在数据库 settings 表中，由管理员在 /app/admin「系统设置」Tab 在线修改并无需重启即时热生效。",
			},
			Table: &DocTable{
				Caption: ".env 核心环境变量清单（启动项与首次初始化 Seed-if-unset）",
				Headers: []string{"变量名", "必填", "说明与建议值"},
				Rows: [][]string{
					{"POSTGRES_PASSWORD", "必填", "PostgreSQL 17 数据库密码，建议使用 24+ 位高熵随机字符串"},
					{"RATIOWATCH_SECRET_K1", "必填", "Base64 编码的 32 字节 AES-256-GCM 主密钥（openssl rand -base64 32），用于加密密文设置与告警渠道凭据并派生默认认证 Pepper"},
					{"RATIOWATCH_ADMIN_EMAIL / PASSWORD", "选填", "可选启动默认管理员邮箱与 8..72 字节密码（可配 RATIOWATCH_ADMIN_NAME）；留空沿用首注册成管理员，配置后启动幂等创建或提权（已有未软删账号保留原密码）"},
					{"RATIOWATCH_PORT", "选填", "宿主机映射端口，默认 8800"},
					{"RATIOWATCH_PUBLIC_URL", "推荐", "首次初始化站点规范域名（如 https://ratiowatch.example.com），驱动 canonical、sitemap.xml、robots.txt、llms.txt 与 Turnstile 域名核对"},
					{"RATIOWATCH_MIRROR_URL", "选填", "首次初始化可选国内镜像域名；留空时页脚不渲染任何镜像占位"},
					{"RATIOWATCH_PROXY_ENABLED", "选填", "首次初始化全局出站代理开关（true / false，默认 false）"},
					{"RATIOWATCH_PROXY_URL", "选填", "首次初始化全局出站代理地址，支持 http/https/socks5/socks5h（加密落库，开启代理时必填）"},
					{"RATIOWATCH_TURNSTILE_SITE_KEY", "选填", "首次初始化 Cloudflare Turnstile Site Key；与 Secret Key 配齐后自动开启注册/登录人机验证"},
					{"RATIOWATCH_TURNSTILE_SECRET_KEY", "选填", "首次初始化 Cloudflare Turnstile Secret Key（加密落库且仅服务端验签使用，绝不回传浏览器）"},
				},
			},
			Callout: &DocCallout{
				Title: "热生效与 Seed-if-unset 语义：",
				Body:  "RATIOWATCH_* 运行设置环境变量仅在数据库 settings 表对应键缺失时执行首次初始化，绝不覆盖管理员在 /app/admin 后台已保存的值；后续修改请直接在「系统设置」保存，多实例通过 Redis 版本键自动热重载。",
			},
		},
		{
			ID:       "proxy",
			TOCLabel: "6. 国内服务器出站代理",
			Title:    "6. 国内服务器配置 socks5h:// 出站代理",
			Paragraphs: []string{
				"如果服务器部署在国内云主机，直连部分海外中转站或 api.telegram.org 可能超时或遭遇 DNS 污染。倍率监控服务内置基于标准库 http.Transport 与 golang.org/x/net/proxy 的纯开源代理传输层，支持 http://、https://、socks5:// 与 socks5h:// 协议及可选用户名密码认证。",
				"国内环境强烈推荐使用 socks5h://（末尾带 h 表示由代理远端解析目标域名，避免本机 DNS 污染），默认仅让「中转站探测」与「Telegram 告警」走代理，企业微信与钉钉保持国内直连低延迟。",
			},
			Code: &DocCodeBlock{
				Label:    ".env · 国内服务器出站代理配置样例",
				CopyAria: "复制国内出站代理环境变量样例",
				Body: `# 启用全局出站代理（支持连接宿主机或同网段代理容器）
RATIOWATCH_PROXY_ENABLED=true
RATIOWATCH_PROXY_URL=socks5h://host.docker.internal:7890

# 默认仅探测与 Telegram 走代理，企微/钉钉保持直连
RATIOWATCH_PROXY_FOR_PROBE=true
RATIOWATCH_PROXY_FOR_TELEGRAM=true
RATIOWATCH_PROXY_FOR_ALL_NOTIFY=false`,
				Foot: "docker-compose.yml 已预配 extra_hosts: ['host.docker.internal:host-gateway']，容器内可直接访问宿主机代理端口。",
			},
			Callout: &DocCallout{
				Warn:  true,
				Title: "出口代理纵深安全建议：",
				Body:  "走代理前目标域名仍会经过 NormalizeHost 拦截裸 IP 与内网后缀；为防 DNS Rebinding 绕过，建议同时在出口代理软件侧配置规则禁止访问 127.0.0.0/8、10.0.0.0/8、172.16.0.0/12、192.168.0.0/16 与 169.254.0.0/16。",
			},
		},
		{
			ID:       "reverse-proxy",
			TOCLabel: "7. HTTPS 反向代理与爬虫放行",
			Title:    "7. Nginx / Caddy HTTPS 反向代理与 AI 爬虫放行",
			Paragraphs: []string{
				"生产环境请通过 Caddy 或 Nginx 终结 HTTPS，并在 /app/admin「系统设置 → 站点」配置 site.public_url（或首次启动通过 RATIOWATCH_PUBLIC_URL 初始化）指定规范公网域名，以确保 SSR 公开页 Canonical、sitemap.xml、robots.txt、llms.txt 与 Turnstile 域名核对始终准确；服务端走拒绝侧不采信可伪造的转发头。",
			},
			Code: &DocCodeBlock{
				Label:    "Caddyfile · 自动申请证书并反代至 8800",
				CopyAria: "复制 Caddyfile 反向代理配置",
				Body: `ratiowatch.example.com {
  encode zstd gzip
  reverse_proxy 127.0.0.1:8800 {
    header_up Host {host}
  }
}`,
				Foot: "若套用 Cloudflare CDN，请务必在 Dashboard → Security → Bots 中关闭 Block AI Scrapers、AI Labyrinth 与 Managed robots.txt，随后用 curl -sI -A 'GPTBot/1.0' 验证返回 200 OK。",
			},
		},
		{
			ID:       "security",
			TOCLabel: "8. 安全策略与多用户边界",
			Title:    "8. 安全策略、SSRF 防护与多用户租户隔离",
			Paragraphs: []string{
				"倍率监控服务 RatioWatch 在设计上把「零凭据面」与「默认拒绝」作为第一原则，全部核心边界均可通过开源源码逐行审计：",
			},
			Bullets: []BulletItem{
				{Lead: "零 API Key 留存：", Body: "所有探测均只访问公开分组倍率接口，绝不采集、透传或持久化用户中转站 API Key、Token 或 Cookie。"},
				{Lead: "纵深 SSRF 拦截：", Body: "目标地址强制 HTTPS、拒绝裸 IP / localhost / .local / .internal、禁用跨站重定向、限制 4 MiB 响应体与严格超时；直连路径经 SafeDialContext 拦截全部私网、回环、链路本地与 CGNAT 地址段。"},
				{Lead: "密文存储与零回显：", Body: "告警渠道凭据、出站代理地址与 Turnstile 私钥均经 AES-256-GCM 密封入库且仅在服务端解密，错误日志、probe_logs、settings_logs 与 API 响应均强制脱敏。"},
				{Lead: "多用户严格隔离：", Body: "密码采用 Argon2id（混入由 Secrets 主密钥稳定派生的服务端 Pepper）哈希，会话表仅存 token_hash；所有个人数据表按 user_id 过滤，跨用户按 ID 访问统一返回 404 防枚举。"},
			},
		},
		{
			ID:       "backup-upgrade",
			TOCLabel: "9. 备份恢复与平滑升级",
			Title:    "9. PostgreSQL 备份恢复与平滑升级",
			Paragraphs: []string{
				"核心监控配置、30 天历史快照与永久只追加告警审计全部保存在 PostgreSQL 中，升级与迁移只需备份数据库与 .env 中的 RATIOWATCH_SECRET_K1 密钥即可（密钥丢失将导致已加密渠道凭据无法解密，请妥善离线备份）。",
			},
			Code: &DocCodeBlock{
				Label:    "Shell · 数据库备份与镜像升级",
				CopyAria: "复制备份与升级命令",
				Body: `# 备份 PostgreSQL 数据
docker compose exec -T postgres pg_dump -U ratiowatch ratiowatch > backup-$(date +%F).sql

# 拉取最新代码并平滑重建容器
git pull origin main
docker compose up -d --build`,
				Foot: "Redis 仅承载限频计数、分布式锁与短期缓存，重启或清空本库桶不会丢失任何持久化监控记录。",
			},
		},
	},
	NextTitle:           "部署完成后如何快速上手？",
	NextDesc:            "查阅使用文档了解 Sub2API / New API 协议差异、分组上限阈值配置、30 天曲线与改名一键改绑。",
	BackQuickCheckLabel: "返回首页试测",
}

var deployContentEN = DocContent{
	HomeRoute:         RouteHomeEN,
	HowToDuration:     "PT2M",
	BreadcrumbAria:    "Breadcrumb",
	BreadcrumbHome:    "Home",
	BreadcrumbCurrent: "Self-Hosting Guide",
	H1:                "RatioWatch Self-Hosting & Deployment Guide",
	AnswerCapsule:     "Deploy RatioWatch in under 2 minutes via Docker Compose, Kubernetes (Kustomize), prebuilt single binaries, or local source builds. Built as a single Go binary with embedded Vue UI and zero private dependencies, requiring only PostgreSQL and Redis with optional socks5h:// outbound proxy support.",
	MetaBadges: []BadgeItem{
		{
			Label: "MIT · Zero Private Deps",
			Class: "badge-down",
		},
		{
			Label: "Docker / K8s / Binary / Local",
			Class: "badge-pri",
		},
		{
			Label: "socks5h:// Outbound Proxy",
		},
	},
	TOCAria:         "Deployment guide sections",
	TOCTitle:        "On This Page",
	SidePrimaryCTA:  "View on GitHub",
	CrossDocHref:    RouteGuideEN,
	CrossDocLabel:   "Read User Guide",
	CopyLabel:       "Copy",
	CopiedLabel:     "Copied",
	CopyFailedLabel: "Copy failed",
	Sections: []DocSection{
		{
			ID:       "docker-compose",
			TOCLabel: "1. Docker Compose Quick Start",
			Title:    "1. One-Command Docker Compose Deployment",
			Paragraphs: []string{
				"RatioWatch ships with a three-stage Dockerfile (Node 24 Vue build -> Go 1.27 static binary with //go:embed -> non-root Alpine 3.21 image with ca-certificates and tzdata) alongside a production-ready docker-compose.yml pairing RatioWatch with PostgreSQL 17 and Redis 8.",
				"Every dependency is a standard public Go module — no private registry credentials or GOPRIVATE overrides are needed.",
			},
			Code: &DocCodeBlock{
				Label:    "Shell · Launch production stack in 3 steps",
				CopyAria: "Copy Docker Compose deployment commands",
				Body: `# 1. Clone the repository and create your .env file
git clone https://github.com/origincoder-org/ratiowatch.git
cd ratiowatch
cp .env.example .env

# 2. Generate a random 32-byte AES-256 key and place it in RATIOWATCH_SECRET_K1
openssl rand -base64 32

# 3. Build, start, and verify health
docker compose up -d --build
curl -fsS --noproxy '*' http://127.0.0.1:8800/api/health && echo "OK"`,
				Foot: "Listens on port 8800 by default. Database tables and append-only audit triggers initialize automatically on startup.",
			},
		},
		{
			ID:       "kubernetes",
			TOCLabel: "2. Kubernetes (K8s) Deployment",
			Title:    "2. Kubernetes (K8s) Deployment",
			Paragraphs: []string{
				"RatioWatch ships with native Kustomize manifests under deploy/k8s/ (Deployment, Service, ConfigMap, and optional in-cluster PostgreSQL/Redis manifests), running a non-root container with built-in /api/health readiness and liveness probes — zero third-party Helm chart lock-in.",
				"For production clusters, point PostgreSQL and Redis to external managed services and inject POSTGRES_PASSWORD, RATIOWATCH_SECRET_K1, and optional RATIOWATCH_PROXY_URL through a Kubernetes Secret. The 5-minute scheduler uses Redis distributed locks so scaling to multiple replicas never duplicates probes or alerts.",
			},
			Bullets: []BulletItem{
				{
					Lead: "Zero Secrets in Git: ",
					Body: "Inject database passwords, AES-256 master keys, and outbound proxy URLs via kubectl create secret or External Secrets.",
				},
				{
					Lead: "External Managed PG / Redis: ",
					Body: "Override database and Redis endpoints in a Kustomize overlay to attach cloud-managed PostgreSQL and Redis clusters directly.",
				},
				{
					Lead: "Multi-Replica Lock Safety: ",
					Body: "Probe cycles and notification dispatch coordinate via Redis distributed locks, enabling safe horizontal scaling.",
				},
			},
			Code: &DocCodeBlock{
				Label:    "Shell · Deploy to Kubernetes with Kustomize",
				CopyAria: "Copy Kubernetes Kustomize deployment commands",
				Body: `# 1. Create namespace and Secret for DB password & AES-256 master key
kubectl create namespace ratiowatch
kubectl -n ratiowatch create secret generic ratiowatch-secret \
  --from-literal=POSTGRES_PASSWORD='<strong-pg-password>' \
  --from-literal=RATIOWATCH_SECRET_K1="$(openssl rand -base64 32)"

# 2. Apply deploy/k8s manifests and verify rollout readiness
kubectl apply -k deploy/k8s
kubectl -n ratiowatch rollout status deploy/ratiowatch`,
				Foot: "Expose HTTPS through your cluster Ingress or Gateway API targeting port 8800, and set RATIOWATCH_PUBLIC_URL in your Deployment for canonical links.",
			},
		},
		{
			ID:       "binary",
			TOCLabel: "3. Prebuilt Binary Deployment",
			Title:    "3. Prebuilt Binary Deployment",
			Paragraphs: []string{
				"Every GitHub Release ships static single-binary archives for Linux and macOS (amd64 and arm64). Both the Vue 3 console and all 6 public SSR pages are compiled in via //go:embed, so target hosts require no Go, Node.js, or Docker runtime.",
				"Configure PostgreSQL 17+ and Redis 7/8 inside config.yaml and run directly. On Linux hosts, pair the executable with deploy/systemd/ratiowatch.service for non-root systemd supervision and automatic restart on boot.",
			},
			Bullets: []BulletItem{
				{
					Lead: "Single-File Zero Runtime Deps: ",
					Body: "One self-contained binary bundles the API, scheduler, Vue 3 UI, and SSR pages with release checksums.",
				},
				{
					Lead: "Systemd Service Unit Included: ",
					Body: "deploy/systemd/ratiowatch.service configures a dedicated service user, environment file loading, and automatic restart policies.",
				},
			},
			Code: &DocCodeBlock{
				Label:    "Shell · Download & run prebuilt single binary",
				CopyAria: "Copy prebuilt binary deployment commands",
				Body: `# 1. Download latest Linux amd64 release archive and extract (or arm64 / darwin)
REPO=https://github.com/origincoder-org/ratiowatch
curl -fsSLO "$REPO/releases/latest/download/ratiowatch_linux_amd64.tar.gz"
tar -xzf ratiowatch_linux_amd64.tar.gz

# 2. Copy config template and set PostgreSQL, Redis & Secrets.Keys.k1
cp config.example.yaml config.yaml
./ratiowatch -f config.yaml

# 3. Optional: install systemd unit for production supervision
# sudo cp deploy/systemd/ratiowatch.service /etc/systemd/system/
# sudo systemctl enable --now ratiowatch`,
				Foot: "Tables and append-only audit triggers initialize automatically on first start. Verify health with curl -fsS --noproxy '*' http://127.0.0.1:8800/api/health.",
			},
		},
		{
			ID:       "local",
			TOCLabel: "4. Local Source Build Deployment",
			Title:    "4. Local Source Build Deployment",
			Paragraphs: []string{
				"Ideal for local development, code audits, or custom builds. You only need Go 1.27+, Node.js 24+ (with pnpm via corepack), and reachable PostgreSQL and Redis instances.",
				"Run (cd cmd/ratiowatch/web && pnpm install --frozen-lockfile && pnpm build) to build the Vue 3 bundle into cmd/ratiowatch/web/dist, then run go build -o bin/ratiowatch ./cmd/ratiowatch to embed it into a single binary. If you prefer not to install databases locally, spin up PostgreSQL and Redis alone with Docker Compose.",
			},
			Bullets: []BulletItem{
				{
					Lead: "100% Public Dependencies: ",
					Body: "All Go modules and npm packages resolve from public registries with zero private registry credentials needed.",
				},
				{
					Lead: "Dependency-Only Local Stack: ",
					Body: "Run docker compose up -d postgres redis to start only the backing stores while running the Go binary directly on your machine.",
				},
			},
			Code: &DocCodeBlock{
				Label:    "Build from Source · pnpm + Go",
				CopyAria: "Copy local source build deployment commands",
				Body: `# 1. Clone source and build embedded Vue UI + Go single binary
git clone https://github.com/origincoder-org/ratiowatch.git
cd ratiowatch
(cd cmd/ratiowatch/web && pnpm install --frozen-lockfile && pnpm build)
go build -o bin/ratiowatch ./cmd/ratiowatch

# 2. Optional: start only PostgreSQL and Redis via Docker
docker compose up -d postgres redis

# 3. Prepare config.yaml and run locally (listens on :8800)
cp cmd/ratiowatch/etc/config.example.yaml cmd/ratiowatch/etc/config.yaml
./bin/ratiowatch -f cmd/ratiowatch/etc/config.yaml`,
				Foot: "Replace Secrets.Keys.k1 with openssl rand -base64 32 before launching; pass RATIOWATCH_PROXY_ENABLED=true and RATIOWATCH_PROXY_URL via env if an outbound proxy is needed.",
			},
		},
		{
			ID:       "env-config",
			TOCLabel: "5. Startup Config & Hot Settings",
			Title:    "5. Startup config.yaml, Live Admin Settings & Env Seeding",
			Paragraphs: []string{
				"config.yaml keeps only start-up essentials (listener, logging, PostgreSQL, Redis, AES-256 Secrets keyring, and optional Admin bootstrap). All 7 runtime setting groups (site URLs, auth, Cloudflare Turnstile, probe cadence, alert delivery, outbound proxy, and public observation pool) live in the database settings table and hot-reload live from /app/admin without restarting.",
			},
			Table: &DocTable{
				Caption: "Core .env variables (startup essentials & seed-if-unset defaults)",
				Headers: []string{"Variable", "Required", "Purpose"},
				Rows: [][]string{
					{"POSTGRES_PASSWORD", "Required", "PostgreSQL 17 password; use a random 24+ character secret"},
					{"RATIOWATCH_SECRET_K1", "Required", "Base64-encoded 32-byte AES-256-GCM master key (openssl rand -base64 32) sealing secret settings, alert credentials, and initial auth pepper derivation"},
					{"RATIOWATCH_ADMIN_EMAIL / PASSWORD", "Optional", "Optional startup default admin email and 8..72-byte password (with optional RATIOWATCH_ADMIN_NAME); leave empty to keep first-registered-user-is-admin, or set both to idempotently create/promote on boot (existing live accounts keep their original password)"},
					{"RATIOWATCH_PORT", "Optional", "Host HTTP port mapping (default 8800)"},
					{"RATIOWATCH_PUBLIC_URL", "Recommended", "Seeds canonical public origin (e.g. https://ratiowatch.example.com) for canonical, sitemap.xml, robots.txt, llms.txt, and Turnstile hostname checks"},
					{"RATIOWATCH_MIRROR_URL", "Optional", "Seeds optional regional mirror URL shown in footer only when configured"},
					{"RATIOWATCH_PROXY_ENABLED", "Optional", "Seeds global outbound proxy toggle (true / false, default false)"},
					{"RATIOWATCH_PROXY_URL", "Optional", "Seeds global outbound proxy URL (http / https / socks5 / socks5h; encrypted at rest, required when enabled)"},
					{"RATIOWATCH_TURNSTILE_SITE_KEY", "Optional", "Seeds Cloudflare Turnstile Site Key; auto-enables captcha on register/login when paired with Secret Key"},
					{"RATIOWATCH_TURNSTILE_SECRET_KEY", "Optional", "Seeds Cloudflare Turnstile Secret Key (encrypted at rest for server-side siteverify only; never returned to clients)"},
				},
			},
			Callout: &DocCallout{
				Title: "Hot-reload & Seed-if-unset semantics: ",
				Body:  "RATIOWATCH_* runtime variables seed missing settings rows once on startup and never overwrite values saved in /app/admin. Subsequent updates hot-reload across all replicas via the Redis settings version key.",
			},
		},
		{
			ID:       "proxy",
			TOCLabel: "6. Outbound Proxy (socks5h://)",
			Title:    "6. Configuring Outbound Proxy for Restricted Networks",
			Paragraphs: []string{
				"When hosting on a network that cannot directly reach overseas AI relays or api.telegram.org, configure an admin-managed outbound proxy using standard http://, https://, socks5://, or socks5h:// URLs (with optional credentials).",
				"We recommend socks5h:// so DNS resolution happens remotely on the proxy side. By default, relay probes and Telegram deliveries route through the proxy while WeCom and DingTalk stay direct.",
			},
			Code: &DocCodeBlock{
				Label:    ".env · Outbound proxy configuration",
				CopyAria: "Copy outbound proxy environment variables",
				Body: `# Enable global outbound proxy (works with host proxy via host.docker.internal)
RATIOWATCH_PROXY_ENABLED=true
RATIOWATCH_PROXY_URL=socks5h://host.docker.internal:7890

# Default routing: proxy probes + Telegram, keep WeCom/DingTalk direct
RATIOWATCH_PROXY_FOR_PROBE=true
RATIOWATCH_PROXY_FOR_TELEGRAM=true
RATIOWATCH_PROXY_FOR_ALL_NOTIFY=false`,
				Foot: "docker-compose.yml includes extra_hosts: ['host.docker.internal:host-gateway'] so the container can reach a host proxy cleanly.",
			},
			Callout: &DocCallout{
				Warn:  true,
				Title: "Defense-in-depth proxy rule: ",
				Body:  "Target hosts still pass strict NormalizeHost checks before proxying, and we recommend blocking RFC 1918, loopback, and link-local IP ranges on your egress proxy to prevent DNS rebinding.",
			},
		},
		{
			ID:       "reverse-proxy",
			TOCLabel: "7. HTTPS Reverse Proxy & Bots",
			Title:    "7. HTTPS Reverse Proxy, Canonical URL & AI Crawler Access",
			Paragraphs: []string{
				"Terminate TLS in front of RatioWatch using Caddy or Nginx, and set site.public_url in /app/admin -> System Settings -> Site (or seed RATIOWATCH_PUBLIC_URL on first boot) so canonical URLs, sitemap.xml, robots.txt, llms.txt, and Turnstile hostname checks always match your public domain. RatioWatch ignores spoofable forwarding headers by design.",
			},
			Code: &DocCodeBlock{
				Label:    "Caddyfile · Automatic HTTPS reverse proxy",
				CopyAria: "Copy Caddyfile snippet",
				Body: `ratiowatch.example.com {
  encode zstd gzip
  reverse_proxy 127.0.0.1:8800 {
    header_up Host {host}
  }
}`,
				Foot: "Behind Cloudflare? Disable 'Block AI Scrapers and Crawlers', 'AI Labyrinth', and 'Managed robots.txt' under Security -> Bots, then verify HTTP 200 with curl -sI -A 'GPTBot/1.0'.",
			},
		},
		{
			ID:       "security",
			TOCLabel: "8. Security & Multi-Tenancy",
			Title:    "8. Security Boundaries, SSRF Guard & Multi-Tenant Isolation",
			Paragraphs: []string{
				"RatioWatch is architected around zero credential exposure and fail-closed defaults, fully auditable in the open-source codebase:",
			},
			Bullets: []BulletItem{
				{Lead: "Zero Relay Credentials: ", Body: "Reads public multiplier endpoints only; never collects, forwards, or stores user API keys, tokens, or cookies."},
				{Lead: "Layered SSRF Protection: ", Body: "Enforces HTTPS, rejects bare IPs, localhost, .local, and .internal hosts, blocks cross-host redirects, caps responses at 4 MiB, and enforces SafeDialContext private-IP blocking on all direct paths."},
				{Lead: "Encrypted Secrets at Rest: ", Body: "Alert webhook secrets, Telegram tokens, and outbound proxy URLs are sealed with AES-256-GCM and scrubbed from logs and API responses."},
				{Lead: "Strict Tenant Isolation: ", Body: "Argon2id + server pepper password hashing, hashed DB sessions, mandatory user_id scoping on every query, and 404 responses on cross-user ID lookups to block enumeration."},
			},
		},
		{
			ID:       "backup-upgrade",
			TOCLabel: "9. Backup & Upgrades",
			Title:    "9. PostgreSQL Backup, Restore & Zero-Friction Upgrades",
			Paragraphs: []string{
				"All user accounts, followed groups, 30-day snapshots, and append-only alert logs reside in PostgreSQL. Always back up both your SQL dump and the RATIOWATCH_SECRET_K1 master key from .env (losing the key prevents decrypting stored channel credentials).",
			},
			Code: &DocCodeBlock{
				Label:    "Shell · Backup PostgreSQL & upgrade stack",
				CopyAria: "Copy backup and upgrade commands",
				Body: `# Dump PostgreSQL database
docker compose exec -T postgres pg_dump -U ratiowatch ratiowatch > backup-$(date +%F).sql

# Pull latest open-source release and rebuild
git pull origin main
docker compose up -d --build`,
				Foot: "Redis stores ephemeral rate limits, distributed probe locks, and short-lived caches only; flushing it never loses monitoring history.",
			},
		},
	},
	NextTitle:           "Instance running? Configure your first relay.",
	NextDesc:            "Read the User Guide to compare Sub2API and New API, configure per-group upper thresholds, and test WeCom, DingTalk, or Telegram alerts.",
	BackQuickCheckLabel: "Back to Instant Check",
}
