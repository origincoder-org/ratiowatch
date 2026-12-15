package domain

import (
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"unicode"
)

// SiteProtocol is the persisted monitored_sites.protocol; never renumber shipped values
// (monitored_sites.protocol 的持久化枚举，已发布数值禁止改动)
type SiteProtocol int16

const (
	SiteProtocolSub2API SiteProtocol = 10 // Sub2API relay protocol (sub2api 协议)
	SiteProtocolNewAPI  SiteProtocol = 20 // NewAPI relay protocol (newapi 协议)

	// SiteProtocolAuto asks preview endpoints to auto-detect sub2api then newapi; never persisted
	// (供实时预览自动探测协议使用，永不落库)
	SiteProtocolAuto = "auto"
)

const (
	defaultSub2APIRatioPath = "/api/v1/model-plaza"
	defaultNewAPIRatioPath  = "/api/pricing"
	maxHostLen              = 255
	maxDomainLen            = 253
	maxLabelLen             = 63
	maxRatioPathLen         = 255
)

// Valid reports whether the protocol is supported (判断协议是否在白名单内)
func (p SiteProtocol) Valid() bool {
	return p == SiteProtocolSub2API || p == SiteProtocolNewAPI
}

// String returns the stable API name (返回对外稳定协议名)
func (p SiteProtocol) String() string {
	switch p {
	case SiteProtocolSub2API:
		return "sub2api"
	case SiteProtocolNewAPI:
		return "newapi"
	default:
		return "unknown"
	}
}

// DefaultRatioPath returns the default public ratio endpoint for the protocol
// (返回该协议默认的公开倍率接口路径)
func (p SiteProtocol) DefaultRatioPath() string {
	switch p {
	case SiteProtocolSub2API:
		return defaultSub2APIRatioPath
	case SiteProtocolNewAPI:
		return defaultNewAPIRatioPath
	default:
		return ""
	}
}

// ParseSiteProtocol parses an API protocol string; unknown values are rejected
// (将协议字符串解析为枚举，未知取值一律拒绝)
func ParseSiteProtocol(s string) (SiteProtocol, bool) {
	switch s {
	case SiteProtocolSub2API.String():
		return SiteProtocolSub2API, true
	case SiteProtocolNewAPI.String():
		return SiteProtocolNewAPI, true
	default:
		return 0, false
	}
}

// ParsePreviewProtocol parses the protocol input for preview requests where "" or "auto"
// requests automatic detection across sub2api and newapi; persisted sites must still use ParseSiteProtocol
// (解析实时预览的协议输入：空串或 auto 表示自动识别，落库站点仍须使用 ParseSiteProtocol)
func ParsePreviewProtocol(s string) (proto SiteProtocol, auto bool, ok bool) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || trimmed == SiteProtocolAuto {
		return 0, true, true
	}
	p, valid := ParseSiteProtocol(trimmed)
	if !valid {
		return 0, false, false
	}
	return p, false, true
}

// ProxyMode is the persisted monitored_sites.proxy_mode; never renumber shipped values
// (monitored_sites.proxy_mode 的持久化枚举，已发布数值禁止改动)
type ProxyMode int16

const (
	ProxyModeAuto   ProxyMode = 10 // Follow global proxy.enabled && proxy.for_probe (跟随全局设置)
	ProxyModeProxy  ProxyMode = 20 // Force global outbound proxy (强制走全局代理)
	ProxyModeDirect ProxyMode = 30 // Force direct connection with SSRF dialer (强制直连)
)

// Valid reports whether the proxy mode is recognized (判断代理模式是否有效)
func (m ProxyMode) Valid() bool {
	return m == ProxyModeAuto || m == ProxyModeProxy || m == ProxyModeDirect
}

// String returns the stable API name (返回对外稳定代理模式名)
func (m ProxyMode) String() string {
	switch m {
	case ProxyModeAuto:
		return "auto"
	case ProxyModeProxy:
		return "proxy"
	case ProxyModeDirect:
		return "direct"
	default:
		return "unknown"
	}
}

