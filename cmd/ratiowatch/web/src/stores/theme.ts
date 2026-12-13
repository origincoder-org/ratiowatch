import { defineStore } from 'pinia'
import { ref } from 'vue'
import { THEME_KEY, Theme, isTheme } from '@/config/theme'

function readStored(): Theme | null {
  try {
    const v = localStorage.getItem(THEME_KEY)
    return isTheme(v) ? v : null
  } catch {
    return null
  }
}

// Stored choice first, then the system preference (先用存储的选择，没有再跟随系统)
function initial(): Theme {
  const stored = readStored()
  if (stored) return stored
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ? Theme.Dark : Theme.Light
}

export const useTheme = defineStore('theme', () => {
  const theme = ref<Theme>(initial())
  let systemListenerAttached = false

  function apply() {
    document.documentElement.dataset.theme = theme.value
    // Follow OS color-scheme changes while no explicit user override is saved (用户未手动覆盖时跟随系统主题变更)
    if (!systemListenerAttached && typeof window !== 'undefined' && window.matchMedia) {
      systemListenerAttached = true
      const mql = window.matchMedia('(prefers-color-scheme: dark)')
      mql.addEventListener?.('change', (e) => {
        if (readStored() !== null) return
        theme.value = e.matches ? Theme.Dark : Theme.Light
        document.documentElement.dataset.theme = theme.value
      })
    }
  }

  function toggle() {
    theme.value = theme.value === Theme.Dark ? Theme.Light : Theme.Dark
    apply()
    try {
      localStorage.setItem(THEME_KEY, theme.value)
    } catch {
      // Not persisted; still works for this visit (写不进存储也不影响本次使用)
    }
  }

  return { theme, apply, toggle }
})
