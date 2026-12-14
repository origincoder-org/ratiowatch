// Pure integer formatting for ratio_micros (1.00x = 1_000_000) and delta_bps (1% = 100).
// Never use floating-point division or multiplication so precision never drifts.
// (微倍率 ratio_micros 与涨跌幅万分比 delta_bps 的纯整数格式化；严禁浮点乘除避免精度失真)
const MICRO_SCALE = BigInt(1_000_000)
const BPS_SCALE = BigInt(100)
const RATIO_INPUT_RE = /^(\d+)(?:\.(\d{1,6}))?$/

// Upper bound matching backend domain.MaxRatioMicros (10_000×) (与后端一致的微倍率上限 10000×)
export const MAX_RATIO_MICROS = 10_000 * 1_000_000
const MAX_RATIO_MICROS_BIG = BigInt(MAX_RATIO_MICROS)

// Minimum delta threshold bounds matching backend min_delta_bps (0..100000 bps = 0%..1000%)
// (最小波动幅度门槛边界，与后端 min_delta_bps 0..100000 万分比即 0%..1000% 对齐)
export const MAX_MIN_DELTA_BPS = 100_000
const MAX_MIN_DELTA_BPS_BIG = BigInt(MAX_MIN_DELTA_BPS)
const PERCENT_INPUT_RE = /^(\d+)(?:\.(\d{1,2}))?$/

export interface ParsedPercentBps {
  valid: boolean
  bps: number
}

// Parse a decimal percentage string (e.g. "5" -> 500 bps, "0.5" -> 50 bps) into integer bps without floats.
// Empty string or "0" resolves to { valid: true, bps: 0 }; valid range is [0, MAX_MIN_DELTA_BPS].
// (纯整数解析百分比字符串为万分比 bps，禁用浮点；空串或 0 表示不过滤，合法范围 [0, 100000])
export function parsePercentInputToBps(input: string): ParsedPercentBps {
  const trimmed = input.trim()
  if (trimmed === '') return { valid: true, bps: 0 }
  const m = PERCENT_INPUT_RE.exec(trimmed)
  if (!m) return { valid: false, bps: 0 }
  const whole = BigInt(m[1]!)
  const frac = BigInt((m[2] ?? '').padEnd(2, '0'))
  const total = whole * BPS_SCALE + frac
  if (total < 0n || total > MAX_MIN_DELTA_BPS_BIG) {
    return { valid: false, bps: 0 }
  }
  return { valid: true, bps: Number(total) }
}

// Format non-negative integer bps as plain percentage string for form inputs (0 returns empty string)
// (将非负万分比格式化为不含 % 的表单输入回显串，0 返回空串)
export function formatPercentInputFromBps(bps: number): string {
  if (!Number.isFinite(bps) || bps <= 0) return ''
  const raw = BigInt(Math.trunc(bps))
  if (raw <= 0n) return ''
  const whole = raw / BPS_SCALE
  const rem = raw % BPS_SCALE
  if (rem === 0n) return whole.toString()
  const frac = rem.toString().padStart(2, '0').replace(/0+$/, '')
  return `${whole.toString()}.${frac}`
}

export type DeltaFormatStyle = 'sign' | 'arrow'

export interface ParsedRatioInput {
  valid: boolean
  micros: number | null
}

export interface ExtractedHost {
  host: string
  stripped: boolean
}

// Parse a decimal ratio input string into integer micro-units without floating point.
// Empty string clears the threshold ({ valid: true, micros: null }); valid range is (0, MAX_RATIO_MICROS].
// (纯字符串/整数解析倍率输入为微倍率，禁用浮点乘法；空串返回清空，合法范围 (0, MAX_RATIO_MICROS])
export function parseRatioInputToMicros(input: string): ParsedRatioInput {
  const trimmed = input.trim()
  if (trimmed === '') return { valid: true, micros: null }
  const m = RATIO_INPUT_RE.exec(trimmed)
  if (!m) return { valid: false, micros: null }
  const whole = BigInt(m[1]!)
  const frac = BigInt((m[2] ?? '').padEnd(6, '0'))
  const total = whole * MICRO_SCALE + frac
  if (total <= 0n || total > MAX_RATIO_MICROS_BIG) {
    return { valid: false, micros: null }
  }
  const asNum = Number(total)
  if (!Number.isSafeInteger(asNum)) return { valid: false, micros: null }
  return { valid: true, micros: asNum }
}

