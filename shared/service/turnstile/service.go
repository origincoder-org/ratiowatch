package turnstile

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
	"github.com/zeromicro/go-zero/core/logx"
)

const (
	defaultVerifyEndpoint = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	defaultTimeout        = 5 * time.Second
	maxTokenBytes         = 4096
	maxResponseBytes      = 64 << 10 // 64 KiB cap on siteverify response bodies (验签响应体上限 64 KiB)
	userAgent             = "RatioWatchBot/1.0"
)

// Deps holds explicit dependencies for constructing a turnstile Service (turnstile 服务的显式依赖)
type Deps struct {
	Settings   *models.Store
	Snapshot   func() *models.Snapshot // Optional snapshot reader override; defaults to Settings.Now (可选快照读取覆盖，默认走 Settings.Now)
	Endpoint   string                  // Optional siteverify URL override for tests (可选验签地址覆盖，供测试使用)
	HTTPClient *http.Client            // Optional direct HTTP client override for tests (可选直连 HTTP 客户端覆盖，供测试使用)
	Timeout    time.Duration           // Optional per-request timeout; defaults to 5s (可选单次验签超时，默认 5 秒)
	Now        func() time.Time
}

// Service verifies Cloudflare Turnstile tokens against the siteverify API with fail-closed semantics
// and live hot-reload from Settings.Now().
// (调用 Cloudflare siteverify 接口校验人机验证令牌的服务：实时读取 Settings.Now()，所有异常与半配置一律走拒绝侧。)
type Service struct {
	settings   *models.Store
	snapshotFn func() *models.Snapshot
	endpoint   string
	httpClient *http.Client
	proxyPool  *probe.ProxyTransportPool
	timeout    time.Duration
	now        func() time.Time
}

type siteverifyRequest struct {
	Secret   string `json:"secret"`
	Response string `json:"response"`
	RemoteIP string `json:"remoteip,omitempty"`
}

type siteverifyMetadata struct {
	ResultWithTestingKey bool `json:"result_with_testing_key"`
}

type siteverifyResponse struct {
	Success    bool               `json:"success"`
	Hostname   string             `json:"hostname"`
	Action     string             `json:"action"`
	ErrorCodes []string           `json:"error-codes"`
	Metadata   siteverifyMetadata `json:"metadata"`
}

var errRedirectForbidden = errors.New("turnstile redirects are forbidden")

func forbidRedirect(_ *http.Request, _ []*http.Request) error {
	return errRedirectForbidden
}

// New constructs a turnstile Service from explicit dependencies (用显式依赖构造 Turnstile 验签服务)
func New(deps Deps) *Service {
	timeout := deps.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	endpoint := strings.TrimSpace(deps.Endpoint)
	if endpoint == "" {
		endpoint = defaultVerifyEndpoint
	}
	nowFn := deps.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	httpClient := deps.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout:       timeout,
			CheckRedirect: forbidRedirect,
			Transport: &http.Transport{
				Proxy:                 nil, // Keep proxy routing explicit via UseProxy + ProxyTransportPool (禁止隐式混用环境代理)
				DialContext:           (&net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}).DialContext,
				ForceAttemptHTTP2:     true,
				MaxIdleConns:          16,
				IdleConnTimeout:       60 * time.Second,
				TLSHandshakeTimeout:   timeout,
				ExpectContinueTimeout: time.Second,
			},
		}
	}

	return &Service{
		settings:   deps.Settings,
		snapshotFn: deps.Snapshot,
		endpoint:   endpoint,
		httpClient: httpClient,
		proxyPool:  probe.NewProxyTransportPool(&net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}),
		timeout:    timeout,
		now:        nowFn,
	}
}

// Close releases idle connections held by the proxy transport pool (关闭代理连接池中的空闲连接)
func (s *Service) Close() {
	if s.proxyPool != nil {
		s.proxyPool.Close()
	}
}

func (s *Service) currentSnapshot() *models.Snapshot {
	if s == nil {
		return nil
	}
	if s.snapshotFn != nil {
		return s.snapshotFn()
	}
	if s.settings != nil {
		return s.settings.Now()
	}
	return nil
}

