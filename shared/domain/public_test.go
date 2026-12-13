package domain

import (
	"testing"
)

func TestUserRole(t *testing.T) {
	cases := []struct {
		name    string
		role    UserRole
		valid   bool
		isAdmin bool
		str     string
	}{
		{
			name:    "user",
			role:    UserRoleUser,
			valid:   true,
			isAdmin: false,
			str:     "user",
		},
		{
			name:    "admin",
			role:    UserRoleAdmin,
			valid:   true,
			isAdmin: true,
			str:     "admin",
		},
		{
			name:    "zero dirty value fails closed",
			role:    UserRole(0),
			valid:   false,
			isAdmin: false,
			str:     "unknown",
		},
		{
			name:    "unknown value fails closed",
			role:    UserRole(99),
			valid:   false,
			isAdmin: false,
			str:     "unknown",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.role.Valid() != tc.valid {
				t.Fatalf("Valid() = %v, want %v", tc.role.Valid(), tc.valid)
			}
			if tc.role.IsAdmin() != tc.isAdmin {
				t.Fatalf("IsAdmin() = %v, want %v", tc.role.IsAdmin(), tc.isAdmin)
			}
			if tc.role.String() != tc.str {
				t.Fatalf("String() = %q, want %q", tc.role.String(), tc.str)
			}
		})
	}

	if r, ok := ParseUserRole("admin"); !ok || r != UserRoleAdmin {
		t.Fatalf("ParseUserRole(admin) = (%v, %v), want (UserRoleAdmin, true)", r, ok)
	}
	if r, ok := ParseUserRole("user"); !ok || r != UserRoleUser {
		t.Fatalf("ParseUserRole(user) = (%v, %v), want (UserRoleUser, true)", r, ok)
	}
	if _, ok := ParseUserRole("superadmin"); ok {
		t.Fatalf("ParseUserRole(superadmin) should be rejected")
	}
}

func TestPublicEnumsStability(t *testing.T) {
	// Pin persisted numeric values so shipped enums can never silently drift (钉住持久化枚举数值，防止后续误改)
	if PublicSiteStatusActive != 10 || PublicSiteStatusUnreachable != 20 || PublicSiteStatusBlocked != 30 {
		t.Fatalf("unexpected PublicSiteStatus values")
	}
	if PublicBadgeNone != 0 || PublicBadgeOfficialVerified != 10 || PublicBadgeCommunitySponsor != 20 {
		t.Fatalf("unexpected PublicBadgeKind values")
	}
	if PublicSourceQuickCheck != 10 || PublicSourceAdminSubmit != 20 || PublicSourceOfficialClaim != 30 {
		t.Fatalf("unexpected PublicSourceKind values")
	}
	if PublicSnapshotStatusSuccess != 10 || PublicSnapshotStatusFailed != 20 {
		t.Fatalf("unexpected PublicSnapshotStatus values")
	}
	if PublicReportStatusDraft != 10 || PublicReportStatusPublished != 20 {
		t.Fatalf("unexpected PublicReportStatus values")
	}
	if PublicAppealTypeDataDispute != 10 || PublicAppealTypeTakedownRequest != 20 || PublicAppealTypeOfficialClaim != 30 {
		t.Fatalf("unexpected PublicAppealType values")
	}
	if PublicAppealStatusPending != 10 || PublicAppealStatusAccepted != 20 || PublicAppealStatusRejected != 30 {
		t.Fatalf("unexpected PublicAppealStatus values")
	}

	if PublicSiteStatus(99).Valid() || PublicSiteStatus(99).AllowsPublicView() {
		t.Fatalf("unknown PublicSiteStatus must fail closed")
	}
	if PublicSiteStatusBlocked.AllowsPublicView() {
		t.Fatalf("blocked site must not allow public view")
	}
	if !PublicSiteStatusActive.AllowsPublicView() || !PublicSiteStatusUnreachable.AllowsPublicView() {
		t.Fatalf("active and unreachable sites must allow public view")
	}
	if PublicReportStatus(99).Valid() || PublicReportStatus(99).IsPublished() {
		t.Fatalf("unknown PublicReportStatus must fail closed")
	}
	if PublicReportStatusDraft.IsPublished() {
		t.Fatalf("draft report must not be published")
	}
	if !PublicReportStatusPublished.IsPublished() {
		t.Fatalf("published report must report IsPublished=true")
	}

	if v, ok := ParsePublicSiteStatus("blocked"); !ok || v != PublicSiteStatusBlocked {
		t.Fatalf("ParsePublicSiteStatus(blocked) failed")
	}
	if _, ok := ParsePublicSiteStatus("deleted"); ok {
		t.Fatalf("ParsePublicSiteStatus(deleted) must fail")
	}
	if v, ok := ParsePublicBadgeKind("official_verified"); !ok || v != PublicBadgeOfficialVerified {
		t.Fatalf("ParsePublicBadgeKind(official_verified) failed")
	}
	if v, ok := ParsePublicBadgeKind("none"); !ok || v != PublicBadgeNone {
		t.Fatalf("ParsePublicBadgeKind(none) failed")
	}
	if _, ok := ParsePublicBadgeKind("vip"); ok {
		t.Fatalf("ParsePublicBadgeKind(vip) must fail")
	}
	if v, ok := ParsePublicSourceKind("quick_check"); !ok || v != PublicSourceQuickCheck {
		t.Fatalf("ParsePublicSourceKind(quick_check) failed")
	}
	if v, ok := ParsePublicSnapshotStatus("success"); !ok || v != PublicSnapshotStatusSuccess {
		t.Fatalf("ParsePublicSnapshotStatus(success) failed")
	}
	if v, ok := ParsePublicReportStatus("published"); !ok || v != PublicReportStatusPublished {
		t.Fatalf("ParsePublicReportStatus(published) failed")
	}
	if v, ok := ParsePublicAppealType("takedown_request"); !ok || v != PublicAppealTypeTakedownRequest {
		t.Fatalf("ParsePublicAppealType(takedown_request) failed")
	}
	if v, ok := ParsePublicAppealStatus("accepted"); !ok || v != PublicAppealStatusAccepted {
		t.Fatalf("ParsePublicAppealStatus(accepted) failed")
	}
}

