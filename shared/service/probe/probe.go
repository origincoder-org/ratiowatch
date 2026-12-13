package probe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
)

const (
	userAgent         = "RatioWatchBot/1.0"
	defaultTimeout    = 15 * time.Second
	maxBodyBytes      = 4 << 20 // 4 MiB cap on upstream ratio responses (上游响应体上限 4 MiB)
	maxRedirects      = 3
	maxRetryAfterCap  = time.Hour
	maxErrorSummary   = 240
	defaultHTTPSSchem = "https"
)

// Group is one parsed upstream group entry with integer micro-ratio (解析后的单个上游分组及其整数微倍率)
type Group struct {
	GroupKey        string `json:"group_key"`                   // Stable binding key (分组绑定键)
	UpstreamGroupID *int64 `json:"upstream_group_id,omitempty"` // Upstream numeric ID for sub2api (sub2api 上游分组 ID)
	Name            string `json:"name"`                        // Display name from upstream (上游分组名称)
	RatioMicros     int64  `json:"ratio_micros"`                // Group multiplier in micro-units (整数微倍率)
}

// Result carries normalized target metadata, HTTP diagnostics, and parsed upstream groups
// (单次探测结果，含规范化站点信息、HTTP 诊断与解析后的分组列表)
type Result struct {
	Host         string
	Protocol     domain.SiteProtocol
	RatioPath    string
	IsCustomPath bool
	HTTPStatus   int
	Duration     time.Duration
	RetryAfter   time.Duration
	Groups       []Group
}

// ProbeRequest configures a probe with optional protocol auto-detection and per-site proxy override
// (带协议自动识别与单站代理模式覆盖的探测入参)
type ProbeRequest struct {
	Host      string
	Protocol  string           // "sub2api", "newapi", or "" / "auto" for automatic detection (站点协议；空串或 auto 自动识别)
	RatioPath string           // Optional custom relative ratio path (可选自定义倍率接口相对路径)
	ProxyMode domain.ProxyMode // Optional; zero defaults to ProxyModeAuto (可选；零值默认跟随全局 ProxyModeAuto)
	Timeout   time.Duration    // Optional; <= 0 uses defaultTimeout (可选；<= 0 使用默认超时)
}

// Option customizes a probe Service (probe 服务构造选项)
type Option func(*Service)

// WithProxyProvider injects a global outbound proxy settings reader
// (注入全局出站代理配置读取函数)
func WithProxyProvider(provider ProxySettingsProvider) Option {
	return func(s *Service) {
		s.proxyProvider = provider
	}
}

// WithHTTPClientForTest overrides the HTTP client and scheme for local httptest servers;
// never expose this option to runtime config or APIs (仅供单元测试注入 httptest 客户端与协议，绝不暴露给配置或接口)
func WithHTTPClientForTest(client *http.Client, scheme string) Option {
	return func(s *Service) {
		if client != nil {
			s.baseClient = client
		}
		if scheme != "" {
			s.scheme = scheme
		}
	}
}

func withLookupForTest(fn ipLookupFunc) Option {
	return func(s *Service) {
		s.lookup = fn
	}
}

// Service fetches and parses public ratio endpoints for sub2api and newapi relays
// (执行 sub2api 与 newapi 公开倍率接口探测与解析的服务)
type Service struct {
	scheme        string
	lookup        ipLookupFunc
	baseClient    *http.Client
	proxyProvider ProxySettingsProvider
	proxyPool     *ProxyTransportPool
	now           func() time.Time
}

