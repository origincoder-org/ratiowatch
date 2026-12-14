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
