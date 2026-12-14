// UI languages and the storage key shared with Go SSR public pages (界面语言取值与公开站共享的存储 key)
export const SiteLanguage = {
  Chinese: 'zh',
  English: 'en',
} as const
export type SiteLanguage = (typeof SiteLanguage)[keyof typeof SiteLanguage]

export const LANGUAGE_KEY = 'app_lang'
// Legacy key read once for backward compatibility when upgrading from older builds (兼容旧版存储 key 的平滑迁移)
export const LEGACY_LANGUAGE_KEY = 'app_language'

export const isSiteLanguage = (v: unknown): v is SiteLanguage =>
  v === SiteLanguage.Chinese || v === SiteLanguage.English

export function parseSiteLanguage(v: unknown): SiteLanguage | null {
  if (typeof v !== 'string') return null
  const normalized = v.trim().toLowerCase()
  return isSiteLanguage(normalized) ? normalized : null
}
