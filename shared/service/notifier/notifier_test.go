package notifier

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/cryptox"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
)

func testNotifierKeyring(t *testing.T) *cryptox.Keyring {
	t.Helper()
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i + 11)
	}
	kr, err := cryptox.NewKeyring("k1", map[string]string{
		"k1": base64.StdEncoding.EncodeToString(raw),
	})
	if err != nil {
		t.Fatalf("NewKeyring: %v", err)
	}
	return kr
}

func TestRenderSiteErrorAndFormatters(t *testing.T) {
	now := time.Date(2026, 12, 15, 1, 30, 0, 0, time.UTC) // 09:30:00 CST
	lastOk := now.Add(-2 * time.Hour)

	rendered, err := RenderSiteError(SiteErrorData{
		SiteHost:         "relay.example.com",
		Protocol:         domain.SiteProtocolSub2API.String(),
		RatioPath:        "/api/v1/auth/settings",
		FailStreak:       3,
		LastError:        "upstream http 502 <bad>",
		LastOkAt:         lastOk,
		NotificationTime: now,
	})
	if err != nil {
		t.Fatalf("RenderSiteError() error: %v", err)
	}
	for _, want := range []string{
		"站点探测连续失败",
		"relay.example.com",
		"Sub2API",
		"/api/v1/auth/settings",
		"**3**",
		"upstream http 502 &lt;bad&gt;",
		"2026-12-15 07:30:00 CST",
		"2026-12-15 09:30:00 CST",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("rendered site_error missing %q:\n%s", want, rendered)
		}
	}

	ding := FormatForDingTalk(rendered)
	if strings.Contains(ding, "<font") || strings.Contains(ding, "</font>") {
		t.Fatalf("FormatForDingTalk leaked font tag:\n%s", ding)
	}

	tg := FormatForTelegram(rendered)
	if strings.Contains(tg, "<font") || !strings.Contains(tg, "<b>") || !strings.Contains(tg, "<code>relay.example.com</code>") {
		t.Fatalf("unexpected FormatForTelegram output:\n%s", tg)
	}
}

