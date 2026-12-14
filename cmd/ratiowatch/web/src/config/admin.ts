import { t } from '@/i18n'

// Persisted public_sites.status enum matching shared/domain/public.go (公开观察站状态枚举，与后端保持一致)
export const PublicSiteStatus = {
  Active: 10,
  Unreachable: 20,
  Blocked: 30,
} as const
export type PublicSiteStatus = (typeof PublicSiteStatus)[keyof typeof PublicSiteStatus]

// Persisted public_sites.verified_badge enum matching shared/domain/public.go (透明徽章枚举)
export const PublicBadgeKind = {
  None: 0,
  OfficialVerified: 10,
  CommunitySponsor: 20,
} as const
export type PublicBadgeKind = (typeof PublicBadgeKind)[keyof typeof PublicBadgeKind]

export const PUBLIC_BADGE_LIST: readonly PublicBadgeKind[] = [
  PublicBadgeKind.None,
  PublicBadgeKind.OfficialVerified,
  PublicBadgeKind.CommunitySponsor,
]

// Persisted public_sites.source_kind enum matching shared/domain/public.go (入池来源枚举)
export const PublicSourceKind = {
  QuickCheck: 10,
  AdminSubmit: 20,
  OfficialClaim: 30,
} as const
export type PublicSourceKind = (typeof PublicSourceKind)[keyof typeof PublicSourceKind]

// Persisted public_appeals.appeal_type enum matching shared/domain/public.go (申诉类型枚举)
export const PublicAppealType = {
  DataDispute: 10,
  TakedownRequest: 20,
  OfficialClaim: 30,
} as const
export type PublicAppealType = (typeof PublicAppealType)[keyof typeof PublicAppealType]

// Persisted public_appeals.status enum matching shared/domain/public.go (申诉处理状态枚举)
export const PublicAppealStatus = {
  Pending: 10,
  Accepted: 20,
  Rejected: 30,
} as const
export type PublicAppealStatus = (typeof PublicAppealStatus)[keyof typeof PublicAppealStatus]

// Persisted public_monthly_reports.status enum matching shared/domain/public.go (月报发布状态枚举)
export const PublicReportStatus = {
  Draft: 10,
  Published: 20,
} as const
export type PublicReportStatus = (typeof PublicReportStatus)[keyof typeof PublicReportStatus]

// Admin console sub-tabs (管理员后台 3 个极简子 Tab)
export const AdminTab = {
  Sites: 'sites',
  Appeals: 'appeals',
  Settings: 'settings',
} as const
export type AdminTab = (typeof AdminTab)[keyof typeof AdminTab]

// Hot-reloaded setting groups in display order matching shared/domain/settings.go
// (管理员系统设置 7 个分组枚举与固定展示顺序，与后端保持一致)
export const AdminSettingGroupName = {
  Site: 'site',
  Auth: 'auth',
  Turnstile: 'turnstile',
  Probe: 'probe',
  Notify: 'notify',
  Proxy: 'proxy',
  Public: 'public',
} as const
export type AdminSettingGroupName = (typeof AdminSettingGroupName)[keyof typeof AdminSettingGroupName]

export const ADMIN_SETTING_GROUP_ORDER: readonly AdminSettingGroupName[] = [
  AdminSettingGroupName.Site,
  AdminSettingGroupName.Auth,
  AdminSettingGroupName.Turnstile,
  AdminSettingGroupName.Probe,
  AdminSettingGroupName.Notify,
  AdminSettingGroupName.Proxy,
  AdminSettingGroupName.Public,
]

// Groups that expose a top-level boolean enabled master toggle (带总开关的设置分组)
export const ADMIN_SETTING_TOGGLE_GROUPS: ReadonlySet<string> = new Set([
  AdminSettingGroupName.Turnstile,
  AdminSettingGroupName.Probe,
  AdminSettingGroupName.Notify,
  AdminSettingGroupName.Proxy,
  AdminSettingGroupName.Public,
])

export interface SettingIntRange {
  min: number
  max: number
}

