package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math/big"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	// ShortIDLength is the fixed length of Base62 public snapshot short codes (公开快照短码固定 8 位 Base62)
	ShortIDLength = 8

	base62Alphabet    = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	maxOfficialURLLen = 512
)

var (
	base62Radix           = big.NewInt(int64(len(base62Alphabet)))
	errInvalidOfficialURL = errors.New("invalid official url")
)

// PublicSiteStatus is the persisted public_sites.status; never renumber shipped values
// (public_sites.status 的持久化枚举，已发布数值禁止改动)
type PublicSiteStatus int16

const (
	PublicSiteStatusActive      PublicSiteStatus = 10 // Observed publicly and scheduled (正常公开观测)
	PublicSiteStatusUnreachable PublicSiteStatus = 20 // Consecutive probe failures; historical archive kept (连续失败暂不可达，保留历史档案)
	PublicSiteStatusBlocked     PublicSiteStatus = 30 // Soft-blocked on appeal or compliance; returns 410 Gone (应申诉或合规软屏蔽，返回 410)
)

// Valid reports whether the public site status is recognized (判断公开站状态是否有效)
func (s PublicSiteStatus) Valid() bool {
	return s == PublicSiteStatusActive || s == PublicSiteStatusUnreachable || s == PublicSiteStatusBlocked
}

// IsBlocked reports whether the site is soft-blocked (判断公开站是否已被软屏蔽)
func (s PublicSiteStatus) IsBlocked() bool {
	return s == PublicSiteStatusBlocked
}

// AllowsPublicView reports whether the site archive can be shown publicly; unknown values fail closed
// (判断公开站是否允许对外展示；未知或脏值一律拒绝)
func (s PublicSiteStatus) AllowsPublicView() bool {
	return s == PublicSiteStatusActive || s == PublicSiteStatusUnreachable
}

// String returns the stable API name (返回对外稳定公开站状态名)
func (s PublicSiteStatus) String() string {
	switch s {
	case PublicSiteStatusActive:
		return "active"
	case PublicSiteStatusUnreachable:
		return "unreachable"
	case PublicSiteStatusBlocked:
		return "blocked"
	default:
		return "unknown"
	}
}

// ParsePublicSiteStatus parses an API status string; unknown values are rejected
// (解析公开站状态字符串，未知取值一律拒绝)
func ParsePublicSiteStatus(s string) (PublicSiteStatus, bool) {
	switch s {
	case PublicSiteStatusActive.String():
		return PublicSiteStatusActive, true
	case PublicSiteStatusUnreachable.String():
		return PublicSiteStatusUnreachable, true
	case PublicSiteStatusBlocked.String():
		return PublicSiteStatusBlocked, true
	default:
		return 0, false
	}
}

// PublicBadgeKind is the persisted public_sites.verified_badge; never renumber shipped values
// (public_sites.verified_badge 的持久化透明徽章枚举，已发布数值禁止改动)
type PublicBadgeKind int16

const (
	PublicBadgeNone             PublicBadgeKind = 0  // Ordinary publicly observed relay (普通公开观测站)
	PublicBadgeOfficialVerified PublicBadgeKind = 10 // Verified by relay owner via DNS TXT or public statement (官方自证公开站)
	PublicBadgeCommunitySponsor PublicBadgeKind = 20 // Disclosed community sponsor with rel="sponsored" (社区赞助站)
)

// Valid reports whether the badge kind is recognized (判断透明徽章类型是否有效)
func (b PublicBadgeKind) Valid() bool {
	return b == PublicBadgeNone || b == PublicBadgeOfficialVerified || b == PublicBadgeCommunitySponsor
}

// String returns the stable API name (返回对外稳定徽章名称)
func (b PublicBadgeKind) String() string {
	switch b {
	case PublicBadgeNone:
		return "none"
	case PublicBadgeOfficialVerified:
		return "official_verified"
	case PublicBadgeCommunitySponsor:
		return "community_sponsor"
	default:
		return "unknown"
	}
}

// ParsePublicBadgeKind parses an API badge string; unknown values are rejected
// (解析透明徽章字符串，未知取值一律拒绝)
func ParsePublicBadgeKind(s string) (PublicBadgeKind, bool) {
	switch s {
	case PublicBadgeNone.String():
		return PublicBadgeNone, true
	case PublicBadgeOfficialVerified.String():
		return PublicBadgeOfficialVerified, true
	case PublicBadgeCommunitySponsor.String():
		return PublicBadgeCommunitySponsor, true
	default:
		return 0, false
	}
}