// PublicStatus reads a single live snapshot and returns whether Turnstile is active alongside its
// public site_key (empty when disabled or misconfigured), preventing torn reads across hot reloads.
// (单次快照一致读取 Turnstile 启用态与公开 site_key，防止热重载瞬间读到撕裂状态，绝不暴露私钥。)
func (s *Service) PublicStatus() (enabled bool, siteKey string) {
	snap := s.currentSnapshot()
	if snap == nil {
		return false, ""
	}
	ts := snap.Turnstile()
	if !ts.Enabled {
		return false, ""
	}
	if ts.Misconfigured {
		return true, ""
	}
	return true, ts.SiteKey
}

// Enabled reports whether Turnstile protection is active (including fail-closed misconfigured state)
// (返回 Turnstile 防护是否处于启用状态，半配置走拒绝侧时同样为 true)
func (s *Service) Enabled() bool {
	enabled, _ := s.PublicStatus()
	return enabled
}

// PublicSiteKey returns the public site key only when Turnstile is enabled and properly configured
// (仅在 Turnstile 正常启用且未误配时返回公开 site_key，绝不暴露 secret_key)
func (s *Service) PublicSiteKey() string {
	_, siteKey := s.PublicStatus()
	return siteKey
}

// Verify validates a Turnstile token for expectedAction ("register" / "login") and optional remoteIP.
// A single live snapshot is loaded once per call so Turnstile, PublicURL, and Proxy stay consistent
// across concurrent hot reloads. When disabled it returns nil; any misconfiguration, malformed token,
// network error, non-200 status, invalid JSON, unsuccessful verdict, or action/hostname mismatch fails
// closed with bizerr.CaptchaFailed.
// (单次验签只读取一次 Settings.Now()，同步获取 Turnstile、PublicURL 与 Proxy 防止热切换撕裂；未启用时直接放行，空令牌返回 CaptchaRequired，其余异常一律走拒绝侧返回 CaptchaFailed。)
func (s *Service) Verify(ctx context.Context, token, remoteIP, expectedAction string) error {
	snap := s.currentSnapshot()
	if snap == nil {
		return nil
	}
	ts := snap.Turnstile()
	if !ts.Enabled {
		return nil
	}
	action := strings.TrimSpace(expectedAction)
	if ts.Misconfigured || strings.TrimSpace(ts.SecretKey) == "" {
		logx.WithContext(ctx).Errorf("turnstile verify rejected action=%s reason=misconfigured", action)
		return fmt.Errorf("%w: turnstile misconfigured", bizerr.CaptchaFailed)
	}

	tok := strings.TrimSpace(token)
	if tok == "" {
		return fmt.Errorf("%w: missing turnstile token", bizerr.CaptchaRequired)
	}
	if !isValidToken(tok) {
		return fmt.Errorf("%w: malformed turnstile token", bizerr.CaptchaFailed)
	}

	expectedHost := extractHostname(snap.PublicURL())
	proxyCfg := snap.Proxy()

	payload := siteverifyRequest{
		Secret:   ts.SecretKey,
		Response: tok,
		RemoteIP: strings.TrimSpace(remoteIP),
	}
	rawReq, err := sonic.ConfigStd.Marshal(payload)
	if err != nil {
		logx.WithContext(ctx).Errorf("turnstile verify marshal failed action=%s", action)
		return fmt.Errorf("%w: marshal request failed", bizerr.CaptchaFailed)
	}

	reqCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, s.endpoint, bytes.NewReader(rawReq))
	if err != nil {
		logx.WithContext(ctx).Errorf("turnstile verify build request failed action=%s", action)
		return fmt.Errorf("%w: build request failed", bizerr.CaptchaFailed)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)

	useProxy := ts.UseProxy && proxyCfg.Configured()
	var client http.Client
	if useProxy {
		tr, trErr := s.proxyPool.Transport(proxyCfg.URL)
		if trErr != nil {
			logx.WithContext(ctx).Errorf("turnstile verify proxy unavailable action=%s", action)
			return fmt.Errorf("%w: outbound proxy unavailable", bizerr.CaptchaFailed)
		}
		client = http.Client{
			Transport:     tr,
			Timeout:       s.timeout,
			CheckRedirect: forbidRedirect,
		}
	} else {
		client = *s.httpClient
		client.Timeout = s.timeout
		client.CheckRedirect = forbidRedirect
	}

	start := s.now()
	resp, err := client.Do(req)
	durationMs := s.now().Sub(start).Milliseconds()
	if err != nil {
		safeErr := scrubSensitive(err.Error(), ts.SecretKey, tok)
		if useProxy {
			safeErr = probe.ScrubProxyURL(safeErr, proxyCfg.URL)
		}
		logx.WithContext(ctx).Errorf("turnstile verify request failed action=%s duration_ms=%d err=%s", action, durationMs, safeErr)
		return fmt.Errorf("%w: siteverify request failed", bizerr.CaptchaFailed)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		logx.WithContext(ctx).Errorf("turnstile verify unexpected status action=%s status=%d duration_ms=%d", action, resp.StatusCode, durationMs)
		return fmt.Errorf("%w: siteverify status %d", bizerr.CaptchaFailed, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		safeErr := scrubSensitive(err.Error(), ts.SecretKey, tok)
		if useProxy {
			safeErr = probe.ScrubProxyURL(safeErr, proxyCfg.URL)
		}
		logx.WithContext(ctx).Errorf("turnstile verify read body failed action=%s duration_ms=%d err=%s", action, durationMs, safeErr)
		return fmt.Errorf("%w: read siteverify response failed", bizerr.CaptchaFailed)
	}
	if len(body) > maxResponseBytes {
		logx.WithContext(ctx).Errorf("turnstile verify response too large action=%s duration_ms=%d", action, durationMs)
		return fmt.Errorf("%w: siteverify response exceeds limit", bizerr.CaptchaFailed)
	}

	var parsed siteverifyResponse
	if err := sonic.ConfigStd.Unmarshal(body, &parsed); err != nil {
		logx.WithContext(ctx).Errorf("turnstile verify decode failed action=%s duration_ms=%d", action, durationMs)
		return fmt.Errorf("%w: decode siteverify response failed", bizerr.CaptchaFailed)
	}

	errCodes := strings.Join(parsed.ErrorCodes, ",")
	if !parsed.Success {
		logx.WithContext(ctx).Infof("turnstile verify rejected action=%s error_codes=%s duration_ms=%d", action, errCodes, durationMs)
		return fmt.Errorf("%w: siteverify rejected", bizerr.CaptchaFailed)
	}

	respAction := strings.TrimSpace(parsed.Action)
	if action != "" {
		// Enforce action match to prevent cross-endpoint token replay; Cloudflare's official dummy testing keys
		// omit action and mark metadata.result_with_testing_key=true (校对 action 防跨接口重放；仅放行 Cloudflare 官方测试密钥的空 action 标记)
		if respAction == "" {
			if !parsed.Metadata.ResultWithTestingKey {
				logx.WithContext(ctx).Infof("turnstile verify rejected action=%s reason=missing_action error_codes=%s duration_ms=%d", action, errCodes, durationMs)
				return fmt.Errorf("%w: turnstile action missing", bizerr.CaptchaFailed)
			}
		} else if !strings.EqualFold(respAction, action) {
			logx.WithContext(ctx).Infof("turnstile verify rejected action=%s reason=action_mismatch error_codes=%s duration_ms=%d", action, errCodes, durationMs)
			return fmt.Errorf("%w: turnstile action mismatch", bizerr.CaptchaFailed)
		}
	}

	if expectedHost != "" {
		respHost := strings.TrimSpace(parsed.Hostname)
		if respHost == "" || !strings.EqualFold(respHost, expectedHost) {
			logx.WithContext(ctx).Infof("turnstile verify rejected action=%s reason=hostname_mismatch error_codes=%s duration_ms=%d", action, errCodes, durationMs)
			return fmt.Errorf("%w: turnstile hostname mismatch", bizerr.CaptchaFailed)
		}
	}

	logx.WithContext(ctx).Infof("turnstile verify passed action=%s error_codes=%s duration_ms=%d", action, errCodes, durationMs)
	return nil
}

func isValidToken(tok string) bool {
	if tok == "" || len(tok) > maxTokenBytes {
		return false
	}
	for _, r := range tok {
		if r <= 0x20 || r == 0x7f || unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

func extractHostname(rawURL string) string {
	v := strings.TrimSpace(rawURL)
	if v == "" {
		return ""
	}
	u, err := url.Parse(v)
	if err != nil || u == nil {
		return ""
	}
	return strings.TrimSpace(u.Hostname())
}

func scrubSensitive(msg, secretKey, token string) string {
	if secretKey != "" {
		msg = strings.ReplaceAll(msg, secretKey, "[redacted]")
	}
	if token != "" {
		msg = strings.ReplaceAll(msg, token, "[redacted]")
	}
	return msg
}
