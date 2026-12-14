package models

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Snapshot is an immutable set of decrypted, validated values. Each getter reports
// whether its group is configured: every required field set and, for a group with a
// switch, the switch on. A group that is not is off; callers must not fall back to YAML
// or to built-in credentials.
// (不可变的一组已解密、已校验的值。每个读取方法都报告分组是否已配置：必填项齐全，有开关的分组
// 还要开关打开。没配置的分组就是关闭，调用方不许回退到 YAML 或内置凭据。)
type Snapshot struct {
	values        map[string]string // Setting id → plaintext (设置 ID → 明文)
	corrupt       map[string]bool   // Setting id → row failed secret-flag/decrypt/validation check (加载时校验或解密失败的设置键)
	explicitEmpty map[string]bool   // Setting id → row explicitly persisted as empty string (显式存为空串的设置键，用于覆盖非空默认值)
}

// NewSnapshot creates an immutable Snapshot from plaintext key-value pairs (从明文键值构造只读设置快照)
func NewSnapshot(values map[string]string) *Snapshot {
	copied := make(map[string]string, len(values))
	var explicitEmpty map[string]bool
	for k, v := range values {
		if v == "" {
			if explicitEmpty == nil {
				explicitEmpty = map[string]bool{}
			}
			explicitEmpty[k] = true
			continue
		}
		copied[k] = v
	}
	return &Snapshot{
		values:        copied,
		explicitEmpty: explicitEmpty,
	}
}

// configured reports whether group name is usable (判断分组是否可用)
func (s *Snapshot) configured(name string) bool {
	if s == nil {
		return false
	}
	g, ok := lookup(name)
	if !ok {
		return false
	}
	if _, missing := missingRequired(g, s.values); missing {
		return false
	}
	if g.hasSwitch() {
		return s.values[g.Name+"."+enabledKey] == "true"
	}
	for _, id := range g.ids() {
		if s.values[id] != "" {
			return true
		}
	}
	return false
}

func (s *Snapshot) str(group, key string) string {
	if s == nil {
		return ""
	}
	return s.values[group+"."+key]
}

// num reads an int field; values were validated on load, so a parse failure only means
// empty (读整数字段；加载时已校验，解析失败只可能是空值)
func (s *Snapshot) num(group, key string) int64 {
	if s == nil {
		return 0
	}
	n, _ := strconv.ParseInt(s.values[group+"."+key], 10, 64)
	return n
}

func (s *Snapshot) isCorrupt(id string) bool {
	return s != nil && s.corrupt[id]
}

func (s *Snapshot) isExplicitEmpty(id string) bool {
	return s != nil && s.explicitEmpty[id]
}

// PublicURL returns the configured public root URL without a trailing slash, or "" when unset
// (返回去掉末尾斜杠的公开站点根地址，未填返回空串)
func (s *Snapshot) PublicURL() string {
	if s == nil {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(s.str(GroupSite, "public_url")), "/")
}

// MirrorURL returns the configured mirror root URL without a trailing slash, or "" when unset
// (返回去掉末尾斜杠的国内镜像根地址，未填返回空串)
func (s *Snapshot) MirrorURL() string {
	if s == nil {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(s.str(GroupSite, "mirror_url")), "/")
}

const (
	defaultSessionTTLSecs            = 2592000                   // Session validity while auth.session_ttl_seconds is unset, 30 days (会话有效期默认 30 天)
	defaultProbeIntervalSecs         = 300                       // Scheduled probe period while probe.interval_seconds is unset (默认轮询周期 300 秒)
	defaultProbeTimeoutSecs          = 15                        // Per-site HTTP timeout while probe.timeout_seconds is unset (默认单站超时 15 秒)
	defaultProbeMaxFails             = 3                         // Failure streak threshold while probe.max_fail_streak is unset (默认连续失败阈值 3 次)
	defaultProbeMaxSitesPerUser      = 50                        // Default followed sites quota per user while unset (单用户默认监控站点上限 50)
	defaultNotifyMaxChannelsPerUser  = 20                        // Default alert channels quota per user while unset (单用户默认报警渠道上限 20)
	defaultPublicProbeIntervalSecs   = 21600                     // Public pool scheduler interval, 6 hours (公开观察池默认巡检周期 6 小时)
	defaultPublicRecheckCooldownSecs = 600                       // Public site recheck cooldown, 10 minutes (单站公开复测默认冷却 10 分钟)
	defaultPublicSnapshotRateLimit   = 10                        // Per-IP public snapshots per minute (单 IP 每分钟公开快照上限)
	defaultPublicIndexMinDays        = 3                         // Minimum observed days for search indexing (单站档案进索引最低观测天数)
	defaultPublicFeaturedSiteURL     = "https://origincoder.com" // Default featured partner URL pinned first when unset (未显式清空时的默认置顶合作站地址)
)

