import { createI18n } from 'vue-i18n'
import { LANGUAGE_KEY, SiteLanguage, isSiteLanguage } from '@/config/locale'
import en from './en'
import zh from './zh'

function stored(): SiteLanguage {
  try {
    const v = localStorage.getItem(LANGUAGE_KEY)
    if (isSiteLanguage(v)) return v
  } catch {
    // Storage can be denied (private mode); Chinese stays usable (存储可能被禁用，退回中文)
  }
  return SiteLanguage.Chinese
}

export const i18n = createI18n({
  legacy: false,
  locale: stored(),
  fallbackLocale: SiteLanguage.Chinese,
  messages: { zh, en },
})

// t for code outside components (config, lib, router, api); call it at render time, never at module load
// (给组件以外的代码用；必须在显示时调用，不能在模块加载时调用，否则文字停在第一次的语言上)
export const t = i18n.global.t

export const currentLanguage = (): SiteLanguage => i18n.global.locale.value as SiteLanguage

export function setLanguage(lang: SiteLanguage) {
  i18n.global.locale.value = lang
  document.documentElement.lang = lang === SiteLanguage.English ? 'en' : 'zh-CN'
  try {
    localStorage.setItem(LANGUAGE_KEY, lang)
  } catch {
    // Not persisted; still works for this visit (写不进存储也不影响本次使用)
  }
}

if (typeof document !== 'undefined') {
  document.documentElement.lang = currentLanguage() === SiteLanguage.English ? 'en' : 'zh-CN'
}