// PublicSourceKind is the persisted public_sites.source_kind; never renumber shipped values
// (public_sites.source_kind 的持久化入池来源枚举，已发布数值禁止改动)
type PublicSourceKind int16

const (
	PublicSourceQuickCheck    PublicSourceKind = 10 // Opt-in snapshot from homepage quick check (首页试测勾选公开)
	PublicSourceAdminSubmit   PublicSourceKind = 20 // Seeded by administrator (管理员录入)
	PublicSourceOfficialClaim PublicSourceKind = 30 // Submitted via official owner verification (站长自证申请)
)

// Valid reports whether the source kind is recognized (判断入池来源是否有效)
func (k PublicSourceKind) Valid() bool {
	return k == PublicSourceQuickCheck || k == PublicSourceAdminSubmit || k == PublicSourceOfficialClaim
}

// String returns the stable API name (返回对外稳定入池来源名)
func (k PublicSourceKind) String() string {
	switch k {
	case PublicSourceQuickCheck:
		return "quick_check"
	case PublicSourceAdminSubmit:
		return "admin_submit"
	case PublicSourceOfficialClaim:
		return "official_claim"
	default:
		return "unknown"
	}
}

// ParsePublicSourceKind parses an API source kind string; unknown values are rejected
// (解析入池来源字符串，未知取值一律拒绝)
func ParsePublicSourceKind(s string) (PublicSourceKind, bool) {
	switch s {
	case PublicSourceQuickCheck.String():
		return PublicSourceQuickCheck, true
	case PublicSourceAdminSubmit.String():
		return PublicSourceAdminSubmit, true
	case PublicSourceOfficialClaim.String():
		return PublicSourceOfficialClaim, true
	default:
		return 0, false
	}
}

// PublicSnapshotStatus is the persisted public_snapshots.status; never renumber shipped values
// (public_snapshots.status 的持久化快照状态枚举，已发布数值禁止改动)
type PublicSnapshotStatus int16

const (
	PublicSnapshotStatusSuccess PublicSnapshotStatus = 10 // Probe succeeded with >= 1 groups (探测成功且有分组)
	PublicSnapshotStatusFailed  PublicSnapshotStatus = 20 // Probe failed or returned zero groups (探测失败或无分组)
)

// Valid reports whether the snapshot status is recognized (判断快照状态是否有效)
func (s PublicSnapshotStatus) Valid() bool {
	return s == PublicSnapshotStatusSuccess || s == PublicSnapshotStatusFailed
}

// String returns the stable API name (返回对外稳定快照状态名)
func (s PublicSnapshotStatus) String() string {
	switch s {
	case PublicSnapshotStatusSuccess:
		return "success"
	case PublicSnapshotStatusFailed:
		return "failed"
	default:
		return "unknown"
	}
}

// ParsePublicSnapshotStatus parses an API snapshot status string; unknown values are rejected
// (解析快照状态字符串，未知取值一律拒绝)
func ParsePublicSnapshotStatus(s string) (PublicSnapshotStatus, bool) {
	switch s {
	case PublicSnapshotStatusSuccess.String():
		return PublicSnapshotStatusSuccess, true
	case PublicSnapshotStatusFailed.String():
		return PublicSnapshotStatusFailed, true
	default:
		return 0, false
	}
}

// PublicReportStatus is the persisted public_monthly_reports.status; never renumber shipped values
// (public_monthly_reports.status 的持久化月报状态枚举，已发布数值禁止改动)
type PublicReportStatus int16

const (
	PublicReportStatusDraft     PublicReportStatus = 10 // Draft visible only to admins (草稿态，仅管理员可见)
	PublicReportStatusPublished PublicReportStatus = 20 // Published to public /reports and sitemap (已发布公开可见)
)

// Valid reports whether the report status is recognized (判断月报状态是否有效)
func (s PublicReportStatus) Valid() bool {
	return s == PublicReportStatusDraft || s == PublicReportStatusPublished
}

// IsPublished reports whether the report is publicly visible; unknown values fail closed
// (判断月报是否已公开上线；未知或脏值一律走拒绝侧)
func (s PublicReportStatus) IsPublished() bool {
	return s == PublicReportStatusPublished
}