// New constructs a probe Service with SSRF-hardened HTTPS transport by default
// (构造默认启用 SSRF 防护与 HTTPS 强制的探测服务)
func New(opts ...Option) *Service {
	s := &Service{
		scheme:    defaultHTTPSSchem,
		lookup:    net.DefaultResolver.LookupIPAddr,
		proxyPool: NewProxyTransportPool(nil),
		now:       time.Now,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	if s.baseClient == nil {
		transport := &http.Transport{
			Proxy:                 nil, // Never route SSRF-checked probes through ambient HTTP proxies (禁止走环境代理绕过 SSRF 校验)
			DialContext:           safeDialContext(s.lookup, nil),
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          32,
			IdleConnTimeout:       60 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: time.Second,
		}
		s.baseClient = &http.Client{
			Transport: transport,
		}
	}
	return s
}

// Close releases idle connections held by the cached outbound proxy transport pool (关闭代理传输连接池中的空闲连接)
func (s *Service) Close() {
	if s.proxyPool != nil {
		s.proxyPool.Close()
	}
}

func (s *Service) proxySettings() ProxySettings {
	if s.proxyProvider == nil {
		return ProxySettings{}
	}
	return s.proxyProvider()
}

// Fetch validates host/protocol/path, performs a bounded GET request using ProxyModeAuto, and parses upstream groups.
// Kept backward compatible for existing callers while honoring global proxy.enabled && proxy.for_probe.
// (向后兼容的探测入口：默认按 ProxyModeAuto 跟随全局代理设置，校验后发起受限 GET 请求并解析分组倍率。)
func (s *Service) Fetch(ctx context.Context, host string, protocol domain.SiteProtocol, ratioPath string, timeout time.Duration) (*Result, error) {
	return s.FetchWithProxy(ctx, host, protocol, ratioPath, domain.ProxyModeAuto, timeout)
}

// FetchWithProxy probes a known protocol using the specified per-site proxyMode
// (按已确定的协议与单站代理模式执行探测)
func (s *Service) FetchWithProxy(
	ctx context.Context,
	host string,
	protocol domain.SiteProtocol,
	ratioPath string,
	proxyMode domain.ProxyMode,
	timeout time.Duration,
) (*Result, error) {
	if !protocol.Valid() {
		return nil, fmt.Errorf("%w: unsupported protocol %d", bizerr.SiteProtocolInvalid, protocol)
	}
	return s.ProbeWithOptions(ctx, ProbeRequest{
		Host:      host,
		Protocol:  protocol.String(),
		RatioPath: ratioPath,
		ProxyMode: proxyMode,
		Timeout:   timeout,
	})
}

// ProbeWithOptions supports optional protocol auto-detection ("auto" or "") and per-site proxy routing.
// When auto-detecting, it probes sub2api (/api/v1/model-plaza) first and falls back to newapi (/api/pricing)
// on probe failure while immediately stopping on SSRF, validation, or context cancellation errors.
// (支持协议自动识别与单站代理覆盖的探测方法：auto 时先试 sub2api 再回退 newapi，遇到校验/SSRF/取消错误立即中止。)
func (s *Service) ProbeWithOptions(ctx context.Context, req ProbeRequest) (*Result, error) {
	proto, auto, ok := domain.ParsePreviewProtocol(req.Protocol)
	if !ok {
		return nil, fmt.Errorf("%w: unsupported protocol %q", bizerr.SiteProtocolInvalid, req.Protocol)
	}
	normHost, err := domain.NormalizeHost(req.Host)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", bizerr.SiteHostBlocked, err)
	}

	mode := req.ProxyMode
	if mode == 0 {
		mode = domain.ProxyModeAuto
	}
	proxyCfg := s.proxySettings()
	useProxy, err := ResolveProxy(mode, proxyCfg)
	if err != nil {
		return nil, err
	}

	timeout := req.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	if !auto {
		return s.fetchOne(ctx, normHost, proto, req.RatioPath, useProxy, proxyCfg.URL, timeout)
	}

	// Validate custom ratio path up front before trying any protocol (在自动试测前先拦截非法自定义路径)
	if req.RatioPath != "" {
		if _, pathErr := domain.NormalizeRatioPath(domain.SiteProtocolSub2API, req.RatioPath); pathErr != nil {
			return nil, fmt.Errorf("%w: %v", bizerr.SitePathInvalid, pathErr)
		}
	}

	resSub2, errSub2 := s.fetchOne(ctx, normHost, domain.SiteProtocolSub2API, req.RatioPath, useProxy, proxyCfg.URL, timeout)
	if errSub2 == nil {
		return resSub2, nil
	}
	if errors.Is(errSub2, bizerr.SiteHostBlocked) ||
		errors.Is(errSub2, bizerr.SitePathInvalid) ||
		errors.Is(errSub2, bizerr.ProxyModeInvalid) ||
		errors.Is(errSub2, bizerr.ProxyNotConfigured) ||
		ctx.Err() != nil {
		return resSub2, errSub2
	}

	resNew, errNew := s.fetchOne(ctx, normHost, domain.SiteProtocolNewAPI, req.RatioPath, useProxy, proxyCfg.URL, timeout)
	if errNew == nil {
		return resNew, nil
	}
	return resNew, errNew
}

