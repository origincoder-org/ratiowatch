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
		{name: "PublicSiteNotFound", err: PublicSiteNotFound, refCode: RCPublicSiteNotFound, httpStatus: http.StatusNotFound, class: "notfound"},
		{name: "PublicSnapshotNotFound", err: PublicSnapshotNotFound, refCode: RCPublicSnapshotNotFound, httpStatus: http.StatusNotFound, class: "notfound"},
		{name: "PublicReportNotFound", err: PublicReportNotFound, refCode: RCPublicReportNotFound, httpStatus: http.StatusNotFound, class: "notfound"},
		{name: "PublicAppealNotFound", err: PublicAppealNotFound, refCode: RCPublicAppealNotFound, httpStatus: http.StatusNotFound, class: "notfound"},
		{name: "PublicSiteBlocked", err: PublicSiteBlocked, refCode: RCPublicSiteBlocked, httpStatus: http.StatusGone, class: "gone"},
		{name: "PublicRecheckCooldown", err: PublicRecheckCooldown, refCode: RCPublicRecheckCooldown, httpStatus: http.StatusTooManyRequests, class: "too_many_requests"},
	}

	// Pin numeric values so ref_codes never drift (钉住新增错误号数值，防止误改)
	if RCCaptchaRequired != 400016 ||
		RCCaptchaFailed != 400017 ||
		RCForbidden != 403000 ||
		RCPublicFeatureDisabled != 403007 ||
		RCPublicSiteNotFound != 404005 ||
		RCPublicSnapshotNotFound != 404006 ||
		RCPublicReportNotFound != 404007 ||
		RCPublicAppealNotFound != 404008 ||
		RCPublicSiteBlocked != 410001 ||
		RCPublicRecheckCooldown != 429001 {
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
}