func TestShortID(t *testing.T) {
	id, err := GenerateShortID()
	if err != nil {
		t.Fatalf("GenerateShortID() error: %v", err)
	}
	if !ValidShortID(id) {
		t.Fatalf("generated id %q failed ValidShortID", id)
	}

	cases := []struct {
		in   string
		want bool
	}{
		{in: "aB39xZ01", want: true},
		{in: "00000000", want: true},
		{in: "short", want: false},
		{in: "tooLong12", want: false},
		{in: "aB39-Z01", want: false},
		{in: "aB39_Z01", want: false},
		{in: "", want: false},
	}
	for _, tc := range cases {
		if got := ValidShortID(tc.in); got != tc.want {
			t.Fatalf("ValidShortID(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestMedianRatioMicros(t *testing.T) {
	cases := []struct {
		name string
		in   []int64
		want int64
	}{
		{name: "empty", in: nil, want: 0},
		{name: "single", in: []int64{1_500_000}, want: 1_500_000},
		{name: "odd unsorted", in: []int64{3_000_000, 1_000_000, 2_000_000}, want: 2_000_000},
		{name: "even exact", in: []int64{4_000_000, 1_000_000, 2_000_000, 3_000_000}, want: 2_500_000},
		{name: "even integer truncation", in: []int64{1, 2}, want: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inCopy := append([]int64(nil), tc.in...)
			got := MedianRatioMicros(tc.in)
			if got != tc.want {
				t.Fatalf("MedianRatioMicros(%v) = %d, want %d", tc.in, got, tc.want)
			}
			for i := range tc.in {
				if tc.in[i] != inCopy[i] {
					t.Fatalf("MedianRatioMicros mutated input slice")
				}
			}
		})
	}
}

func TestGroupsHash(t *testing.T) {
	a := []PublicGroupDigest{
		{GroupKey: "id:2", Name: "Claude", RatioMicros: 1_500_000},
		{GroupKey: "id:1", Name: "Default", RatioMicros: 1_000_000},
	}
	b := []PublicGroupDigest{
		{GroupKey: "id:1", Name: "Default", RatioMicros: 1_000_000},
		{GroupKey: "id:2", Name: "Claude", RatioMicros: 1_500_000},
	}
	c := []PublicGroupDigest{
		{GroupKey: "id:1", Name: "Default", RatioMicros: 1_000_000},
		{GroupKey: "id:2", Name: "Claude", RatioMicros: 1_600_000},
	}

	ha := GroupsHash(a)
	hb := GroupsHash(b)
	hc := GroupsHash(c)
	if len(ha) != 64 {
		t.Fatalf("expected 64-char sha256 hex, got len=%d", len(ha))
	}
	if ha != hb {
		t.Fatalf("GroupsHash should be order-independent: %s != %s", ha, hb)
	}
	if ha == hc {
		t.Fatalf("GroupsHash must change when ratio changes")
	}
}

func TestValidMonthKeyAndOfficialURL(t *testing.T) {
	if !ValidMonthKey("2026-12") || !ValidMonthKey("2025-01") {
		t.Fatalf("valid month keys rejected")
	}
	if ValidMonthKey("2026-13") || ValidMonthKey("2026-1") || ValidMonthKey("2026-12-01") || ValidMonthKey("") {
		t.Fatalf("invalid month keys accepted")
	}

	if got, err := NormalizeOfficialURL(""); err != nil || got != "" {
		t.Fatalf("empty official url should be allowed, got (%q, %v)", got, err)
	}
	if got, err := NormalizeOfficialURL("https://relay.example.com/pricing"); err != nil || got != "https://relay.example.com/pricing" {
		t.Fatalf("valid https official url rejected: (%q, %v)", got, err)
	}
	for _, bad := range []string{
		"http://relay.example.com",
		"https://127.0.0.1",
		"https://user:pass@relay.example.com",
		"https://localhost/test",
		"javascript:alert(1)",
	} {
		if _, err := NormalizeOfficialURL(bad); err == nil {
			t.Fatalf("expected NormalizeOfficialURL(%q) to fail", bad)
		}
	}
}
