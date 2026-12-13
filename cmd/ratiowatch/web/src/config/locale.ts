// UI languages and the storage key (界面语言取值与存储 key)
export const SiteLanguage = {
  Chinese: 'zh',
  English: 'en',
} as const
export type SiteLanguage = (typeof SiteLanguage)[keyof typeof SiteLanguage]

export const LANGUAGE_KEY = 'app_language'

export const isSiteLanguage = (v: unknown): v is SiteLanguage =>
  v === SiteLanguage.Chinese || v === SiteLanguage.English
