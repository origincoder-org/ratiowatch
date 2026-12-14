import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import * as authApi from '@/api/auth'
import { getToken, setToken } from '@/api/client'
import { getMe, updateMe, type UpdateMeReq, type UserProfile } from '@/api/me'

export const useAuth = defineStore('auth', () => {
  const token = ref<string | null>(getToken())
  const user = ref<UserProfile | null>(null)
  const proxyConfigured = ref(false)
  const loaded = ref(false)
  const authenticated = computed(() => !!token.value)
  const role = computed(() => (user.value?.role ?? '').trim().toLowerCase())
  const isAdmin = computed(() => role.value === 'admin')

  let inflightLoad: Promise<UserProfile | null> | null = null

  function applyAuthSession(res: authApi.AuthResp) {
    setToken(res.token)
    token.value = res.token
    user.value = res.user
    proxyConfigured.value = Boolean(res.proxy_configured)
    loaded.value = true
  }

  async function register(email: string, password: string, nickname?: string) {
    const trimmedNickname = nickname?.trim()
    const res = await authApi.register({
      email,
      password,
      ...(trimmedNickname ? { nickname: trimmedNickname } : {}),
    })
    applyAuthSession(res)
    return res
  }

  async function login(email: string, password: string) {
    const res = await authApi.login({ email, password })
    applyAuthSession(res)
    return res
  }

  // Verify the current session with GET /api/me; user profile and proxy_configured come from the server every time
  // (调 GET /api/me 校验当前登录态；用户信息与 proxy_configured 始终以服务端为准)
  async function load(force = false): Promise<UserProfile | null> {
    if (!token.value) {
      clear()
      return null
    }
    if (!force && loaded.value && user.value) {
      return user.value
    }
    if (inflightLoad) return inflightLoad

    inflightLoad = (async () => {
      try {
        const res = await getMe()
        user.value = res.user
        proxyConfigured.value = Boolean(res.proxy_configured)
        loaded.value = true
        return res.user
      } finally {
        inflightLoad = null
      }
    })()

    return inflightLoad
  }

  async function updateProfile(req: UpdateMeReq): Promise<UserProfile> {
    const res = await updateMe(req)
    user.value = res.user
    proxyConfigured.value = Boolean(res.proxy_configured)
    loaded.value = true
    return res.user
  }

  function setProxyConfigured(configured: boolean) {
    proxyConfigured.value = Boolean(configured)
  }

  // Local sign-out: used on 401 and after logout (本地登出：401 和退出登录后用)
  function clear() {
    setToken(null)
    token.value = null
    user.value = null
    proxyConfigured.value = false
    loaded.value = false
    inflightLoad = null
  }

  async function logout() {
    try {
      if (token.value) await authApi.logout()
    } finally {
      clear()
    }
  }

  return {
    token,
    user,
    proxyConfigured,
    loaded,
    authenticated,
    role,
    isAdmin,
    register,
    login,
    load,
    updateProfile,
    setProxyConfigured,
    clear,
    logout,
  }
})
