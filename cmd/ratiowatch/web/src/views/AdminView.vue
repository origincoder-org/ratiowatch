<script setup lang="ts">
import { ArrowLeft, LogOut, ShieldCheck } from 'lucide-vue-next'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { listAdminAppeals } from '@/api/admin'
import LangSwitch from '@/components/LangSwitch.vue'
import ThemeSwitch from '@/components/ThemeSwitch.vue'
import AdminAppealsReportsTab from '@/components/admin/AdminAppealsReportsTab.vue'
import AdminPublicSitesTab from '@/components/admin/AdminPublicSitesTab.vue'
import AdminSettingsTab from '@/components/admin/AdminSettingsTab.vue'
import { AdminTab, PublicAppealStatus } from '@/config/admin'
import { SiteLanguage } from '@/config/locale'
import { currentLanguage } from '@/i18n'
import { buildHomeUrl, navigateExternal } from '@/lib/redirect'
import { useAuth } from '@/stores/auth'
import { useToast } from '@/stores/toast'

const { t } = useI18n()
const auth = useAuth()
const toast = useToast()

const activeTab = ref<AdminTab>(AdminTab.Sites)
const pendingAppealCount = ref(0)
const loggingOut = ref(false)

const isChinese = computed(() => currentLanguage() === SiteLanguage.Chinese)
const homeHref = computed(() => (isChinese.value ? '/' : '/en'))
const accountDisplay = computed(() => auth.user?.nickname || auth.user?.email || '')

// Preload pending appeal count for the Tab 2 badge even while viewing Tab 1
// (首屏预加载待处理申诉数量，便于在 Tab 1 时即可在 Tab 2 徽标中看到待办数)
async function prefetchPendingAppealsCount() {
  try {
    const resp = await listAdminAppeals({
      status: PublicAppealStatus.Pending,
      page: 1,
      page_size: 1,
    })
    pendingAppealCount.value = typeof resp.pending_count === 'number' ? resp.pending_count : (resp.total ?? 0)
  } catch {
    // Non-blocking badge prefetch; opening Tab 2 surfaces full error via toast (徽标预取失败不阻塞页面，切到 Tab 2 时正常提示)
  }
}

onMounted(() => {
  void prefetchPendingAppealsCount()
})

async function handleLogout() {
  if (loggingOut.value) return
  loggingOut.value = true
  try {
    await auth.logout()
    toast.success(t('monitor.page.logoutToast'))
  } catch (e) {
    toast.error(e)
  } finally {
    loggingOut.value = false
    navigateExternal(buildHomeUrl(currentLanguage()))
  }
}
</script>

