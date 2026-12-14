package notifier

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/cryptox"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
	"github.com/zeromicro/go-zero/core/logx"
)

const (
	defaultSendTimeout       = 10 * time.Second
	defaultTelegramBase      = "https://api.telegram.org"
	telegramParseModeHTML    = "HTML"
	maxProviderBodyBytes     = 64 * 1024
	maxSafeErrSummaryLen     = 240
	userAgent                = "RatioWatchBot/1.0"
	ratioChangedTitle        = "[倍率监控服务 RatioWatch] 分组倍率发生变动"
	ratioChangedUpTitle      = "[倍率监控服务 RatioWatch] 分组倍率上涨提醒"
	ratioChangedDownTitle    = "[倍率监控服务 RatioWatch] 分组倍率下调提醒"
	thresholdExceededTitle   = "[倍率监控服务 RatioWatch] 分组倍率超过设定上限"
	groupRenamedTitle        = "[倍率监控服务 RatioWatch] 已关注分组名称已同步变更"
	groupMissingSub2Title    = "[倍率监控服务 RatioWatch] 已关注分组已被站长下架"
	groupMissingNewTitle     = "[倍率监控服务 RatioWatch] 已关注分组下架或改名"
	siteErrorTitle           = "[倍率监控服务 RatioWatch] 站点探测连续失败"
	testAlertTitle           = "[倍率监控服务 RatioWatch] 报警渠道连通性测试成功"
	aggregatedAlertsTitle    = "[倍率监控服务 RatioWatch] 站点单轮告警汇总"
	ratioChangedTitleEn      = "[RatioWatch] Group Ratio Changed"
	ratioChangedUpTitleEn    = "[RatioWatch] Group Ratio Increased"
	ratioChangedDownTitleEn  = "[RatioWatch] Group Ratio Decreased"
	thresholdExceededTitleEn = "[RatioWatch] Group Ratio Exceeded Threshold"
	groupRenamedTitleEn      = "[RatioWatch] Followed Group Renamed"
	groupMissingSub2TitleEn  = "[RatioWatch] Followed Group Delisted"
	groupMissingNewTitleEn   = "[RatioWatch] Followed Group Missing or Renamed"
	siteErrorTitleEn         = "[RatioWatch] Site Probe Failed Consecutively"
	testAlertTitleEn         = "[RatioWatch] Alert Channel Test Succeeded"
	aggregatedAlertsTitleEn  = "[RatioWatch] Site Alert Summary"
)

// DeliveryError wraps a sanitized outbound notification error with transient retry classification
// (包装脱敏后的告警外发错误，并标记是否属于网络超时或 429/5xx 等可退避重试的瞬时失败)
type DeliveryError struct {
	Message   string
	Retryable bool
}

func (e *DeliveryError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// IsRetryableDeliveryError reports whether err represents a transient outbound delivery failure
// (network/timeout, HTTP 429/5xx, or provider temporary throttle) safe to retry with backoff.
// (判断外发错误是否属于网络超时、HTTP 429/5xx 或通道临时限流等瞬时失败，决定是否进行退避重试。)
func IsRetryableDeliveryError(err error) bool {
	if err == nil {
		return false
	}
	var de *DeliveryError
	if errors.As(err, &de) {
		return de.Retryable
	}
	return false
}

func isRetryableHTTPStatus(status int) bool {
	return status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
}

// ProxySettingsProvider supplies the latest decrypted global outbound proxy settings snapshot
// (提供最新全局出站代理运行参数的回调，与 probe 共用签名)
type ProxySettingsProvider = probe.ProxySettingsProvider

// CandidateSummary describes one newly seen group included in a group_missing alert
// (分组消失告警附带的单个同期候选分组)
type CandidateSummary struct {
	Name        string
	RatioMicros int64
}

// AlertPayloadItem bundles one persisted alert event with its optional missing-group candidates
// for single-event, aggregated, and generic JSON Webhook outbound payloads.
// (单条告警事件及可选分组消失候选摘要，供单发、同轮聚合与通用 JSON Webhook 外发复用。)
type AlertPayloadItem struct {
	Event      models.AlertEvents
	Candidates []CandidateSummary
}

// deliveryEnvelope carries both rendered text/title and structured metadata through deliver()
// so text-based bots and structured JSON webhooks share one dispatch pipeline.
// (统一封装渲染后的标题正文与结构化事件元数据，使文本类机器人与结构化 JSON Webhook 共用一条外发管线。)
type deliveryEnvelope struct {
	Event      string
	Lang       domain.ResponseLanguage
	DeliveryID string
	Title      string
	Body       string
	Site       *models.MonitoredSites
	Items      []AlertPayloadItem
}

// Option customizes a notifier Service (notifier 服务构造选项)
type Option func(*Service)

// WithProxyProvider injects a global outbound proxy settings reader
// (注入全局出站代理配置读取函数)
func WithProxyProvider(provider ProxySettingsProvider) Option {
	return func(s *Service) {
		s.proxyProvider = provider
	}
}

// WithHTTPClientForTest overrides the direct HTTP client and permits local test URLs in unit/integration tests
// (仅供测试注入直连 httptest 客户端并允许本地测试地址，绝不暴露给运行配置)
func WithHTTPClientForTest(client *http.Client) Option {
	return func(s *Service) {
		if client != nil {
			s.httpClient = client
		}
		s.allowInsecureTest = true
	}
}

// WithTelegramBaseURLForTest overrides the Telegram Bot API base URL for httptest-based verification
// (仅供测试替换 Telegram Bot API 基础地址)
func WithTelegramBaseURLForTest(baseURL string) Option {
	return func(s *Service) {
		if baseURL != "" {
			s.telegramBaseURL = strings.TrimRight(baseURL, "/")
			s.allowInsecureTest = true
		}
	}
}

// ShouldUseProxy determines whether outbound notifications for kind route through the global proxy.
// Telegram follows ForTelegram || ForAllNotify; WeCom, DingTalk, Feishu, and Generic Webhook stay direct unless ForAllNotify is on.
// (按渠道类型与全局代理开关判定告警外发是否走代理：Telegram 跟随 ForTelegram||ForAllNotify，企微、钉钉、飞书与通用 Webhook 默认直连仅在 ForAllNotify 开启时走代理。)
func ShouldUseProxy(kind domain.ChannelKind, cfg probe.ProxySettings) bool {
	if !cfg.Configured() {
		return false
	}
	switch kind {
	case domain.ChannelKindTelegram:
		return cfg.ForTelegram || cfg.ForAllNotify
	case domain.ChannelKindWecom, domain.ChannelKindDingTalk, domain.ChannelKindFeishu, domain.ChannelKindWebhook:
		return cfg.ForAllNotify
	default:
		return false
	}
}

// Service manages alert channel credentials and outbound delivery to WeCom, DingTalk, Telegram, Feishu, and Generic JSON Webhook
// (管理报警渠道凭据加解密并向企微、钉钉、Telegram、飞书与通用 JSON Webhook 投递告警的服务)
type Service struct {
	keyring           *cryptox.Keyring
	httpClient        *http.Client
	proxyProvider     ProxySettingsProvider
	proxyPool         *probe.ProxyTransportPool
	telegramBaseURL   string
	allowInsecureTest bool
	timeout           time.Duration
	now               func() time.Time
}

// New constructs a notifier Service backed by keyring (用密钥环构造报警通知服务)
func New(keyring *cryptox.Keyring, opts ...Option) *Service {
	s := &Service{
		keyring:         keyring,
		proxyPool:       probe.NewProxyTransportPool(&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}),
		telegramBaseURL: defaultTelegramBase,
		timeout:         defaultSendTimeout,
		now:             time.Now,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	if s.httpClient == nil {
		s.httpClient = &http.Client{
			Timeout:       s.timeout,
			CheckRedirect: forbidWebhookRedirect,
			Transport: &http.Transport{
				Proxy:               nil, // Prevent proxy bypass of SSRF checks on direct channel paths (直连路径禁止环境代理绕过 SSRF 校验)
				DialContext:         probe.SafeDialContext(&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}),
				ForceAttemptHTTP2:   true,
				MaxIdleConns:        16,
				IdleConnTimeout:     60 * time.Second,
				TLSHandshakeTimeout: 10 * time.Second,
			},
		}
	}
	return s
}