// Allowed integer ranges mirroring backend settings catalog validation (与后端设置目录严格一致的整数范围)
export const ADMIN_SETTING_INT_RANGES: Readonly<Record<string, SettingIntRange>> = {
  'auth.session_ttl_seconds': { min: 1, max: 31536000 },
  'probe.interval_seconds': { min: 60, max: 86400 },
  'probe.timeout_seconds': { min: 3, max: 60 },
  'probe.max_fail_streak': { min: 1, max: 20 },
  'probe.max_sites_per_user': { min: 0, max: 1000 },
  'notify.max_channels_per_user': { min: 0, max: 200 },
  'public.probe_interval_seconds': { min: 1800, max: 86400 },
  'public.recheck_cooldown_seconds': { min: 60, max: 3600 },
  'public.snapshot_rate_limit_per_min': { min: 1, max: 60 },
  'public.index_min_days': { min: 1, max: 30 },
}

// Validate optional http/https root URL without embedded credentials (校验可选 http/https 站点根地址，禁止凭据)
export function isValidSiteUrl(raw: string): boolean {
  const trimmed = raw.trim()
  if (!trimmed) return true
  if (/\s/.test(trimmed)) return false
  try {
    const parsed = new URL(trimmed)
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return false
    if (!parsed.hostname || parsed.username || parsed.password) return false
    return true
  } catch {
    return false
  }
}

