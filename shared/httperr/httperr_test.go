package httperr_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/httperr"
)

func TestErrHTTPStatusMappings(t *testing.T) {
	cases := []struct {
		name           string
		err            error
		wantStatus     int
		wantCode       string
		wantRef        int64
		wantRetryAfter int64
		wantHeader     string
	}{
		{
			name:       "blocked public site returns 410 Gone",
			err:        bizerr.PublicSiteBlocked,
			wantStatus: http.StatusGone,
			wantCode:   httperr.EGone,
			wantRef:    bizerr.RCPublicSiteBlocked,
		},
		{
			name:           "recheck cooldown returns 429 Too Many Requests with retry_after_seconds",
			err:            bizerr.PublicRecheckCooldownAfter(45),
			wantStatus:     http.StatusTooManyRequests,
			wantCode:       httperr.ETooManyRequests,
			wantRef:        bizerr.RCPublicRecheckCooldown,
			wantRetryAfter: 45,
			wantHeader:     "45",
		},
		{
			name:           "site probe cooldown returns 429 Too Many Requests with retry_after_seconds",
			err:            bizerr.SiteProbeCooldownAfter(15),
			wantStatus:     http.StatusTooManyRequests,
			wantCode:       httperr.ETooManyRequests,
			wantRef:        bizerr.RCSiteProbeCooldown,
			wantRetryAfter: 15,
			wantHeader:     "15",
		},
		{
			name:       "forbidden returns 403 Forbidden",
			err:        bizerr.Forbidden,
			wantStatus: http.StatusForbidden,
			wantCode:   httperr.EForbidden,
			wantRef:    bizerr.RCForbidden,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/api/public/sites/example.com", nil)
			httperr.Err(rec, req, tc.err)

			if rec.Code != tc.wantStatus {
				t.Fatalf("HTTP status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if gotHeader := rec.Header().Get("Retry-After"); gotHeader != tc.wantHeader {
				t.Fatalf("Retry-After header = %q, want %q", gotHeader, tc.wantHeader)
			}
			var body struct {
				Code              string `json:"code"`
				Message           string `json:"message"`
				RefCode           int64  `json:"ref_code"`
				RetryAfterSeconds int64  `json:"retry_after_seconds"`
			}
			if err := sonic.ConfigStd.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			if body.Code != tc.wantCode {
				t.Fatalf("body.code = %q, want %q", body.Code, tc.wantCode)
			}
			if body.RefCode != tc.wantRef {
				t.Fatalf("body.ref_code = %d, want %d", body.RefCode, tc.wantRef)
			}
			if body.RetryAfterSeconds != tc.wantRetryAfter {
				t.Fatalf("body.retry_after_seconds = %d, want %d", body.RetryAfterSeconds, tc.wantRetryAfter)
			}
			if body.Message == "" {
				t.Fatalf("body.message should not be empty")
			}
		})
	}
}
