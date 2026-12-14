package bizerr

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestErrorCodeTableAndLocales(t *testing.T) {
	cases := []struct {
		name       string
		err        *BizError
		refCode    int64
		httpStatus int
		class      string
	}{
		{name: "CaptchaRequired", err: CaptchaRequired, refCode: RCCaptchaRequired, httpStatus: http.StatusBadRequest, class: "invalid"},
		{name: "CaptchaFailed", err: CaptchaFailed, refCode: RCCaptchaFailed, httpStatus: http.StatusBadRequest, class: "invalid"},
		{name: "Forbidden", err: Forbidden, refCode: RCForbidden, httpStatus: http.StatusForbidden, class: "forbidden"},
		{name: "PublicFeatureDisabled", err: PublicFeatureDisabled, refCode: RCPublicFeatureDisabled, httpStatus: http.StatusForbidden, class: "forbidden"},
		{name: "SiteQuotaExceeded", err: SiteQuotaExceeded, refCode: RCSiteQuotaExceeded, httpStatus: http.StatusForbidden, class: "forbidden"},
		{name: "ChannelQuotaExceeded", err: ChannelQuotaExceeded, refCode: RCChannelQuotaExceeded, httpStatus: http.StatusForbidden, class: "forbidden"},
		{name: "PublicSiteNotFound", err: PublicSiteNotFound, refCode: RCPublicSiteNotFound, httpStatus: http.StatusNotFound, class: "notfound"},
		{name: "PublicSnapshotNotFound", err: PublicSnapshotNotFound, refCode: RCPublicSnapshotNotFound, httpStatus: http.StatusNotFound, class: "notfound"},
		{name: "PublicReportNotFound", err: PublicReportNotFound, refCode: RCPublicReportNotFound, httpStatus: http.StatusNotFound, class: "notfound"},
		{name: "PublicAppealNotFound", err: PublicAppealNotFound, refCode: RCPublicAppealNotFound, httpStatus: http.StatusNotFound, class: "notfound"},
		{name: "SessionNotFound", err: SessionNotFound, refCode: RCSessionNotFound, httpStatus: http.StatusNotFound, class: "notfound"},
		{name: "PublicSiteBlocked", err: PublicSiteBlocked, refCode: RCPublicSiteBlocked, httpStatus: http.StatusGone, class: "gone"},
		{name: "PublicRecheckCooldown", err: PublicRecheckCooldown, refCode: RCPublicRecheckCooldown, httpStatus: http.StatusTooManyRequests, class: "too_many_requests"},
		{name: "SiteProbeCooldown", err: SiteProbeCooldown, refCode: RCSiteProbeCooldown, httpStatus: http.StatusTooManyRequests, class: "too_many_requests"},
	}

	// Pin numeric values so ref_codes never drift (钉住新增错误号数值，防止误改)
	if RCCaptchaRequired != 400016 ||
		RCCaptchaFailed != 400017 ||
		RCForbidden != 403000 ||
		RCPublicFeatureDisabled != 403007 ||
		RCSiteQuotaExceeded != 403008 ||
		RCChannelQuotaExceeded != 403009 ||
		RCPublicSiteNotFound != 404005 ||
		RCPublicSnapshotNotFound != 404006 ||
		RCPublicReportNotFound != 404007 ||
		RCPublicAppealNotFound != 404008 ||
		RCSessionNotFound != 404009 ||
		RCPublicSiteBlocked != 410001 ||
		RCPublicRecheckCooldown != 429001 ||
		RCSiteProbeCooldown != 429002 {
		t.Fatalf("unexpected ref_code constant values")
	}

	zhCtx := SetLang(context.Background(), LangZh)
	enCtx := SetLang(context.Background(), LangEn)

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.err.RefCode != tc.refCode {
				t.Fatalf("RefCode = %d, want %d", tc.err.RefCode, tc.refCode)
			}
			if tc.err.StatusCode() != tc.httpStatus {
				t.Fatalf("StatusCode() = %d, want %d", tc.err.StatusCode(), tc.httpStatus)
			}
			if tc.err.Code != tc.class {
				t.Fatalf("Code = %q, want %q", tc.err.Code, tc.class)
			}
			zhMsg := tc.err.WithContext(zhCtx).Localize()
			if zhMsg == "" || zhMsg == tc.err.RefMsgId {
				t.Fatalf("missing zh locale for %s: %q", tc.err.RefMsgId, zhMsg)
			}
			enMsg := tc.err.WithContext(enCtx).Localize()
			if enMsg == "" || enMsg == tc.err.RefMsgId {
				t.Fatalf("missing en locale for %s: %q", tc.err.RefMsgId, enMsg)
			}
		})
	}

	cooldown := PublicRecheckCooldownAfter(180)
	if !errors.Is(cooldown, PublicRecheckCooldown) {
		t.Fatalf("PublicRecheckCooldownAfter must match PublicRecheckCooldown via errors.Is")
	}
	if !strings.Contains(cooldown.WithContext(zhCtx).Localize(), "180") {
		t.Fatalf("zh cooldown message should contain retry seconds")
	}
	if !strings.Contains(cooldown.WithContext(enCtx).Localize(), "180") {
		t.Fatalf("en cooldown message should contain retry seconds")
	}
	if cooldown.RetryAfter != 180 {
		t.Fatalf("cooldown.RetryAfter = %d, want 180", cooldown.RetryAfter)
	}

	probeCooldown := SiteProbeCooldownAfter(15)
	if !errors.Is(probeCooldown, SiteProbeCooldown) || probeCooldown.RetryAfter != 15 {
		t.Fatalf("SiteProbeCooldownAfter(15) mismatch: err=%v retryAfter=%d", probeCooldown, probeCooldown.RetryAfter)
	}
	if !strings.Contains(probeCooldown.WithContext(zhCtx).Localize(), "15") ||
		!strings.Contains(probeCooldown.WithContext(enCtx).Localize(), "15") {
		t.Fatalf("probe cooldown message should contain retry seconds")
	}

	siteQuota := SiteQuotaExceededWithLimit(50)
	if !errors.Is(siteQuota, SiteQuotaExceeded) ||
		!strings.Contains(siteQuota.WithContext(zhCtx).Localize(), "50") ||
		!strings.Contains(siteQuota.WithContext(enCtx).Localize(), "50") {
		t.Fatalf("SiteQuotaExceededWithLimit(50) mismatch")
	}

	chQuota := ChannelQuotaExceededWithLimit(20)
	if !errors.Is(chQuota, ChannelQuotaExceeded) ||
		!strings.Contains(chQuota.WithContext(zhCtx).Localize(), "20") ||
		!strings.Contains(chQuota.WithContext(enCtx).Localize(), "20") {
		t.Fatalf("ChannelQuotaExceededWithLimit(20) mismatch")
	}
}
