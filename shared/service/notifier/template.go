package notifier

import (
	"bytes"
	"embed"
	"fmt"
	"regexp"
	"strings"
	"text/template"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/domain"
)

//go:embed tmpl/*.tmpl
var tmplFS embed.FS

var templateFuncs = template.FuncMap{
	"raw":    inlineRaw,
	"md":     markdownEscape,
	"when":   formatNotificationTime,
	"whenEn": formatNotificationTimeEn,
	"ratio":  domain.FormatRatioMicros,
	"delta":  domain.FormatDeltaBps,
	"proto":  DisplayProtocol,
}

var alertTemplates = template.Must(template.New("notifier").Funcs(templateFuncs).ParseFS(tmplFS, "tmpl/*.tmpl"))

var fontTagPattern = regexp.MustCompile(`(?i)</?font(?:\s[^>]*)?>`)

// DisplayTimeLayout is the canonical human-readable Beijing time format (给人看的北京时间格式)
const DisplayTimeLayout = "2006-01-02 15:04:05"

// RatioChangedData holds template variables for alert_ratio_changed*.tmpl (倍率变动告警模板数据)
type RatioChangedData struct {
	SiteHost             string
	SiteRemark           string
	Protocol             string
	GroupName            string
	PreviousName         string
	HasYesterdayBaseline bool
	BaselineMicros       int64
	TodayMicros          int64
	DeltaBps             int64
	DeltaText            string // Optional preformatted override, e.g. "0× → 非0×" (可选涨跌幅覆盖文案，如 0× → 非0×)
	DirectionLabel       string
	IsUp                 bool // True when today's ratio increased over baseline (今日倍率较基线上涨时为 true)
	IsDown               bool // True when today's ratio decreased below baseline (今日倍率较基线下调时为 true)
	NotificationTime     time.Time
}

// ThresholdExceededData holds template variables for alert_threshold_exceeded*.tmpl (超过上限阈值告警模板数据)
type ThresholdExceededData struct {
	SiteHost             string
	SiteRemark           string
	Protocol             string
	GroupName            string
	PreviousName         string
	HasYesterdayBaseline bool
	BaselineMicros       int64
	TodayMicros          int64
	ThresholdMicros      int64
	ExceedMicros         int64 // Positive overage (TodayMicros - ThresholdMicros) (超出设定上限的微倍率差值)
	DeltaBps             int64
	DeltaText            string // Optional override, e.g. "0× → 非0×" (可选涨跌幅覆盖文案)
	DirectionLabel       string
	HasBaselineChange    bool // True when today also deviated from baseline so one alert carries both (同轮兼有基线涨跌时为 true)
	NotificationTime     time.Time
}

// GroupRenamedData holds template variables for alert_group_renamed*.tmpl (sub2api 站长修改分组名称提醒模板数据)
type GroupRenamedData struct {
	SiteHost         string
	SiteRemark       string
	Protocol         string
	PreviousName     string
	GroupName        string
	TodayMicros      int64
	NotificationTime time.Time
}

// CandidateData holds one candidate group item for alert_group_missing*.tmpl (分组下架/改名告警里的单个同期候选分组)
type CandidateData struct {
	Name        string
	RatioMicros int64
}

// GroupMissingData holds template variables for alert_group_missing*.tmpl (全协议分组下架/改名告警模板数据)
type GroupMissingData struct {
	SiteHost         string
	SiteRemark       string
	Protocol         string
	GroupName        string
	Candidates       []CandidateData
	NotificationTime time.Time
}

// TestAlertData holds template variables for alert_test*.tmpl (报警渠道测试消息模板数据)
type TestAlertData struct {
	ChannelName      string
	ChannelKindLabel string
	NotificationTime time.Time
}

// SiteErrorData holds template variables for site_error*.tmpl (站点连续探测失败告警模板数据)
type SiteErrorData struct {
	SiteHost         string
	SiteRemark       string
	Protocol         string
	RatioPath        string
	FailStreak       int
	LastError        string
	LastOkAt         time.Time
	NotificationTime time.Time
}

// AggregatedAlertItem describes one entry inside alert_aggregated*.tmpl (单站同轮汇总告警中的单条事件项)
type AggregatedAlertItem struct {
	Kind            string
	GroupName       string
	PreviousName    string
	BaselineMicros  int64
	TodayMicros     int64
	ThresholdMicros int64
	ExceedMicros    int64
	DeltaBps        int64
	DeltaText       string
	IsUp            bool
	IsDown          bool
	CandidateHint   string
}