// Close closes idle connections on the cached proxy transport pool (关闭代理传输连接池的空闲连接)
func (s *Service) Close() {
	if s.proxyPool != nil {
		s.proxyPool.Close()
	}
}

func (s *Service) proxySettings() probe.ProxySettings {
	if s.proxyProvider == nil {
		return probe.ProxySettings{}
	}
	return s.proxyProvider()
}

// SendAlert decrypts the channel's credentials, renders the Chinese alert template, and delivers it
// (解密渠道凭据、按中文告警模板渲染并外发通知)
func (s *Service) SendAlert(ctx context.Context, ch models.AlertChannels, site models.MonitoredSites, event models.AlertEvents, candidates []CandidateSummary) error {
	return s.SendAlertWithLang(ctx, ch, site, event, candidates, domain.ResponseChinese)
}

// SendAlertWithLang decrypts the channel's credentials, renders the localized alert template for lang, and delivers it
// (解密渠道凭据、按用户通知语言渲染结构化模板并外发通知)
func (s *Service) SendAlertWithLang(
	ctx context.Context,
	ch models.AlertChannels,
	site models.MonitoredSites,
	event models.AlertEvents,
	candidates []CandidateSummary,
	lang domain.ResponseLanguage,
) error {
	cfg, err := s.OpenConfig(ch.Id, ch.Kind, ch.ConfigCipher)
	if err != nil {
		return fmt.Errorf("decrypt channel credentials failed")
	}

	normLang := domain.NormalizeResponseLanguage(string(lang))
	zeroToNonZeroText := normLang.Pick("0× → 非0×", "0× → non-0×")

	var title, body string
	switch event.Kind {
	case domain.AlertKindRatioChanged:
		dir := domain.DeltaDirection(event.BaselineRatioMicros, event.TodayRatioMicros)
		switch dir {
		case domain.DeltaDirectionUp:
			title = normLang.Pick(ratioChangedUpTitle, ratioChangedUpTitleEn)
		case domain.DeltaDirectionDown:
			title = normLang.Pick(ratioChangedDownTitle, ratioChangedDownTitleEn)
		default:
			title = normLang.Pick(ratioChangedTitle, ratioChangedTitleEn)
		}
		deltaText := ""
		if event.BaselineRatioMicros == 0 && event.TodayRatioMicros > 0 {
			deltaText = zeroToNonZeroText
		}
		body, err = RenderRatioChangedLang(normLang, RatioChangedData{
			SiteHost:             site.Host,
			SiteRemark:           site.Remark,
			Protocol:             site.Protocol.String(),
			GroupName:            event.GroupName,
			PreviousName:         event.PreviousName,
			HasYesterdayBaseline: event.HasYesterdayBaseline,
			BaselineMicros:       event.BaselineRatioMicros,
			TodayMicros:          event.TodayRatioMicros,
			DeltaBps:             event.DeltaBps,
			DeltaText:            deltaText,
			DirectionLabel:       DirectionLabel(normLang, dir),
			IsUp:                 dir == domain.DeltaDirectionUp,
			IsDown:               dir == domain.DeltaDirectionDown,
			NotificationTime:     event.TriggeredAt,
		})

	case domain.AlertKindThresholdExceeded:
		title = normLang.Pick(thresholdExceededTitle, thresholdExceededTitleEn)
		thresholdMicros := int64(0)
		if event.ThresholdRatioMicros != nil {
			thresholdMicros = *event.ThresholdRatioMicros
		}
		exceedMicros := event.TodayRatioMicros - thresholdMicros
		if exceedMicros < 0 {
			exceedMicros = 0
		}
		dir := domain.DeltaDirection(event.BaselineRatioMicros, event.TodayRatioMicros)
		deltaText := ""
		if event.BaselineRatioMicros == 0 && event.TodayRatioMicros > 0 {
			deltaText = zeroToNonZeroText
		}
		body, err = RenderThresholdExceededLang(normLang, ThresholdExceededData{
			SiteHost:             site.Host,
			SiteRemark:           site.Remark,
			Protocol:             site.Protocol.String(),
			GroupName:            event.GroupName,
			PreviousName:         event.PreviousName,
			HasYesterdayBaseline: event.HasYesterdayBaseline,
			BaselineMicros:       event.BaselineRatioMicros,
			TodayMicros:          event.TodayRatioMicros,
			ThresholdMicros:      thresholdMicros,
			ExceedMicros:         exceedMicros,
			DeltaBps:             event.DeltaBps,
			DeltaText:            deltaText,
			DirectionLabel:       DirectionLabel(normLang, dir),
			HasBaselineChange:    event.TodayRatioMicros != event.BaselineRatioMicros,
			NotificationTime:     event.TriggeredAt,
		})

	case domain.AlertKindGroupRenamed:
		title = normLang.Pick(groupRenamedTitle, groupRenamedTitleEn)
		body, err = RenderGroupRenamedLang(normLang, GroupRenamedData{
			SiteHost:         site.Host,
			SiteRemark:       site.Remark,
			Protocol:         site.Protocol.String(),
			PreviousName:     event.PreviousName,
			GroupName:        event.GroupName,
			TodayMicros:      event.TodayRatioMicros,
			NotificationTime: event.TriggeredAt,
		})

	case domain.AlertKindGroupMissing:
		if site.Protocol == domain.SiteProtocolSub2API {
			title = normLang.Pick(groupMissingSub2Title, groupMissingSub2TitleEn)
		} else {
			title = normLang.Pick(groupMissingNewTitle, groupMissingNewTitleEn)
		}
		candData := make([]CandidateData, 0, len(candidates))
		for _, c := range candidates {
			candData = append(candData, CandidateData{
				Name:        c.Name,
				RatioMicros: c.RatioMicros,
			})
		}
		body, err = RenderGroupMissingLang(normLang, GroupMissingData{
			SiteHost:         site.Host,
			SiteRemark:       site.Remark,
			Protocol:         site.Protocol.String(),
			GroupName:        event.GroupName,
			Candidates:       candData,
			NotificationTime: event.TriggeredAt,
		})

	case domain.AlertKindSiteError:
		title = normLang.Pick(siteErrorTitle, siteErrorTitleEn)
		var lastOkAt time.Time
		if site.LastOkAt != nil {
			lastOkAt = *site.LastOkAt
		}
		body, err = RenderSiteErrorLang(normLang, SiteErrorData{
			SiteHost:         site.Host,
			SiteRemark:       site.Remark,
			Protocol:         site.Protocol.String(),
			RatioPath:        site.RatioPath,
			FailStreak:       site.FailStreak,
			LastError:        site.LastError,
			LastOkAt:         lastOkAt,
			NotificationTime: event.TriggeredAt,
		})

	default:
		return fmt.Errorf("unsupported alert kind %d", event.Kind)
	}
	if err != nil {
		return fmt.Errorf("render alert message failed")
	}

	siteCopy := site
	return s.deliver(ctx, ch.Id, ch.Kind, cfg, deliveryEnvelope{
		Event:      event.Kind.String(),
		Lang:       normLang,
		DeliveryID: models.AlertEventDispatchKey(event.Id, ch.Id),
		Title:      title,
		Body:       body,
		Site:       &siteCopy,
		Items: []AlertPayloadItem{
			{
				Event:      event,
				Candidates: candidates,
			},
		},
	})
}