// ParseProxyMode parses an API proxy mode string; unknown values are rejected
// (将代理模式字符串解析为枚举，未知取值一律拒绝)
func ParseProxyMode(s string) (ProxyMode, bool) {
	switch s {
	case ProxyModeAuto.String():
		return ProxyModeAuto, true
	case ProxyModeProxy.String():
		return ProxyModeProxy, true
	case ProxyModeDirect.String():
		return ProxyModeDirect, true
	default:
		return 0, false
	}
}

// SiteStatus is the persisted monitored_sites.status (monitored_sites.status 站点监控状态)
type SiteStatus int16

const (
	SiteStatusActive SiteStatus = 10 // Probing normally (正常监控中)
	SiteStatusError  SiteStatus = 20 // Consecutive probe failures hit threshold (连续探测失败置为异常)
)

// Valid reports whether the site status is recognized (判断站点状态是否有效)
func (s SiteStatus) Valid() bool {
	return s == SiteStatusActive || s == SiteStatusError
}

// String returns the stable API name (返回对外稳定状态名)
func (s SiteStatus) String() string {
	switch s {
	case SiteStatusActive:
		return "active"
	case SiteStatusError:
		return "error"
	default:
		return "unknown"
	}
}

// ParseSiteStatus parses an API site status string (解析站点状态字符串)
func ParseSiteStatus(s string) (SiteStatus, bool) {
	switch s {
	case SiteStatusActive.String():
		return SiteStatusActive, true
	case SiteStatusError.String():
		return SiteStatusError, true
	default:
		return 0, false
	}
}

// GroupStatus is the persisted followed_groups.status (followed_groups.status 关注分组状态)
type GroupStatus int16

const (
	GroupStatusActive  GroupStatus = 10 // Present in latest upstream snapshot (上游存在且正常监控)
	GroupStatusMissing GroupStatus = 20 // Disappeared from upstream newapi response (从 newapi 上游结果中消失)
)

// Valid reports whether the group status is recognized (判断分组状态是否有效)
func (s GroupStatus) Valid() bool {
	return s == GroupStatusActive || s == GroupStatusMissing
}

// String returns the stable API name (返回对外稳定状态名)
func (s GroupStatus) String() string {
	switch s {
	case GroupStatusActive:
		return "active"
	case GroupStatusMissing:
		return "missing"
	default:
		return "unknown"
	}
}

// ParseGroupStatus parses an API group status string (解析分组状态字符串)
func ParseGroupStatus(s string) (GroupStatus, bool) {
	switch s {
	case GroupStatusActive.String():
		return GroupStatusActive, true
	case GroupStatusMissing.String():
		return GroupStatusMissing, true
	default:
		return 0, false
	}
}

// ChannelKind is the persisted alert_channels.kind (alert_channels.kind 报警渠道类型)
type ChannelKind int16

const (
	ChannelKindWecom    ChannelKind = 10 // WeCom group robot webhook (企业微信机器人)
	ChannelKindDingTalk ChannelKind = 20 // DingTalk group robot webhook (钉钉机器人)
	ChannelKindTelegram ChannelKind = 30 // Telegram bot API (Telegram 机器人)
	ChannelKindFeishu   ChannelKind = 40 // Feishu / Lark group robot webhook (飞书机器人)
	ChannelKindWebhook  ChannelKind = 50 // Generic JSON webhook with optional HMAC-SHA256 signature (通用 JSON Webhook)
)

// Valid reports whether the channel kind is supported (判断报警渠道类型是否有效)
func (k ChannelKind) Valid() bool {
	return k == ChannelKindWecom ||
		k == ChannelKindDingTalk ||
		k == ChannelKindTelegram ||
		k == ChannelKindFeishu ||
		k == ChannelKindWebhook
}

// String returns the stable API name (返回对外稳定渠道类型名)
func (k ChannelKind) String() string {
	switch k {
	case ChannelKindWecom:
		return "wecom"
	case ChannelKindDingTalk:
		return "dingtalk"
	case ChannelKindTelegram:
		return "telegram"
	case ChannelKindFeishu:
		return "feishu"
	case ChannelKindWebhook:
		return "webhook"
	default:
		return "unknown"
	}
}

