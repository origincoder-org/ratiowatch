import type { LocationQuery, LocationQueryRaw } from 'vue-router'
import { SiteLanguage } from '@/config/locale'
import { PreviewProtocol, isPreviewProtocol } from '@/config/monitor'
import { normalizeHostInput } from '@/lib/ratio'

export type AuthModalMode = 'login' | 'register'

export interface SitePrefill {
  host: string
  protocol?: PreviewProtocol
  ratioPath?: string
}

function firstQueryString(val: LocationQuery[string] | unknown): string {
  if (typeof val === 'string') return val
  if (Array.isArray(val) && typeof val[0] === 'string') return val[0]
  return ''
}

const LOCAL_REDIRECT_ORIGIN = 'https://local.invalid'
const DOT_DOT_SEGMENT_RE = /(^|\/)\.\.(\/|$)/

// Reject ASCII control characters U+0000..U+001F and U+007F (matching /[\u0000-\u001f\u007f]/)
// (拦截全部 ASCII 控制字符，防止换行、空字节或制表符绕过路径校验)
function hasControlChar(s: string): boolean {
  for (let i = 0; i < s.length; i++) {
    const code = s.charCodeAt(i)
    if (code <= 0x1f || code === 0x7f) return true
  }
  return false
}

// Allow only same-site console paths under '/app' resolving to LOCAL_REDIRECT_ORIGIN.
// Rejects control characters, protocol-relative URLs, external origins, dot-dot traversal,
// SSR marketing routes, and auth routes so post-login navigation stays safely inside the console.
// (严格校验重定向目标：仅放行同源 /app 及其子路径，拦截控制字符、开放重定向、路径穿越与非控制台路径)
export function sanitizeRedirectPath(raw: unknown, fallback = '/app'): string {
  const str = firstQueryString(raw)
  if (hasControlChar(str)) {
    return fallback
  }
  const trimmed = str.trim()
  if (!trimmed || !trimmed.startsWith('/') || trimmed.startsWith('//') || trimmed.startsWith('/\\')) {
    return fallback
  }
  const rawPathPart = trimmed.split(/[?#]/)[0] ?? ''
  if (DOT_DOT_SEGMENT_RE.test(rawPathPart)) {
    return fallback
  }
  let parsed: URL
  try {
    parsed = new URL(trimmed, LOCAL_REDIRECT_ORIGIN)
  } catch {
    return fallback
  }
  if (parsed.origin !== LOCAL_REDIRECT_ORIGIN || parsed.username !== '' || parsed.password !== '') {
    return fallback
  }
  const normalizedPath = parsed.pathname.replace(/\/+$/, '') || '/'
  if (normalizedPath !== '/app' && !normalizedPath.startsWith('/app/')) {
    return fallback
  }
  return `${parsed.pathname}${parsed.search}${parsed.hash}`
}

// Extract optional homepage trial prefill params from /register or /app query strings
// (从首页试测跳转或控制台路由参数中提取预填站点域名、协议与路径)
export function extractSitePrefill(query: LocationQuery): SitePrefill | null {
  const rawHost = firstQueryString(query.prefill_host) || firstQueryString(query.host)
  const host = normalizeHostInput(rawHost)
  if (!host) return null

  const rawProto = (firstQueryString(query.prefill_protocol) || firstQueryString(query.protocol))
    .trim()
    .toLowerCase()
  const protocol: PreviewProtocol | undefined = isPreviewProtocol(rawProto) ? rawProto : undefined

  const rawPath = (firstQueryString(query.prefill_path) || firstQueryString(query.ratio_path)).trim()
  const ratioPath = rawPath.startsWith('/') && rawPath.length <= 256 ? rawPath : undefined

  return { host, protocol, ratioPath }
}

// Build /app prefill query params when redirecting from /register or /login after homepage quick-check
// (构造跳转 /app 时的预填查询参数，自动拉起添加关注弹窗)
export function buildAppPrefillQuery(query: LocationQuery): LocationQueryRaw | null {
  const prefill = extractSitePrefill(query)
  if (!prefill) return null
  const out: LocationQueryRaw = { prefill_host: prefill.host }
  if (prefill.protocol) out.prefill_protocol = prefill.protocol
  if (prefill.ratioPath) out.prefill_path = prefill.ratioPath
  return out
}

// Build localized public SSR homepage URL without modal trigger parameters (构造不带弹框参数的对应语言官网首页地址)
export function buildHomeUrl(lang: SiteLanguage): string {
  return lang === SiteLanguage.English ? '/en' : '/'
}

// Build public SSR homepage URL that opens the login or register modal, preserving safe redirect and prefill params
// (构造跳转至官网首页并拉起登录/注册弹框的地址，保留安全的控制台 redirect 与试测预填参数)
export function buildHomeAuthUrl(mode: AuthModalMode, lang: SiteLanguage, query?: LocationQuery): string {
  const base = buildHomeUrl(lang)
  const params = new URLSearchParams()
  params.set('auth', mode)
  if (query) {
    const safeRedirect = sanitizeRedirectPath(query.redirect, '')
    if (safeRedirect) {
      params.set('redirect', safeRedirect)
    }
    const prefill = extractSitePrefill(query)
    if (prefill) {
      params.set('host', prefill.host)
      if (prefill.protocol) params.set('protocol', prefill.protocol)
      if (prefill.ratioPath) params.set('ratio_path', prefill.ratioPath)
    }
  }
  return `${base}?${params.toString()}`
}

// Perform a full-page replace navigation back to the Go SSR website without polluting browser history
// (执行整页替换跳转回到 Go SSR 官网，避免在浏览器历史栈留下无效 SPA 过渡页)
export function navigateExternal(url: string): void {
  if (typeof window !== 'undefined') {
    window.location.replace(url)
  }
}