// Format positive integer ratio_micros as a plain decimal string (no × suffix) for editing inputs
// (将正整数微倍率格式化为不带 × 的小数输入回显串，0 返回空串)
export function formatRatioInputFromMicros(micros: number): string {
  if (!Number.isFinite(micros) || micros <= 0) return ''
  const raw = BigInt(Math.trunc(micros))
  if (raw <= 0n) return ''
  const whole = raw / MICRO_SCALE
  const rem = raw % MICRO_SCALE
  let frac = rem.toString().padStart(6, '0').replace(/0+$/, '')
  if (frac.length < 2) frac = frac.padEnd(2, '0')
  return `${whole.toString()}.${frac}`
}

// Format integer ratio_micros with at least two decimal places and trailing × (整数微倍率转至少两位小数的倍率字符串)
export function formatRatioMicros(micros: number): string {
  if (!Number.isFinite(micros)) return '-'
  const raw = BigInt(Math.trunc(micros))
  const sign = raw < 0n ? '-' : ''
  const abs = raw < 0n ? -raw : raw
  const whole = abs / MICRO_SCALE
  const rem = abs % MICRO_SCALE
  let frac = rem.toString().padStart(6, '0').replace(/0+$/, '')
  if (frac.length < 2) frac = frac.padEnd(2, '0')
  return `${sign}${whole.toString()}.${frac}×`
}

// Format integer delta_bps (100 bps = 1%) without floating point (整数万分比转百分比字符串，不走浮点)
export function formatDeltaBps(bps: number, style: DeltaFormatStyle = 'sign'): string {
  if (!Number.isFinite(bps)) return '-'
  const raw = BigInt(Math.trunc(bps))
  if (raw === 0n) return '0%'
  const positive = raw > 0n
  const abs = positive ? raw : -raw
  const whole = abs / BPS_SCALE
  const rem = abs % BPS_SCALE
  const numStr =
    rem === 0n
      ? whole.toString()
      : `${whole.toString()}.${rem.toString().padStart(2, '0').replace(/0+$/, '')}`
  if (style === 'arrow') return positive ? `▲ ${numStr}%` : `▼ ${numStr}%`
  return positive ? `+${numStr}%` : `-${numStr}%`
}

// Extract bare lowercase host[:port] from a user-entered domain or full URL and report whether scheme/path was stripped
// (从域名或完整 URL 提取裸域名并标记是否剥离了协议、路径或参数)
export function extractHostDetails(raw: string): ExtractedHost {
  const trimmed = raw.trim()
  if (!trimmed) return { host: '', stripped: false }
  const withoutScheme = trimmed.replace(/^https?:\/\//i, '')
  const authority = withoutScheme.replace(/[/?#].*$/, '')
  const hostOnly = authority.includes('@') ? authority.slice(authority.lastIndexOf('@') + 1) : authority
  const host = hostOnly.trim().toLowerCase()
  const stripped = host !== '' && trimmed.toLowerCase() !== host
  return { host, stripped }
}

// Normalize user-entered site address to bare lowercase host[:port] (归一化用户输入的站点地址为裸域名)
export function normalizeHostInput(raw: string): string {
  return extractHostDetails(raw).host
}

const GENERIC_SUBDOMAINS = new Set(['api', 'relay', 'one', 'www', 'proxy', 'gw', 'hub'])

// Pick a clean single-letter monogram from host for the site avatar (提取站点首字母徽标，跳过 api/relay 等泛前缀)
export function extractSiteMonogram(host: string): string {
  const clean = normalizeHostInput(host).replace(/:\d+$/, '')
  if (!clean) return 'R'
  const parts = clean.split('.').filter(Boolean)
  const target = parts.length >= 2 && GENERIC_SUBDOMAINS.has(parts[0]!) ? parts[1]! : parts[0]!
  const ch = /[a-z0-9]/i.exec(target)?.[0]
  return ch ? ch.toUpperCase() : 'R'
}