// ParseChannelKind parses an API channel kind string (解析报警渠道类型字符串)
func ParseChannelKind(s string) (ChannelKind, bool) {
	switch s {
	case ChannelKindWecom.String():
		return ChannelKindWecom, true
	case ChannelKindDingTalk.String():
		return ChannelKindDingTalk, true
	case ChannelKindTelegram.String():
		return ChannelKindTelegram, true
	case ChannelKindFeishu.String():
		return ChannelKindFeishu, true
	case ChannelKindWebhook.String():
		return ChannelKindWebhook, true
	default:
		return 0, false
	}
}

// AlertKind is the persisted alert_events.kind (alert_events.kind 告警事件类型)
type AlertKind int16

const (
	AlertKindRatioChanged      AlertKind = 10 // Followed group ratio deviated from baseline (关注分组倍率偏离基线)
	AlertKindGroupMissing      AlertKind = 20 // Followed group disappeared upstream across protocols (已关注分组从上游下架或消失)
	AlertKindThresholdExceeded AlertKind = 30 // Followed group ratio exceeded upper threshold (关注分组倍率超过设定上限)
	AlertKindGroupRenamed      AlertKind = 40 // Followed sub2api group was renamed upstream (站长修改已关注分组名称)
	AlertKindSiteError         AlertKind = 50 // Site entered error status after consecutive probe failures (站点连续探测失败进入异常状态)
)

// Valid reports whether the alert kind is recognized (判断告警类型是否有效)
func (k AlertKind) Valid() bool {
	return k == AlertKindRatioChanged ||
		k == AlertKindGroupMissing ||
		k == AlertKindThresholdExceeded ||
		k == AlertKindGroupRenamed ||
		k == AlertKindSiteError
}

// String returns the stable API name (返回对外稳定告警类型名)
func (k AlertKind) String() string {
	switch k {
	case AlertKindRatioChanged:
		return "ratio_changed"
	case AlertKindGroupMissing:
		return "group_missing"
	case AlertKindThresholdExceeded:
		return "threshold_exceeded"
	case AlertKindGroupRenamed:
		return "group_renamed"
	case AlertKindSiteError:
		return "site_error"
	default:
		return "unknown"
	}
}

// ParseAlertKind parses an API alert kind string (解析告警类型字符串)
func ParseAlertKind(s string) (AlertKind, bool) {
	switch s {
	case AlertKindRatioChanged.String():
		return AlertKindRatioChanged, true
	case AlertKindGroupMissing.String():
		return AlertKindGroupMissing, true
	case AlertKindThresholdExceeded.String():
		return AlertKindThresholdExceeded, true
	case AlertKindGroupRenamed.String():
		return AlertKindGroupRenamed, true
	case AlertKindSiteError.String():
		return AlertKindSiteError, true
	default:
		return 0, false
	}
}

// DeliveryStatus is the persisted alert_deliveries.status (alert_deliveries.status 投递状态)
type DeliveryStatus int16

const (
	DeliveryStatusPending DeliveryStatus = 10 // Queued for outbound send (待投递)
	DeliveryStatusSent    DeliveryStatus = 20 // Accepted by channel provider (已发送)
	DeliveryStatusFailed  DeliveryStatus = 30 // Outbound send failed (发送失败)
	DeliveryStatusSkipped DeliveryStatus = 40 // Skipped because notify.enabled is off (全局通知关闭而跳过)
)

// Valid reports whether the delivery status is recognized (判断投递状态是否有效)
func (s DeliveryStatus) Valid() bool {
	return s == DeliveryStatusPending ||
		s == DeliveryStatusSent ||
		s == DeliveryStatusFailed ||
		s == DeliveryStatusSkipped
}

// String returns the stable API name (返回对外稳定投递状态名)
func (s DeliveryStatus) String() string {
	switch s {
	case DeliveryStatusPending:
		return "pending"
	case DeliveryStatusSent:
		return "sent"
	case DeliveryStatusFailed:
		return "failed"
	case DeliveryStatusSkipped:
		return "skipped"
	default:
		return "unknown"
	}
}

