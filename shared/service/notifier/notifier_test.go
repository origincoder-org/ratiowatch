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

func TestLocalizedTemplatesRemarkAndAggregation(t *testing.T) {
	now := time.Date(2026, 12, 15, 2, 0, 0, 0, time.UTC) // 10:00:00 CST

	t.Run("zh templates include site remark when present", func(t *testing.T) {
		rc, err := RenderRatioChangedLang(domain.ResponseChinese, RatioChangedData{
			SiteHost:             "relay.example.com",
			SiteRemark:           "主力中转站",
			Protocol:             domain.SiteProtocolSub2API.String(),
			GroupName:            "claude-max",
			HasYesterdayBaseline: true,
			BaselineMicros:       1_000_000,
			TodayMicros:          1_500_000,
			DeltaBps:             5000,
			DirectionLabel:       DirectionLabel(domain.ResponseChinese, domain.DeltaDirectionUp),
			IsUp:                 true,
			NotificationTime:     now,
		})
		if err != nil {
			t.Fatalf("RenderRatioChangedLang(zh): %v", err)
		}
		for _, want := range []string{"主力中转站", "分组倍率上涨提醒", "+50%", "relay.example.com"} {
			if !strings.Contains(rc, want) {
				t.Fatalf("zh ratio_changed missing %q:\n%s", want, rc)
			}
		}

		agg, err := RenderAggregatedAlertsLang(domain.ResponseChinese, AggregatedAlertData{
			SiteHost:   "relay.example.com",
			SiteRemark: "主力中转站",
			Protocol:   domain.SiteProtocolSub2API.String(),
			Items: []AggregatedAlertItem{
				{
					Kind:            domain.AlertKindThresholdExceeded.String(),
					GroupName:       "claude-max",
					BaselineMicros:  1_000_000,
					TodayMicros:     2_500_000,
					ThresholdMicros: 2_000_000,
					ExceedMicros:    500_000,
				},
				{
					Kind:           domain.AlertKindRatioChanged.String(),
					GroupName:      "gpt-4o",
					BaselineMicros: 1_000_000,
					TodayMicros:    1_200_000,
					DeltaBps:       2000,
					IsUp:           true,
				},
			},
			NotificationTime: now,
		})
		if err != nil {
			t.Fatalf("RenderAggregatedAlertsLang(zh): %v", err)
		}
		for _, want := range []string{"站点单轮告警汇总（共 2 条）", "主力中转站", "claude-max", "gpt-4o", "+20%"} {
			if !strings.Contains(agg, want) {
				t.Fatalf("zh aggregated missing %q:\n%s", want, agg)
			}
		}
	})

	t.Run("all 7 English templates render cleanly with remark and formatters", func(t *testing.T) {
		outputs := make([]string, 0, 7)

		s1, err := RenderRatioChangedLang(domain.ResponseEnglish, RatioChangedData{
			SiteHost:             "relay.example.com",
			SiteRemark:           "Primary Relay",
			Protocol:             domain.SiteProtocolSub2API.String(),
			GroupName:            "claude-max",
			HasYesterdayBaseline: true,
			BaselineMicros:       1_000_000,
			TodayMicros:          1_250_000,
			DeltaBps:             2500,
			DirectionLabel:       DirectionLabel(domain.ResponseEnglish, domain.DeltaDirectionUp),
			IsUp:                 true,
			NotificationTime:     now,
		})
		if err != nil || !strings.Contains(s1, "Group Ratio Increased") || !strings.Contains(s1, "Primary Relay") {
			t.Fatalf("en ratio_changed failed: err=%v out=%s", err, s1)
		}
		outputs = append(outputs, s1)

		s2, err := RenderThresholdExceededLang(domain.ResponseEnglish, ThresholdExceededData{
			SiteHost:             "relay.example.com",
			SiteRemark:           "Primary Relay",
			Protocol:             domain.SiteProtocolSub2API.String(),
			GroupName:            "claude-max",
			HasYesterdayBaseline: true,
			BaselineMicros:       1_000_000,
			TodayMicros:          2_500_000,
			ThresholdMicros:      2_000_000,
			ExceedMicros:         500_000,
			DeltaBps:             15000,
			DirectionLabel:       DirectionLabel(domain.ResponseEnglish, domain.DeltaDirectionUp),
			HasBaselineChange:    true,
			NotificationTime:     now,
		})
		if err != nil || !strings.Contains(s2, "Group Ratio Exceeded Threshold") || !strings.Contains(s2, "Primary Relay") {
			t.Fatalf("en threshold_exceeded failed: err=%v out=%s", err, s2)
		}
		outputs = append(outputs, s2)

		s3, err := RenderGroupRenamedLang(domain.ResponseEnglish, GroupRenamedData{
			SiteHost:         "relay.example.com",
			SiteRemark:       "Primary Relay",
			Protocol:         domain.SiteProtocolSub2API.String(),
			PreviousName:     "old-claude",
			GroupName:        "new-claude",
			TodayMicros:      1_200_000,
			NotificationTime: now,
		})
		if err != nil || !strings.Contains(s3, "Followed Group Renamed") || !strings.Contains(s3, "old-claude") {
			t.Fatalf("en group_renamed failed: err=%v out=%s", err, s3)
		}
		outputs = append(outputs, s3)

		s4, err := RenderGroupMissingLang(domain.ResponseEnglish, GroupMissingData{
			SiteHost:         "relay.example.com",
			SiteRemark:       "Primary Relay",
			Protocol:         domain.SiteProtocolNewAPI.String(),
			GroupName:        "vip-group",
			Candidates:       []CandidateData{{Name: "svip-group", RatioMicros: 1_500_000}},
			NotificationTime: now,
		})
		if err != nil || !strings.Contains(s4, "Followed Group Missing or Renamed") || !strings.Contains(s4, "svip-group") {
			t.Fatalf("en group_missing failed: err=%v out=%s", err, s4)
		}
		outputs = append(outputs, s4)

		s5, err := RenderSiteErrorLang(domain.ResponseEnglish, SiteErrorData{
			SiteHost:         "relay.example.com",
			SiteRemark:       "Primary Relay",
			Protocol:         domain.SiteProtocolSub2API.String(),
			RatioPath:        "/api/v1/model-plaza",
			FailStreak:       3,
			LastError:        "upstream http 502",
			NotificationTime: now,
		})
		if err != nil || !strings.Contains(s5, "Site Probe Failed Consecutively") || !strings.Contains(s5, "Primary Relay") {
			t.Fatalf("en site_error failed: err=%v out=%s", err, s5)
		}
		outputs = append(outputs, s5)

		s6, err := RenderTestAlertLang(domain.ResponseEnglish, TestAlertData{
			ChannelName:      "Ops Bot",
			ChannelKindLabel: ChannelKindLabel(domain.ResponseEnglish, domain.ChannelKindFeishu),
			NotificationTime: now,
		})
		if err != nil || !strings.Contains(s6, "Alert Channel Test Succeeded") || !strings.Contains(s6, "Feishu") {
			t.Fatalf("en test_alert failed: err=%v out=%s", err, s6)
		}
		outputs = append(outputs, s6)

		s7, err := RenderAggregatedAlertsLang(domain.ResponseEnglish, AggregatedAlertData{
			SiteHost:   "relay.example.com",
			SiteRemark: "Primary Relay",
			Protocol:   domain.SiteProtocolNewAPI.String(),
			Items: []AggregatedAlertItem{
				{
					Kind:           domain.AlertKindRatioChanged.String(),
					GroupName:      "claude-max",
					BaselineMicros: 1_000_000,
					TodayMicros:    1_300_000,
					DeltaBps:       3000,
					IsUp:           true,
				},
				{
					Kind:          domain.AlertKindGroupMissing.String(),
					GroupName:     "old-group",
					CandidateHint: "new-group",
				},
			},
			NotificationTime: now,
		})
		if err != nil || !strings.Contains(s7, "Site Alert Summary (2 alerts)") || !strings.Contains(s7, "Primary Relay") {
			t.Fatalf("en aggregated failed: err=%v out=%s", err, s7)
		}
		outputs = append(outputs, s7)

		for idx, out := range outputs {
			ding := FormatForDingTalk(out)
			if strings.Contains(ding, "<font") || strings.Contains(ding, "</font>") {
				t.Fatalf("template #%d FormatForDingTalk leaked font tag:\n%s", idx+1, ding)
			}
			tg := FormatForTelegram(out)
			if strings.Contains(tg, "<font") {
				t.Fatalf("template #%d FormatForTelegram leaked font tag:\n%s", idx+1, tg)
			}
		}
	})
}