// SendAggregatedAlertsWithLang renders a single localized summary notification for multiple events
// triggered on the same site in one probe round and delivers it in one outbound push.
// (将单站同轮产生的多条告警事件按用户语言渲染为 1 条聚合摘要消息并执行单次外发。)
func (s *Service) SendAggregatedAlertsWithLang(
	ctx context.Context,
	ch models.AlertChannels,
	site models.MonitoredSites,
	items []AlertPayloadItem,
	lang domain.ResponseLanguage,
) error {
	if len(items) == 0 {
		return nil
	}
	if len(items) == 1 {
		return s.SendAlertWithLang(ctx, ch, site, items[0].Event, items[0].Candidates, lang)
	}
	cfg, err := s.OpenConfig(ch.Id, ch.Kind, ch.ConfigCipher)
	if err != nil {
		return fmt.Errorf("decrypt channel credentials failed")
	}

	normLang := domain.NormalizeResponseLanguage(string(lang))
	zeroToNonZeroText := normLang.Pick("0× → 非0×", "0× → non-0×")

	tmplItems := make([]AggregatedAlertItem, 0, len(items))
	var notifyTime time.Time
	for _, item := range items {
		ev := item.Event
		if notifyTime.IsZero() || ev.TriggeredAt.After(notifyTime) {
			notifyTime = ev.TriggeredAt
		}
		dir := domain.DeltaDirection(ev.BaselineRatioMicros, ev.TodayRatioMicros)
		deltaText := ""
		if ev.BaselineRatioMicros == 0 && ev.TodayRatioMicros > 0 {
			deltaText = zeroToNonZeroText
		}
		thresholdMicros := int64(0)
		exceedMicros := int64(0)
		if ev.ThresholdRatioMicros != nil {
			thresholdMicros = *ev.ThresholdRatioMicros
			if ev.TodayRatioMicros > thresholdMicros {
				exceedMicros = ev.TodayRatioMicros - thresholdMicros
			}
		}
		candHint := ""
		if len(item.Candidates) > 0 {
			limit := len(item.Candidates)
			if limit > 3 {
				limit = 3
			}
			names := make([]string, 0, limit)
			for _, c := range item.Candidates[:limit] {
				names = append(names, c.Name)
			}
			candHint = strings.Join(names, normLang.Pick("、", ", "))
		}
		tmplItems = append(tmplItems, AggregatedAlertItem{
			Kind:            ev.Kind.String(),
			GroupName:       ev.GroupName,
			PreviousName:    ev.PreviousName,
			BaselineMicros:  ev.BaselineRatioMicros,
			TodayMicros:     ev.TodayRatioMicros,
			ThresholdMicros: thresholdMicros,
			ExceedMicros:    exceedMicros,
			DeltaBps:        ev.DeltaBps,
			DeltaText:       deltaText,
			IsUp:            dir == domain.DeltaDirectionUp,
			IsDown:          dir == domain.DeltaDirectionDown,
			CandidateHint:   candHint,
		})
	}
	if notifyTime.IsZero() {
		notifyTime = s.now()
	}

	title := normLang.Pick(aggregatedAlertsTitle, aggregatedAlertsTitleEn)
	body, err := RenderAggregatedAlertsLang(normLang, AggregatedAlertData{
		SiteHost:         site.Host,
		SiteRemark:       site.Remark,
		Protocol:         site.Protocol.String(),
		Items:            tmplItems,
		NotificationTime: notifyTime,
	})
	if err != nil {
		return fmt.Errorf("render aggregated alert message failed")
	}

	siteCopy := site
	return s.deliver(ctx, ch.Id, ch.Kind, cfg, deliveryEnvelope{
		Event:      "aggregated",
		Lang:       normLang,
		DeliveryID: models.AlertEventDispatchKey(items[0].Event.Id, ch.Id),
		Title:      title,
		Body:       body,
		Site:       &siteCopy,
		Items:      items,
	})
}