// ParseDeliveryStatus parses an API delivery status string (解析投递状态字符串)
func ParseDeliveryStatus(s string) (DeliveryStatus, bool) {
	switch s {
	case DeliveryStatusPending.String():
		return DeliveryStatusPending, true
	case DeliveryStatusSent.String():
		return DeliveryStatusSent, true
	case DeliveryStatusFailed.String():
		return DeliveryStatusFailed, true
	case DeliveryStatusSkipped.String():
		return DeliveryStatusSkipped, true
	default:
		return 0, false
	}
}

// ProbeTrigger is the persisted probe_logs.trigger_source (probe_logs.trigger_source 探测触发来源)
type ProbeTrigger int16

const (
	ProbeTriggerSchedule ProbeTrigger = 10 // Background periodic scheduler (后台定时轮询)
	ProbeTriggerManual   ProbeTrigger = 20 // User-triggered manual probe (用户手动触发)
	ProbeTriggerCreate   ProbeTrigger = 30 // Initial probe during site creation (添加站点首采)
)

// Valid reports whether the probe trigger is recognized (判断探测来源是否有效)
func (t ProbeTrigger) Valid() bool {
	return t == ProbeTriggerSchedule || t == ProbeTriggerManual || t == ProbeTriggerCreate
}

// String returns the stable API name (返回对外稳定触发来源名)
func (t ProbeTrigger) String() string {
	switch t {
	case ProbeTriggerSchedule:
		return "schedule"
	case ProbeTriggerManual:
		return "manual"
	case ProbeTriggerCreate:
		return "create"
	default:
		return "unknown"
	}
}

// ParseProbeTrigger parses an API probe trigger string (解析探测来源字符串)
func ParseProbeTrigger(s string) (ProbeTrigger, bool) {
	switch s {
	case ProbeTriggerSchedule.String():
		return ProbeTriggerSchedule, true
	case ProbeTriggerManual.String():
		return ProbeTriggerManual, true
	case ProbeTriggerCreate.String():
		return ProbeTriggerCreate, true
	default:
		return 0, false
	}
}

var (
	errInvalidHost      = errors.New("invalid host")
	errInvalidRatioPath = errors.New("invalid ratio path")
	errInvalidProtocol  = errors.New("invalid site protocol")
)

// NormalizeHost canonicalizes a user-supplied relay host or full URL to lowercase "domain" or "domain:port".
// It smartly strips optional http:// or https:// schemes plus trailing path, query and fragment so pasting a full
// console URL works out of the box, while strictly rejecting other schemes, backslashes, userinfo (user:pass@),
// whitespace, bare IP literals, localhost, .local and .internal suffixes to prevent SSRF bypasses.
// Outbound probing always enforces HTTPS regardless of the pasted scheme.
// (智能规范化域名或完整 URL 为小写的 domain 或 domain:port：自动剥离 http/https 协议与路径/查询串/锚点，
// 同时严格拒绝其他协议、反斜杠、userinfo、空白、裸 IP 和内网后缀以防 SSRF 绕过；实际探测仍强制走 HTTPS。)
func NormalizeHost(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errInvalidHost
	}
	for _, r := range s {
		if r <= 0x20 || r == 0x7f || unicode.IsSpace(r) || r == '\\' {
			return "", errInvalidHost
		}
	}
	if idx := strings.Index(s, "://"); idx >= 0 {
		scheme := strings.ToLower(s[:idx])
		if scheme != "https" && scheme != "http" {
			return "", errInvalidHost
		}
		s = s[idx+3:]
	}
	if cut := strings.IndexAny(s, "/?#"); cut >= 0 {
		s = s[:cut]
	}
	if s == "" || strings.ContainsAny(s, `/\?#@[]`) {
		return "", errInvalidHost
	}

	s = strings.ToLower(s)
	host := s
	portStr := ""
	if strings.Contains(s, ":") {
		var err error
		host, portStr, err = net.SplitHostPort(s)
		if err != nil || !isValidTCPPort(portStr) {
			return "", errInvalidHost
		}
	}
	if !isValidPublicDomain(host) {
		return "", errInvalidHost
	}

	out := host
	if portStr != "" {
		out = host + ":" + portStr
	}
	if len(out) > maxHostLen {
		return "", errInvalidHost
	}
	return out, nil
}

