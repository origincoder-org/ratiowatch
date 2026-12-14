package models

import (
	"net"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/shared/domain"
)

// Group names; a setting id is "<group>.<field>" (分组名；设置 ID 是「分组.字段」)
const (
	GroupSite      = "site"
	GroupAuth      = "auth"
	GroupTurnstile = "turnstile"
	GroupProbe     = "probe"
	GroupNotify    = "notify"
	GroupProxy     = "proxy"
	GroupPublic    = "public"
)

// enabledKey is the switch field; in a group that has one, required fields are only
// required while it is on (开关字段；有开关的分组只在开启时检查必填)
const enabledKey = "enabled"

// legacyAuthSessionTTLID is the legacy key name from earlier releases; still read as a fallback
// when auth.session_ttl_seconds is absent (兼容旧版库的会话有效期键名，在新键缺失时自动回退读取)
const legacyAuthSessionTTLID = "auth.sessionTTL"

const maxTurnstileKeyLen = 256

// Field is one entry of the catalog (字段清单里的一项)
type Field struct {
	Key       string // Name inside the group, e.g. public_url (组内字段名)
	Label     string // Chinese name on the settings page (设置页中文名)
	Hint      string // Help text on the settings page (设置页说明)
	Type      domain.SettingType
	Secret    bool // Sealed at rest, never sent back to any client (加密存储，永不返回给客户端)
	Required  bool // The group is off until this is set (未填时整组视为关闭)
	Immutable bool // Generated secrets cannot be changed from the console (生成后不可由后台修改)

	check func(string) error // Extra format check after the type check (类型检查之后的格式检查)
}

// Group is a set of fields saved together (一起保存的一组字段)
type Group struct {
	Name   string
	Label  string
	Fields []Field
}

// ID returns the setting id of f in g (返回字段的设置 ID)
func (g Group) ID(f Field) string { return g.Name + "." + f.Key }

func (g Group) field(id string) (Field, bool) {
	key, ok := strings.CutPrefix(id, g.Name+".")
	if !ok {
		return Field{}, false
	}
	for _, f := range g.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return Field{}, false
}

func (g Group) ids() []string {
	out := make([]string, 0, len(g.Fields))
	for _, f := range g.Fields {
		out = append(out, g.ID(f))
	}
	return out
}

func (g Group) hasSwitch() bool {
	_, ok := g.field(g.Name + "." + enabledKey)
	return ok
}

// validate checks v against the field's type and format; v is already trimmed and
// non-empty. The error text reaches the settings page verbatim as the reason, so it is
// written in both languages (按字段类型和格式校验 v；v 已去空白且非空。错误文字会原样显示在设置页上作为原因，所以中英文都写)
func (f Field) validate(v string) error {
	switch f.Type {
	case domain.SettingString:
	case domain.SettingInt:
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return reasonf("须为不小于 0 的整数", "must be a whole number of at least 0")
		}
	case domain.SettingBool:
		if v != "true" && v != "false" {
			return reasonf("只能是 true 或 false", "must be true or false")
		}
	case domain.SettingJSON:
		if !sonic.ConfigStd.Valid([]byte(v)) {
			return reasonf("不是合法的 JSON", "is not valid JSON")
		}
	default:
		return reasonf("未知的设置项类型", "unknown setting type")
	}
	if f.check != nil {
		return f.check(v)
	}
	return nil
}

func checkMinLen(n int) func(string) error {
	return func(v string) error {
		if len(v) < n {
			return reasonf("至少 %d 个字符", "must be at least %d characters", n)
		}
		return nil
	}
}

func checkIntRange(minVal, maxVal int64) func(string) error {
	return func(v string) error {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < minVal || n > maxVal {
			return reasonf("须为 %d 到 %d 之间的整数", "must be an integer between %d and %d", minVal, maxVal)
		}
		return nil
	}
}

func hasDisallowedURLChars(v string) bool {
	for _, r := range v {
		if r <= 0x20 || r == 0x7f || unicode.IsSpace(r) {
			return true
		}
	}
	return false
}

func isValidPortStr(port string) bool {
	if port == "" {
		return true
	}
	if port[0] == '0' {
		return false
	}
	n, err := strconv.Atoi(port)
	return err == nil && n >= 1 && n <= 65535
}

