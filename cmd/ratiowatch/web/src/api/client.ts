import axios, { AxiosError } from 'axios'
import { currentLanguage, t } from '@/i18n'

// Backend error body is {code, message, ref_code}; message is already localized by Accept-Language, so the
// frontend shows it as is: no translating, no branching on message text.
// (后端错误体 {code, message, ref_code}；message 已按 Accept-Language 本地化，前端原样显示，不翻译、不按文本判断)
export interface ApiError {
  status: number // HTTP status, 0 for network errors (HTTP 状态码，网络错误为 0)
  code: string // Error class, e.g. invalid / unauthorized (错误类别)
  refCode: number // Business error number, 0 if absent (业务错误号，没有为 0)
  message: string // Shown to the user as is (直接给用户看的文案)
  requestId: string // X-Request-Id response header, for log lookup (响应头 X-Request-Id，按它查日志)
}

export const TOKEN_KEY = 'app_token'

export const getToken = (): string | null => {
  try {
    return localStorage.getItem(TOKEN_KEY)
  } catch {
    return null
  }
}
export const setToken = (token: string | null) => {
  try {
    if (token) localStorage.setItem(TOKEN_KEY, token)
    else localStorage.removeItem(TOKEN_KEY)
  } catch {
    // Storage denied: the session lasts until reload (存储被禁用时只在本次页面内有效)
  }
}

// Registered by main.ts so this module does not import the store or router (由 main.ts 注册，避免循环引用)
let onUnauthorized: (() => void) | undefined
export const setUnauthorizedHandler = (fn: () => void) => {
  onUnauthorized = fn
}

export const isApiError = (e: unknown): e is ApiError =>
  typeof e === 'object' && e !== null && 'status' in e && 'refCode' in e

const http = axios.create({ baseURL: '/api', timeout: 30_000 })

http.interceptors.request.use((config) => {
  const token = getToken()
  if (token) config.headers.Authorization = `Bearer ${token}`
  config.headers['Accept-Language'] = currentLanguage()
  return config
})

http.interceptors.response.use(
  (res) => res,
  async (err: AxiosError<{ code?: string; message?: string; ref_code?: number }>) => {
    const res = err.response
    // A failed file download arrives as a Blob; read the JSON error body out of it (下载失败时错误体是 Blob，读出里面的 JSON)
    if (res?.data instanceof Blob) {
      try {
        res.data = JSON.parse(await res.data.text())
      } catch {
        res.data = {}
      }
    }
    const apiErr: ApiError = {
      status: res?.status ?? 0,
      code: res?.data?.code ?? '',
      refCode: res?.data?.ref_code ?? 0,
      message: res ? (res.data?.message ?? '') : t('error.network'),
      requestId: String(res?.headers?.['x-request-id'] ?? ''),
    }
    // Only session-expiry 401 signs out; wrong credentials (401002 on login or change-password) must keep the session intact
    // (只有会话失效 401 登出；登录或改密接口返回的 401002 是密码不匹配，不是会话过期)
    const reqUrl = err.config?.url ?? ''
    const isCredentialMismatch =
      apiErr.refCode === 401002 || /^\/?(?:api\/)?auth\/login(?:$|[?#/])/.test(reqUrl)
    if (apiErr.status === 401 && !isCredentialMismatch) onUnauthorized?.()
    return Promise.reject(apiErr)
  },
)

// Success bodies are the bare JSON object, no envelope (成功响应就是裸 JSON，没有外层信封)
export const api = {
  get: async <T>(url: string, params?: Record<string, string | number | boolean | undefined>): Promise<T> =>
    (await http.get<T>(url, { params })).data,
  // headers carries Idempotency-Key on money-moving writes (动钱的写接口用 headers 带 Idempotency-Key)
  post: async <T>(url: string, body?: object, headers?: Record<string, string>): Promise<T> =>
    (await http.post<T>(url, body, { headers })).data,
  put: async <T>(url: string, body?: object): Promise<T> => (await http.put<T>(url, body)).data,
  patch: async <T>(url: string, body?: object): Promise<T> => (await http.patch<T>(url, body)).data,
  delete: async <T>(url: string): Promise<T> => (await http.delete<T>(url)).data,
  // Binary download with the file name from Content-Disposition (二进制下载，文件名取自 Content-Disposition)
  download: async (url: string): Promise<{ blob: Blob; filename: string }> => {
    const res = await http.get<Blob>(url, { responseType: 'blob', timeout: 120_000 })
    const m = /filename="?([^";]+)"?/.exec(String(res.headers['content-disposition'] ?? ''))
    return { blob: res.data, filename: m ? decodeURIComponent(m[1]) : 'download' }
  },
  // Multipart upload; the browser sets the boundary (multipart 上传，边界由浏览器设置)
  upload: async <T>(url: string, form: FormData): Promise<T> =>
    (await http.post<T>(url, form, { timeout: 120_000 })).data,
}