func (s *Service) fetchOne(
	ctx context.Context,
	normHost string,
	protocol domain.SiteProtocol,
	ratioPath string,
	useProxy bool,
	proxyURL string,
	timeout time.Duration,
) (*Result, error) {
	normPath, err := domain.NormalizeRatioPath(protocol, ratioPath)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", bizerr.SitePathInvalid, err)
	}

	res := &Result{
		Host:         normHost,
		Protocol:     protocol,
		RatioPath:    normPath,
		IsCustomPath: normPath != protocol.DefaultRatioPath(),
	}

	var client http.Client
	if useProxy {
		proxyTr, trErr := s.proxyPool.Transport(proxyURL)
		if trErr != nil {
			return res, fmt.Errorf("%w: outbound proxy unavailable", bizerr.ProbeFailed)
		}
		client = http.Client{
			Transport: proxyTr,
			Timeout:   timeout,
		}
	} else {
		client = *s.baseClient
		client.Timeout = timeout
	}

	targetURL := s.scheme + "://" + normHost + normPath
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return res, fmt.Errorf("%w: build request: %v", bizerr.ProbeFailed, err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")

	client.CheckRedirect = func(nextReq *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return fmt.Errorf("%w: too many redirects", bizerr.ProbeFailed)
		}
		if nextReq.URL == nil || !strings.EqualFold(nextReq.URL.Scheme, s.scheme) {
			return fmt.Errorf("%w: redirect scheme blocked", bizerr.SiteHostBlocked)
		}
		if !strings.EqualFold(nextReq.URL.Host, normHost) {
			return fmt.Errorf("%w: cross-host redirect blocked", bizerr.SiteHostBlocked)
		}
		redirectPath := nextReq.URL.Path
		if redirectPath == "" {
			redirectPath = "/"
		}
		if _, pathErr := domain.NormalizeRatioPath(protocol, redirectPath); pathErr != nil {
			return fmt.Errorf("%w: redirect path blocked", bizerr.SitePathInvalid)
		}
		nextReq.Header.Set("User-Agent", userAgent)
		nextReq.Header.Set("Accept", "application/json")
		return nil
	}

	start := s.now()
	resp, err := client.Do(req)
	res.Duration = s.now().Sub(start)
	if err != nil {
		if errors.Is(err, bizerr.SiteHostBlocked) || errors.Is(err, bizerr.SitePathInvalid) || errors.Is(err, bizerr.ProbeFailed) {
			return res, err
		}
		if useProxy {
			// Map proxied transport failures to coarse safe categories so resolved internal proxy IPs never leak
			// (代理传输层错误统一映射为粗粒度安全分类，杜绝解析后的内网 IP:Port 外泄)
			return res, fmt.Errorf("%w: %s", bizerr.ProbeFailed, ClassifyProxyTransportError(err))
		}
		return res, fmt.Errorf("%w: %s", bizerr.ProbeFailed, sanitizeNetError(err, ""))
	}
	defer resp.Body.Close()

	res.HTTPStatus = resp.StatusCode
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		res.RetryAfter = parseRetryAfter(resp.Header.Get("Retry-After"), s.now())
		if res.RetryAfter > 0 {
			return res, fmt.Errorf("%w: upstream status %d retry_after=%s", bizerr.ProbeFailed, resp.StatusCode, res.RetryAfter)
		}
		return res, fmt.Errorf("%w: upstream status %d", bizerr.ProbeFailed, resp.StatusCode)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return res, fmt.Errorf("%w: upstream status %d", bizerr.ProbeFailed, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		if useProxy {
			return res, fmt.Errorf("%w: %s", bizerr.ProbeFailed, ClassifyProxyTransportError(err))
		}
		return res, fmt.Errorf("%w: read body: %s", bizerr.ProbeFailed, sanitizeNetError(err, ""))
	}
	if len(body) > maxBodyBytes {
		return res, fmt.Errorf("%w: response body exceeds 4MiB limit", bizerr.ProbeFailed)
	}

	groups, err := ParseGroups(protocol, body)
	if err != nil {
		return res, err
	}
	res.Groups = groups
	return res, nil
}

