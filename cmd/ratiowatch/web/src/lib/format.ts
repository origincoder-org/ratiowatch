import { t } from '@/i18n'

// Display time is always Beijing time (UTC+8, no DST), independent of the browser time zone:
// with time `YYYY-MM-DD HH:mm:ss`, date only `YYYY-MM-DD`, clock time `HH:mm`. Never use toLocaleString.
// (展示时间统一北京时间，不随浏览器时区；带时间 YYYY-MM-DD HH:mm:ss，只到天 YYYY-MM-DD，时分 HH:mm；禁用 toLocaleString)
const CST_OFFSET = 8 * 3600
const pad = (n: number) => String(n).padStart(2, '0')

function cstParts(sec: number) {
  // Shift +8h then read the UTC fields (平移 8 小时后读 UTC 字段即北京时间)
  const d = new Date((Math.floor(sec) + CST_OFFSET) * 1000)
  return {
    date: `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}`,
    clock: `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`,
    time: `${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}:${pad(d.getUTCSeconds())}`,
  }
}

// 0 means "none" and shows as - (0 表示没有，显示成 -)
export function formatTime(sec: number): string {
  if (!sec) return '-'
  const p = cstParts(sec)
  return `${p.date} ${p.time}`
}

export const formatDate = (sec: number): string => (!sec ? '-' : cstParts(sec).date)

// Clock time `HH:mm` in Beijing time for compact sync timestamps (北京时间时分 HH:mm，用于紧凑展示更新时间)
export const formatClockTime = (sec: number): string => (!sec ? '-' : cstParts(sec).clock)

// Short month-day `MM-DD` extracted from `YYYY-MM-DD` biz_date (从 YYYY-MM-DD 业务日提取简短月日 MM-DD)
export function formatMonthDay(bizDate: string): string {
  const m = /^\d{4}-(\d{2}-\d{2})$/.exec(bizDate.trim())
  return m ? m[1]! : bizDate || '-'
}

export type RelativeTimeKind = 'none' | 'justNow' | 'minutes' | 'hours' | 'days'

export interface RelativeTimeParts {
  kind: RelativeTimeKind
  value: number
}

// Compute coarse relative elapsed bucket from Unix seconds for tooltips/headers (计算相对耗时分档，供相对时间展示)
export function computeRelativeTimeParts(
  sec: number,
  nowSec = Math.floor(Date.now() / 1000),
): RelativeTimeParts {
  if (!Number.isFinite(sec) || sec <= 0) return { kind: 'none', value: 0 }
  const diff = Math.max(0, Math.floor(nowSec) - Math.floor(sec))
  if (diff < 60) return { kind: 'justNow', value: 0 }
  if (diff < 3600) return { kind: 'minutes', value: Math.floor(diff / 60) }
  if (diff < 86400) return { kind: 'hours', value: Math.floor(diff / 3600) }
  return { kind: 'days', value: Math.floor(diff / 86400) }
}

// Localized relative timestamp paired with full Beijing time tooltips (本地化相对时间文本，搭配完整北京时间 tooltip)
export function formatRelativeTime(sec: number, nowSec = Math.floor(Date.now() / 1000)): string {
  const parts = computeRelativeTimeParts(sec, nowSec)
  switch (parts.kind) {
    case 'none':
      return '-'
    case 'justNow':
      return t('common.relativeTime.justNow')
    case 'minutes':
      return t('common.relativeTime.minutesAgo', { n: parts.value }, parts.value)
    case 'hours':
      return t('common.relativeTime.hoursAgo', { n: parts.value }, parts.value)
    case 'days':
      return t('common.relativeTime.daysAgo', { n: parts.value }, parts.value)
  }
}

// UTF-8 byte length matching Go len(password) 8–72 byte password validation (按 UTF-8 字节数统计密码长度，与后端一致)
export function utf8ByteLength(value: string): number {
  return new TextEncoder().encode(value).length
}

// Produce a readable browser/OS summary from raw User-Agent strings for active sessions (将 User-Agent 归纳为易读设备摘要)
export function summarizeUserAgent(ua: string): string {
  const trimmed = ua.trim()
  if (!trimmed) return '-'
  if (/^curl\//i.test(trimmed)) return 'curl'

  let browser = ''
  if (/Edg\//i.test(trimmed)) browser = 'Edge'
  else if (/OPR\//i.test(trimmed)) browser = 'Opera'
  else if (/Firefox\//i.test(trimmed)) browser = 'Firefox'
  else if (/Chrome\//i.test(trimmed) && !/Chromium\//i.test(trimmed)) browser = 'Chrome'
  else if (/Safari\//i.test(trimmed) && !/Chrome\//i.test(trimmed)) browser = 'Safari'

  let os = ''
  if (/iPhone|iPad|iPod/i.test(trimmed)) os = 'iOS'
  else if (/Android/i.test(trimmed)) os = 'Android'
  else if (/Mac OS X|Macintosh/i.test(trimmed)) os = 'macOS'
  else if (/Windows NT/i.test(trimmed)) os = 'Windows'
  else if (/Linux/i.test(trimmed)) os = 'Linux'

  if (browser && os) return `${browser} · ${os}`
  if (browser) return browser
  if (os) return os
  return trimmed.length > 48 ? `${trimmed.slice(0, 48)}…` : trimmed
}