func isValidTurnstileKey(v string) bool {
	if v == "" || len(v) > maxTurnstileKeyLen {
		return false
	}
	return !hasDisallowedURLChars(v)
}

func checkTurnstileKey(v string) error {
	if !isValidTurnstileKey(v) {
		return reasonf("长度须为 1 到 %d 个字符且不含空白或控制字符", "must be 1 to %d characters without whitespace or control characters", maxTurnstileKeyLen)
	}
	return nil
}

func checkHTTPURL(v string) error {
	if hasDisallowedURLChars(v) {
		return reasonf("不是合法的 HTTP/HTTPS 地址", "must be a valid http:// or https:// URL")
	}
	u, err := url.Parse(v)
	if err != nil || u == nil {
		return reasonf("不是合法的 HTTP/HTTPS 地址", "must be a valid http:// or https:// URL")
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Hostname() == "" || u.User != nil || !isValidPortStr(u.Port()) {
		return reasonf("须为合法的 http:// 或 https:// 地址且不含凭据", "must be a valid http:// or https:// URL without credentials")
	}
	return nil
}

// ValidateProxyURL checks that raw is a well-formed outbound proxy URL with scheme
// http://, https://, socks5://, or socks5h:// and a valid host. It never echoes raw
// or embedded credentials in the returned error.
// (校验出站代理地址：仅放行 http/https/socks5/socks5h 且须有合法主机名，错误信息绝不回显原串或凭据。)
func ValidateProxyURL(raw string) error {
	if raw == "" || hasDisallowedURLChars(raw) {
		return reasonf("代理地址格式不合法", "invalid proxy URL format")
	}
	u, err := url.Parse(raw)
	if err != nil || u == nil {
		return reasonf("代理地址格式不合法", "invalid proxy URL format")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
	default:
		return reasonf("代理协议仅支持 http://、https://、socks5:// 或 socks5h://", "proxy scheme must be http://, https://, socks5://, or socks5h://")
	}
	host := u.Hostname()
	if host == "" || u.Host == "" || u.Opaque != "" || u.RawQuery != "" || u.Fragment != "" {
		return reasonf("代理地址缺少合法主机或包含不支持的片段", "proxy URL must have a valid host without query or fragment")
	}
	if u.Path != "" && u.Path != "/" {
		return reasonf("代理地址不能包含路径", "proxy URL must not contain a path")
	}
	if !isValidPortStr(u.Port()) {
		return reasonf("代理端口不合法", "proxy port is invalid")
	}
	// Reject host containing unescaped @ or stray colons outside IPv6 brackets (拒绝未转义的畸形主机)
	if strings.ContainsAny(host, "@/?#\\") {
		return reasonf("代理主机名不合法", "proxy host is invalid")
	}
	if u.Port() != "" {
		if _, _, splitErr := net.SplitHostPort(u.Host); splitErr != nil {
			return reasonf("代理主机与端口格式不合法", "proxy host:port is invalid")
		}
	}
	return nil
}

// MaskProxyURL redacts credentials and hostname from raw while keeping only the scheme
// (and port when present) so logs and summaries never leak proxy addresses or passwords.
// (脱敏代理地址：彻底抹除用户名、密码与完整主机地址，仅保留协议与端口。)
func MaskProxyURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || u == nil || u.Scheme == "" || u.Hostname() == "" {
		return "***"
	}
	scheme := strings.ToLower(u.Scheme)
	if port := u.Port(); port != "" {
		return scheme + "://***:" + port
	}
	return scheme + "://***"
}