// SendTest renders alert_test.tmpl in Chinese and dispatches a live test notification using cfg
// (渲染中文测试模板并向目标渠道发送一条实时测试告警)
func (s *Service) SendTest(ctx context.Context, ch models.AlertChannels, cfg Config) error {
	return s.SendTestWithLang(ctx, ch, cfg, domain.ResponseChinese)
}

// SendTestWithLang renders the localized test template for lang and dispatches a live test notification
// (按指定通知语言渲染测试模板并向目标渠道发送实时测试告警)
func (s *Service) SendTestWithLang(ctx context.Context, ch models.AlertChannels, cfg Config, lang domain.ResponseLanguage) error {
	normLang := domain.NormalizeResponseLanguage(string(lang))
	now := s.now()
	body, err := RenderTestAlertLang(normLang, TestAlertData{
		ChannelName:      ch.Name,
		ChannelKindLabel: ChannelKindLabel(normLang, ch.Kind),
		NotificationTime: now,
	})
	if err != nil {
		return fmt.Errorf("render test alert failed")
	}
	return s.deliver(ctx, ch.Id, ch.Kind, cfg, deliveryEnvelope{
		Event:      "test",
		Lang:       normLang,
		DeliveryID: models.ChannelTestDispatchKey(strconv.FormatInt(now.UnixNano(), 10), ch.Id),
		Title:      normLang.Pick(testAlertTitle, testAlertTitleEn),
		Body:       body,
	})
}

// deliver wraps outbound provider HTTP calls with recover and timeout, scrubbing channel and proxy secrets from all errors
// (带超时与 recover 保护执行外发请求，并彻底过滤所有错误里的渠道凭据与代理地址)
func (s *Service) deliver(ctx context.Context, channelID string, kind domain.ChannelKind, cfg Config, env deliveryEnvelope) (retErr error) {
	defer func() {
		if p := recover(); p != nil {
			logx.WithContext(ctx).Errorf("notifier send panic channel=%s kind=%s: %v", channelID, kind, p)
			retErr = fmt.Errorf("outbound send panic")
		}
	}()

	sendCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	proxyCfg := s.proxySettings()
	useProxy := ShouldUseProxy(kind, proxyCfg)

	start := s.now()
	logx.WithContext(ctx).Infof("notifier sending channel=%s kind=%s event=%s lang=%s via_proxy=%v", channelID, kind, env.Event, env.Lang, useProxy)

	var err error
	switch kind {
	case domain.ChannelKindWecom:
		err = s.sendWecom(sendCtx, cfg, env.Body, useProxy, proxyCfg.URL)
	case domain.ChannelKindDingTalk:
		err = s.sendDingTalk(sendCtx, cfg, env.Title, FormatForDingTalk(env.Body), useProxy, proxyCfg.URL)
	case domain.ChannelKindTelegram:
		err = s.sendTelegram(sendCtx, cfg, FormatForTelegram(env.Body), useProxy, proxyCfg.URL)
	case domain.ChannelKindFeishu:
		err = s.sendFeishu(sendCtx, cfg, env, useProxy, proxyCfg.URL)
	case domain.ChannelKindWebhook:
		err = s.sendWebhook(sendCtx, cfg, env, useProxy, proxyCfg.URL)
	default:
		err = fmt.Errorf("unsupported channel kind %d", kind)
	}

	elapsed := s.now().Sub(start)
	if err != nil {
		retryable := IsRetryableDeliveryError(err)
		safe := scrubSecrets(err.Error(), cfg, proxyCfg.URL)
		logx.WithContext(ctx).Errorf("notifier send failed channel=%s kind=%s via_proxy=%v retryable=%v elapsed=%s err=%s", channelID, kind, useProxy, retryable, elapsed, safe)
		return &DeliveryError{
			Message:   safe,
			Retryable: retryable,
		}
	}
	logx.WithContext(ctx).Infof("notifier send ok channel=%s kind=%s via_proxy=%v elapsed=%s", channelID, kind, useProxy, elapsed)
	return nil
}