const (
	minSessionTTLSecs            = 1
	maxSessionTTLSecs            = 31536000
	minProbeIntervalSecs         = 60
	maxProbeIntervalSecs         = 86400
	minProbeTimeoutSecs          = 3
	maxProbeTimeoutSecs          = 60
	minProbeMaxFails             = 1
	maxProbeMaxFails             = 20
	maxProbeMaxSitesPerUser      = 1000
	maxNotifyMaxChannelsPerUser  = 200
	minPublicProbeIntervalSecs   = 1800
	maxPublicProbeIntervalSecs   = 86400
	minPublicRecheckCooldownSecs = 60
	maxPublicRecheckCooldownSecs = 3600
	minPublicSnapshotRateLimit   = 1
	maxPublicSnapshotRateLimit   = 60
	minPublicIndexMinDays        = 1
	maxPublicIndexMinDays        = 30
)

// Auth tunes registration and sessions; unset fields carry the defaults above
// (开放注册与会话参数；没填的字段取上面的默认值)
type Auth struct {
	Pepper          string
	SessionTTL      time.Duration
	RegisterEnabled bool // Public sign-up switch; unset or "true" is on, explicit "false" or dirty values refuse (公开注册开关；未填或 true 开启，false 或脏值拒绝)
}

// Auth returns the auth group with backward compatibility for legacy auth.sessionTTL
// (返回登录认证分组设置；优先读 auth.session_ttl_seconds，缺失时向下兼容回退读取旧键 auth.sessionTTL)
func (s *Snapshot) Auth() (Auth, bool) {
	if s == nil {
		return Auth{
			SessionTTL:      defaultSessionTTLSecs * time.Second,
			RegisterEnabled: true,
		}, false
	}
	ttlSecs := s.num(GroupAuth, "session_ttl_seconds")
	if ttlSecs < minSessionTTLSecs || ttlSecs > maxSessionTTLSecs {
		ttlSecs = s.num(GroupAuth, "sessionTTL")
	}
	if ttlSecs < minSessionTTLSecs || ttlSecs > maxSessionTTLSecs {
		ttlSecs = defaultSessionTTLSecs
	}
	a := Auth{
		Pepper:          s.str(GroupAuth, "pepper"),
		SessionTTL:      time.Duration(ttlSecs) * time.Second,
		RegisterEnabled: s.RegisterEnabled(),
	}
	configured := s.configured(GroupAuth) || s.values[legacyAuthSessionTTLID] != ""
	return a, configured
}

// RegisterEnabled reports whether new users may self-register (defaults to true when unset; malformed values fail closed)
// (返回是否允许公开注册：未填默认 true，显式 false 或脏值一律走拒绝侧)
func (s *Snapshot) RegisterEnabled() bool {
	if s == nil {
		return true
	}
	if s.isCorrupt(GroupAuth + ".register_enabled") {
		return false
	}
	return s.boolDefaultOn(GroupAuth, "register_enabled")
}

// boolDefaultOn returns true when the setting is unset or "true", and false on explicit "false"
// or any malformed value so corrupted data fails closed (未设置或为 true 时返回 true，显式 false 或脏值走关闭侧)
func (s *Snapshot) boolDefaultOn(group, key string) bool {
	if s == nil {
		return true
	}
	if s.isCorrupt(group + "." + key) {
		return false
	}
	v := s.str(group, key)
	return v == "" || v == "true"
}

// TurnstileSettings is the normalized fail-closed Cloudflare Turnstile runtime state
// (严格走拒绝侧的 Cloudflare Turnstile 运行态配置)
type TurnstileSettings struct {
	Enabled       bool
	Misconfigured bool
	SiteKey       string
	SecretKey     string
	UseProxy      bool
}