// ParseGroups parses raw upstream JSON into normalized, sorted Group records
// (按站点协议解析上游原始 JSON 为规范且排序后的分组微倍率列表)
func ParseGroups(protocol domain.SiteProtocol, body []byte) ([]Group, error) {
	switch protocol {
	case domain.SiteProtocolSub2API:
		return parseSub2APIGroups(body)
	case domain.SiteProtocolNewAPI:
		return parseNewAPIGroups(body)
	default:
		return nil, fmt.Errorf("%w: unsupported protocol %d", bizerr.SiteProtocolInvalid, protocol)
	}
}

type sub2apiGroupRaw struct {
	ID             int64    `json:"id"`
	Name           string   `json:"name"`
	RateMultiplier *float64 `json:"rate_multiplier"`
}

type sub2apiPayload struct {
	Groups []sub2apiGroupRaw `json:"groups"`
	Data   *struct {
		Groups []sub2apiGroupRaw `json:"groups"`
	} `json:"data"`
}

func parseSub2APIGroups(body []byte) ([]Group, error) {
	var payload sub2apiPayload
	if err := sonic.ConfigStd.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("%w: decode sub2api json: %v", bizerr.ProbeFailed, err)
	}
	rawGroups := payload.Groups
	if payload.Data != nil && payload.Data.Groups != nil {
		rawGroups = payload.Data.Groups
	}
	if len(rawGroups) == 0 {
		return nil, fmt.Errorf("%w: sub2api payload has no groups", bizerr.ProbeFailed)
	}

	byKey := make(map[string]Group, len(rawGroups))
	for _, raw := range rawGroups {
		name := strings.TrimSpace(raw.Name)
		if raw.ID <= 0 || name == "" || raw.RateMultiplier == nil {
			return nil, fmt.Errorf("%w: invalid sub2api group entry", bizerr.ProbeFailed)
		}
		micros, ok := domain.FloatToRatioMicros(*raw.RateMultiplier)
		if !ok {
			return nil, fmt.Errorf("%w: invalid sub2api multiplier for group %d", bizerr.ProbeFailed, raw.ID)
		}
		idCopy := raw.ID
		key := domain.Sub2APIGroupKey(raw.ID)
		byKey[key] = Group{
			GroupKey:        key,
			UpstreamGroupID: &idCopy,
			Name:            name,
			RatioMicros:     micros,
		}
	}
	if len(byKey) == 0 {
		return nil, fmt.Errorf("%w: sub2api payload has no valid groups", bizerr.ProbeFailed)
	}

	out := make([]Group, 0, len(byKey))
	for _, g := range byKey {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UpstreamGroupID != nil && out[j].UpstreamGroupID != nil && *out[i].UpstreamGroupID != *out[j].UpstreamGroupID {
			return *out[i].UpstreamGroupID < *out[j].UpstreamGroupID
		}
		return out[i].GroupKey < out[j].GroupKey
	})
	return out, nil
}

type newapiPayload struct {
	GroupRatio map[string]*float64 `json:"group_ratio"`
	Data       json.RawMessage     `json:"data"` // Standard New-API puts model array here; wrapped relays may put {"group_ratio":{...}} (标准 New-API 此处是模型数组，部分封装站此处为对象)
}

type newapiNestedData struct {
	GroupRatio map[string]*float64 `json:"group_ratio"`
}