// AggregatedAlertData holds template variables for alert_aggregated*.tmpl (单站同轮多条告警汇总模板数据)
type AggregatedAlertData struct {
	SiteHost         string
	SiteRemark       string
	Protocol         string
	Items            []AggregatedAlertItem
	NotificationTime time.Time
}

func localizedTemplateName(base string, lang domain.ResponseLanguage) string {
	if domain.NormalizeResponseLanguage(string(lang)) == domain.ResponseEnglish {
		return base + "_en.tmpl"
	}
	return base + ".tmpl"
}

// RenderRatioChanged renders alert_ratio_changed.tmpl in Chinese (渲染中文分组倍率涨跌提醒正文)
func RenderRatioChanged(data RatioChangedData) (string, error) {
	return RenderRatioChangedLang(domain.ResponseChinese, data)
}

// RenderRatioChangedLang renders the ratio-changed alert template for lang (按指定语言渲染分组倍率涨跌提醒正文)
func RenderRatioChangedLang(lang domain.ResponseLanguage, data RatioChangedData) (string, error) {
	if !data.IsUp && !data.IsDown {
		switch strings.TrimSpace(data.DirectionLabel) {
		case DirectionLabelZh(domain.DeltaDirectionUp), DirectionLabel(domain.ResponseEnglish, domain.DeltaDirectionUp):
			data.IsUp = true
		case DirectionLabelZh(domain.DeltaDirectionDown), DirectionLabel(domain.ResponseEnglish, domain.DeltaDirectionDown):
			data.IsDown = true
		case "":
			// Infer direction from micros only when caller omitted DirectionLabel so explicit flat labels keep the neutral fallback
			// (仅当调用方未传方向文案时按微倍率差值兜底推断，确保显式「持平」保留中性兜底分支)
			switch domain.DeltaDirection(data.BaselineMicros, data.TodayMicros) {
			case domain.DeltaDirectionUp:
				data.IsUp = true
			case domain.DeltaDirectionDown:
				data.IsDown = true
			}
		}
	}
	return renderTemplate(localizedTemplateName("alert_ratio_changed", lang), data)
}

// RenderThresholdExceeded renders alert_threshold_exceeded.tmpl in Chinese (渲染中文分组倍率超上限告警正文)
func RenderThresholdExceeded(data ThresholdExceededData) (string, error) {
	return RenderThresholdExceededLang(domain.ResponseChinese, data)
}

// RenderThresholdExceededLang renders the threshold-exceeded alert template for lang (按指定语言渲染分组倍率超上限告警正文)
func RenderThresholdExceededLang(lang domain.ResponseLanguage, data ThresholdExceededData) (string, error) {
	return renderTemplate(localizedTemplateName("alert_threshold_exceeded", lang), data)
}

// RenderGroupRenamed renders alert_group_renamed.tmpl in Chinese (渲染中文站长修改分组名称提醒正文)
func RenderGroupRenamed(data GroupRenamedData) (string, error) {
	return RenderGroupRenamedLang(domain.ResponseChinese, data)
}

// RenderGroupRenamedLang renders the group-renamed alert template for lang (按指定语言渲染分组改名提醒正文)
func RenderGroupRenamedLang(lang domain.ResponseLanguage, data GroupRenamedData) (string, error) {
	return renderTemplate(localizedTemplateName("alert_group_renamed", lang), data)
}

// RenderGroupMissing renders alert_group_missing.tmpl in Chinese (渲染中文全协议分组下架/改名告警正文)
func RenderGroupMissing(data GroupMissingData) (string, error) {
	return RenderGroupMissingLang(domain.ResponseChinese, data)
}

// RenderGroupMissingLang renders the group-missing alert template for lang (按指定语言渲染全协议分组下架/改名告警正文)
func RenderGroupMissingLang(lang domain.ResponseLanguage, data GroupMissingData) (string, error) {
	return renderTemplate(localizedTemplateName("alert_group_missing", lang), data)
}

// RenderTestAlert renders alert_test.tmpl in Chinese (渲染中文报警渠道连通性测试正文)
func RenderTestAlert(data TestAlertData) (string, error) {
	return RenderTestAlertLang(domain.ResponseChinese, data)
}