// Turnstile returns normalized Turnstile settings with strict fail-closed semantics:
//   - explicit enabled == "false" -> disabled
//   - enabled == "" and both keys empty (with no corrupt rows) -> disabled
//   - enabled == "" or "true" with valid site_key and secret_key -> enabled
//   - any half-configuration, missing key, decrypt failure, or dirty value -> Enabled: true, Misconfigured: true
//
// (严格按走拒绝侧语义归一化 Turnstile 配置：显式 false 或全空关闭；合法双密钥且未显式关闭时开启；其余一切半配置/缺密钥/解密失败/脏值返回 Enabled=true 且 Misconfigured=true。)
func (s *Snapshot) Turnstile() TurnstileSettings {
	if s == nil {
		return TurnstileSettings{}
	}
	rawUseProxy := strings.TrimSpace(s.str(GroupTurnstile, "use_proxy"))
	useProxyDirty := s.isCorrupt(GroupTurnstile+".use_proxy") ||
		(rawUseProxy != "" && rawUseProxy != "true" && rawUseProxy != "false")
	useProxy := !useProxyDirty && rawUseProxy == "true"

	if s.isCorrupt(GroupTurnstile + "." + enabledKey) {
		return TurnstileSettings{
			Enabled:       true,
			Misconfigured: true,
			UseProxy:      useProxy,
		}
	}

	enabled := strings.TrimSpace(s.str(GroupTurnstile, enabledKey))
	if enabled == "false" {
		return TurnstileSettings{
			Enabled:       false,
			Misconfigured: false,
			UseProxy:      useProxy,
		}
	}

	if useProxyDirty || s.isCorrupt(GroupTurnstile+".site_key") || s.isCorrupt(GroupTurnstile+".secret_key") {
		return TurnstileSettings{
			Enabled:       true,
			Misconfigured: true,
			UseProxy:      useProxy,
		}
	}

	siteKey := strings.TrimSpace(s.str(GroupTurnstile, "site_key"))
	secretKey := strings.TrimSpace(s.str(GroupTurnstile, "secret_key"))

	if enabled == "" && siteKey == "" && secretKey == "" {
		return TurnstileSettings{
			Enabled:       false,
			Misconfigured: false,
			UseProxy:      useProxy,
		}
	}

	if (enabled == "" || enabled == "true") && isValidTurnstileKey(siteKey) && isValidTurnstileKey(secretKey) {
		return TurnstileSettings{
			Enabled:       true,
			Misconfigured: false,
			SiteKey:       siteKey,
			SecretKey:     secretKey,
			UseProxy:      useProxy,
		}
	}

	return TurnstileSettings{
		Enabled:       true,
		Misconfigured: true,
		UseProxy:      useProxy,
	}
}

// quotaOrDefault parses a non-negative integer quota where explicit "0" means unlimited,
// while unset, corrupt, or out-of-range values fail closed to def.
// (读取非负整数配额：仅显式写入 "0" 表示不限制，未填、损坏或越界均走保护侧回退默认值。)
func (s *Snapshot) quotaOrDefault(group, key string, def, maxVal int) int {
	if s == nil {
		return def
	}
	id := group + "." + key
	if s.isCorrupt(id) {
		return def
	}
	raw := strings.TrimSpace(s.str(group, key))
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 || n > maxVal {
		return def
	}
	return n
}

// Probe holds runtime polling settings; unset or out-of-range fields fall back to safe defaults
// (定时探测运行参数；未填或越界字段回退安全默认值)
type Probe struct {
	Enabled         bool
	Interval        time.Duration
	Timeout         time.Duration
	MaxFailStreak   int
	MaxSitesPerUser int // 0 means unlimited (0 表示不限制)
}

// Probe returns the effective probing parameters with built-in defaults applied
// (返回带内置默认值的探测采集运行参数)
func (s *Snapshot) Probe() Probe {
	if s == nil {
		return Probe{
			Enabled:         true,
			Interval:        defaultProbeIntervalSecs * time.Second,
			Timeout:         defaultProbeTimeoutSecs * time.Second,
			MaxFailStreak:   defaultProbeMaxFails,
			MaxSitesPerUser: defaultProbeMaxSitesPerUser,
		}
	}
	intervalSecs := s.num(GroupProbe, "interval_seconds")
	if intervalSecs < minProbeIntervalSecs || intervalSecs > maxProbeIntervalSecs {
		intervalSecs = defaultProbeIntervalSecs
	}
	timeoutSecs := s.num(GroupProbe, "timeout_seconds")
	if timeoutSecs < minProbeTimeoutSecs || timeoutSecs > maxProbeTimeoutSecs {
		timeoutSecs = defaultProbeTimeoutSecs
	}
	maxFails := int(s.num(GroupProbe, "max_fail_streak"))
	if maxFails < minProbeMaxFails || maxFails > maxProbeMaxFails {
		maxFails = defaultProbeMaxFails
	}
	return Probe{
		Enabled:         s.boolDefaultOn(GroupProbe, enabledKey),
		Interval:        time.Duration(intervalSecs) * time.Second,
		Timeout:         time.Duration(timeoutSecs) * time.Second,
		MaxFailStreak:   maxFails,
		MaxSitesPerUser: s.quotaOrDefault(GroupProbe, "max_sites_per_user", defaultProbeMaxSitesPerUser, maxProbeMaxSitesPerUser),
	}
}