func parseNewAPIGroups(body []byte) ([]Group, error) {
	var payload newapiPayload
	if err := sonic.ConfigStd.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("%w: decode newapi json: %v", bizerr.ProbeFailed, err)
	}
	ratioMap := payload.GroupRatio
	if len(ratioMap) == 0 {
		trimmed := bytes.TrimSpace(payload.Data)
		if len(trimmed) > 0 && trimmed[0] == '{' {
			var nested newapiNestedData
			if err := sonic.ConfigStd.Unmarshal(trimmed, &nested); err != nil {
				return nil, fmt.Errorf("%w: decode newapi data object: %v", bizerr.ProbeFailed, err)
			}
			ratioMap = nested.GroupRatio
		}
	}
	if len(ratioMap) == 0 {
		return nil, fmt.Errorf("%w: newapi payload has no groups", bizerr.ProbeFailed)
	}

	byKey := make(map[string]Group, len(ratioMap))
	for rawName, ratioPtr := range ratioMap {
		name := strings.TrimSpace(rawName)
		if name == "" || ratioPtr == nil {
			return nil, fmt.Errorf("%w: invalid newapi group entry", bizerr.ProbeFailed)
		}
		micros, ok := domain.FloatToRatioMicros(*ratioPtr)
		if !ok {
			return nil, fmt.Errorf("%w: invalid newapi multiplier for group %q", bizerr.ProbeFailed, name)
		}
		key := domain.NewAPIGroupKey(name)
		byKey[key] = Group{
			GroupKey:    key,
			Name:        name,
			RatioMicros: micros,
		}
	}
	if len(byKey) == 0 {
		return nil, fmt.Errorf("%w: newapi payload has no valid groups", bizerr.ProbeFailed)
	}

	out := make([]Group, 0, len(byKey))
	for _, g := range byKey {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// parseRetryAfter parses an HTTP Retry-After header (seconds or HTTP-date) and caps the duration
// (解析 Retry-After 响应头并做上限截断，防止上游返回异常长阻塞时间)
func parseRetryAfter(raw string, now time.Time) time.Duration {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	if secs, err := strconv.Atoi(s); err == nil {
		if secs <= 0 {
			return 0
		}
		d := time.Duration(secs) * time.Second
		if d > maxRetryAfterCap {
			return maxRetryAfterCap
		}
		return d
	}
	if ts, err := http.ParseTime(s); err == nil {
		d := ts.Sub(now)
		if d <= 0 {
			return 0
		}
		if d > maxRetryAfterCap {
			return maxRetryAfterCap
		}
		return d
	}
	return 0
}

// SafeErrorSummary condenses a probe error into a bounded, UTF-8 safe summary for storage in last_error / probe_logs
// (将探测错误压缩为按字符截断、UTF-8 合法且无敏感信息的摘要，用于落库展示)
func SafeErrorSummary(err error, httpStatus int) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, bizerr.SiteHostBlocked) {
		return "site host blocked by SSRF guard"
	}
	if errors.Is(err, bizerr.SitePathInvalid) {
		return "invalid ratio path"
	}
	if errors.Is(err, bizerr.SiteProtocolInvalid) {
		return "unsupported site protocol"
	}
	if errors.Is(err, bizerr.ProxyModeInvalid) {
		return "invalid proxy mode"
	}
	if errors.Is(err, bizerr.ProxyNotConfigured) {
		return "outbound proxy not configured"
	}
	if httpStatus >= 400 {
		return fmt.Sprintf("upstream http %d", httpStatus)
	}
	return sanitizeNetError(err, "")
}

// sanitizeNetError unwraps *url.Error, scrubs proxy credentials in full, and clips by UTF-8 runes LAST.
// (先解包并完整脱敏代理凭据，最后一步才按 UTF-8 字符数截断，避免截断边界泄漏半截密钥。)
func sanitizeNetError(err error, proxyURL string) string {
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		err = ue.Err
	}
	msg := err.Error()
	if proxyURL != "" {
		msg = ScrubProxyURL(msg, proxyURL)
	}
	return clipUTF8(msg, maxErrorSummary)
}

// clipUTF8 drops invalid UTF-8 sequences and truncates by rune count so PostgreSQL never sees SQLSTATE 22021
// (清理非法 UTF-8 并按字符数截断，避免中文字符从中间切坏导致 PostgreSQL 报 22021)
func clipUTF8(s string, limit int) string {
	s = strings.TrimSpace(strings.ToValidUTF8(s, ""))
	runes := []rune(s)
	if len(runes) > limit {
		return string(runes[:limit])
	}
	return s
}
