package notifier

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
)

func TestValidateAndMaskFeishuAndWebhook(t *testing.T) {
	kr := testNotifierKeyring(t)
	// Production Service without allowInsecureTest enforces strict HTTPS + public domain validation
	// (生产构造不开启测试豁免，验证严格 HTTPS、公网域名、禁 userinfo 与密钥长度/控制字符校验)
	svc := New(kr)
	t.Cleanup(svc.Close)

	longSecret512 := strings.Repeat("s", 512)
	tooLongSecret513 := strings.Repeat("s", 513)
	tooLongURL := "https://hooks.example.com/" + strings.Repeat("a", 2048)

	cases := []struct {
		name       string
		kind       domain.ChannelKind
		cfg        Config
		wantErr    bool
		wantMask   string
		wantSecret bool
		wantURL    string
		wantSecVal string
	}{
		{
			name: "feishu valid public https without secret",
			kind: domain.ChannelKindFeishu,
			cfg: Config{
				WebhookURL: "  https://open.feishu.cn/open-apis/bot/v2/hook/12345678-abcd-ef01-2345-6789abcdef01  ",
			},
			wantErr:    false,
			wantMask:   "open.feishu.cn/...ef01",
			wantSecret: false,
			wantURL:    "https://open.feishu.cn/open-apis/bot/v2/hook/12345678-abcd-ef01-2345-6789abcdef01",
		},
		{
			name: "feishu valid public https with secret",
			kind: domain.ChannelKindFeishu,
			cfg: Config{
				WebhookURL: "https://open.larksuite.com/open-apis/bot/v2/hook/short",
				Secret:     "  FeishuSignKey_2026  ",
			},
			wantErr:    false,
			wantMask:   "open.larksuite.com/***",
			wantSecret: true,
			wantURL:    "https://open.larksuite.com/open-apis/bot/v2/hook/short",
			wantSecVal: "FeishuSignKey_2026",
		},
		{
			name: "feishu valid 512-byte secret",
			kind: domain.ChannelKindFeishu,
			cfg: Config{
				WebhookURL: "https://open.feishu.cn/open-apis/bot/v2/hook/abcdef1234567890",
				Secret:     longSecret512,
			},
			wantErr:    false,
			wantMask:   "open.feishu.cn/...7890",
			wantSecret: true,
			wantURL:    "https://open.feishu.cn/open-apis/bot/v2/hook/abcdef1234567890",
			wantSecVal: longSecret512,
		},
		{
			name:    "feishu rejects empty url",
			kind:    domain.ChannelKindFeishu,
			cfg:     Config{},
			wantErr: true,
		},
		{
			name: "feishu rejects http plaintext",
			kind: domain.ChannelKindFeishu,
			cfg: Config{
				WebhookURL: "http://open.feishu.cn/open-apis/bot/v2/hook/123456789012",
			},
			wantErr: true,
		},
		{
			name: "feishu rejects bare ipv4",
			kind: domain.ChannelKindFeishu,
			cfg: Config{
				WebhookURL: "https://127.0.0.1/open-apis/bot/v2/hook/123456789012",
			},
			wantErr: true,
		},
		{
			name: "feishu rejects localhost",
			kind: domain.ChannelKindFeishu,
			cfg: Config{
				WebhookURL: "https://localhost/hook",
			},
			wantErr: true,
		},
		{
			name: "feishu rejects .local",
			kind: domain.ChannelKindFeishu,
			cfg: Config{
				WebhookURL: "https://bot.local/hook",
			},
			wantErr: true,
		},
		{
			name: "feishu rejects .internal",
			kind: domain.ChannelKindFeishu,
			cfg: Config{
				WebhookURL: "https://bot.internal/hook",
			},
			wantErr: true,
		},
		{
			name: "feishu rejects userinfo",
			kind: domain.ChannelKindFeishu,
			cfg: Config{
				WebhookURL: "https://user:pass@open.feishu.cn/hook",
			},
			wantErr: true,
		},
		{
			name: "feishu rejects secret with internal space",
			kind: domain.ChannelKindFeishu,
			cfg: Config{
				WebhookURL: "https://open.feishu.cn/hook",
				Secret:     "bad secret",
			},
			wantErr: true,
		},
		{
			name: "feishu rejects secret with control char",
			kind: domain.ChannelKindFeishu,
			cfg: Config{
				WebhookURL: "https://open.feishu.cn/hook",
				Secret:     "bad\nsecret",
			},
			wantErr: true,
		},
		{
			name: "feishu rejects secret over 512 chars",
			kind: domain.ChannelKindFeishu,
			cfg: Config{
				WebhookURL: "https://open.feishu.cn/hook",
				Secret:     tooLongSecret513,
			},
			wantErr: true,
		},
		{
			name: "webhook valid public https hides query token in mask",
			kind: domain.ChannelKindWebhook,
			cfg: Config{
				WebhookURL: "https://hooks.example.com/notify?token=super_secret_query_token_9999",
			},
			wantErr:    false,
			wantMask:   "hooks.example.com/***",
			wantSecret: false,
			wantURL:    "https://hooks.example.com/notify?token=super_secret_query_token_9999",
		},
		{
			name: "webhook valid public https with path token and secret",
			kind: domain.ChannelKindWebhook,
			cfg: Config{
				WebhookURL: "https://hooks.example.com/v1/incoming/abcdef1234567890?api_key=never_expose_me",
				Secret:     "  whsec_my signing key 2026  ",
			},
			wantErr:    false,
			wantMask:   "hooks.example.com/...7890",
			wantSecret: true,
			wantURL:    "https://hooks.example.com/v1/incoming/abcdef1234567890?api_key=never_expose_me",
			wantSecVal: "whsec_my signing key 2026",
		},
		{
			name: "webhook rejects http plaintext",
			kind: domain.ChannelKindWebhook,
			cfg: Config{
				WebhookURL: "http://hooks.example.com/notify",
			},
			wantErr: true,
		},
		{
			name: "webhook rejects bare ipv4",
			kind: domain.ChannelKindWebhook,
			cfg: Config{
				WebhookURL: "https://10.0.0.8/notify",
			},
			wantErr: true,
		},
		{
			name: "webhook rejects bare ipv6",
			kind: domain.ChannelKindWebhook,
			cfg: Config{
				WebhookURL: "https://[::1]/notify",
			},
			wantErr: true,
		},
		{
			name: "webhook rejects localhost",
			kind: domain.ChannelKindWebhook,
			cfg: Config{
				WebhookURL: "https://localhost:8443/notify",
			},
			wantErr: true,
		},
		{
			name: "webhook rejects .local",
			kind: domain.ChannelKindWebhook,
			cfg: Config{
				WebhookURL: "https://hook.local/notify",
			},
			wantErr: true,
		},
		{
			name: "webhook rejects .internal",
			kind: domain.ChannelKindWebhook,
			cfg: Config{
				WebhookURL: "https://hook.internal/notify",
			},
			wantErr: true,
		},
		{
			name: "webhook rejects userinfo",
			kind: domain.ChannelKindWebhook,
			cfg: Config{
				WebhookURL: "https://admin:secret@hooks.example.com/notify",
			},
			wantErr: true,
		},
		{
			name: "webhook rejects url with control char",
			kind: domain.ChannelKindWebhook,
			cfg: Config{
				WebhookURL: "https://hooks.example.com/notify\x00evil",
			},
			wantErr: true,
		},
		{
			name: "webhook rejects oversized url",
			kind: domain.ChannelKindWebhook,
			cfg: Config{
				WebhookURL: tooLongURL,
			},
			wantErr: true,
		},
		{
			name: "webhook rejects secret with control char",
			kind: domain.ChannelKindWebhook,
			cfg: Config{
				WebhookURL: "https://hooks.example.com/notify",
				Secret:     "whsec_bad\tsecret",
			},
			wantErr: true,
		},
		{
			name: "webhook rejects secret with trailing newline",
			kind: domain.ChannelKindWebhook,
			cfg: Config{
				WebhookURL: "https://hooks.example.com/notify",
				Secret:     "whsec_bad\r\n",
			},
			wantErr: true,
		},
		{
			name: "feishu rejects url with trailing newline",
			kind: domain.ChannelKindFeishu,
			cfg: Config{
				WebhookURL: "https://open.feishu.cn/hook\n",
			},
			wantErr: true,
		},
		{
			name: "webhook rejects secret over 512 chars",
			kind: domain.ChannelKindWebhook,
			cfg: Config{
				WebhookURL: "https://hooks.example.com/notify",
				Secret:     tooLongSecret513,
			},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clean, mask, hasSecret, err := svc.ValidateAndMask(tc.kind, tc.cfg)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateAndMask(%s) err = %v, wantErr = %v", tc.kind, err, tc.wantErr)
			}
			if tc.wantErr {
				if !errors.Is(err, bizerr.ChannelConfigInvalid) {
					t.Fatalf("ValidateAndMask(%s) err = %v, want bizerr.ChannelConfigInvalid", tc.kind, err)
				}
				return
			}
			if mask != tc.wantMask {
				t.Fatalf("maskedTarget = %q, want %q", mask, tc.wantMask)
			}
			if strings.Contains(mask, "super_secret_query_token") || strings.Contains(mask, "never_expose_me") {
				t.Fatalf("maskedTarget leaked query token: %q", mask)
			}
			if hasSecret != tc.wantSecret {
				t.Fatalf("hasSecret = %v, want %v", hasSecret, tc.wantSecret)
			}
			if clean.WebhookURL != tc.wantURL || clean.Secret != tc.wantSecVal {
				t.Fatalf("clean = %+v, want url=%q secret=%q", clean, tc.wantURL, tc.wantSecVal)
			}

			// Verify SealConfig + OpenConfig round-trip with (id, kind) AAD (校验加密与 AAD 绑定往返一致)
			cipher, err := svc.SealConfig("ch-roundtrip", tc.kind, clean)
			if err != nil {
				t.Fatalf("SealConfig: %v", err)
			}
			opened, err := svc.OpenConfig("ch-roundtrip", tc.kind, cipher)
			if err != nil {
				t.Fatalf("OpenConfig: %v", err)
			}
			if opened != clean {
				t.Fatalf("OpenConfig = %+v, want %+v", opened, clean)
			}
		})
	}
}

