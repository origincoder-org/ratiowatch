import { createI18n } from 'vue-i18n'
import { LANGUAGE_KEY, LEGACY_LANGUAGE_KEY, SiteLanguage, parseSiteLanguage } from '@/config/locale'
import en from './en'
import zh from './zh'

function readQueryLanguage(search?: string): SiteLanguage | null {
  const rawSearch = search ?? (typeof window !== 'undefined' ? window.location.search : '')
  if (!rawSearch) return null
  try {
    const params = new URLSearchParams(rawSearch)
    return parseSiteLanguage(params.get('lang'))
  } catch {
    return null
  }
}

function persistLanguage(lang: SiteLanguage) {
  try {
    if (typeof localStorage === 'undefined') return
    localStorage.setItem(LANGUAGE_KEY, lang)
    localStorage.removeItem(LEGACY_LANGUAGE_KEY)
  } catch {
    // Not persisted; still works for this visit (写不进存储也不影响本次使用)
  }
}

function readStoredLanguage(): SiteLanguage | null {
  try {
    if (typeof localStorage === 'undefined') return null
    const current = parseSiteLanguage(localStorage.getItem(LANGUAGE_KEY))
    if (current) return current
    const legacy = parseSiteLanguage(localStorage.getItem(LEGACY_LANGUAGE_KEY))
    if (legacy) {
      persistLanguage(legacy)
      return legacy
    }
  } catch {
    // Storage can be denied (private mode); Chinese stays usable (存储可能被禁用，退回中文)
  }
  return null
}

// Resolve initial locale: URL `?lang=en|zh` takes precedence, then shared `app_lang` (migrating legacy key), else zh
// (按 URL ?lang 优先、共享 localStorage['app_lang'] 次之、默认中文的顺序初始化语言，确保与 SSR 公开站双向一致)
export function resolveInitialLanguage(search?: string): SiteLanguage {
  const fromQuery = readQueryLanguage(search)
  if (fromQuery) {
    persistLanguage(fromQuery)
    return fromQuery
  }
  return readStoredLanguage() ?? SiteLanguage.Chinese
}

function syncDocumentLang(lang: SiteLanguage) {
  if (typeof document !== 'undefined' && document.documentElement) {
    document.documentElement.lang = lang === SiteLanguage.English ? 'en' : 'zh-CN'
  }
}

export const i18n = createI18n({
  legacy: false,
  locale: resolveInitialLanguage(),
  fallbackLocale: SiteLanguage.Chinese,
  messages: { zh, en },
})

// t for code outside components (config, lib, router, api); call it at render time, never at module load
// (给组件以外的代码用；必须在显示时调用，不能在模块加载时调用，否则文字停在第一次的语言上)
export const t = i18n.global.t

export const currentLanguage = (): SiteLanguage => i18n.global.locale.value as SiteLanguage

export function setLanguage(lang: SiteLanguage) {
  i18n.global.locale.value = lang
  syncDocumentLang(lang)
  persistLanguage(lang)
}

// Sync locale from a Vue Router query value such as `/app?lang=en` (路由携带 ?lang 参数时实时切换并持久化语言)
export function syncLanguageFromQuery(raw: unknown): boolean {
  const candidate = Array.isArray(raw) ? raw[0] : raw
  const parsed = parseSiteLanguage(candidate)
  if (!parsed) return false
  if (currentLanguage() !== parsed) {
    setLanguage(parsed)
  } else {
    persistLanguage(parsed)
  }
  return true
}

syncDocumentLang(currentLanguage())

if (typeof window !== 'undefined' && typeof window.addEventListener === 'function') {
  window.addEventListener('storage', (event) => {
    if (event.key !== LANGUAGE_KEY) return
    const next = parseSiteLanguage(event.newValue)
    if (!next || next === currentLanguage()) return
    i18n.global.locale.value = next
    syncDocumentLang(next)
  })
}