// String returns the stable API name (返回对外稳定月报状态名)
func (s PublicReportStatus) String() string {
	switch s {
	case PublicReportStatusDraft:
		return "draft"
	case PublicReportStatusPublished:
		return "published"
	default:
		return "unknown"
	}
}

// ParsePublicReportStatus parses an API report status string; unknown values are rejected
// (解析月报状态字符串，未知取值一律拒绝)
func ParsePublicReportStatus(s string) (PublicReportStatus, bool) {
	switch s {
	case PublicReportStatusDraft.String():
		return PublicReportStatusDraft, true
	case PublicReportStatusPublished.String():
		return PublicReportStatusPublished, true
	default:
		return 0, false
	}
}

// PublicAppealType is the persisted public_appeals.appeal_type; never renumber shipped values
// (public_appeals.appeal_type 的持久化申诉类型枚举，已发布数值禁止改动)
type PublicAppealType int16

const (
	PublicAppealTypeDataDispute     PublicAppealType = 10 // Data accuracy dispute (数据异议)
	PublicAppealTypeTakedownRequest PublicAppealType = 20 // Request soft-blocking of public profile (申请下架)
	PublicAppealTypeOfficialClaim   PublicAppealType = 30 // Relay owner self-verification claim (官方自证)
)

// Valid reports whether the appeal type is recognized (判断申诉类型是否有效)
func (t PublicAppealType) Valid() bool {
	return t == PublicAppealTypeDataDispute || t == PublicAppealTypeTakedownRequest || t == PublicAppealTypeOfficialClaim
}

// String returns the stable API name (返回对外稳定申诉类型名)
func (t PublicAppealType) String() string {
	switch t {
	case PublicAppealTypeDataDispute:
		return "data_dispute"
	case PublicAppealTypeTakedownRequest:
		return "takedown_request"
	case PublicAppealTypeOfficialClaim:
		return "official_claim"
	default:
		return "unknown"
	}
}

// ParsePublicAppealType parses an API appeal type string; unknown values are rejected
// (解析申诉类型字符串，未知取值一律拒绝)
func ParsePublicAppealType(s string) (PublicAppealType, bool) {
	switch s {
	case PublicAppealTypeDataDispute.String():
		return PublicAppealTypeDataDispute, true
	case PublicAppealTypeTakedownRequest.String():
		return PublicAppealTypeTakedownRequest, true
	case PublicAppealTypeOfficialClaim.String():
		return PublicAppealTypeOfficialClaim, true
	default:
		return 0, false
	}
}

// PublicAppealStatus is the persisted public_appeals.status; never renumber shipped values
// (public_appeals.status 的持久化申诉处理状态枚举，已发布数值禁止改动)
type PublicAppealStatus int16

const (
	PublicAppealStatusPending  PublicAppealStatus = 10 // Awaiting admin review (待处理)
	PublicAppealStatusAccepted PublicAppealStatus = 20 // Accepted by admin (已采纳)
	PublicAppealStatusRejected PublicAppealStatus = 30 // Rejected by admin (已驳回)
)

// Valid reports whether the appeal status is recognized (判断申诉处理状态是否有效)
func (s PublicAppealStatus) Valid() bool {
	return s == PublicAppealStatusPending || s == PublicAppealStatusAccepted || s == PublicAppealStatusRejected
}

// String returns the stable API name (返回对外稳定申诉处理状态名)
func (s PublicAppealStatus) String() string {
	switch s {
	case PublicAppealStatusPending:
		return "pending"
	case PublicAppealStatusAccepted:
		return "accepted"
	case PublicAppealStatusRejected:
		return "rejected"
	default:
		return "unknown"
	}
}

// ParsePublicAppealStatus parses an API appeal status string; unknown values are rejected
// (解析申诉处理状态字符串，未知取值一律拒绝)
func ParsePublicAppealStatus(s string) (PublicAppealStatus, bool) {
	switch s {
	case PublicAppealStatusPending.String():
		return PublicAppealStatusPending, true
	case PublicAppealStatusAccepted.String():
		return PublicAppealStatusAccepted, true
	case PublicAppealStatusRejected.String():
		return PublicAppealStatusRejected, true
	default:
		return 0, false
	}
}