type wecomPayload struct {
	MsgType  string `json:"msgtype"`
	Markdown struct {
		Content string `json:"content"`
	} `json:"markdown"`
}

type webhookResp struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
}

func (s *Service) sendWecom(ctx context.Context, cfg Config, content string, useProxy bool, proxyURL string) error {
	payload := wecomPayload{MsgType: "markdown"}
	payload.Markdown.Content = content
	respBody, status, err := s.postJSON(ctx, cfg.WebhookURL, payload, useProxy, proxyURL)
	if err != nil {
		return err
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return &DeliveryError{
			Message:   fmt.Sprintf("wecom http %d", status),
			Retryable: isRetryableHTTPStatus(status),
		}
	}
	var parsed webhookResp
	if err := sonic.ConfigStd.Unmarshal(respBody, &parsed); err == nil && parsed.ErrCode != 0 {
		// WeCom -1 (system busy) and 45009 (rate limit) are transient (企微 -1 系统繁忙与 45009 限频可重试)
		return &DeliveryError{
			Message:   fmt.Sprintf("wecom errcode=%d errmsg=%s", parsed.ErrCode, strings.TrimSpace(parsed.ErrMsg)),
			Retryable: parsed.ErrCode == -1 || parsed.ErrCode == 45009,
		}
	}
	return nil
}

type dingTalkPayload struct {
	MsgType  string `json:"msgtype"`
	Markdown struct {
		Title string `json:"title"`
		Text  string `json:"text"`
	} `json:"markdown"`
}

// SignDingTalk computes the DingTalk webhook timestamp (milliseconds) and Base64 HMAC-SHA256 signature
// (按钉钉机器人加签规范计算毫秒时间戳与 Base64 编码的 HMAC-SHA256 签名)
func SignDingTalk(secret string, now time.Time) (timestamp string, sign string) {
	timestamp = strconv.FormatInt(now.UnixMilli(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestamp + "\n" + secret))
	sign = base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return timestamp, sign
}

func (s *Service) sendDingTalk(ctx context.Context, cfg Config, title, content string, useProxy bool, proxyURL string) error {
	targetURL := cfg.WebhookURL
	if cfg.Secret != "" {
		parsed, err := url.Parse(targetURL)
		if err != nil {
			return fmt.Errorf("invalid dingtalk webhook")
		}
		ts, sign := SignDingTalk(cfg.Secret, s.now())
		q := parsed.Query()
		q.Set("timestamp", ts)
		q.Set("sign", sign)
		parsed.RawQuery = q.Encode()
		targetURL = parsed.String()
	}

	payload := dingTalkPayload{MsgType: "markdown"}
	payload.Markdown.Title = title
	payload.Markdown.Text = content
	respBody, status, err := s.postJSON(ctx, targetURL, payload, useProxy, proxyURL)
	if err != nil {
		return err
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return &DeliveryError{
			Message:   fmt.Sprintf("dingtalk http %d", status),
			Retryable: isRetryableHTTPStatus(status),
		}
	}
	var parsed webhookResp
	if err := sonic.ConfigStd.Unmarshal(respBody, &parsed); err == nil && parsed.ErrCode != 0 {
		// DingTalk -1 (system busy) and 130101 (rate limit) are transient (钉钉 -1 系统繁忙与 130101 限频可重试)
		return &DeliveryError{
			Message:   fmt.Sprintf("dingtalk errcode=%d errmsg=%s", parsed.ErrCode, strings.TrimSpace(parsed.ErrMsg)),
			Retryable: parsed.ErrCode == -1 || parsed.ErrCode == 130101,
		}
	}
	return nil
}

type telegramPayload struct {
	ChatID    string `json:"chat_id"`
	Text      string `json:"text"`
	ParseMode string `json:"parse_mode,omitempty"`
}

type telegramResp struct {
	OK          bool   `json:"ok"`
	ErrorCode   int    `json:"error_code"`
	Description string `json:"description"`
}

func (s *Service) sendTelegram(ctx context.Context, cfg Config, content string, useProxy bool, proxyURL string) error {
	targetURL := s.telegramBaseURL + "/bot" + cfg.BotToken + "/sendMessage"
	payload := telegramPayload{
		ChatID:    cfg.ChatID,
		Text:      content,
		ParseMode: telegramParseModeHTML,
	}
	respBody, status, err := s.postJSON(ctx, targetURL, payload, useProxy, proxyURL)
	if err != nil {
		return err
	}
	var parsed telegramResp
	if uErr := sonic.ConfigStd.Unmarshal(respBody, &parsed); uErr == nil {
		if !parsed.OK {
			code := parsed.ErrorCode
			if code == 0 {
				code = status
			}
			return &DeliveryError{
				Message:   fmt.Sprintf("telegram code=%d desc=%s", code, strings.TrimSpace(parsed.Description)),
				Retryable: isRetryableHTTPStatus(code),
			}
		}
		return nil
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return &DeliveryError{
			Message:   fmt.Sprintf("telegram http %d", status),
			Retryable: isRetryableHTTPStatus(status),
		}
	}
	return nil
}

const webhookSchemaVersion = 1

type feishuPayload struct {
	Timestamp string     `json:"timestamp,omitempty"` // 签名秒级时间戳字符串（配置加签密钥时填写）
	Sign      string     `json:"sign,omitempty"`      // 飞书 HMAC-SHA256 Base64 签名（配置加签密钥时填写）
	MsgType   string     `json:"msg_type"`            // 飞书消息类型，固定 interactive 交互卡片
	Card      feishuCard `json:"card"`                // 飞书交互卡片主体
}