// Notify holds runtime outbound alert settings (告警外发运行参数)
type Notify struct {
	Enabled            bool
	MaxChannelsPerUser int // 0 means unlimited (0 表示不限制)
}

// Notify returns the effective scheduled alert delivery settings
// (返回带内置默认值的定时告警外发设置)
func (s *Snapshot) Notify() Notify {
	if s == nil {
		return Notify{
			Enabled:            true,
			MaxChannelsPerUser: defaultNotifyMaxChannelsPerUser,
		}
	}
	return Notify{
		Enabled:            s.boolDefaultOn(GroupNotify, enabledKey),
		MaxChannelsPerUser: s.quotaOrDefault(GroupNotify, "max_channels_per_user", defaultNotifyMaxChannelsPerUser, maxNotifyMaxChannelsPerUser),
	}
}

// ProxySettings holds runtime outbound proxy configuration for probes, alert notifications, and Turnstile checks.
// URL is decrypted inside the process and must never be logged or returned to clients.
// (探测、告警通知与人机验签共用的全局出站代理运行参数；URL 仅进程内使用，严禁写入日志或返回客户端。)
type ProxySettings struct {
	Enabled      bool
	URL          string
	ForProbe     bool
	ForTelegram  bool
	ForAllNotify bool
}

// Configured reports whether the global outbound proxy is both switched on and backed by a valid URL
// (判断全局出站代理是否已启用且配置了合法代理地址)
func (p ProxySettings) Configured() bool {
	return p.Enabled && strings.TrimSpace(p.URL) != ""
}

// Proxy returns the effective outbound proxy settings with safe defaults applied
// (返回带安全默认值的全局出站代理设置；脏值走关闭侧)
func (s *Snapshot) Proxy() ProxySettings {
	if s == nil {
		return ProxySettings{
			Enabled:      false,
			ForProbe:     true,
			ForTelegram:  true,
			ForAllNotify: false,
		}
	}
	rawURL := strings.TrimSpace(s.str(GroupProxy, "url"))
	if rawURL != "" && ValidateProxyURL(rawURL) != nil {
		rawURL = ""
	}
	return ProxySettings{
		Enabled:      s.str(GroupProxy, enabledKey) == "true",
		URL:          rawURL,
		ForProbe:     s.boolDefaultOn(GroupProxy, "for_probe"),
		ForTelegram:  s.boolDefaultOn(GroupProxy, "for_telegram"),
		ForAllNotify: s.str(GroupProxy, "for_all_notify") == "true",
	}
}

// PublicSettings holds runtime public observation pool, snapshot, and indexing settings
// (公开观察池、快照限频、复测冷却与薄内容索引守卫的运行参数)
type PublicSettings struct {
	Enabled                bool
	DefaultPublishSnapshot bool
	ProbeInterval          time.Duration
	RecheckCooldown        time.Duration
	SnapshotRateLimit      int
	IndexMinDays           int
	FeaturedSiteURL        string
}

// FeaturedSiteHost returns the normalized lowercase hostname extracted from FeaturedSiteURL,
// stripping scheme, path, and trailing slashes; returns "" when unset or invalid.
// (从 FeaturedSiteURL 提取小写规范主机名，去除协议头、路径与尾斜杠；未配置或非法时返回空串)
func (p PublicSettings) FeaturedSiteHost() string {
	raw := strings.TrimSpace(p.FeaturedSiteURL)
	if raw == "" || checkHTTPURL(raw) != nil {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(u.Hostname()), "."))
}

