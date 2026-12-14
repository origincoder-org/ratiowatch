import { defineStore } from 'pinia'
import { ref } from 'vue'
import { THEME_KEY, Theme, isTheme } from '@/config/theme'

function readStored(): Theme | null {
  try {
    if (typeof localStorage === 'undefined') return null
    const v = localStorage.getItem(THEME_KEY)
    return isTheme(v) ? v : null
  } catch {
    return null
  }
}

function systemTheme(): Theme {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return Theme.Light
  }
  return window.matchMedia('(prefers-color-scheme: dark)').matches ? Theme.Dark : Theme.Light
}

// Stored choice first, then the system preference (先用存储的选择，没有再跟随系统)
export function resolveInitialTheme(): Theme {
  return readStored() ?? systemTheme()
}

function syncDocumentTheme(mode: Theme) {
  if (typeof document === 'undefined' || !document.documentElement) return
  document.documentElement.dataset.theme = mode
  const meta = document.querySelector?.('meta[name="color-scheme"]')
  if (meta) {
    meta.setAttribute('content', mode)
  }
}

export const useTheme = defineStore('theme', () => {
  const theme = ref<Theme>(resolveInitialTheme())
  let systemListenerAttached = false
  let storageListenerAttached = false

  function apply() {
    syncDocumentTheme(theme.value)
    // Follow OS color-scheme changes while no explicit user override is saved (用户未手动覆盖时跟随系统主题变更)
    if (!systemListenerAttached && typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
      systemListenerAttached = true
      const mql = window.matchMedia('(prefers-color-scheme: dark)')
      mql.addEventListener?.('change', (e) => {
        if (readStored() !== null) return
        theme.value = e.matches ? Theme.Dark : Theme.Light
        syncDocumentTheme(theme.value)
      })
    }
    // Stay synchronized when another tab (e.g. SSR public pages) updates `app_theme` (跨标签页同步公开站与控制台主题切换)
    if (
      !storageListenerAttached &&
      typeof window !== 'undefined' &&
      typeof window.addEventListener === 'function'
    ) {
      storageListenerAttached = true
      window.addEventListener('storage', (event) => {
        if (event.key !== THEME_KEY && event.key !== null) return
        theme.value = isTheme(event.newValue) ? event.newValue : resolveInitialTheme()
        syncDocumentTheme(theme.value)
      })
    }
  }

  function toggle() {
    theme.value = theme.value === Theme.Dark ? Theme.Light : Theme.Dark
    apply()
    try {
      if (typeof localStorage !== 'undefined') {
        localStorage.setItem(THEME_KEY, theme.value)
      }
    } catch {
      // Not persisted; still works for this visit (写不进存储也不影响本次使用)
    }
  }

  return { theme, apply, toggle }
})
