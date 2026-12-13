import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory } from 'vue-router'
import { SiteLanguage } from '@/config/locale'
import { i18n, t } from '@/i18n'
import { createAppRouter } from '@/router'
import { useAuth } from '@/stores/auth'
import { useToast } from '@/stores/toast'

describe('admin route permission guard', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    i18n.global.locale.value = SiteLanguage.Chinese
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('redirects cold direct /app/admin navigation by a regular user to /app and emits localized error toast', async () => {
    const auth = useAuth()
    const toast = useToast()
    auth.token = 'regular-token'
    auth.loaded = true
    auth.user = {
      id: 'u-regular',
      email: 'member@example.com',
      nickname: 'Member',
      status: 'active',
      role: 'user',
    }

    const router = createAppRouter(createMemoryHistory())
    await router.push('/app/admin')
    await router.isReady()

    expect(router.currentRoute.value.path).toBe('/app')
    expect(toast.items).toHaveLength(1)
    expect(toast.items[0]?.kind).toBe('error')
    expect(toast.items[0]?.text).toBe(t('admin.page.noPermission'))
  })

  it('keeps regular user on /app, preserves document.title, and emits English error toast on in-app /app/admin navigation', async () => {
    const fakeDocument = { title: '' }
    vi.stubGlobal('document', fakeDocument)
    i18n.global.locale.value = SiteLanguage.English
    const auth = useAuth()
    const toast = useToast()
    auth.token = 'regular-token'
    auth.loaded = true
    auth.user = {
      id: 'u-regular',
      email: 'member@example.com',
      nickname: 'Member',
      status: 'active',
      role: 'user',
    }

    const router = createAppRouter(createMemoryHistory())
    await router.push('/app')
    await router.isReady()
    expect(toast.items).toHaveLength(0)
    expect(fakeDocument.title).toBe('Watchlist - RatioWatch')

    await router.push('/app/admin')

    expect(router.currentRoute.value.path).toBe('/app')
    expect(fakeDocument.title).toBe('Watchlist - RatioWatch')
    expect(toast.items).toHaveLength(1)
    expect(toast.items[0]?.kind).toBe('error')
    expect(toast.items[0]?.text).toBe('Admin permission required. Redirected to Watchlist.')
  })

  it('clears pending denied toast on aborted redirect so switching to admin does not emit a stale error toast', async () => {
    const auth = useAuth()
    const toast = useToast()
    auth.token = 'regular-token'
    auth.loaded = true
    auth.user = {
      id: 'u-regular',
      email: 'member@example.com',
      nickname: 'Member',
      status: 'active',
      role: 'user',
    }

    const router = createAppRouter(createMemoryHistory())
    let abortAppRedirect = true
    router.beforeEach((to) => {
      if (abortAppRedirect && to.path === '/app') {
        return false
      }
      return true
    })

    await router.push('/app/admin')
    expect(toast.items).toHaveLength(0)

    // Switch session to admin and allow navigation; no stale permission-denied toast should appear
    // (切换为管理员并恢复导航后，此前中断的重定向不得残留误弹无权限提示)
    abortAppRedirect = false
    auth.user = {
      id: 'u-admin',
      email: 'admin@example.com',
      nickname: 'Admin',
      status: 'active',
      role: 'admin',
    }

    await router.push('/app/admin')
    expect(router.currentRoute.value.path).toBe('/app/admin')
    expect(toast.items).toHaveLength(0)

    await router.push('/app')
    expect(router.currentRoute.value.path).toBe('/app')
    expect(toast.items).toHaveLength(0)
  })

  it('allows admin user to open /app/admin without pushing an error toast', async () => {
    const auth = useAuth()
    const toast = useToast()
    auth.token = 'admin-token'
    auth.loaded = true
    auth.user = {
      id: 'u-admin',
      email: 'admin@example.com',
      nickname: 'Admin',
      status: 'active',
      role: 'admin',
    }

    const router = createAppRouter(createMemoryHistory())
    await router.push('/app/admin')
    await router.isReady()

    expect(router.currentRoute.value.path).toBe('/app/admin')
    expect(toast.items).toHaveLength(0)
  })
})
