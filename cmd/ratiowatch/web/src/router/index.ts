import { defineComponent, watch } from 'vue'
import { createMemoryHistory, createRouter, createWebHistory, type RouterHistory } from 'vue-router'
import { currentLanguage, i18n, syncLanguageFromQuery, t } from '@/i18n'
import {
  buildAppPrefillQuery,
  buildHomeAuthUrl,
  navigateExternal,
  sanitizeRedirectPath,
  type AuthModalMode,
} from '@/lib/redirect'
import { useAuth } from '@/stores/auth'
import { useToast } from '@/stores/toast'

declare module 'vue-router' {
  interface RouteMeta {
    titleKey?: string // i18n key of the page title (页面标题的词条 key)
    public?: boolean // No login needed (无需登录)
    requiresAuth?: boolean // Requires a verified session (需登录校验)
    guestOnly?: boolean // Redirects authenticated users to /app and guests to homepage auth modal (已登录进控制台，游客回官网弹框)
    admin?: boolean // Admin only; the server is the real gate (仅管理员；真正的闸门在服务端)
  }
}

// Legacy /login and /register routes redirect inside beforeEach before rendering any view.
// (旧 /login、/register 路由在 beforeEach 中直接分流至控制台或官网弹框，占位组件永不渲染)
const RedirectPlaceholder = defineComponent({
  name: 'RedirectPlaceholder',
  render: () => null,
})

const ADMIN_DENIED_TOAST_MS = 5000

// Public marketing pages (/, /guide, /deploy, /en*) are served by Go SSR; never register '/' here.
// (公开官网由 Go SSR 承载，此处只注册 /app 与旧 /login、/register 衔接路由，不吞掉 /)
export function createAppRouter(
  history: RouterHistory = typeof window !== 'undefined' ? createWebHistory() : createMemoryHistory(),
) {
  // Defer permission-denied toast until after redirect lands on /app so cold loads never lose or pre-expire it
  // (首次直达 /app/admin 被重定向到 /app 时延后到 afterEach 落地后再弹提示，避免首屏挂载前或切页加载期间丢失)
  let pendingDeniedToast = false

  const instance = createRouter({
    history,
    routes: [
      {
        path: '/app',
        name: 'app',
        component: () => import('@/views/MonitorView.vue'),
        meta: { requiresAuth: true, titleKey: 'monitor.page.title' },
      },
      {
        path: '/app/admin',
        name: 'admin',
        component: () => import('@/views/AdminView.vue'),
        meta: { requiresAuth: true, admin: true, titleKey: 'admin.page.title' },
      },
      {
        path: '/login',
        name: 'login',
        component: RedirectPlaceholder,
        meta: { guestOnly: true, titleKey: 'login.title' },
      },
      {
        path: '/register',
        name: 'register',
        component: RedirectPlaceholder,
        meta: { guestOnly: true, titleKey: 'register.title' },
      },
      {
        path: '/:pathMatch(.*)*',
        name: 'not-found',
        component: () => import('@/views/NotFoundView.vue'),
        meta: { public: true, titleKey: 'notFound.title' },
      },
    ],
  })

  instance.beforeEach(async (to, from) => {
    syncLanguageFromQuery(to.query.lang)
    const auth = useAuth()

    if (to.meta.requiresAuth) {
      const redirect = sanitizeRedirectPath(to.fullPath, '/app')
      if (!auth.token) {
        pendingDeniedToast = false
        navigateExternal(buildHomeAuthUrl('login', currentLanguage(), { redirect }))
        return false
      }
      if (!auth.loaded) {
        try {
          await auth.load()
        } catch {
          pendingDeniedToast = false
          auth.clear()
          navigateExternal(buildHomeAuthUrl('login', currentLanguage(), { redirect }))
          return false
        }
      }
      if (!auth.user) {
        pendingDeniedToast = false
        auth.clear()
        navigateExternal(buildHomeAuthUrl('login', currentLanguage(), { redirect }))
        return false
      }
      if (to.meta.admin) {
        if (!auth.isAdmin) {
          // Already on /app: duplicate redirect skips afterEach, so show the toast immediately and abort navigation
          // (已在 /app 时重定向回 /app 会被视作重复导航而不触发 afterEach，需立即弹提示并拦截跳转)
          if (from.matched.length > 0 && from.path === '/app') {
            pendingDeniedToast = false
            useToast().error(t('admin.page.noPermission'), ADMIN_DENIED_TOAST_MS)
            return false
          }
          pendingDeniedToast = true
          return { path: '/app', replace: true }
        }
        pendingDeniedToast = false
      }
      return true
    }

    if (to.meta.guestOnly) {
      if (auth.token) {
        if (!auth.loaded) {
          try {
            await auth.load()
          } catch {
            pendingDeniedToast = false
            auth.clear()
          }
        }
        if (auth.user) {
          // Carry over homepage quick-check host/protocol into /app when already signed in (已登录从首页试测过来时保留预填参数)
          const prefill = buildAppPrefillQuery(to.query)
          if (prefill) {
            return { path: '/app', query: prefill }
          }
          return sanitizeRedirectPath(to.query.redirect, '/app')
        }
      }
      const mode: AuthModalMode = to.name === 'register' || to.path === '/register' ? 'register' : 'login'
      navigateExternal(buildHomeAuthUrl(mode, currentLanguage(), to.query))
      return false
    }

    return true
  })

  instance.afterEach((to, _from, failure) => {
    if (failure) {
      pendingDeniedToast = false
      return
    }
    syncDocumentTitle(to.meta.titleKey)
    if (pendingDeniedToast) {
      pendingDeniedToast = false
      if (to.name === 'app') {
        useToast().error(t('admin.page.noPermission'), ADMIN_DENIED_TOAST_MS)
      }
    }
  })

  instance.onError(() => {
    pendingDeniedToast = false
  })

  return instance
}

function syncDocumentTitle(titleKey?: string) {
  if (typeof document === 'undefined') return
  document.title = `${titleKey ? t(titleKey) + ' - ' : ''}${t('common.appName')}`
}

const router = createAppRouter()

// Keep tab title localized immediately after switching language (切换语言后立即同步浏览器标签标题)
watch(
  () => i18n.global.locale.value,
  () => {
    syncDocumentTitle(router.currentRoute.value.meta.titleKey)
  },
)

export default router