// Public returns the effective public observation pool parameters with safe defaults applied;
// malformed boolean values fail closed (返回带安全默认值的公开观察池设置；布尔脏值走关闭侧)
func (s *Snapshot) Public() PublicSettings {
	if s == nil {
		return PublicSettings{
			Enabled:                true,
			DefaultPublishSnapshot: true,
			ProbeInterval:          defaultPublicProbeIntervalSecs * time.Second,
			RecheckCooldown:        defaultPublicRecheckCooldownSecs * time.Second,
			SnapshotRateLimit:      defaultPublicSnapshotRateLimit,
			IndexMinDays:           defaultPublicIndexMinDays,
			FeaturedSiteURL:        defaultPublicFeaturedSiteURL,
		}
	}
	intervalSecs := s.num(GroupPublic, "probe_interval_seconds")
	if intervalSecs < minPublicProbeIntervalSecs || intervalSecs > maxPublicProbeIntervalSecs {
		intervalSecs = defaultPublicProbeIntervalSecs
	}
	cooldownSecs := s.num(GroupPublic, "recheck_cooldown_seconds")
	if cooldownSecs < minPublicRecheckCooldownSecs || cooldownSecs > maxPublicRecheckCooldownSecs {
		cooldownSecs = defaultPublicRecheckCooldownSecs
	}
	rateLimit := int(s.num(GroupPublic, "snapshot_rate_limit_per_min"))
	if rateLimit < minPublicSnapshotRateLimit || rateLimit > maxPublicSnapshotRateLimit {
		rateLimit = defaultPublicSnapshotRateLimit
	}
	indexMinDays := int(s.num(GroupPublic, "index_min_days"))
	if indexMinDays < minPublicIndexMinDays || indexMinDays > maxPublicIndexMinDays {
		indexMinDays = defaultPublicIndexMinDays
	}

	featuredID := GroupPublic + ".featured_site_url"
	featuredURL := defaultPublicFeaturedSiteURL
	if rawFeatured := strings.TrimSpace(s.str(GroupPublic, "featured_site_url")); rawFeatured != "" {
		if checkHTTPURL(rawFeatured) == nil {
			featuredURL = strings.TrimRight(rawFeatured, "/")
		} else {
			featuredURL = ""
		}
	} else if s.isExplicitEmpty(featuredID) || s.isCorrupt(featuredID) {
		featuredURL = ""
	}

	return PublicSettings{
		Enabled:                s.boolDefaultOn(GroupPublic, enabledKey),
		DefaultPublishSnapshot: s.boolDefaultOn(GroupPublic, "default_publish_snapshot"),
		ProbeInterval:          time.Duration(intervalSecs) * time.Second,
		RecheckCooldown:        time.Duration(cooldownSecs) * time.Second,
		SnapshotRateLimit:      rateLimit,
		IndexMinDays:           indexMinDays,
		FeaturedSiteURL:        featuredURL,
	}
}

func groupNameForID(id string) (string, bool) {
	if id == legacyAuthSessionTTLID {
		return GroupAuth, true
	}
	if g, _, ok := fieldByID(id); ok {
		return g.Name, true
	}
	return "", false
}

// ChangedGroups lists the groups whose stored values or corruption states differ from prev, sorted by name.
// It compares plaintext inside the process and returns names only, so logs never carry values.
// (列出相对 prev 有变化的分组，按名称排序。在进程内比较明文与异常标记，只返回分组名，日志里不会带值。)
func (s *Snapshot) ChangedGroups(prev *Snapshot) []string {
	var (
		beforeVals    map[string]string
		beforeCorrupt map[string]bool
		beforeEmpty   map[string]bool
	)
	if prev != nil {
		beforeVals = prev.values
		beforeCorrupt = prev.corrupt
		beforeEmpty = prev.explicitEmpty
	}
	seen := map[string]bool{}
	mark := func(id string) {
		if name, ok := groupNameForID(id); ok {
			seen[name] = true
		}
	}
	for id, v := range s.values {
		if beforeVals[id] != v {
			mark(id)
		}
	}
	for id := range beforeVals {
		if _, ok := s.values[id]; !ok {
			mark(id)
		}
	}
	for id, c := range s.corrupt {
		if beforeCorrupt[id] != c {
			mark(id)
		}
	}
	for id := range beforeCorrupt {
		if !s.corrupt[id] {
			mark(id)
		}
	}
	for id, e := range s.explicitEmpty {
		if beforeEmpty[id] != e {
			mark(id)
		}
	}
	for id := range beforeEmpty {
		if !s.explicitEmpty[id] {
			mark(id)
		}
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}