// catalog is the single list of settings: a key that is not here is never read or saved
// (所有设置项的唯一清单：不在这里的键不会被读取或保存)
var catalog = []Group{
	{
		Name:  GroupSite,
		Label: "站点",
		Fields: []Field{
			{
				Key:   "public_url",
				Label: "公开站点根地址",
				Hint:  "对外访问的根地址，如 https://ratiowatch.example.com；留空时回退可信请求 Host",
				Type:  domain.SettingString,
				check: checkHTTPURL,
			},
			{
				Key:   "mirror_url",
				Label: "国内镜像地址",
				Hint:  "选填国内镜像站点根地址；留空时页脚不展示",
				Type:  domain.SettingString,
				check: checkHTTPURL,
			},
		},
	},
	{
		Name:  GroupAuth,
		Label: "登录认证",
		Fields: []Field{
			{
				Key:   "register_enabled",
				Label: "开放用户注册",
				Hint:  "开启后允许新用户凭邮箱和密码自助注册；默认开启",
				Type:  domain.SettingBool,
			},
			{
				Key:   "session_ttl_seconds",
				Label: "会话有效期（秒）",
				Hint:  "登录会话有效期，范围 1–31536000 秒，默认 2592000 秒（30 天）",
				Type:  domain.SettingInt,
				check: checkIntRange(1, 31536000),
			},
			{
				Key:       "pepper",
				Label:     "认证 Pepper",
				Hint:      "首次启动自动派生并加密存储；不可修改，防止既有密码和会话失效",
				Type:      domain.SettingString,
				Secret:    true,
				Immutable: true,
				check:     checkMinLen(32),
			},
		},
	},
	{
		Name:  GroupTurnstile,
		Label: "人机验证",
		Fields: []Field{
			{
				Key:   enabledKey,
				Label: "启用 Cloudflare Turnstile",
				Hint:  "开启后注册、登录与公开申诉接口强制校验 Turnstile 令牌；关闭时不加载外部脚本，默认关闭",
				Type:  domain.SettingBool,
			},
			{
				Key:      "site_key",
				Label:    "Site Key（公开键）",
				Hint:     "Cloudflare Turnstile 控制台生成的公开站点密钥，开启时必填",
				Type:     domain.SettingString,
				Required: true,
				check:    checkTurnstileKey,
			},
			{
				Key:      "secret_key",
				Label:    "Secret Key（服务端密钥）",
				Hint:     "Cloudflare Turnstile 服务端验签密钥，加密存储；留空提交保留旧密钥，开启时必填",
				Type:     domain.SettingString,
				Secret:   true,
				Required: true,
				check:    checkTurnstileKey,
			},
			{
				Key:   "use_proxy",
				Label: "验签走全局出站代理",
				Hint:  "开启后 siteverify 服务端验签复用全局出站代理；默认关闭",
				Type:  domain.SettingBool,
			},
		},
	},
	{
		Name:  GroupProbe,
		Label: "探测采集",
		Fields: []Field{
			{
				Key:   enabledKey,
				Label: "启用定时采集",
				Hint:  "关闭后暂停后台定时轮询，不影响手动探测；默认开启",
				Type:  domain.SettingBool,
			},
			{
				Key:   "interval_seconds",
				Label: "轮询周期（秒）",
				Hint:  "定时拉取倍率的时间间隔，范围 60–86400 秒，默认 300 秒",
				Type:  domain.SettingInt,
				check: checkIntRange(60, 86400),
			},
			{
				Key:   "timeout_seconds",
				Label: "单站请求超时（秒）",
				Hint:  "请求上游倍率接口的超时上限，范围 3–60 秒，默认 15 秒",
				Type:  domain.SettingInt,
				check: checkIntRange(3, 60),
			},
			{
				Key:   "max_fail_streak",
				Label: "连续失败异常阈值",
				Hint:  "单站连续失败达到该次数后置为采集异常，范围 1–20 次，默认 3 次",
				Type:  domain.SettingInt,
				check: checkIntRange(1, 20),
			},
			{
				Key:   "max_sites_per_user",
				Label: "单用户监控站点上限",
				Hint:  "单账号最多关注的未删除站点数，范围 0–1000（0 表示不限制），默认 50",
				Type:  domain.SettingInt,
				check: checkIntRange(0, 1000),
			},
		},
	},
	{
		Name:  GroupNotify,
		Label: "告警通知",
		Fields: []Field{
			{
				Key:   enabledKey,
				Label: "启用定时告警外发",
				Hint:  "关闭后定时告警仅记录为已跳过，避免本地或测试环境误发真实群；默认开启",
				Type:  domain.SettingBool,
			},
			{
				Key:   "max_channels_per_user",
				Label: "单用户报警渠道上限",
				Hint:  "单账号最多配置的未删除报警渠道数，范围 0–200（0 表示不限制），默认 20",
				Type:  domain.SettingInt,
				check: checkIntRange(0, 200),
			},
		},
	},
	{
		Name:  GroupProxy,
		Label: "出站代理",
		Fields: []Field{
			{
				Key:   enabledKey,
				Label: "启用出站代理",
				Hint:  "开启后允许探测与指定通知经全局出站代理发送；默认关闭",
				Type:  domain.SettingBool,
			},
			{
				Key:      "url",
				Label:    "代理地址",
				Hint:     "支持 http://、https://、socks5://、socks5h://（国内优先推荐 socks5h://）；启用代理时必填",
				Type:     domain.SettingString,
				Secret:   true,
				Required: true,
				check:    ValidateProxyURL,
			},
			{
				Key:   "for_probe",
				Label: "探测默认走代理",
				Hint:  "站点代理模式为 auto 时是否走全局代理；默认开启",
				Type:  domain.SettingBool,
			},
			{
				Key:   "for_telegram",
				Label: "Telegram 走代理",
				Hint:  "Telegram 告警外发是否走全局代理；默认开启",
				Type:  domain.SettingBool,
			},
			{
				Key:   "for_all_notify",
				Label: "全部告警渠道走代理",
				Hint:  "是否令企微、钉钉等全部告警渠道也走全局代理；默认关闭",
				Type:  domain.SettingBool,
			},
		},
	},
	{
		Name:  GroupPublic,
		Label: "公开观察池",
		Fields: []Field{
			{
				Key:   enabledKey,
				Label: "启用公开观察池",
				Hint:  "公开观察榜、查价快照与月度报告总开关；默认开启",
				Type:  domain.SettingBool,
			},
			{
				Key:   "default_publish_snapshot",
				Label: "首页试测默认勾选公开快照",
				Hint:  "首页免登录试测是否默认勾选「生成可分享公开快照」；默认开启",
				Type:  domain.SettingBool,
			},
			{
				Key:   "probe_interval_seconds",
				Label: "公开池巡检周期（秒）",
				Hint:  "公开观察站低频巡检间隔，范围 1800–86400 秒，默认 21600 秒（6 小时）",
				Type:  domain.SettingInt,
				check: checkIntRange(1800, 86400),
			},
			{
				Key:   "recheck_cooldown_seconds",
				Label: "单站复测冷却时间（秒）",
				Hint:  "单站公开复测防刷冷却时长，范围 60–3600 秒，默认 600 秒（10 分钟）",
				Type:  domain.SettingInt,
				check: checkIntRange(60, 3600),
			},
			{
				Key:   "snapshot_rate_limit_per_min",
				Label: "单 IP 每分钟快照上限",
				Hint:  "单 IP 每分钟创建公开查价快照的次数上限，范围 1–60 次，默认 10 次",
				Type:  domain.SettingInt,
				check: checkIntRange(1, 60),
			},
			{
				Key:   "index_min_days",
				Label: "单站入索引最低观测天数",
				Hint:  "单站档案页输出 index, follow 与进入 sitemap 的最低累计观测天数，范围 1–30 天，默认 3 天",
				Type:  domain.SettingInt,
				check: checkIntRange(1, 30),
			},
			{
				Key:   "featured_site_url",
				Label: "默认置顶合作站 URL",
				Hint:  "首页速览与公开观察榜第 1 位默认置顶站点（需 http:// 或 https://），留空即关闭默认置顶",
				Type:  domain.SettingString,
				check: checkHTTPURL,
			},
		},
	},
}

// lookup finds a group by name (按名称找分组)
func lookup(name string) (Group, bool) {
	for _, g := range catalog {
		if g.Name == name {
			return g, true
		}
	}
	return Group{}, false
}

// fieldByID finds the catalog field of a setting id (按设置 ID 找字段)
func fieldByID(id string) (Group, Field, bool) {
	for _, g := range catalog {
		if f, ok := g.field(id); ok {
			return g, f, true
		}
	}
	return Group{}, Field{}, false
}