<template>
  <div class="flex min-h-dvh flex-col bg-canvas text-ink">
    <a
      href="#admin-main-content"
      class="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:rounded-control focus:bg-primary focus:px-4 focus:py-2.5 focus:text-sm focus:font-semibold focus:text-primary-fg"
    >
      {{ t('monitor.page.skipToMain') }}
    </a>

    <!-- Sticky Top Header Bar (1:1 aligned with MonitorView.vue) -->
    <header class="sticky top-0 z-20 h-16 border-b border-line bg-header-bg backdrop-blur-md">
      <div
        class="mx-auto flex h-full w-full max-w-[1240px] items-center justify-between gap-2 px-4 sm:gap-4 sm:px-6"
      >
        <!-- Brand & Back to Monitor Console Link -->
        <div class="flex min-w-0 items-center gap-2 sm:gap-3">
          <a
            :href="homeHref"
            class="group flex min-w-0 cursor-pointer items-center gap-2 rounded-control px-1 py-1 no-underline transition-colors hover:bg-surface-hover focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:px-1.5"
            :aria-label="t('monitor.page.brandHomeAria')"
            :title="t('monitor.page.homeLink')"
          >
            <span
              class="brand-mark size-8 shrink-0 rounded-xl transition-transform group-hover:scale-[1.03] sm:size-9"
              aria-hidden="true"
            >
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none">
                <circle
                  cx="12"
                  cy="12"
                  r="8.5"
                  stroke="currentColor"
                  stroke-opacity="0.38"
                  stroke-width="1.75"
                />
                <circle
                  cx="12"
                  cy="12"
                  r="4.5"
                  stroke="currentColor"
                  stroke-opacity="0.72"
                  stroke-width="1.75"
                />
                <path d="M12 12L18 6" stroke="currentColor" stroke-width="2" stroke-linecap="round" />
                <circle cx="18" cy="6" r="1.9" fill="currentColor" />
                <circle cx="12" cy="12" r="1.8" fill="currentColor" />
              </svg>
            </span>
            <span class="flex min-w-0 items-baseline gap-2">
              <span
                class="truncate text-base font-bold tracking-tight text-ink transition-colors group-hover:text-primary-active sm:text-lg"
              >
                {{ t('common.appName') }}
              </span>
              <span
                v-if="isChinese"
                class="hidden text-sm font-medium whitespace-nowrap text-muted sm:inline"
                lang="en"
              >
                {{ t('monitor.page.brandEn') }}
              </span>
            </span>
          </a>

          <RouterLink
            to="/app"
            class="inline-flex min-h-10 shrink-0 items-center gap-1.5 rounded-control border border-line bg-surface px-2.5 text-sm font-semibold whitespace-nowrap text-ink-secondary no-underline transition-colors hover:border-line-strong hover:bg-surface-hover hover:text-ink focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:min-h-9"
            :aria-label="t('admin.page.backToMonitor')"
          >
            <ArrowLeft class="size-4 shrink-0" aria-hidden="true" />
            <span class="hidden md:inline">{{ t('admin.page.backToMonitor') }}</span>
            <span class="md:hidden">{{ t('admin.page.backShort') }}</span>
          </RouterLink>
        </div>

        <!-- Header Actions -->
        <div class="flex shrink-0 items-center gap-1.5 sm:gap-2">
          <span
            class="hidden min-h-9 items-center gap-2 rounded-full border border-primary-border bg-primary-soft px-3 text-sm font-semibold whitespace-nowrap text-primary-active lg:inline-flex"
            :title="auth.user?.email"
          >
            <ShieldCheck class="size-4 shrink-0" aria-hidden="true" />
            <span v-if="accountDisplay" class="max-w-44 truncate">{{ accountDisplay }} ·</span>
            <span>{{ t('admin.page.adminBadge') }}</span>
          </span>

          <div class="flex items-center gap-0.5">
            <LangSwitch />
            <ThemeSwitch />
          </div>

          <button
            type="button"
            class="inline-flex min-h-10 shrink-0 cursor-pointer items-center gap-1.5 rounded-control px-2.5 text-sm font-semibold whitespace-nowrap text-muted transition-colors hover:bg-surface-hover hover:text-ink focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50 sm:min-h-9"
            :disabled="loggingOut"
            :aria-label="t('monitor.page.logout')"
            :title="t('monitor.page.logout')"
            @click="handleLogout"
          >
            <LogOut class="size-4 shrink-0" aria-hidden="true" />
            <span class="hidden sm:inline">{{ t('monitor.page.logout') }}</span>
          </button>
        </div>
      </div>
    </header>

    <!-- Main Admin Workspace -->
    <main
      id="admin-main-content"
      class="mx-auto flex w-full max-w-[1240px] flex-1 flex-col gap-5 px-4 py-6 sm:px-6"
    >
      <!-- Page Head -->
      <div class="flex flex-wrap items-end justify-between gap-3">
        <div class="min-w-0">
          <h1 class="text-2xl font-bold tracking-tight text-ink">
            {{ t('admin.page.title') }}
          </h1>
          <p class="mt-1.5 max-w-[74ch] text-sm leading-relaxed text-ink-secondary sm:text-base">
            {{ t('admin.page.subtitle') }}
          </p>
        </div>

        <div
          class="inline-flex min-h-9 items-center gap-2 rounded-full border border-line-strong bg-surface px-3.5 text-sm font-semibold whitespace-nowrap text-ink-secondary"
        >
          <span class="badge border-primary-border bg-primary-soft text-primary-active">
            {{ t('admin.page.adminOnlyPill') }}
          </span>
          <span class="font-mono text-muted">noindex, nofollow</span>
        </div>
      </div>

      <!-- 3 Minimal Sub-Tabs -->
      <div
        class="card flex flex-wrap items-center gap-1.5 p-1.5"
        role="tablist"
        :aria-label="t('admin.tabs.ariaLabel')"
      >
        <button
          id="admin-tab-sites"
          type="button"
          role="tab"
          :aria-selected="activeTab === AdminTab.Sites"
          aria-controls="admin-panel-sites"
          class="inline-flex min-h-10 cursor-pointer items-center gap-2 rounded-row px-4 text-sm font-semibold whitespace-nowrap transition-colors focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:text-base"
          :class="
            activeTab === AdminTab.Sites
              ? 'bg-primary text-primary-fg'
              : 'text-ink-secondary hover:bg-surface-hover hover:text-ink'
          "
          @click="activeTab = AdminTab.Sites"
        >
          <span>{{ t('admin.tabs.sites') }}</span>
        </button>

        <button
          id="admin-tab-appeals"
          type="button"
          role="tab"
          :aria-selected="activeTab === AdminTab.Appeals"
          aria-controls="admin-panel-appeals"
          class="inline-flex min-h-10 cursor-pointer items-center gap-2 rounded-row px-4 text-sm font-semibold whitespace-nowrap transition-colors focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:text-base"
          :class="
            activeTab === AdminTab.Appeals
              ? 'bg-primary text-primary-fg'
              : 'text-ink-secondary hover:bg-surface-hover hover:text-ink'
          "
          @click="activeTab = AdminTab.Appeals"
        >
          <span>{{ t('admin.tabs.appeals') }}</span>
          <span
            v-if="pendingAppealCount > 0"
            class="inline-flex min-h-6 min-w-6 items-center justify-center rounded-full border px-1.5 font-mono text-sm font-bold tabular-nums"
            :class="
              activeTab === AdminTab.Appeals
                ? 'border-primary-fg/35 bg-primary-fg/20 text-primary-fg'
                : 'border-danger-border bg-danger-soft text-danger-ink'
            "
          >
            {{ pendingAppealCount }}
          </span>
        </button>

        <button
          id="admin-tab-settings"
          type="button"
          role="tab"
          :aria-selected="activeTab === AdminTab.Settings"
          aria-controls="admin-panel-settings"
          class="inline-flex min-h-10 cursor-pointer items-center gap-2 rounded-row px-4 text-sm font-semibold whitespace-nowrap transition-colors focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:text-base"
          :class="
            activeTab === AdminTab.Settings
              ? 'bg-primary text-primary-fg'
              : 'text-ink-secondary hover:bg-surface-hover hover:text-ink'
          "
          @click="activeTab = AdminTab.Settings"
        >
          <span>{{ t('admin.tabs.settings') }}</span>
        </button>
      </div>

      <!-- Active Tab Panel -->
      <div
        v-if="activeTab === AdminTab.Sites"
        id="admin-panel-sites"
        role="tabpanel"
        aria-labelledby="admin-tab-sites"
      >
        <AdminPublicSitesTab />
      </div>

      <div
        v-else-if="activeTab === AdminTab.Appeals"
        id="admin-panel-appeals"
        role="tabpanel"
        aria-labelledby="admin-tab-appeals"
      >
        <AdminAppealsReportsTab @pending-count="pendingAppealCount = $event" />
      </div>

      <div v-else id="admin-panel-settings" role="tabpanel" aria-labelledby="admin-tab-settings">
        <AdminSettingsTab />
      </div>
    </main>

    <!-- Minimal Admin Footer -->
    <footer class="mx-auto w-full max-w-[1240px] px-4 pb-6 sm:px-6">
      <div
        class="flex flex-wrap items-center justify-between gap-2 border-t border-line pt-3.5 text-sm leading-relaxed text-muted"
      >
        <span>{{ t('admin.page.footerLeft') }}</span>
        <span class="font-mono">{{ t('admin.page.footerRight') }}</span>
      </div>
    </footer>
  </div>
</template>
