// Color themes and the storage key (配色主题取值与存储 key)
export const Theme = {
  Light: 'light',
  Dark: 'dark',
} as const
export type Theme = (typeof Theme)[keyof typeof Theme]

export const THEME_KEY = 'app_theme'

export const isTheme = (v: unknown): v is Theme => v === Theme.Light || v === Theme.Dark