type feishuCard struct {
	Config   feishuCardConfig    `json:"config"`   // 卡片渲染配置
	Header   feishuCardHeader    `json:"header"`   // 卡片顶部标题栏
	Elements []feishuCardElement `json:"elements"` // 卡片正文元素列表
}

type feishuCardConfig struct {
	WideScreenMode bool `json:"wide_screen_mode"` // 启用宽屏自适应渲染
}

type feishuCardHeader struct {
	Title    feishuPlainText `json:"title"`    // 卡片标题对象
	Template string          `json:"template"` // 标题栏主题色
}

type feishuPlainText struct {
	Tag     string `json:"tag"`     // 文本标签，固定 plain_text
	Content string `json:"content"` // 标题正文
}

type feishuCardElement struct {
	Tag     string `json:"tag"`     // 元素类型，固定 markdown
	Content string `json:"content"` // 剥离企微私有标签后的 Markdown 正文
}

type feishuResp struct {
	Code          *int   `json:"code"`          // 飞书新版响应错误码（0 表示成功）
	Msg           string `json:"msg"`           // 飞书新版响应描述
	StatusCode    *int   `json:"StatusCode"`    // 飞书旧版自定义机器人响应码（0 表示成功）
	StatusMessage string `json:"StatusMessage"` // 飞书旧版响应描述
}

// SignFeishu computes the Feishu custom bot webhook timestamp (Unix seconds) and Base64 HMAC-SHA256 signature.
// Per Feishu specification, "<timestamp>\n<secret>" is used as the HMAC-SHA256 key over an empty payload.
// (按飞书自定义机器人加签规范计算秒级时间戳与 Base64 HMAC-SHA256 签名：以 "<timestamp>\n<secret>" 为密钥对空字节计算摘要。)
func SignFeishu(secret string, now time.Time) (timestamp string, sign string) {
	timestamp = strconv.FormatInt(now.Unix(), 10)
	stringToSign := fmt.Sprintf("%s\n%s", timestamp, secret)
	mac := hmac.New(sha256.New, []byte(stringToSign))
	_, _ = mac.Write([]byte{})
	sign = base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return timestamp, sign
}

func feishuCardTemplate(env deliveryEnvelope) string {
	switch env.Event {
	case "test":
		return "green"
	case domain.AlertKindThresholdExceeded.String(), domain.AlertKindSiteError.String():
		return "red"
	case domain.AlertKindGroupMissing.String(), "aggregated":
		return "orange"
	case domain.AlertKindRatioChanged.String():
		if len(env.Items) == 1 && env.Items[0].Event.TodayRatioMicros > env.Items[0].Event.BaselineRatioMicros {
			return "orange"
		}
		return "blue"
	default:
		return "blue"
	}
}

func isRetryableFeishuCode(code int) bool {
	// Feishu 11232 (bot frequency limit), 9499 (transient server error), and 99991400 (open API throttle) are retryable
	// (飞书 11232 机器人频控、9499 服务端瞬时错误与 99991400 开放平台限流可退避重试)
	switch code {
	case 11232, 9499, 99991400:
		return true
	default:
		return false
	}
}

func (s *Service) sendFeishu(ctx context.Context, cfg Config, env deliveryEnvelope, useProxy bool, proxyURL string) error {
	payload := feishuPayload{
		MsgType: "interactive",
		Card: feishuCard{
			Config: feishuCardConfig{
				WideScreenMode: true,
			},
			Header: feishuCardHeader{
				Title: feishuPlainText{
					Tag:     "plain_text",
					Content: env.Title,
				},
				Template: feishuCardTemplate(env),
			},
			Elements: []feishuCardElement{
				{
					Tag:     "markdown",
					Content: FormatForFeishu(env.Body),
				},
			},
		},
	}
	if cfg.Secret != "" {
		ts, sign := SignFeishu(cfg.Secret, s.now())
		payload.Timestamp = ts
		payload.Sign = sign
	}

	respBody, status, err := s.postJSON(ctx, cfg.WebhookURL, payload, useProxy, proxyURL)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return &DeliveryError{
			Message:   fmt.Sprintf("feishu http %d", status),
			Retryable: isRetryableHTTPStatus(status),
		}
	}

	var parsed feishuResp
	if uErr := sonic.ConfigStd.Unmarshal(respBody, &parsed); uErr != nil {
		return &DeliveryError{
			Message:   "feishu invalid json response",
			Retryable: false,
		}
	}
	// Require explicit code == 0 or legacy StatusCode == 0 so empty JSON {} never falsely passes as success
	// (必须显式返回 code == 0 或旧字段 StatusCode == 0，防止空 JSON 对象 {} 被误判成功)
	if parsed.Code == nil && parsed.StatusCode == nil {
		return &DeliveryError{
			Message:   "feishu response missing code",
			Retryable: false,
		}
	}
	if parsed.Code != nil && *parsed.Code != 0 {
		return &DeliveryError{
			Message:   fmt.Sprintf("feishu code=%d msg=%s", *parsed.Code, strings.TrimSpace(parsed.Msg)),
			Retryable: isRetryableFeishuCode(*parsed.Code),
		}
	}
	if parsed.StatusCode != nil && *parsed.StatusCode != 0 {
		return &DeliveryError{
			Message:   fmt.Sprintf("feishu code=%d msg=%s", *parsed.StatusCode, strings.TrimSpace(parsed.StatusMessage)),
			Retryable: isRetryableFeishuCode(*parsed.StatusCode),
		}
	}
	return nil
}

