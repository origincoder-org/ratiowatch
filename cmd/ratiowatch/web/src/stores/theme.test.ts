import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { THEME_KEY, Theme } from '@/config/theme'
import { resolveInitialTheme, useTheme } from './theme'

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

describe('theme store synchronization with SSR', () => {
  let storage: ReturnType<typeof createMemoryStorage>
  let colorSchemeContent: string
  let prefersDark: boolean
  let storageHandler: ((event: StorageEvent) => void) | null

  beforeEach(() => {
    setActivePinia(createPinia())
    storage = createMemoryStorage()
    colorSchemeContent = 'light dark'
    prefersDark = false
    storageHandler = null

    vi.stubGlobal('localStorage', storage)
    vi.stubGlobal('document', {
      documentElement: { dataset: {} as Record<string, string> },
      querySelector: (selector: string) =>
        selector === 'meta[name="color-scheme"]'
          ? {
              setAttribute: (_name: string, val: string) => {
                colorSchemeContent = val
              },
            }
          : null,
    })
    vi.stubGlobal('window', {
      matchMedia: () => ({
        matches: prefersDark,
        addEventListener: vi.fn(),
      }),
      addEventListener: (type: string, listener: (event: StorageEvent) => void) => {
        if (type === 'storage') storageHandler = listener
      },
    })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('uses shared app_theme key and prioritizes stored override over system preference', () => {
    expect(THEME_KEY).toBe('app_theme')

    prefersDark = true
    storage.setItem(THEME_KEY, Theme.Light)
    expect(resolveInitialTheme()).toBe(Theme.Light)

    prefersDark = false
    storage.setItem(THEME_KEY, Theme.Dark)
    expect(resolveInitialTheme()).toBe(Theme.Dark)
  })

  it('follows prefers-color-scheme when app_theme is unset or invalid', () => {
    prefersDark = true
    expect(resolveInitialTheme()).toBe(Theme.Dark)

    prefersDark = false
    storage.setItem(THEME_KEY, 'sepia')
    expect(resolveInitialTheme()).toBe(Theme.Light)
  })

  it('persists app_theme, syncs meta color-scheme, and handles cross-tab storage updates', () => {
    prefersDark = true
    const store = useTheme()
    expect(store.theme).toBe(Theme.Dark)

    store.apply()
    expect(document.documentElement.dataset.theme).toBe(Theme.Dark)
    expect(colorSchemeContent).toBe(Theme.Dark)

    store.toggle()
    expect(store.theme).toBe(Theme.Light)
    expect(storage.getItem(THEME_KEY)).toBe(Theme.Light)
    expect(document.documentElement.dataset.theme).toBe(Theme.Light)
    expect(colorSchemeContent).toBe(Theme.Light)

    storageHandler?.({ key: THEME_KEY, newValue: Theme.Dark } as StorageEvent)
    expect(store.theme).toBe(Theme.Dark)
    expect(document.documentElement.dataset.theme).toBe(Theme.Dark)
    expect(colorSchemeContent).toBe(Theme.Dark)
  })
})