func TestSendAggregatedAlertsWithLangSendsSingleRequest(t *testing.T) {
	var (
		callCount int
		lastBody  string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		buf := make([]byte, 8192)
		n, _ := r.Body.Read(buf)
		lastBody = string(buf[:n])
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	t.Cleanup(srv.Close)

	kr := testNotifierKeyring(t)
	svc := New(kr, WithHTTPClientForTest(srv.Client()))
	cipher, err := svc.SealConfig("ch-agg", domain.ChannelKindWecom, Config{WebhookURL: srv.URL + "/hook"})
	if err != nil {
		t.Fatalf("SealConfig: %v", err)
	}
	ch := models.AlertChannels{
		Id:           "ch-agg",
		Kind:         domain.ChannelKindWecom,
		Name:         "Ops",
		ConfigCipher: cipher,
	}
	site := models.MonitoredSites{
		Id:       "site-1",
		Host:     "relay.example.com",
		Remark:   "Prod Relay",
		Protocol: domain.SiteProtocolSub2API,
	}
	now := time.Now()
	items := []AlertPayloadItem{
		{
			Event: models.AlertEvents{
				Id:                  "ev-1",
				SiteId:              "site-1",
				Kind:                domain.AlertKindRatioChanged,
				GroupName:           "claude-max",
				BaselineRatioMicros: 1_000_000,
				TodayRatioMicros:    1_300_000,
				DeltaBps:            3000,
				TriggeredAt:         now,
			},
		},
		{
			Event: models.AlertEvents{
				Id:                  "ev-2",
				SiteId:              "site-1",
				Kind:                domain.AlertKindRatioChanged,
				GroupName:           "gpt-4o",
				BaselineRatioMicros: 1_000_000,
				TodayRatioMicros:    800_000,
				DeltaBps:            -2000,
				TriggeredAt:         now,
			},
		},
	}

	if err := svc.SendAggregatedAlertsWithLang(context.Background(), ch, site, items, domain.ResponseEnglish); err != nil {
		t.Fatalf("SendAggregatedAlertsWithLang: %v", err)
	}
	if callCount != 1 {
		t.Fatalf("outbound HTTP call count = %d, want 1", callCount)
	}
	for _, want := range []string{"Site Alert Summary (2 alerts)", "Prod Relay", "claude-max", "gpt-4o"} {
		if !strings.Contains(lastBody, want) {
			t.Fatalf("aggregated payload missing %q:\n%s", want, lastBody)
		}
	}
}
