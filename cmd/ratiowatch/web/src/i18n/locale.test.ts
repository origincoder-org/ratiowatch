import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { LANGUAGE_KEY, LEGACY_LANGUAGE_KEY, SiteLanguage } from '@/config/locale'
import { currentLanguage, resolveInitialLanguage, setLanguage, syncLanguageFromQuery } from './index'

function createMemoryStorage(initial: Record<string, string> = {}) {
  const store = new Map<string, string>(Object.entries(initial))
  return {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => {
      store.set(key, value)
    },
    removeItem: (key: string) => {
      store.delete(key)
    },
    clear: () => {
      store.clear()
    },
  }
}

describe('i18n language synchronization with SSR', () => {
  let storage: ReturnType<typeof createMemoryStorage>
  let fakeDoc: { documentElement: { lang: string } }

  beforeEach(() => {
    storage = createMemoryStorage()
    fakeDoc = { documentElement: { lang: 'zh-CN' } }
    vi.stubGlobal('localStorage', storage)
    vi.stubGlobal('document', fakeDoc)
    setLanguage(SiteLanguage.Chinese)
    storage.clear()
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('uses shared app_lang storage key', () => {
    expect(LANGUAGE_KEY).toBe('app_lang')
  })

  it('prefers URL ?lang=en / ?lang=zh over stored preference and persists app_lang', () => {
    storage.setItem(LANGUAGE_KEY, SiteLanguage.Chinese)
    expect(resolveInitialLanguage('?lang=en')).toBe(SiteLanguage.English)
    expect(storage.getItem(LANGUAGE_KEY)).toBe(SiteLanguage.English)

    expect(resolveInitialLanguage('?lang=ZH')).toBe(SiteLanguage.Chinese)
    expect(storage.getItem(LANGUAGE_KEY)).toBe(SiteLanguage.Chinese)
  })

  it('reads localStorage app_lang when URL query is absent or invalid', () => {
    storage.setItem(LANGUAGE_KEY, SiteLanguage.English)
    expect(resolveInitialLanguage('')).toBe(SiteLanguage.English)
    expect(resolveInitialLanguage('?lang=fr')).toBe(SiteLanguage.English)
  })

  it('migrates legacy app_language key to app_lang', () => {
    storage.setItem(LEGACY_LANGUAGE_KEY, SiteLanguage.English)
    expect(resolveInitialLanguage('')).toBe(SiteLanguage.English)
    expect(storage.getItem(LANGUAGE_KEY)).toBe(SiteLanguage.English)
    expect(storage.getItem(LEGACY_LANGUAGE_KEY)).toBeNull()
  })

  it('falls back to Chinese when nothing is set', () => {
    expect(resolveInitialLanguage('')).toBe(SiteLanguage.Chinese)
  })

  it('persists app_lang and updates document lang on setLanguage and syncLanguageFromQuery', () => {
    setLanguage(SiteLanguage.English)
    expect(currentLanguage()).toBe(SiteLanguage.English)
    expect(fakeDoc.documentElement.lang).toBe('en')
    expect(storage.getItem(LANGUAGE_KEY)).toBe(SiteLanguage.English)

    expect(syncLanguageFromQuery('zh')).toBe(true)
    expect(currentLanguage()).toBe(SiteLanguage.Chinese)
    expect(fakeDoc.documentElement.lang).toBe('zh-CN')
    expect(storage.getItem(LANGUAGE_KEY)).toBe(SiteLanguage.Chinese)

    expect(syncLanguageFromQuery('invalid')).toBe(false)
    expect(currentLanguage()).toBe(SiteLanguage.Chinese)
  })
})
