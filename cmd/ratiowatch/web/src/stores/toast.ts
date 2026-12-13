import { defineStore } from 'pinia'
import { ref } from 'vue'
import { isApiError } from '@/api/client'

export type ToastKind = 'success' | 'error'
export interface ToastItem {
  id: number
  kind: ToastKind
  text: string
}

const DEFAULT_TOAST_DURATION_MS = 4000

export const useToast = defineStore('toast', () => {
  const items = ref<ToastItem[]>([])
  let seq = 0

  function push(kind: ToastKind, text: string, durationMs = DEFAULT_TOAST_DURATION_MS) {
    const id = ++seq
    items.value.push({ id, kind, text })
    setTimeout(() => {
      items.value = items.value.filter((i) => i.id !== id)
    }, durationMs)
  }

  const success = (text: string, durationMs?: number) => push('success', text, durationMs)
  // Show the backend message as is; the request id helps support find the log
  // (原样显示后端文案；带上请求 ID 方便按它查日志)
  const error = (e: unknown, durationMs?: number) => {
    if (isApiError(e)) push('error', e.requestId ? `${e.message} (${e.requestId})` : e.message, durationMs)
    else push('error', String(e), durationMs)
  }

  function clear() {
    items.value = []
  }

  return { items, success, error, clear }
})