// Validate outbound proxy URL allowing http/https/socks5/socks5h schemes without path/query/hash
// (校验出站代理地址协议、主机名，禁止携带路径、查询串或锚点)
export function isValidProxyUrl(raw: string): boolean {
  const trimmed = raw.trim()
  if (!trimmed || /\s/.test(trimmed)) return false
  const schemeMatch = /^(https?|socks5h?):\/\/(.+)$/i.exec(trimmed)
  if (!schemeMatch) return false
  try {
    // Normalize socks5/socks5h to http for consistent WHATWG hostname parsing across engines
    // (统一替换为 http 以便在各浏览器引擎中一致解析主机名与端口)
    const normalized = trimmed.replace(/^socks5h?:\/\//i, 'http://')
    const parsed = new URL(normalized)
    if (!parsed.hostname) return false
    if (parsed.pathname !== '' && parsed.pathname !== '/') return false
    if (parsed.search || parsed.hash) return false
    return true
  } catch {
    return false
  }
}

// Validate Turnstile site/secret key length and character safety (校验 Turnstile 密钥长度与合法字符)
export function isValidTurnstileKey(raw: string): boolean {
  const trimmed = raw.trim()
  if (trimmed.length < 1 || trimmed.length > 256) return false
  for (let i = 0; i < trimmed.length; i++) {
    const code = trimmed.charCodeAt(i)
    if (code <= 0x20 || code === 0x7f) return false
  }
  return true
}

// Validate integer setting string against inclusive bounds (校验整数设置项的合法性与范围)
export function isIntInRange(raw: string, min: number, max: number): boolean {
  const trimmed = raw.trim()
  if (!/^-?\d+$/.test(trimmed)) return false
  const num = Number(trimmed)
  return Number.isSafeInteger(num) && num >= min && num <= max
}

export function publicSiteStatusLabel(status: number): string {
  switch (status) {
    case PublicSiteStatus.Active:
      return t('config.admin.siteStatus.active')
    case PublicSiteStatus.Unreachable:
      return t('config.admin.siteStatus.unreachable')
    case PublicSiteStatus.Blocked:
      return t('config.admin.siteStatus.blocked')
    default:
      return t('config.admin.siteStatus.unknown')
  }
}

export function publicSiteStatusTone(status: number): string {
  switch (status) {
    case PublicSiteStatus.Active:
      return 'border-success-border bg-success-soft text-success-ink'
    case PublicSiteStatus.Unreachable:
      return 'border-warning-border bg-warning-soft text-warning-ink'
    case PublicSiteStatus.Blocked:
      return 'border-danger-border bg-danger-soft text-danger-ink'
    default:
      return 'border-neutral-border bg-neutral-soft text-neutral-ink'
  }
}

export function publicBadgeLabel(badge: number): string {
  switch (badge) {
    case PublicBadgeKind.None:
      return t('config.admin.badge.none')
    case PublicBadgeKind.OfficialVerified:
      return t('config.admin.badge.officialVerified')
    case PublicBadgeKind.CommunitySponsor:
      return t('config.admin.badge.communitySponsor')
    default:
      return t('config.admin.badge.unknown')
  }
}

export function publicBadgeTone(badge: number): string {
  switch (badge) {
    case PublicBadgeKind.OfficialVerified:
      return 'border-success-border bg-success-soft text-success-ink'
    case PublicBadgeKind.CommunitySponsor:
      return 'border-primary-border bg-primary-soft text-primary-active'
    default:
      return 'border-neutral-border bg-neutral-soft text-neutral-ink'
  }
}

export function publicSourceLabel(source: number): string {
  switch (source) {
    case PublicSourceKind.QuickCheck:
      return t('config.admin.source.quickCheck')
    case PublicSourceKind.AdminSubmit:
      return t('config.admin.source.adminSubmit')
    case PublicSourceKind.OfficialClaim:
      return t('config.admin.source.officialClaim')
    default:
      return t('config.admin.source.unknown')
  }
}

export function publicAppealTypeLabel(appealType: number): string {
  switch (appealType) {
    case PublicAppealType.DataDispute:
      return t('config.admin.appealType.dataDispute')
    case PublicAppealType.TakedownRequest:
      return t('config.admin.appealType.takedownRequest')
    case PublicAppealType.OfficialClaim:
      return t('config.admin.appealType.officialClaim')
    default:
      return t('config.admin.appealType.unknown')
  }
}

export function publicAppealTypeTone(appealType: number): string {
  switch (appealType) {
    case PublicAppealType.TakedownRequest:
      return 'border-danger-border bg-danger-soft text-danger-ink'
    case PublicAppealType.OfficialClaim:
      return 'border-primary-border bg-primary-soft text-primary-active'
    default:
      return 'border-neutral-border bg-neutral-soft text-neutral-ink'
  }
}

export function publicAppealStatusLabel(status: number): string {
  switch (status) {
    case PublicAppealStatus.Pending:
      return t('config.admin.appealStatus.pending')
    case PublicAppealStatus.Accepted:
      return t('config.admin.appealStatus.accepted')
    case PublicAppealStatus.Rejected:
      return t('config.admin.appealStatus.rejected')
    default:
      return t('config.admin.appealStatus.unknown')
  }
}

export function publicAppealStatusTone(status: number): string {
  switch (status) {
    case PublicAppealStatus.Pending:
      return 'border-warning-border bg-warning-soft text-warning-ink'
    case PublicAppealStatus.Accepted:
      return 'border-success-border bg-success-soft text-success-ink'
    case PublicAppealStatus.Rejected:
      return 'border-neutral-border bg-neutral-soft text-neutral-ink'
    default:
      return 'border-neutral-border bg-neutral-soft text-neutral-ink'
  }
}

export function publicReportStatusLabel(status: number): string {
  switch (status) {
    case PublicReportStatus.Published:
      return t('config.admin.reportStatus.published')
    case PublicReportStatus.Draft:
      return t('config.admin.reportStatus.draft')
    default:
      return t('config.admin.reportStatus.unknown')
  }
}

export function publicReportStatusTone(status: number): string {
  switch (status) {
    case PublicReportStatus.Published:
      return 'border-success-border bg-success-soft text-success-ink'
    case PublicReportStatus.Draft:
      return 'border-warning-border bg-warning-soft text-warning-ink'
    default:
      return 'border-neutral-border bg-neutral-soft text-neutral-ink'
  }
}

// Parse multi-line seed site input into trimmed non-empty unique entries preserving order
// (解析多行种子站域名输入：去空行、去空白并按输入顺序去重)
export function parseBatchHostLines(raw: string): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const line of raw.split(/[\r\n,]+/)) {
    const trimmed = line.trim()
    if (!trimmed) continue
    const key = trimmed.toLowerCase()
    if (seen.has(key)) continue
    seen.add(key)
    out.push(trimmed)
  }
  return out
}

// Validate YYYY-MM calendar month key (校验 YYYY-MM 月份键)
export function isValidMonthKey(raw: string): boolean {
  const m = /^(\d{4})-(\d{2})$/.exec(raw.trim())
  if (!m) return false
  const year = Number(m[1])
  const month = Number(m[2])
  return year >= 2020 && year <= 2100 && month >= 1 && month <= 12
}

// Build recent N calendar months in Beijing time (UTC+8) formatted as YYYY-MM
// (生成按北京时间倒序排列的最近 N 个月份列表 YYYY-MM)
export function recentBeijingMonths(count = 12, nowMs = Date.now()): string[] {
  const cstDate = new Date(nowMs + 8 * 3600 * 1000)
  let year = cstDate.getUTCFullYear()
  let month = cstDate.getUTCMonth() + 1
  const out: string[] = []
  for (let i = 0; i < count; i++) {
    out.push(`${year}-${String(month).padStart(2, '0')}`)
    month--
    if (month === 0) {
      month = 12
      year--
    }
  }
  return out
}