func TestScrubSecretsFeishuAndWebhook(t *testing.T) {
	cfg := Config{
		WebhookURL: "https://hooks.example.com/v2/hook/12345678-abcd-ef01-2345-6789abcdef01?token=query_secret_987654",
		Secret:     "whsec_super_secret_key_42",
	}
	rawMsg := "provider failed url=" + cfg.WebhookURL +
		" path=12345678-abcd-ef01-2345-6789abcdef01" +
		" tok=query_secret_987654" +
		" secret=" + cfg.Secret

	scrubbed := scrubSecrets(rawMsg, cfg, "")
	for _, leak := range []string{
		cfg.WebhookURL,
		cfg.Secret,
		"12345678-abcd-ef01-2345-6789abcdef01",
		"query_secret_987654",
	} {
		if strings.Contains(scrubbed, leak) {
			t.Fatalf("scrubSecrets leaked %q in %q", leak, scrubbed)
		}
	}
}

func TestShouldUseProxyFeishuAndWebhook(t *testing.T) {
	telegramOnly := probe.ProxySettings{
		Enabled:      true,
		URL:          "http://proxy.example.com:8080",
		ForTelegram:  true,
		ForAllNotify: false,
	}
	allNotify := probe.ProxySettings{
		Enabled:      true,
		URL:          "http://proxy.example.com:8080",
		ForTelegram:  false,
		ForAllNotify: true,
	}

	for _, kind := range []domain.ChannelKind{domain.ChannelKindFeishu, domain.ChannelKindWebhook} {
		if ShouldUseProxy(kind, telegramOnly) {
			t.Fatalf("ShouldUseProxy(%s, ForTelegram only) = true, want false", kind)
		}
		if !ShouldUseProxy(kind, allNotify) {
			t.Fatalf("ShouldUseProxy(%s, ForAllNotify=true) = false, want true", kind)
		}
	}
}