type webhookPayload struct {
	SchemaVersion int                 `json:"schema_version"` // 协议版本号，固定为 1
	Event         string              `json:"event"`          // 事件类型（ratio_changed / threshold_exceeded / group_missing / group_renamed / site_error / aggregated / test）
	Lang          string              `json:"lang"`           // 推送语言（zh / en）
	SentAt        int64               `json:"sent_at"`        // 外发时间戳（Unix 秒）
	Title         string              `json:"title"`          // 通知标题
	Summary       string              `json:"summary"`        // 剥离企微私有标签后的 Markdown 摘要
	Site          *webhookSitePayload `json:"site,omitempty"` // 所属站点信息（测试消息省略）
	Items         []webhookEventItem  `json:"items"`          // 事件明细数组（测试消息为空数组）
}

type webhookSitePayload struct {
	ID       string `json:"id"`       // 监控站点 ID
	Host     string `json:"host"`     // 站点域名
	Remark   string `json:"remark"`   // 站点备注名
	Protocol string `json:"protocol"` // 站点协议（sub2api / newapi）
}

type webhookEventItem struct {
	EventID              string             `json:"event_id"`                         // 告警事件 ID
	Kind                 string             `json:"kind"`                             // 单条告警事件类型
	GroupKey             string             `json:"group_key"`                        // 分组绑定键
	GroupName            string             `json:"group_name"`                       // 触发时分组名
	PreviousName         string             `json:"previous_name"`                    // 原分组名（改名告警有效）
	BaselineRatioMicros  int64              `json:"baseline_ratio_micros"`            // 对比基线微倍率
	TodayRatioMicros     int64              `json:"today_ratio_micros"`               // 触发时最新微倍率
	ThresholdRatioMicros *int64             `json:"threshold_ratio_micros,omitempty"` // 触发超限告警当时生效的上限微倍率
	DeltaBps             int64              `json:"delta_bps"`                        // 涨跌幅万分比
	TriggeredAt          int64              `json:"triggered_at"`                     // 触发时间戳（Unix 秒）
	Candidates           []webhookCandidate `json:"candidates"`                       // 分组消失时的候选新分组列表
}

type webhookCandidate struct {
	Name        string `json:"name"`         // 候选分组名称
	RatioMicros int64  `json:"ratio_micros"` // 候选分组微倍率
}

// SignWebhook computes the RatioWatch generic JSON Webhook HMAC-SHA256 signature header value
// formatted as "sha256=<hex>" over "<timestamp>.<rawBody>" using secret as the HMAC key.
// (按通用 JSON Webhook 规范计算签名头值：以 secret 对 "<timestamp>.<rawBody>" 做 HMAC-SHA256 并返回 "sha256=<hex>"。)
func SignWebhook(secret, timestamp string, rawBody []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(rawBody)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func (s *Service) sendWebhook(ctx context.Context, cfg Config, env deliveryEnvelope, useProxy bool, proxyURL string) error {
	sentAt := s.now()
	sentUnix := sentAt.Unix()
	timestamp := strconv.FormatInt(sentUnix, 10)
	deliveryID := strings.TrimSpace(env.DeliveryID)
	if deliveryID == "" {
		deliveryID = "delivery:" + strconv.FormatInt(sentAt.UnixNano(), 10)
	}

	var sitePayload *webhookSitePayload
	if env.Site != nil {
		sitePayload = &webhookSitePayload{
			ID:       env.Site.Id,
			Host:     env.Site.Host,
			Remark:   env.Site.Remark,
			Protocol: env.Site.Protocol.String(),
		}
	}

	items := make([]webhookEventItem, 0, len(env.Items))
	for _, item := range env.Items {
		ev := item.Event
		var thresholdPtr *int64
		if ev.ThresholdRatioMicros != nil {
			v := *ev.ThresholdRatioMicros
			thresholdPtr = &v
		}
		var triggeredAt int64
		if !ev.TriggeredAt.IsZero() {
			triggeredAt = ev.TriggeredAt.Unix()
		}
		cands := make([]webhookCandidate, 0, len(item.Candidates))
		for _, c := range item.Candidates {
			cands = append(cands, webhookCandidate{
				Name:        c.Name,
				RatioMicros: c.RatioMicros,
			})
		}
		items = append(items, webhookEventItem{
			EventID:              ev.Id,
			Kind:                 ev.Kind.String(),
			GroupKey:             ev.GroupKey,
			GroupName:            ev.GroupName,
			PreviousName:         ev.PreviousName,
			BaselineRatioMicros:  ev.BaselineRatioMicros,
			TodayRatioMicros:     ev.TodayRatioMicros,
			ThresholdRatioMicros: thresholdPtr,
			DeltaBps:             ev.DeltaBps,
			TriggeredAt:          triggeredAt,
			Candidates:           cands,
		})
	}

	payload := webhookPayload{
		SchemaVersion: webhookSchemaVersion,
		Event:         env.Event,
		Lang:          string(domain.NormalizeResponseLanguage(string(env.Lang))),
		SentAt:        sentUnix,
		Title:         env.Title,
		Summary:       FormatForWebhookSummary(env.Body),
		Site:          sitePayload,
		Items:         items,
	}

	raw, err := sonic.ConfigStd.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal webhook payload failed")
	}

	headers := make(http.Header)
	headers.Set("X-RatioWatch-Event", env.Event)
	headers.Set("X-RatioWatch-Timestamp", timestamp)
	headers.Set("X-RatioWatch-Delivery", deliveryID)
	if cfg.Secret != "" {
		headers.Set("X-RatioWatch-Signature", SignWebhook(cfg.Secret, timestamp, raw))
	}

	_, status, err := s.postRawJSON(ctx, cfg.WebhookURL, raw, headers, useProxy, proxyURL)
	if err != nil {
		return err
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return &DeliveryError{
			Message:   fmt.Sprintf("webhook http %d", status),
			Retryable: isRetryableHTTPStatus(status),
		}
	}
	return nil
}

var errWebhookRedirectForbidden = errors.New("webhook redirects are forbidden")

func forbidWebhookRedirect(_ *http.Request, _ []*http.Request) error {
	return errWebhookRedirectForbidden
}