func TestDeliveryRetryableClassification(t *testing.T) {
	cases := []struct {
		name          string
		kind          domain.ChannelKind
		status        int
		body          string
		redirectTo    string
		wantErr       bool
		wantRetryable bool
	}{
		{
			name:          "wecom 503 is retryable",
			kind:          domain.ChannelKindWecom,
			status:        http.StatusServiceUnavailable,
			body:          `service unavailable`,
			wantErr:       true,
			wantRetryable: true,
		},
		{
			name:          "wecom 429 is retryable",
			kind:          domain.ChannelKindWecom,
			status:        http.StatusTooManyRequests,
			body:          `rate limited`,
			wantErr:       true,
			wantRetryable: true,
		},
		{
			name:          "wecom 400 is not retryable",
			kind:          domain.ChannelKindWecom,
			status:        http.StatusBadRequest,
			body:          `bad request`,
			wantErr:       true,
			wantRetryable: false,
		},
		{
			name:          "wecom errcode 45009 rate limit is retryable",
			kind:          domain.ChannelKindWecom,
			status:        http.StatusOK,
			body:          `{"errcode":45009,"errmsg":"api freq out of limit"}`,
			wantErr:       true,
			wantRetryable: true,
		},
		{
			name:          "wecom errcode 93000 invalid webhook is not retryable",
			kind:          domain.ChannelKindWecom,
			status:        http.StatusOK,
			body:          `{"errcode":93000,"errmsg":"invalid webhook url"}`,
			wantErr:       true,
			wantRetryable: false,
		},
		{
			name:          "dingtalk 502 is retryable",
			kind:          domain.ChannelKindDingTalk,
			status:        http.StatusBadGateway,
			body:          `bad gateway`,
			wantErr:       true,
			wantRetryable: true,
		},
		{
			name:          "dingtalk errcode 130101 throttle is retryable",
			kind:          domain.ChannelKindDingTalk,
			status:        http.StatusOK,
			body:          `{"errcode":130101,"errmsg":"send too fast"}`,
			wantErr:       true,
			wantRetryable: true,
		},
		{
			name:          "dingtalk errcode 310000 bad sign is not retryable",
			kind:          domain.ChannelKindDingTalk,
			status:        http.StatusOK,
			body:          `{"errcode":310000,"errmsg":"sign not match"}`,
			wantErr:       true,
			wantRetryable: false,
		},
		{
			name:          "telegram 429 is retryable",
			kind:          domain.ChannelKindTelegram,
			status:        http.StatusTooManyRequests,
			body:          `{"ok":false,"error_code":429,"description":"Too Many Requests"}`,
			wantErr:       true,
			wantRetryable: true,
		},
		{
			name:          "telegram 401 unauthorized is not retryable",
			kind:          domain.ChannelKindTelegram,
			status:        http.StatusUnauthorized,
			body:          `{"ok":false,"error_code":401,"description":"Unauthorized"}`,
			wantErr:       true,
			wantRetryable: false,
		},
		{
			name:          "redirect forbidden is not retryable",
			kind:          domain.ChannelKindWecom,
			status:        http.StatusFound,
			redirectTo:    "https://example.com/other",
			wantErr:       true,
			wantRetryable: false,
		},
		{
			name:          "wecom 200 ok succeeds",
			kind:          domain.ChannelKindWecom,
			status:        http.StatusOK,
			body:          `{"errcode":0,"errmsg":"ok"}`,
			wantErr:       false,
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

			opts := []Option{WithHTTPClientForTest(srv.Client())}
			cfg := Config{WebhookURL: srv.URL + "/hook"}
			if tc.kind == domain.ChannelKindTelegram {
				opts = append(opts, WithTelegramBaseURLForTest(srv.URL))
				cfg = Config{BotToken: "123456:ABCDEF", ChatID: "99999"}
			}
			svc := New(kr, opts...)
			cipher, err := svc.SealConfig("ch-1", tc.kind, cfg)
			if err != nil {
				t.Fatalf("SealConfig: %v", err)
			}

			ch := models.AlertChannels{
				Id:           "ch-1",
				Kind:         tc.kind,
				ConfigCipher: cipher,
			}
			site := models.MonitoredSites{
				Id:         "site-1",
				Host:       "relay.example.com",
				Protocol:   domain.SiteProtocolSub2API,
				RatioPath:  "/api/v1/auth/settings",
				FailStreak: 3,
				LastError:  "upstream timeout",
			}
			ev := models.AlertEvents{
				Id:          "ev-1",
				SiteId:      "site-1",
				Kind:        domain.AlertKindSiteError,
				GroupKey:    "__site__",
				GroupName:   "relay.example.com",
				TriggeredAt: time.Now(),
			}

			sendErr := svc.SendAlert(context.Background(), ch, site, ev, nil)
			if (sendErr != nil) != tc.wantErr {
				t.Fatalf("SendAlert() err = %v, wantErr = %v", sendErr, tc.wantErr)
			}
			if got := IsRetryableDeliveryError(sendErr); got != tc.wantRetryable {
				t.Fatalf("IsRetryableDeliveryError(%v) = %v, want %v", sendErr, got, tc.wantRetryable)
			}
		})
	}
}

func TestDeliverySSRFBlockedNotRetryable(t *testing.T) {
	kr := testNotifierKeyring(t)
	// Use production SafeDialContext transport without test bypass so loopback hits bizerr.SiteHostBlocked
	// (使用真实生产 SafeDialContext 传输层，验证命中 SSRF 拦截时标记为不可重试)
	svc := New(kr)
	t.Cleanup(svc.Close)

	cipher, err := svc.SealConfig("ch-ssrf", domain.ChannelKindWecom, Config{
		WebhookURL: "https://127.0.0.1/hook",
	})
	if err != nil {
		t.Fatalf("SealConfig: %v", err)
	}
	ch := models.AlertChannels{
		Id:           "ch-ssrf",
		Kind:         domain.ChannelKindWecom,
		ConfigCipher: cipher,
	}
	site := models.MonitoredSites{
		Id:         "site-1",
		Host:       "relay.example.com",
		Protocol:   domain.SiteProtocolSub2API,
		FailStreak: 3,
		LastError:  "upstream timeout",
	}
	ev := models.AlertEvents{
		Id:          "ev-ssrf",
		SiteId:      "site-1",
		Kind:        domain.AlertKindSiteError,
		GroupKey:    "__site__",
		GroupName:   "relay.example.com",
		TriggeredAt: time.Now(),
	}

	sendErr := svc.SendAlert(context.Background(), ch, site, ev, nil)
	if sendErr == nil {
		t.Fatalf("expected SSRF error for loopback webhook, got nil")
	}
	if IsRetryableDeliveryError(sendErr) {
		t.Fatalf("SSRF blocked delivery error must not be retryable, got err=%v", sendErr)
	}
}