func isValidTCPPort(portStr string) bool {
	if portStr == "" || portStr[0] == '0' {
		return false
	}
	for i := 0; i < len(portStr); i++ {
		if portStr[i] < '0' || portStr[i] > '9' {
			return false
		}
	}
	n, err := strconv.Atoi(portStr)
	return err == nil && n >= 1 && n <= 65535
}

func isValidPublicDomain(host string) bool {
	if host == "" || len(host) > maxDomainLen {
		return false
	}
	if strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}
	if host == "localhost" ||
		strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") ||
		strings.HasSuffix(host, ".internal") {
		return false
	}

	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > maxLabelLen {
			return false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
				return false
			}
		}
	}

	// Requiring an alphabetic or punycode TLD also blocks octal/hex/short IPv4 forms such as 0177.0.0.1
	// (要求顶级域为纯字母或 punycode，同时拦截八进制/十六进制/缩略 IPv4 绕过)
	tld := labels[len(labels)-1]
	if len(tld) < 2 {
		return false
	}
	if strings.HasPrefix(tld, "xn--") {
		return len(tld) > 4
	}
	for i := 0; i < len(tld); i++ {
		if tld[i] < 'a' || tld[i] > 'z' {
			return false
		}
	}
	return true
}

// NormalizeRatioPath validates a custom relative ratio endpoint or falls back to the protocol default when empty
// (校验自定义倍率相对路径；为空时返回对应协议的默认路径)
func NormalizeRatioPath(protocol SiteProtocol, raw string) (string, error) {
	if !protocol.Valid() {
		return "", errInvalidProtocol
	}
	if raw == "" {
		return protocol.DefaultRatioPath(), nil
	}
	if len(raw) > maxRatioPathLen || !strings.HasPrefix(raw, "/") {
		return "", errInvalidRatioPath
	}
	for _, r := range raw {
		if r <= 0x20 || r == 0x7f || unicode.IsSpace(r) {
			return "", errInvalidRatioPath
		}
	}
	if strings.Contains(raw, "..") ||
		strings.Contains(raw, "//") ||
		strings.Contains(raw, `\`) ||
		strings.Contains(raw, "#") {
		return "", errInvalidRatioPath
	}
	lower := strings.ToLower(raw)
	if strings.Contains(lower, "http:") || strings.Contains(lower, "https:") {
		return "", errInvalidRatioPath
	}
	return raw, nil
}

// Sub2APIGroupKey builds the stable group binding key for sub2api groups so renames preserve history
// (构造 sub2api 的稳定分组键，保证上游改名后关注与基线不断链)
func Sub2APIGroupKey(id int64) string {
	return "id:" + strconv.FormatInt(id, 10)
}

// NewAPIGroupKey builds the name-based group binding key for newapi groups
// (构造 newapi 按名称绑定的分组键)
func NewAPIGroupKey(name string) string {
	return "name:" + name
}

const (
	// MaxMinDeltaBps caps the per-site minimum ratio delta alert threshold at 1000% (100_000 bps)
	// (单站最小波动幅度告警门槛上限 1000%，即 100_000 万分比)
	MaxMinDeltaBps int64 = 100_000
)

// NormalizeThresholdMicros validates an optional upper alert threshold in micro-units:
// nil or 0 clears/disables the threshold; negative values or values exceeding MaxRatioMicros are rejected
// (校验可选分组上限微倍率阈值：nil 或 0 表示不启用/清空，负值或超过 MaxRatioMicros 一律拒绝)
func NormalizeThresholdMicros(raw *int64) (*int64, bool) {
	if raw == nil || *raw == 0 {
		return nil, true
	}
	if *raw < 0 || *raw > MaxRatioMicros {
		return nil, false
	}
	v := *raw
	return &v, true
}

// NormalizeMinDeltaBps validates a site's minimum delta_bps noise filter threshold in [0, MaxMinDeltaBps]
// (校验站点最小波动幅度门槛：0 表示不过滤，有效范围为 0..100000 万分比，越界拒绝)
func NormalizeMinDeltaBps(raw int64) (int64, bool) {
	if raw < 0 || raw > MaxMinDeltaBps {
		return 0, false
	}
	return raw, true
}
