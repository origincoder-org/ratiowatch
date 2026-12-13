import { createPinia } from 'pinia'
import { createApp } from 'vue'
import { setUnauthorizedHandler } from './api/client'
import App from './App.vue'
import { currentLanguage, i18n } from './i18n'
import { buildHomeAuthUrl, navigateExternal, sanitizeRedirectPath } from './lib/redirect'
import router from './router'
import { useAuth } from './stores/auth'
import { useTheme } from './stores/theme'
import './style.css'

const pinia = createPinia()
const app = createApp(App).use(pinia).use(i18n).use(router)

// Clear local session and redirect to the homepage login modal on any non-login 401 response
// (非登录接口返回 401 时清理会话并跳转至官网首页登录弹框，单次护栏防止并发 401 重复跳)
let redirectingToAuth = false
setUnauthorizedHandler(() => {
  const auth = useAuth(pinia)
  auth.clear()
  if (redirectingToAuth) return
  const cur = router.currentRoute.value
  if (cur.matched.length > 0 && cur.path !== '/login' && cur.path !== '/register') {
    redirectingToAuth = true
    navigateExternal(
      buildHomeAuthUrl('login', currentLanguage(), {
        redirect: sanitizeRedirectPath(cur.fullPath, '/app'),
      }),
    )
  }
})

// Apply the stored or system theme before the first paint (首屏渲染前套用存储的或系统的主题)
useTheme(pinia).apply()

app.mount('#app')