// ValidShortID reports whether s is a valid 8-character Base62 snapshot short code
// (校验 s 是否为合法的 8 位 Base62 公开快照短码)
func ValidShortID(s string) bool {
	if len(s) != ShortIDLength {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		isUpper := c >= 'A' && c <= 'Z'
		isLower := c >= 'a' && c <= 'z'
		if !isDigit && !isUpper && !isLower {
			return false
		}
	}
	return true
}

// GenerateShortID creates a cryptographically random 8-character Base62 short code
// (生成密码学随机的 8 位 Base62 短码)
func GenerateShortID() (string, error) {
	buf := make([]byte, ShortIDLength)
	for i := range buf {
		n, err := rand.Int(rand.Reader, base62Radix)
		if err != nil {
			return "", err
		}
		buf[i] = base62Alphabet[n.Int64()]
	}
	return string(buf), nil
}

// MedianRatioMicros computes the integer median of micro-ratio values without mutating the input slice.
// For an even number of elements, it returns (sorted[n/2-1] + sorted[n/2]) / 2 using integer arithmetic
// (计算微倍率切片的整数中位数，不修改原切片；偶数项采用 (sorted[n/2-1] + sorted[n/2]) / 2 整数口径)
func MedianRatioMicros(values []int64) int64 {
	n := len(values)
	if n == 0 {
		return 0
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	mid := n / 2
	if n%2 == 1 {
		return sorted[mid]
	}
	// Overflow-safe integer average matching (a+b)/2 for non-negative micro-ratios (防止大数相加溢出的整数平均)
	a := sorted[mid-1]
	b := sorted[mid]
	return a + (b-a)/2
}

// PublicGroupDigest holds the minimal group fields hashed for 10-minute snapshot deduplication
// (用于 10 分钟公开快照防膨胀去重哈希的分组摘要)
type PublicGroupDigest struct {
	GroupKey    string
	Name        string
	RatioMicros int64
}

// GroupsHash computes a deterministic SHA-256 hex digest over groups sorted by GroupKey,
// covering group_key, name, and ratio_micros so identical snapshots deduplicate reliably
// (按 group_key 排序后对 group_key + name + ratio_micros 计算确定性 SHA-256 十六进制哈希，供 10 分钟快照去重)
func GroupsHash(groups []PublicGroupDigest) string {
	sorted := slices.Clone(groups)
	slices.SortFunc(sorted, func(a, b PublicGroupDigest) int {
		if a.GroupKey != b.GroupKey {
			return strings.Compare(a.GroupKey, b.GroupKey)
		}
		if a.Name != b.Name {
			return strings.Compare(a.Name, b.Name)
		}
		switch {
		case a.RatioMicros < b.RatioMicros:
			return -1
		case a.RatioMicros > b.RatioMicros:
			return 1
		default:
			return 0
		}
	})
	h := sha256.New()
	for _, g := range sorted {
		h.Write([]byte(g.GroupKey))
		h.Write([]byte{0})
		h.Write([]byte(g.Name))
		h.Write([]byte{0})
		h.Write([]byte(strconv.FormatInt(g.RatioMicros, 10)))
		h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ValidMonthKey reports whether s is a valid YYYY-MM calendar month key
// (校验 s 是否为合法的 YYYY-MM 月份键)
func ValidMonthKey(s string) bool {
	if len(s) != 7 || s[4] != '-' {
		return false
	}
	t, err := time.Parse("2006-01", s)
	if err != nil {
		return false
	}
	return t.Format("2006-01") == s
}

// NormalizeOfficialURL validates an optional public homepage link for verified/sponsored badges.
// Empty input returns ("", nil); non-empty values must be https:// URLs without credentials,
// control characters, private/local hosts, or excessive length.
// (校验可选脱敏官方链接：空串返回空；非空须为无凭据、无控制字符且指向公网域名的 https:// 地址)
func NormalizeOfficialURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if len(s) > maxOfficialURLLen {
		return "", errInvalidOfficialURL
	}
	for _, r := range s {
		if r <= 0x20 || r == 0x7f || unicode.IsSpace(r) {
			return "", errInvalidOfficialURL
		}
	}
	u, err := url.Parse(s)
	if err != nil || u == nil {
		return "", errInvalidOfficialURL
	}
	if !strings.EqualFold(u.Scheme, "https") || u.User != nil || u.Opaque != "" || u.Host == "" {
		return "", errInvalidOfficialURL
	}
	if _, hostErr := NormalizeHost(u.Host); hostErr != nil {
		return "", errInvalidOfficialURL
	}
	return u.String(), nil
}