// RenderTestAlertLang renders the test alert template for lang (按指定语言渲染报警渠道连通性测试正文)
func RenderTestAlertLang(lang domain.ResponseLanguage, data TestAlertData) (string, error) {
	return renderTemplate(localizedTemplateName("alert_test", lang), data)
}

// RenderSiteError renders site_error.tmpl in Chinese (渲染中文站点连续探测异常告警正文)
func RenderSiteError(data SiteErrorData) (string, error) {
	return RenderSiteErrorLang(domain.ResponseChinese, data)
}

// RenderSiteErrorLang renders the site-error alert template for lang (按指定语言渲染站点连续探测异常告警正文)
func RenderSiteErrorLang(lang domain.ResponseLanguage, data SiteErrorData) (string, error) {
	return renderTemplate(localizedTemplateName("site_error", lang), data)
}

// RenderAggregatedAlerts renders alert_aggregated.tmpl in Chinese (渲染中文单站同轮多条告警汇总正文)
func RenderAggregatedAlerts(data AggregatedAlertData) (string, error) {
	return RenderAggregatedAlertsLang(domain.ResponseChinese, data)
}

// RenderAggregatedAlertsLang renders the aggregated alert summary template for lang (按指定语言渲染单站同轮多条告警汇总正文)
func RenderAggregatedAlertsLang(lang domain.ResponseLanguage, data AggregatedAlertData) (string, error) {
	return renderTemplate(localizedTemplateName("alert_aggregated", lang), data)
}

func renderTemplate(name string, data any) (string, error) {
	var buf bytes.Buffer
	if err := alertTemplates.ExecuteTemplate(&buf, name, data); err != nil {
		return "", fmt.Errorf("notifier: execute template %s: %w", name, err)
	}
	return strings.TrimSpace(buf.String()), nil
}

// FormatForDingTalk strips WeCom-only <font> tags so DingTalk receives clean standard Markdown
// without leaked HTML color markup while preserving headings, bold, inline code, blockquotes, and lists.
// (钉钉外发格式适配器：剥离企微私有 <font> 标签，保留标准 Markdown 标题、加粗、行内代码、引用与列表，避免客户端渲染异常或标签泄漏。)
func FormatForDingTalk(content string) string {
	return strings.TrimSpace(stripFontTags(content))
}

// FormatForFeishu strips WeCom-only <font> tags so Feishu interactive card markdown elements
// render cleanly without leaked HTML color markup.
// (飞书外发格式适配器：剥离企微私有 <font> 标签，确保飞书交互卡片 Markdown 正文干净渲染不泄漏标签。)
func FormatForFeishu(content string) string {
	return strings.TrimSpace(stripFontTags(content))
}

// FormatForWebhookSummary strips WeCom-only <font> tags to produce a clean Markdown summary
// for generic JSON Webhook payloads.
// (通用 JSON Webhook 摘要适配器：剥离企微私有 <font> 标签，输出可直接消费的干净 Markdown 摘要。)
func FormatForWebhookSummary(content string) string {
	return strings.TrimSpace(stripFontTags(content))
}

