import { describe, expect, it } from 'vitest'
import {
  ADMIN_SETTING_GROUP_ORDER,
  ADMIN_SETTING_INT_RANGES,
  AdminSettingGroupName,
  AdminTab,
  PublicAppealStatus,
  PublicAppealType,
  PublicBadgeKind,
  PublicReportStatus,
  PublicSiteStatus,
  isIntInRange,
  isValidMonthKey,
  isValidProxyUrl,
  isValidSiteUrl,
  isValidTurnstileKey,
  parseBatchHostLines,
  publicAppealStatusLabel,
  publicAppealTypeLabel,
  publicBadgeLabel,
  publicReportStatusLabel,
  publicSiteStatusLabel,
  recentBeijingMonths,
} from './admin'

describe('admin config helpers', () => {
  it('parses multi-line and comma-separated host lines while deduplicating case-insensitively', () => {
    const raw = `
      https://Relay-Alpha.example/
      https://api-nova.example, https://relay-alpha.example/

      open-gateway.example
    `
    expect(parseBatchHostLines(raw)).toEqual([
      'https://Relay-Alpha.example/',
      'https://api-nova.example',
      'open-gateway.example',
    ])
    expect(parseBatchHostLines('   \n  \r\n  ')).toEqual([])
  })

  it('validates YYYY-MM month keys strictly', () => {
    expect(isValidMonthKey('2026-12')).toBe(true)
    expect(isValidMonthKey('2026-01')).toBe(true)
    expect(isValidMonthKey('2026-00')).toBe(false)
    expect(isValidMonthKey('2026-13')).toBe(false)
    expect(isValidMonthKey('2026-1')).toBe(false)
    expect(isValidMonthKey('invalid')).toBe(false)
  })

  it('builds recent Beijing months in reverse chronological order across year boundary', () => {
    // 2026-01-01 00:30:00 CST = 2025-12-31T16:30:00Z
    const ms = Date.UTC(2025, 11, 31, 16, 30, 0)
    expect(recentBeijingMonths(3, ms)).toEqual(['2026-01', '2025-12', '2025-11'])
  })

  it('resolves non-empty localized labels for known and unknown admin enum values', () => {
    expect(publicSiteStatusLabel(PublicSiteStatus.Active).length).toBeGreaterThan(0)
    expect(publicSiteStatusLabel(PublicSiteStatus.Blocked).length).toBeGreaterThan(0)
    expect(publicSiteStatusLabel(999).length).toBeGreaterThan(0)

    expect(publicBadgeLabel(PublicBadgeKind.None).length).toBeGreaterThan(0)
    expect(publicBadgeLabel(PublicBadgeKind.OfficialVerified).length).toBeGreaterThan(0)
    expect(publicBadgeLabel(PublicBadgeKind.CommunitySponsor).length).toBeGreaterThan(0)

    expect(publicAppealTypeLabel(PublicAppealType.TakedownRequest).length).toBeGreaterThan(0)
    expect(publicAppealStatusLabel(PublicAppealStatus.Pending).length).toBeGreaterThan(0)
    expect(publicReportStatusLabel(PublicReportStatus.Published).length).toBeGreaterThan(0)
  })

  it('exposes the 3 admin tabs and ordered 7 setting groups', () => {
    expect(AdminTab.Sites).toBe('sites')
    expect(AdminTab.Appeals).toBe('appeals')
    expect(AdminTab.Settings).toBe('settings')
    expect(ADMIN_SETTING_GROUP_ORDER).toEqual([
      AdminSettingGroupName.Site,
      AdminSettingGroupName.Auth,
      AdminSettingGroupName.Turnstile,
      AdminSettingGroupName.Probe,
      AdminSettingGroupName.Notify,
      AdminSettingGroupName.Proxy,
      AdminSettingGroupName.Public,
    ])
    expect(ADMIN_SETTING_INT_RANGES['auth.session_ttl_seconds']).toEqual({ min: 1, max: 31536000 })
    expect(ADMIN_SETTING_INT_RANGES['probe.max_sites_per_user']).toEqual({ min: 0, max: 1000 })
    expect(ADMIN_SETTING_INT_RANGES['notify.max_channels_per_user']).toEqual({ min: 0, max: 200 })
  })

  it('validates site URLs, proxy URLs, Turnstile keys, and integer ranges', () => {
    expect(isValidSiteUrl('')).toBe(true)
    expect(isValidSiteUrl('https://ratiowatch.example.com')).toBe(true)
    expect(isValidSiteUrl('http://localhost:8800')).toBe(true)
    expect(isValidSiteUrl('ftp://ratiowatch.example.com')).toBe(false)
    expect(isValidSiteUrl('https://user:pass@ratiowatch.example.com')).toBe(false)
    expect(isValidSiteUrl('https://bad host.example')).toBe(false)

    expect(isValidProxyUrl('socks5h://127.0.0.1:1080')).toBe(true)
    expect(isValidProxyUrl('socks5://user:pass@proxy.example:1080')).toBe(true)
    expect(isValidProxyUrl('http://127.0.0.1:7890')).toBe(true)
    expect(isValidProxyUrl('http://127.0.0.1:7890/')).toBe(true)
    expect(isValidProxyUrl('https://proxy.example:8443')).toBe(true)
    expect(isValidProxyUrl('http://127.0.0.1:7890/path')).toBe(false)
    expect(isValidProxyUrl('http://127.0.0.1:7890?a=1')).toBe(false)
    expect(isValidProxyUrl('http://127.0.0.1:7890#frag')).toBe(false)
    expect(isValidProxyUrl('ftp://127.0.0.1:21')).toBe(false)
    expect(isValidProxyUrl('')).toBe(false)
    expect(isValidProxyUrl('socks5h://')).toBe(false)

    expect(isValidTurnstileKey('0x4AAAAAAAxxxxxxxxxxxxxxxx')).toBe(true)
    expect(isValidTurnstileKey('')).toBe(false)
    expect(isValidTurnstileKey('has space')).toBe(false)
    expect(isValidTurnstileKey('a'.repeat(257))).toBe(false)

    expect(isIntInRange('300', 60, 86400)).toBe(true)
    expect(isIntInRange('59', 60, 86400)).toBe(false)
    expect(isIntInRange('86401', 60, 86400)).toBe(false)
    expect(isIntInRange('0', 0, 1000)).toBe(true)
    expect(isIntInRange('1000', 0, 1000)).toBe(true)
    expect(isIntInRange('-1', 0, 1000)).toBe(false)
    expect(isIntInRange('1001', 0, 1000)).toBe(false)
    expect(isIntInRange('0', 0, 200)).toBe(true)
    expect(isIntInRange('200', 0, 200)).toBe(true)
    expect(isIntInRange('201', 0, 200)).toBe(false)
    expect(isIntInRange('12.5', 1, 60)).toBe(false)
    expect(isIntInRange('abc', 1, 60)).toBe(false)
  })
})