func (s *Service) postJSON(ctx context.Context, targetURL string, payload any, useProxy bool, proxyURL string) ([]byte, int, error) {
	raw, err := sonic.ConfigStd.Marshal(payload)
	if err != nil {
		return nil, 0, fmt.Errorf("marshal webhook payload failed")
	}
	return s.postRawJSON(ctx, targetURL, raw, nil, useProxy, proxyURL)
}

func (s *Service) postRawJSON(ctx context.Context, targetURL string, raw []byte, extraHeaders http.Header, useProxy bool, proxyURL string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(raw))
	if err != nil {
		return nil, 0, fmt.Errorf("build outbound request failed")
	}
	for k, vals := range extraHeaders {
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("User-Agent", userAgent)

	// Always forbid redirects on outbound webhook calls (both direct and proxied) to block cross-host jumps
	// (直连与代理外发一律禁止 HTTP 重定向，防止跨 Host 跳转或 HTTPS 降级)
	var client http.Client
	if useProxy {
		tr, trErr := s.proxyPool.Transport(proxyURL)
		if trErr != nil {
			return nil, 0, errors.New("outbound proxy unavailable")
		}
		client = http.Client{
			Transport:     tr,
			Timeout:       s.timeout,
			CheckRedirect: forbidWebhookRedirect,
		}
	} else {
		client = *s.httpClient
		client.CheckRedirect = forbidWebhookRedirect
	}

	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, errWebhookRedirectForbidden) {
			return nil, 0, &DeliveryError{
				Message:   fmt.Sprintf("outbound request failed: %s", errWebhookRedirectForbidden.Error()),
				Retryable: false,
			}
		}
		// Caller cancellation and SSRF host blocks are terminal; network/timeout errors are transient
		// (调用方主动取消与 SSRF 内网拦截不重试，网络与超时错误可重试)
		retryable := !errors.Is(err, context.Canceled) && !errors.Is(err, bizerr.SiteHostBlocked)
		if useProxy {
			// Map proxied transport failures to coarse safe categories so resolved internal proxy IPs never leak
			// (代理外发传输层错误统一映射为粗粒度安全分类，绝不透出解析后的内网 IP:Port 原文)
			return nil, 0, &DeliveryError{
				Message:   probe.ClassifyProxyTransportError(err),
				Retryable: retryable,
			}
		}
		// Unwrap *url.Error so targetURL (holding bot_token / webhook key) never enters errors or logs;
		// leave truncation to deliver() after scrubSecrets() completes.
		// (解包 *url.Error 避免完整 URL 泄漏；不在截断前脱敏，统一由 deliver() 先脱敏后截断。)
		var ue *url.Error
		if errors.As(err, &ue) && ue.Err != nil {
			return nil, 0, &DeliveryError{
				Message:   fmt.Sprintf("outbound request failed: %s", ue.Err.Error()),
				Retryable: retryable,
			}
		}
		return nil, 0, &DeliveryError{
			Message:   "outbound request failed",
			Retryable: retryable,
		}
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxProviderBodyBytes))
	if err != nil {
		return nil, resp.StatusCode, &DeliveryError{
			Message:   "read provider response failed",
			Retryable: true,
		}
	}
	return body, resp.StatusCode, nil
}

// SafeErrorSummary clamps an error message to a safe storage length (把外发错误截断为安全落库摘要)
func SafeErrorSummary(err error) string {
	if err == nil {
		return ""
	}
	return clipSummary(err.Error())
}

func scrubSecrets(msg string, cfg Config, proxyURL string) string {
	candidates := make([]string, 0, 8)
	addCandidate := func(s string) {
		if s != "" {
			candidates = append(candidates, s)
		}
	}

	addCandidate(cfg.WebhookURL)
	addCandidate(cfg.Secret)
	if cfg.Secret != "" {
		if escaped := url.QueryEscape(cfg.Secret); escaped != cfg.Secret {
			addCandidate(escaped)
		}
	}
	addCandidate(cfg.BotToken)

	// Also scrub embedded webhook query tokens and long path secrets in case a provider echoes them back
	// (同时脱敏 Webhook 查询串参数与长路径密钥段，防止第三方错误响应回显局部凭据)
	if cfg.WebhookURL != "" {
		if parsed, err := url.Parse(cfg.WebhookURL); err == nil {
			addCandidate(parsed.RawQuery)
			for _, vals := range parsed.Query() {
				for _, v := range vals {
					if len(v) >= 6 {
						addCandidate(v)
						if escaped := url.QueryEscape(v); escaped != v {
							addCandidate(escaped)
						}
					}
				}
			}
			trimmedPath := strings.TrimRight(parsed.Path, "/")
			if idx := strings.LastIndex(trimmedPath, "/"); idx >= 0 {
				if lastSeg := trimmedPath[idx+1:]; len(lastSeg) >= 12 {
					addCandidate(lastSeg)
				}
			}
		}
	}

	// Sort longest first so full URLs/tokens redact before any shorter substring (按长度降序替换，避免短子串截断长凭据导致残留)
	slices.SortFunc(candidates, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	for _, secret := range candidates {
		msg = strings.ReplaceAll(msg, secret, "[redacted]")
	}
	if proxyURL != "" {
		msg = probe.ScrubProxyURL(msg, proxyURL)
	}
	return clipSummary(msg)
}

// clipSummary strips invalid UTF-8 and truncates by rune count so multi-byte characters are never split
// (清理非法 UTF-8 并按字符数截断，避免中文错误串切坏触发 PostgreSQL 22021)
func clipSummary(s string) string {
	s = strings.TrimSpace(strings.ToValidUTF8(s, ""))
	runes := []rune(s)
	if len(runes) > maxSafeErrSummaryLen {
		return string(runes[:maxSafeErrSummaryLen])
	}
	return s
}