func TestFeishuDeliveryCardAndSigning(t *testing.T) {
	fixedNow := time.Date(2026, 12, 15, 4, 30, 15, 0, time.UTC)
	fixedTS := strconv.FormatInt(fixedNow.Unix(), 10)
	secret := "FeishuBotSignSecret_2026"

	// Independent Feishu HMAC-SHA256 verification (按飞书官方规范独立验算签名)
	expectedMAC := hmac.New(sha256.New, []byte(fixedTS+"\n"+secret))
	_, _ = expectedMAC.Write([]byte{})
	expectedSign := base64.StdEncoding.EncodeToString(expectedMAC.Sum(nil))

	if ts, sign := SignFeishu(secret, fixedNow); ts != fixedTS || sign != expectedSign {
		t.Fatalf("SignFeishu = (%q, %q), want (%q, %q)", ts, sign, fixedTS, expectedSign)
	}

	var received []feishuPayload
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var p feishuPayload
		if err := sonic.ConfigStd.Unmarshal(body, &p); err != nil {
			t.Errorf("unmarshal feishu payload: %v (body=%s)", err, string(body))
		}
		received = append(received, p)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":0,"msg":"success","data":{}}`))
	}))
	t.Cleanup(srv.Close)

	kr := testNotifierKeyring(t)
	svc := New(kr, WithHTTPClientForTest(srv.Client()))
	svc.now = func() time.Time { return fixedNow }

	site := models.MonitoredSites{
		Id:       "site-1",
		Host:     "relay.example.com",
		Remark:   "Primary Relay",
		Protocol: domain.SiteProtocolSub2API,
	}
	ev1 := models.AlertEvents{
		Id:                   "ev-feishu-1",
		SiteId:               "site-1",
		Kind:                 domain.AlertKindRatioChanged,
		GroupKey:             "id:1",
		GroupName:            "claude-max",
		BaselineRatioMicros:  1_000_000,
		TodayRatioMicros:     1_500_000,
		DeltaBps:             5000,
		HasYesterdayBaseline: true,
		TriggeredAt:          fixedNow,
	}
	ev2 := models.AlertEvents{
		Id:                   "ev-feishu-2",
		SiteId:               "site-1",
		Kind:                 domain.AlertKindRatioChanged,
		GroupKey:             "id:2",
		GroupName:            "gpt-4o",
		BaselineRatioMicros:  1_000_000,
		TodayRatioMicros:     800_000,
		DeltaBps:             -2000,
		HasYesterdayBaseline: true,
		TriggeredAt:          fixedNow,
	}

	// 1. Unsigned single alert (zh)
	unsignedCipher, err := svc.SealConfig("ch-fs-1", domain.ChannelKindFeishu, Config{
		WebhookURL: srv.URL + "/open-apis/bot/v2/hook/123456789012",
	})
	if err != nil {
		t.Fatalf("SealConfig unsigned: %v", err)
	}
	chUnsigned := models.AlertChannels{
		Id:           "ch-fs-1",
		Kind:         domain.ChannelKindFeishu,
		Name:         "飞书告警群",
		ConfigCipher: unsignedCipher,
	}
	if err := svc.SendAlertWithLang(context.Background(), chUnsigned, site, ev1, nil, domain.ResponseChinese); err != nil {
		t.Fatalf("SendAlertWithLang(zh unsigned): %v", err)
	}

	// 2. Signed aggregated alert (en)
	signedCfg := Config{
		WebhookURL: srv.URL + "/open-apis/bot/v2/hook/123456789012",
		Secret:     secret,
	}
	signedCipher, err := svc.SealConfig("ch-fs-2", domain.ChannelKindFeishu, signedCfg)
	if err != nil {
		t.Fatalf("SealConfig signed: %v", err)
	}
	chSigned := models.AlertChannels{
		Id:           "ch-fs-2",
		Kind:         domain.ChannelKindFeishu,
		Name:         "Ops Lark",
		ConfigCipher: signedCipher,
	}
	if err := svc.SendAggregatedAlertsWithLang(context.Background(), chSigned, site, []AlertPayloadItem{
		{Event: ev1},
		{Event: ev2},
	}, domain.ResponseEnglish); err != nil {
		t.Fatalf("SendAggregatedAlertsWithLang(en signed): %v", err)
	}

	// 3. Signed test alert (en)
	if err := svc.SendTestWithLang(context.Background(), chSigned, signedCfg, domain.ResponseEnglish); err != nil {
		t.Fatalf("SendTestWithLang(en signed): %v", err)
	}

	if len(received) != 3 {
		t.Fatalf("received %d feishu payloads, want 3", len(received))
	}

	// Validate unsigned single zh card
	p0 := received[0]
	if p0.MsgType != "interactive" || p0.Timestamp != "" || p0.Sign != "" {
		t.Fatalf("unexpected unsigned feishu payload header: %+v", p0)
	}
	if p0.Card.Header.Title.Tag != "plain_text" || p0.Card.Header.Title.Content != ratioChangedUpTitle {
		t.Fatalf("unexpected zh card title: %+v", p0.Card.Header)
	}
	if len(p0.Card.Elements) != 1 || p0.Card.Elements[0].Tag != "markdown" {
		t.Fatalf("unexpected zh card elements: %+v", p0.Card.Elements)
	}
	if strings.Contains(p0.Card.Elements[0].Content, "<font") || !strings.Contains(p0.Card.Elements[0].Content, "claude-max") {
		t.Fatalf("unexpected zh card markdown body:\n%s", p0.Card.Elements[0].Content)
	}

	// Validate signed aggregated en card
	p1 := received[1]
	if p1.MsgType != "interactive" || p1.Timestamp != fixedTS || p1.Sign != expectedSign {
		t.Fatalf("unexpected signed feishu payload: ts=%q sign=%q want (%q, %q)", p1.Timestamp, p1.Sign, fixedTS, expectedSign)
	}
	if p1.Card.Header.Title.Content != aggregatedAlertsTitleEn {
		t.Fatalf("unexpected en aggregated title: %q", p1.Card.Header.Title.Content)
	}
	if strings.Contains(p1.Card.Elements[0].Content, "<font") || !strings.Contains(p1.Card.Elements[0].Content, "Site Alert Summary (2 alerts)") {
		t.Fatalf("unexpected en aggregated markdown body:\n%s", p1.Card.Elements[0].Content)
	}

	// Validate signed test en card
	p2 := received[2]
	if p2.Timestamp != fixedTS || p2.Sign != expectedSign || p2.Card.Header.Title.Content != testAlertTitleEn {
		t.Fatalf("unexpected en test feishu card: %+v", p2)
	}
	if strings.Contains(p2.Card.Elements[0].Content, "<font") || !strings.Contains(p2.Card.Elements[0].Content, "Ops Lark") {
		t.Fatalf("unexpected en test markdown body:\n%s", p2.Card.Elements[0].Content)
	}
}

