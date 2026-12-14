package domain

import "testing"

func TestAlertKindStability(t *testing.T) {
	// Pin persisted AlertKind values so shipped DB rows never silently drift (钉住持久化告警类型数值，防止后续误改)
	if AlertKindRatioChanged != 10 ||
		AlertKindGroupMissing != 20 ||
		AlertKindThresholdExceeded != 30 ||
		AlertKindGroupRenamed != 40 ||
		AlertKindSiteError != 50 {
		t.Fatalf("unexpected AlertKind values")
	}

	cases := []struct {
		name      string
		kind      AlertKind
		wantValid bool
		wantStr   string
	}{
		{
			name:      "ratio_changed",
			kind:      AlertKindRatioChanged,
			wantValid: true,
			wantStr:   "ratio_changed",
		},
		{
			name:      "group_missing",
			kind:      AlertKindGroupMissing,
			wantValid: true,
			wantStr:   "group_missing",
		},
		{
			name:      "threshold_exceeded",
			kind:      AlertKindThresholdExceeded,
			wantValid: true,
			wantStr:   "threshold_exceeded",
		},
		{
			name:      "group_renamed",
			kind:      AlertKindGroupRenamed,
			wantValid: true,
			wantStr:   "group_renamed",
		},
		{
			name:      "site_error",
			kind:      AlertKindSiteError,
			wantValid: true,
			wantStr:   "site_error",
		},
		{
			name:      "zero dirty value fails closed",
			kind:      AlertKind(0),
			wantValid: false,
			wantStr:   "unknown",
		},
		{
			name:      "unknown value fails closed",
			kind:      AlertKind(99),
			wantValid: false,
			wantStr:   "unknown",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.kind.Valid() != tc.wantValid {
				t.Fatalf("Valid() = %v, want %v", tc.kind.Valid(), tc.wantValid)
			}
			if tc.kind.String() != tc.wantStr {
				t.Fatalf("String() = %q, want %q", tc.kind.String(), tc.wantStr)
			}
			if tc.wantValid {
				parsed, ok := ParseAlertKind(tc.wantStr)
				if !ok || parsed != tc.kind {
					t.Fatalf("ParseAlertKind(%q) = (%v, %v), want (%v, true)", tc.wantStr, parsed, ok, tc.kind)
				}
			}
		})
	}

	if _, ok := ParseAlertKind("unknown"); ok {
		t.Fatalf("ParseAlertKind(unknown) must be rejected")
	}
	if _, ok := ParseAlertKind(""); ok {
		t.Fatalf("ParseAlertKind(empty) must be rejected")
	}
}

func TestChannelKindStability(t *testing.T) {
	// Pin persisted ChannelKind values so shipped DB rows never silently drift (钉住持久化渠道类型数值，防止后续误改)
	if ChannelKindWecom != 10 ||
		ChannelKindDingTalk != 20 ||
		ChannelKindTelegram != 30 ||
		ChannelKindFeishu != 40 ||
		ChannelKindWebhook != 50 {
		t.Fatalf("unexpected ChannelKind values")
	}

	cases := []struct {
		name      string
		kind      ChannelKind
		wantValid bool
		wantStr   string
	}{
		{
			name:      "wecom",
			kind:      ChannelKindWecom,
			wantValid: true,
			wantStr:   "wecom",
		},
		{
			name:      "dingtalk",
			kind:      ChannelKindDingTalk,
			wantValid: true,
			wantStr:   "dingtalk",
		},
		{
			name:      "telegram",
			kind:      ChannelKindTelegram,
			wantValid: true,
			wantStr:   "telegram",
		},
		{
			name:      "feishu",
			kind:      ChannelKindFeishu,
			wantValid: true,
			wantStr:   "feishu",
		},
		{
			name:      "webhook",
			kind:      ChannelKindWebhook,
			wantValid: true,
			wantStr:   "webhook",
		},
		{
			name:      "zero dirty value fails closed",
			kind:      ChannelKind(0),
			wantValid: false,
			wantStr:   "unknown",
		},
		{
			name:      "unknown value fails closed",
			kind:      ChannelKind(99),
			wantValid: false,
			wantStr:   "unknown",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.kind.Valid() != tc.wantValid {
				t.Fatalf("Valid() = %v, want %v", tc.kind.Valid(), tc.wantValid)
			}
			if tc.kind.String() != tc.wantStr {
				t.Fatalf("String() = %q, want %q", tc.kind.String(), tc.wantStr)
			}
			if tc.wantValid {
				parsed, ok := ParseChannelKind(tc.wantStr)
				if !ok || parsed != tc.kind {
					t.Fatalf("ParseChannelKind(%q) = (%v, %v), want (%v, true)", tc.wantStr, parsed, ok, tc.kind)
				}
			}
		})
	}

	for _, bad := range []string{"", "unknown", "lark", "slack", "FEISHU"} {
		if _, ok := ParseChannelKind(bad); ok {
			t.Fatalf("ParseChannelKind(%q) must be rejected", bad)
		}
	}
}

func TestResponseLanguageHelpers(t *testing.T) {
	cases := []struct {
		name           string
		raw            string
		wantParsed     ResponseLanguage
		wantParsedOK   bool
		wantNormalized ResponseLanguage
	}{
		{
			name:           "zh exact",
			raw:            "zh",
			wantParsed:     ResponseChinese,
			wantParsedOK:   true,
			wantNormalized: ResponseChinese,
		},
		{
			name:           "en exact",
			raw:            "en",
			wantParsed:     ResponseEnglish,
			wantParsedOK:   true,
			wantNormalized: ResponseEnglish,
		},
		{
			name:           "en uppercase trimmed",
			raw:            "  EN ",
			wantParsed:     ResponseEnglish,
			wantParsedOK:   true,
			wantNormalized: ResponseEnglish,
		},
		{
			name:           "empty falls back to zh",
			raw:            "",
			wantParsed:     "",
			wantParsedOK:   false,
			wantNormalized: ResponseChinese,
		},
		{
			name:           "unknown falls back to zh",
			raw:            "ja",
			wantParsed:     "",
			wantParsedOK:   false,
			wantNormalized: ResponseChinese,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParseResponseLanguage(tc.raw)
			if ok != tc.wantParsedOK || got != tc.wantParsed {
				t.Fatalf("ParseResponseLanguage(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.wantParsed, tc.wantParsedOK)
			}
			if norm := NormalizeResponseLanguage(tc.raw); norm != tc.wantNormalized {
				t.Fatalf("NormalizeResponseLanguage(%q) = %q, want %q", tc.raw, norm, tc.wantNormalized)
			}
		})
	}
}

func TestNormalizeMinDeltaBps(t *testing.T) {
	cases := []struct {
		name   string
		raw    int64
		want   int64
		wantOK bool
	}{
		{name: "zero disables filter", raw: 0, want: 0, wantOK: true},
		{name: "positive within range", raw: 500, want: 500, wantOK: true},
		{name: "max boundary accepted", raw: MaxMinDeltaBps, want: MaxMinDeltaBps, wantOK: true},
		{name: "negative rejected", raw: -1, want: 0, wantOK: false},
		{name: "above max rejected", raw: MaxMinDeltaBps + 1, want: 0, wantOK: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := NormalizeMinDeltaBps(tc.raw)
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("NormalizeMinDeltaBps(%d) = (%d, %v), want (%d, %v)", tc.raw, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