// FormatForTelegram converts rendered alert Markdown into safe, balanced Telegram HTML
// using only universally supported tags (<b>, <code>, <blockquote>) after stripping WeCom <font> tags.
// (Telegram 外发格式适配器：先剥离企微私有 <font> 标签，再将告警 Markdown 确定性转换为全端兼容的安全 Telegram HTML。)
func FormatForTelegram(content string) string {
	cleaned := strings.ReplaceAll(stripFontTags(content), "\r\n", "\n")
	cleaned = strings.ReplaceAll(cleaned, "\r", "\n")
	lines := strings.Split(cleaned, "\n")

	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines); {
		line := lines[i]
		if isBlockquoteLine(line) {
			quoteLines := make([]string, 0, 2)
			for i < len(lines) && isBlockquoteLine(lines[i]) {
				body := trimBlockquotePrefix(lines[i])
				quoteLines = append(quoteLines, formatTelegramInline(body, true))
				i++
			}
			out = append(out, "<blockquote>"+strings.Join(quoteLines, "\n")+"</blockquote>")
			continue
		}
		i++
		switch {
		case strings.HasPrefix(line, "### "):
			body := strings.TrimPrefix(line, "### ")
			out = append(out, "<b>"+formatTelegramInline(body, false)+"</b>")
		case strings.HasPrefix(line, "- "):
			body := strings.TrimPrefix(line, "- ")
			out = append(out, "• "+formatTelegramInline(body, true))
		case strings.TrimSpace(line) == "":
			out = append(out, "")
		default:
			out = append(out, formatTelegramInline(line, true))
		}
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func isBlockquoteLine(line string) bool {
	return line == ">" || strings.HasPrefix(line, "> ")
}

func trimBlockquotePrefix(line string) string {
	if strings.HasPrefix(line, "> ") {
		return strings.TrimPrefix(line, "> ")
	}
	return strings.TrimPrefix(line, ">")
}

// formatTelegramInline translates inline Markdown (`code` and **bold**) on a single line into balanced
// Telegram HTML while escaping raw HTML metacharacters outside tags.
// (将单行内联 Markdown 的行内代码与加粗转换为严格闭合的 Telegram HTML，同时转义正文中的原始 HTML 特殊字符。)
func formatTelegramInline(s string, allowBold bool) string {
	var b strings.Builder
	b.Grow(len(s) + 16)

	for i := 0; i < len(s); {
		if s[i] == '`' {
			end := strings.IndexByte(s[i+1:], '`')
			if end >= 0 {
				if end > 0 {
					b.WriteString("<code>")
					b.WriteString(escapeTelegramText(s[i+1 : i+1+end]))
					b.WriteString("</code>")
				}
				i += end + 2
				continue
			}
			// Neutralize an unmatched stray backtick so raw Markdown markers never leak (中和未成对的孤立反引号，避免泄漏原始 Markdown 标记)
			b.WriteByte('\'')
			i++
			continue
		}

		if i+1 < len(s) && s[i] == '*' && s[i+1] == '*' {
			closeIdx := findClosingBold(s, i+2)
			if closeIdx >= 0 {
				inner := s[i+2 : closeIdx]
				if inner != "" {
					rendered := formatTelegramInline(inner, false)
					if allowBold {
						b.WriteString("<b>")
						b.WriteString(rendered)
						b.WriteString("</b>")
					} else {
						b.WriteString(rendered)
					}
				}
				i = closeIdx + 2
				continue
			}
			// Neutralize unmatched ** without emitting an unclosed <b> tag (未成对的 ** 不生成未闭合 <b> 标签)
			b.WriteString("∗∗")
			i += 2
			continue
		}

		next := i + 1
		for next < len(s) && s[next] != '`' && !(next+1 < len(s) && s[next] == '*' && s[next+1] == '*') {
			next++
		}
		b.WriteString(escapeTelegramText(s[i:next]))
		i = next
	}
	return b.String()
}

// findClosingBold locates the matching closing ** starting at start while skipping paired `code` spans
// so bold and code tags can never cross-nest.
// (从 start 起查找配对闭合 **，跳过成对反引号代码块，防止 <b> 与 <code> 交叉嵌套。)
func findClosingBold(s string, start int) int {
	for j := start; j < len(s); {
		if s[j] == '`' {
			if end := strings.IndexByte(s[j+1:], '`'); end >= 0 {
				j += end + 2
				continue
			}
			j++
			continue
		}
		if j+1 < len(s) && s[j] == '*' && s[j+1] == '*' {
			return j
		}
		j++
	}
	return -1
}

// escapeTelegramText escapes raw HTML metacharacters for Telegram HTML parse_mode while preserving
// already-escaped &lt;, &gt;, and &amp; entities produced by inlineRaw so text is never double-escaped.
// (为 Telegram HTML 模式转义原始尖括号与 & 符号，同时保留 inlineRaw 已产出的 &lt;/&gt;/&amp; 避免二次转义。)
func escapeTelegramText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '&':
			if strings.HasPrefix(s[i:], "&lt;") {
				b.WriteString("&lt;")
				i += 3
			} else if strings.HasPrefix(s[i:], "&gt;") {
				b.WriteString("&gt;")
				i += 3
			} else if strings.HasPrefix(s[i:], "&amp;") {
				b.WriteString("&amp;")
				i += 4
			} else {
				b.WriteString("&amp;")
			}
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func stripFontTags(content string) string {
	return fontTagPattern.ReplaceAllString(content, "")
}

// FormatBeijingTime formats t in Beijing time for human-readable alert messages
// (将时间按北京时间格式化为可读文本)
func FormatBeijingTime(t time.Time) string {
	return t.In(domain.CST).Format(DisplayTimeLayout)
}

func formatNotificationTime(t time.Time) string {
	if t.IsZero() {
		return "未提供"
	}
	return FormatBeijingTime(t)
}

func formatNotificationTimeEn(t time.Time) string {
	if t.IsZero() {
		return "N/A"
	}
	return FormatBeijingTime(t)
}

// inlineRaw sanitizes single-line untrusted values (hostnames, upstream group names) so line breaks,
// backticks, asterisks, and HTML angle brackets cannot break section layout or inject tags.
// (清理单行外部值中的换行、反引号、星号与尖括号，防止上游站点或分组名破坏分段排版或注入标签。)
func inlineRaw(value string) string {
	return strings.NewReplacer(
		"\r", " ",
		"\n", " ",
		"`", "'",
		"*", "∗",
		"<", "&lt;",
		">", "&gt;",
	).Replace(value)
}

// markdownEscape escapes Markdown control characters for free-form text segments (转义自由文本里的 Markdown 控制符)
func markdownEscape(value string) string {
	value = strings.NewReplacer("\r", " ", "\n", " ", "<", "&lt;", ">", "&gt;", `\`, `\\`).Replace(value)
	for _, ch := range []string{"`", "*", "_", "~", "|", "[", "]", "(", ")"} {
		value = strings.ReplaceAll(value, ch, `\`+ch)
	}
	return value
}

// DisplayProtocol maps internal protocol enum values to canonical user-facing names
// (将底层协议枚举值映射为用户可见的规范品牌展示名)
func DisplayProtocol(protocol string) string {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case domain.SiteProtocolSub2API.String():
		return "Sub2API"
	case domain.SiteProtocolNewAPI.String(), "new-api", "new api":
		return "New API"
	default:
		return protocol
	}
}

// DirectionLabelZh maps direction strings to Chinese labels for alert templates
// (将涨跌方向映射为中文标签)
func DirectionLabelZh(direction string) string {
	return DirectionLabel(domain.ResponseChinese, direction)
}

// DirectionLabel maps direction strings to localized labels for alert templates
// (按指定语言将涨跌方向映射为可读标签)
func DirectionLabel(lang domain.ResponseLanguage, direction string) string {
	if domain.NormalizeResponseLanguage(string(lang)) == domain.ResponseEnglish {
		switch direction {
		case domain.DeltaDirectionUp:
			return "Up"
		case domain.DeltaDirectionDown:
			return "Down"
		default:
			return "Flat"
		}
	}
	switch direction {
	case domain.DeltaDirectionUp:
		return "上涨"
	case domain.DeltaDirectionDown:
		return "下跌"
	default:
		return "持平"
	}
}

// ChannelKindLabelZh maps ChannelKind to Chinese labels for test alerts
// (将渠道枚举映射为中文名称)
func ChannelKindLabelZh(kind domain.ChannelKind) string {
	return ChannelKindLabel(domain.ResponseChinese, kind)
}

// ChannelKindLabel maps ChannelKind to localized labels for test alerts
// (按指定语言将渠道枚举映射为可读名称)
func ChannelKindLabel(lang domain.ResponseLanguage, kind domain.ChannelKind) string {
	if domain.NormalizeResponseLanguage(string(lang)) == domain.ResponseEnglish {
		switch kind {
		case domain.ChannelKindWecom:
			return "WeCom"
		case domain.ChannelKindDingTalk:
			return "DingTalk"
		case domain.ChannelKindTelegram:
			return "Telegram"
		case domain.ChannelKindFeishu:
			return "Feishu"
		case domain.ChannelKindWebhook:
			return "Generic Webhook"
		default:
			return "Unknown Channel"
		}
	}
	switch kind {
	case domain.ChannelKindWecom:
		return "企业微信"
	case domain.ChannelKindDingTalk:
		return "钉钉"
	case domain.ChannelKindTelegram:
		return "Telegram"
	case domain.ChannelKindFeishu:
		return "飞书"
	case domain.ChannelKindWebhook:
		return "通用 Webhook"
	default:
		return "未知渠道"
	}
}