func TestFeishuDeliveryResponseClassification(t *testing.T) {
	cases := []struct {
		name          string
		status        int
		body          string
		redirectTo    string
		wantErr       bool
		wantRetryable bool
	}{
		{
			name:    "code 0 succeeds",
			status:  http.StatusOK,
			body:    `{"code":0,"msg":"success","data":{}}`,
			wantErr: false,
		},
		{
			name:    "legacy StatusCode 0 succeeds",
			status:  http.StatusOK,
			body:    `{"Extra":null,"StatusCode":0,"StatusMessage":"success"}`,
			wantErr: false,
		},
		{
			name:          "empty json object fails non-retryable",
			status:        http.StatusOK,
			body:          `{}`,
			wantErr:       true,
			wantRetryable: false,
		},
		{
			name:          "non-json 200 fails non-retryable",
			status:        http.StatusOK,
			body:          `ok`,
			wantErr:       true,
			wantRetryable: false,
		},
		{
			name:          "code 11232 frequency limit is retryable",
			status:        http.StatusOK,
			body:          `{"code":11232,"msg":"trigger frequency limit"}`,
			wantErr:       true,
			wantRetryable: true,
		},
		{
			name:          "code 9499 internal error is retryable",
			status:        http.StatusOK,
			body:          `{"code":9499,"msg":"internal error"}`,
			wantErr:       true,
			wantRetryable: true,
		},
		{
			name:          "code 19021 sign mismatch is not retryable",
			status:        http.StatusOK,
			body:          `{"code":19021,"msg":"sign match fail"}`,
			wantErr:       true,
			wantRetryable: false,
		},
		{
			name:          "legacy StatusCode non-zero is not retryable",
			status:        http.StatusOK,
			body:          `{"StatusCode":19024,"StatusMessage":"Key Words Not Found"}`,
			wantErr:       true,
			wantRetryable: false,
		},
		{
			name:          "http 429 is retryable",
			status:        http.StatusTooManyRequests,
			body:          `rate limited`,
			wantErr:       true,
			wantRetryable: true,
		},
		{
			name:          "http 503 is retryable",
			status:        http.StatusServiceUnavailable,
			body:          `service unavailable`,
			wantErr:       true,
			wantRetryable: true,
		},
		{
			name:          "http 400 is not retryable",
			status:        http.StatusBadRequest,
			body:          `bad request`,
			wantErr:       true,
			wantRetryable: false,
		},
		{
			name:          "http 302 redirect is forbidden and not retryable",
			status:        http.StatusFound,
			redirectTo:    "https://example.com/other",
			wantErr:       true,
			wantRetryable: false,
		},
	}

	kr := testNotifierKeyring(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.redirectTo != "" {
					w.Header().Set("Location", tc.redirectTo)
					w.WriteHeader(tc.status)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(srv.Close)

			svc := New(kr, WithHTTPClientForTest(srv.Client()))
			cfg := Config{
				WebhookURL: srv.URL + "/open-apis/bot/v2/hook/123456789012",
				Secret:     "feishu_secret_no_leak",
			}
			ch := models.AlertChannels{
				Id:   "ch-fs-cls",
				Kind: domain.ChannelKindFeishu,
				Name: "Feishu Test",
			}
			err := svc.SendTestWithLang(context.Background(), ch, cfg, domain.ResponseChinese)
			if (err != nil) != tc.wantErr {
				t.Fatalf("SendTestWithLang() err = %v, wantErr = %v", err, tc.wantErr)
			}
			if got := IsRetryableDeliveryError(err); got != tc.wantRetryable {
				t.Fatalf("IsRetryableDeliveryError(%v) = %v, want %v", err, got, tc.wantRetryable)
			}
		})
	}

	t.Run("provider error echoing feishu secret and url is scrubbed", func(t *testing.T) {
		secret := "feishu_super_secret_xyz"
		var hookURL string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"code":19021,"msg":"bad sign for ` + secret + ` at ` + hookURL + `"}`))
		}))
		t.Cleanup(srv.Close)
		hookURL = srv.URL + "/open-apis/bot/v2/hook/abcdef1234567890"

		svc := New(kr, WithHTTPClientForTest(srv.Client()))
		err := svc.SendTestWithLang(context.Background(), models.AlertChannels{
			Id:   "ch-fs-scrub",
			Kind: domain.ChannelKindFeishu,
			Name: "Feishu Scrub",
		}, Config{
			WebhookURL: hookURL,
			Secret:     secret,
		}, domain.ResponseChinese)
		if err == nil {
			t.Fatalf("expected error from code=19021")
		}
		if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "abcdef1234567890") {
			t.Fatalf("feishu error leaked credential: %q", err.Error())
		}
	})
}

func TestWebhookDeliveryPayloadsHeadersAndSignature(t *testing.T) {
	fixedNow := time.Date(2026, 12, 15, 6, 15, 30, 0, time.UTC)
	fixedUnix := fixedNow.Unix()
	fixedTS := strconv.FormatInt(fixedUnix, 10)
	secret := "whsec_ratiowatch_hmac_2026"

	type capturedReq struct {
		headers http.Header
		rawBody []byte
	}
	var captured []capturedReq

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		captured = append(captured, capturedReq{
			headers: r.Header.Clone(),
			rawBody: body,
		})
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(srv.Close)

	kr := testNotifierKeyring(t)
	svc := New(kr, WithHTTPClientForTest(srv.Client()))
	svc.now = func() time.Time { return fixedNow }

	signedCfg := Config{
		WebhookURL: srv.URL + "/hooks/ratiowatch?token=query_secret_123456",
		Secret:     secret,
	}
	signedCipher, err := svc.SealConfig("ch-wh-1", domain.ChannelKindWebhook, signedCfg)
	if err != nil {
		t.Fatalf("SealConfig signed webhook: %v", err)
	}
	chSigned := models.AlertChannels{
		Id:           "ch-wh-1",
		Kind:         domain.ChannelKindWebhook,
		Name:         "Ops Automation",
		ConfigCipher: signedCipher,
	}

	unsignedCfg := Config{
		WebhookURL: srv.URL + "/hooks/unsigned",
	}
	unsignedCipher, err := svc.SealConfig("ch-wh-2", domain.ChannelKindWebhook, unsignedCfg)
	if err != nil {
		t.Fatalf("SealConfig unsigned webhook: %v", err)
	}
	chUnsigned := models.AlertChannels{
		Id:           "ch-wh-2",
		Kind:         domain.ChannelKindWebhook,
		Name:         "Unsigned Hook",
		ConfigCipher: unsignedCipher,
	}

	site := models.MonitoredSites{
		Id:       "site-wh-1",
		Host:     "relay.example.com",
		Remark:   "主力中转站",
		Protocol: domain.SiteProtocolNewAPI,
	}
	thresh := int64(2_000_000)
	evThresh := models.AlertEvents{
		Id:                   "ev-wh-1",
		SiteId:               site.Id,
		Kind:                 domain.AlertKindThresholdExceeded,
		GroupKey:             "name:claude-max",
		GroupName:            "claude-max",
		PreviousName:         "claude-pro",
		BaselineRatioMicros:  1_000_000,
		TodayRatioMicros:     2_500_000,
		ThresholdRatioMicros: &thresh,
		DeltaBps:             15000,
		HasYesterdayBaseline: true,
		TriggeredAt:          fixedNow.Add(-10 * time.Second),
	}
	evMissing := models.AlertEvents{
		Id:                   "ev-wh-2",
		SiteId:               site.Id,
		Kind:                 domain.AlertKindGroupMissing,
		GroupKey:             "name:vip-old",
		GroupName:            "vip-old",
		BaselineRatioMicros:  1_200_000,
		TodayRatioMicros:     0,
		DeltaBps:             0,
		HasYesterdayBaseline: true,
		TriggeredAt:          fixedNow.Add(-5 * time.Second),
	}
	missingCands := []CandidateSummary{
		{
			Name:        "vip-new",
			RatioMicros: 1_500_000,
		},
	}

	// 1. Signed single alert (zh)
	if err := svc.SendAlertWithLang(context.Background(), chSigned, site, evThresh, nil, domain.ResponseChinese); err != nil {
		t.Fatalf("SendAlertWithLang webhook: %v", err)
	}
	// 2. Signed aggregated alert (en)
	if err := svc.SendAggregatedAlertsWithLang(context.Background(), chSigned, site, []AlertPayloadItem{
		{Event: evThresh},
		{Event: evMissing, Candidates: missingCands},
	}, domain.ResponseEnglish); err != nil {
		t.Fatalf("SendAggregatedAlertsWithLang webhook: %v", err)
	}
	// 3. Unsigned test alert (en)
	if err := svc.SendTestWithLang(context.Background(), chUnsigned, unsignedCfg, domain.ResponseEnglish); err != nil {
		t.Fatalf("SendTestWithLang unsigned webhook: %v", err)
	}
	// 4. Signed ratio_changed, group_renamed, and site_error single events
	evRatio := models.AlertEvents{
		Id:                   "ev-wh-3",
		SiteId:               site.Id,
		Kind:                 domain.AlertKindRatioChanged,
		GroupKey:             "name:gpt-4o",
		GroupName:            "gpt-4o",
		BaselineRatioMicros:  1_000_000,
		TodayRatioMicros:     1_200_000,
		DeltaBps:             2000,
		HasYesterdayBaseline: true,
		TriggeredAt:          fixedNow,
	}
	if err := svc.SendAlertWithLang(context.Background(), chSigned, site, evRatio, nil, domain.ResponseEnglish); err != nil {
		t.Fatalf("SendAlertWithLang(ratio_changed) webhook: %v", err)
	}
	evRenamed := models.AlertEvents{
		Id:               "ev-wh-4",
		SiteId:           site.Id,
		Kind:             domain.AlertKindGroupRenamed,
		GroupKey:         "id:9",
		GroupName:        "claude-sonnet-4",
		PreviousName:     "claude-sonnet",
		TodayRatioMicros: 1_500_000,
		TriggeredAt:      fixedNow,
	}
	if err := svc.SendAlertWithLang(context.Background(), chSigned, site, evRenamed, nil, domain.ResponseChinese); err != nil {
		t.Fatalf("SendAlertWithLang(group_renamed) webhook: %v", err)
	}
	evSiteErr := models.AlertEvents{
		Id:          "ev-wh-5",
		SiteId:      site.Id,
		Kind:        domain.AlertKindSiteError,
		GroupKey:    "__site__",
		GroupName:   site.Host,
		TriggeredAt: fixedNow,
	}
	if err := svc.SendAlertWithLang(context.Background(), chSigned, site, evSiteErr, nil, domain.ResponseChinese); err != nil {
		t.Fatalf("SendAlertWithLang(site_error) webhook: %v", err)
	}

	if len(captured) != 6 {
		t.Fatalf("captured %d webhook calls, want 6", len(captured))
	}

	verifySignature := func(t *testing.T, req capturedReq, wantEvent, wantDelivery string, wantSigned bool) webhookPayload {
		t.Helper()
		if got := req.headers.Get("Content-Type"); got != "application/json; charset=utf-8" {
			t.Fatalf("Content-Type = %q, want application/json; charset=utf-8", got)
		}
		if got := req.headers.Get("User-Agent"); got != userAgent {
			t.Fatalf("User-Agent = %q, want %q", got, userAgent)
		}
		if got := req.headers.Get("X-RatioWatch-Event"); got != wantEvent {
			t.Fatalf("X-RatioWatch-Event = %q, want %q", got, wantEvent)
		}
		ts := req.headers.Get("X-RatioWatch-Timestamp")
		if ts != fixedTS {
			t.Fatalf("X-RatioWatch-Timestamp = %q, want %q", ts, fixedTS)
		}
		delivery := req.headers.Get("X-RatioWatch-Delivery")
		if delivery == "" || (wantDelivery != "" && delivery != wantDelivery) {
			t.Fatalf("X-RatioWatch-Delivery = %q, want %q", delivery, wantDelivery)
		}

		sig := req.headers.Get("X-RatioWatch-Signature")
		if wantSigned {
			mac := hmac.New(sha256.New, []byte(secret))
			_, _ = mac.Write([]byte(ts + "." + string(req.rawBody)))
			wantSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
			if sig != wantSig {
				t.Fatalf("X-RatioWatch-Signature = %q, want %q", sig, wantSig)
			}
		} else if sig != "" {
			t.Fatalf("expected no X-RatioWatch-Signature when secret is empty, got %q", sig)
		}

		var payload webhookPayload
		if err := sonic.ConfigStd.Unmarshal(req.rawBody, &payload); err != nil {
			t.Fatalf("unmarshal webhook payload: %v", err)
		}
		if payload.SchemaVersion != 1 || payload.Event != wantEvent || payload.SentAt != fixedUnix {
			t.Fatalf("unexpected webhook envelope: %+v", payload)
		}
		if strings.Contains(payload.Summary, "<font") || strings.Contains(payload.Summary, "</font>") {
			t.Fatalf("webhook summary leaked <font> tag:\n%s", payload.Summary)
		}
		return payload
	}

	// Verify #1: single threshold_exceeded (zh, signed)
	p0 := verifySignature(t, captured[0], "threshold_exceeded", models.AlertEventDispatchKey(evThresh.Id, chSigned.Id), true)
	if p0.Lang != "zh" || p0.Title != thresholdExceededTitle {
		t.Fatalf("single webhook lang/title mismatch: lang=%q title=%q", p0.Lang, p0.Title)
	}
	if p0.Site == nil || p0.Site.ID != site.Id || p0.Site.Host != site.Host || p0.Site.Remark != site.Remark || p0.Site.Protocol != "newapi" {
		t.Fatalf("single webhook site mismatch: %+v", p0.Site)
	}
	if len(p0.Items) != 1 {
		t.Fatalf("single webhook items len = %d, want 1", len(p0.Items))
	}
	it0 := p0.Items[0]
	if it0.EventID != evThresh.Id ||
		it0.Kind != "threshold_exceeded" ||
		it0.GroupKey != "name:claude-max" ||
		it0.GroupName != "claude-max" ||
		it0.PreviousName != "claude-pro" ||
		it0.BaselineRatioMicros != 1_000_000 ||
		it0.TodayRatioMicros != 2_500_000 ||
		it0.ThresholdRatioMicros == nil || *it0.ThresholdRatioMicros != 2_000_000 ||
		it0.DeltaBps != 15000 ||
		it0.TriggeredAt != evThresh.TriggeredAt.Unix() {
		t.Fatalf("single webhook item mismatch: %+v", it0)
	}

	// Verify #2: aggregated (en, signed, 2 items including candidates)
	p1 := verifySignature(t, captured[1], "aggregated", models.AlertEventDispatchKey(evThresh.Id, chSigned.Id), true)
	if p1.Lang != "en" || p1.Title != aggregatedAlertsTitleEn {
		t.Fatalf("aggregated webhook lang/title mismatch: lang=%q title=%q", p1.Lang, p1.Title)
	}
	if len(p1.Items) != 2 {
		t.Fatalf("aggregated webhook items len = %d, want 2", len(p1.Items))
	}
	it1 := p1.Items[1]
	if it1.EventID != evMissing.Id || it1.Kind != "group_missing" || len(it1.Candidates) != 1 ||
		it1.Candidates[0].Name != "vip-new" || it1.Candidates[0].RatioMicros != 1_500_000 {
		t.Fatalf("aggregated second item mismatch: %+v", it1)
	}

	// Verify #3: test (en, unsigned, site omitted, items=[])
	p2 := verifySignature(t, captured[2], "test", "", false)
	if p2.Lang != "en" || p2.Title != testAlertTitleEn || p2.Site != nil || len(p2.Items) != 0 {
		t.Fatalf("test webhook payload mismatch: %+v", p2)
	}
	var rawMap map[string]any
	if err := sonic.ConfigStd.Unmarshal(captured[2].rawBody, &rawMap); err != nil {
		t.Fatalf("unmarshal test raw map: %v", err)
	}
	if _, hasSite := rawMap["site"]; hasSite {
		t.Fatalf("test webhook payload must omit site field, got %s", string(captured[2].rawBody))
	}
	if !strings.Contains(string(captured[2].rawBody), `"items":[]`) {
		t.Fatalf("test webhook payload must serialize empty items array, got %s", string(captured[2].rawBody))
	}

	// Verify #4..#6: ratio_changed, group_renamed, site_error events
	p3 := verifySignature(t, captured[3], "ratio_changed", models.AlertEventDispatchKey(evRatio.Id, chSigned.Id), true)
	if p3.Lang != "en" || len(p3.Items) != 1 || p3.Items[0].ThresholdRatioMicros != nil || p3.Items[0].DeltaBps != 2000 {
		t.Fatalf("ratio_changed webhook payload mismatch: %+v", p3)
	}
	p4 := verifySignature(t, captured[4], "group_renamed", models.AlertEventDispatchKey(evRenamed.Id, chSigned.Id), true)
	if p4.Lang != "zh" || len(p4.Items) != 1 || p4.Items[0].PreviousName != "claude-sonnet" || p4.Items[0].GroupName != "claude-sonnet-4" {
		t.Fatalf("group_renamed webhook payload mismatch: %+v", p4)
	}
	p5 := verifySignature(t, captured[5], "site_error", models.AlertEventDispatchKey(evSiteErr.Id, chSigned.Id), true)
	if p5.Lang != "zh" || len(p5.Items) != 1 || p5.Items[0].GroupKey != "__site__" {
		t.Fatalf("site_error webhook payload mismatch: %+v", p5)
	}
}

func TestWebhookDeliveryStatusRedirectTimeoutAndSSRF(t *testing.T) {
	cases := []struct {
		name          string
		status        int
		redirectTo    string
		wantErr       bool
		wantRetryable bool
	}{
		{
			name:    "http 200 succeeds",
			status:  http.StatusOK,
			wantErr: false,
		},
		{
			name:    "http 201 succeeds",
			status:  http.StatusCreated,
			wantErr: false,
		},
		{
			name:    "http 204 succeeds",
			status:  http.StatusNoContent,
			wantErr: false,
		},
		{
			name:          "http 429 is retryable",
			status:        http.StatusTooManyRequests,
			wantErr:       true,
			wantRetryable: true,
		},
		{
			name:          "http 500 is retryable",
			status:        http.StatusInternalServerError,
			wantErr:       true,
			wantRetryable: true,
		},
		{
			name:          "http 503 is retryable",
			status:        http.StatusServiceUnavailable,
			wantErr:       true,
			wantRetryable: true,
		},
		{
			name:          "http 400 is not retryable",
			status:        http.StatusBadRequest,
			wantErr:       true,
			wantRetryable: false,
		},
		{
			name:          "http 401 is not retryable",
			status:        http.StatusUnauthorized,
			wantErr:       true,
			wantRetryable: false,
		},
		{
			name:          "http 301 redirect is forbidden and not retryable",
			status:        http.StatusMovedPermanently,
			redirectTo:    "https://example.com/hijack",
			wantErr:       true,
			wantRetryable: false,
		},
		{
			name:          "http 302 redirect is forbidden and not retryable",
			status:        http.StatusFound,
			redirectTo:    "http://127.0.0.1/internal",
			wantErr:       true,
			wantRetryable: false,
		},
	}

	kr := testNotifierKeyring(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.redirectTo != "" {
					w.Header().Set("Location", tc.redirectTo)
					w.WriteHeader(tc.status)
					return
				}
				w.WriteHeader(tc.status)
			}))
			t.Cleanup(srv.Close)

			svc := New(kr, WithHTTPClientForTest(srv.Client()))
			err := svc.SendTestWithLang(context.Background(), models.AlertChannels{
				Id:   "ch-wh-status",
				Kind: domain.ChannelKindWebhook,
				Name: "Webhook Status",
			}, Config{
				WebhookURL: srv.URL + "/hook",
			}, domain.ResponseChinese)
			if (err != nil) != tc.wantErr {
				t.Fatalf("SendTestWithLang() err = %v, wantErr = %v", err, tc.wantErr)
			}
			if got := IsRetryableDeliveryError(err); got != tc.wantRetryable {
				t.Fatalf("IsRetryableDeliveryError(%v) = %v, want %v", err, got, tc.wantRetryable)
			}
		})
	}

	t.Run("network timeout is retryable", func(t *testing.T) {
		release := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			<-release
			w.WriteHeader(http.StatusOK)
		}))
		t.Cleanup(func() {
			close(release)
			srv.Close()
		})

		svc := New(kr, WithHTTPClientForTest(srv.Client()))
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		defer cancel()

		err := svc.SendTestWithLang(ctx, models.AlertChannels{
			Id:   "ch-wh-timeout",
			Kind: domain.ChannelKindWebhook,
			Name: "Webhook Timeout",
		}, Config{
			WebhookURL: srv.URL + "/slow",
		}, domain.ResponseChinese)
		if err == nil {
			t.Fatalf("expected timeout error, got nil")
		}
		if !IsRetryableDeliveryError(err) {
			t.Fatalf("timeout error must be retryable, got err=%v", err)
		}
	})

	t.Run("production SafeDialContext blocks loopback for feishu and webhook as non-retryable", func(t *testing.T) {
		// Production Service uses probe.SafeDialContext without test bypass (使用真实生产 SafeDialContext 传输层)
		prodSvc := New(kr)
		t.Cleanup(prodSvc.Close)

		for _, kind := range []domain.ChannelKind{domain.ChannelKindFeishu, domain.ChannelKindWebhook} {
			err := prodSvc.SendTestWithLang(context.Background(), models.AlertChannels{
				Id:   "ch-ssrf-" + kind.String(),
				Kind: kind,
				Name: "SSRF Test",
			}, Config{
				WebhookURL: "https://127.0.0.1/hook",
			}, domain.ResponseChinese)
			if err == nil {
				t.Fatalf("kind=%s expected SSRF block error for 127.0.0.1, got nil", kind)
			}
			if IsRetryableDeliveryError(err) {
				t.Fatalf("kind=%s SSRF blocked delivery error must not be retryable, got err=%v", kind, err)
			}
		}
	})
}
