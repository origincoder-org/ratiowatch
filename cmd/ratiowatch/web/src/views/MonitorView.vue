<script setup lang="ts">
import {
  Activity,
  AlertOctagon,
  AlertTriangle,
  Bell,
  BellRing,
  Clock,
  Globe,
  LogOut,
  Plus,
  RefreshCw,
  Settings,
  ShieldCheck,
  WifiOff,
} from 'lucide-vue-next'
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { listChannels, type ChannelItem } from '@/api/channels'
import { deleteFollow, listFollows, probeFollowSite, type FollowedSiteItem } from '@/api/follows'
import { listTodayRatios, type TodayRatioCounts, type TodayRatioItem } from '@/api/ratios'
import LangSwitch from '@/components/LangSwitch.vue'
import ThemeSwitch from '@/components/ThemeSwitch.vue'
import AccountDialog from '@/components/monitor/AccountDialog.vue'
import AddSiteDialog from '@/components/monitor/AddSiteDialog.vue'
import AlertHistoryDialog from '@/components/monitor/AlertHistoryDialog.vue'
import ChannelsDialog from '@/components/monitor/ChannelsDialog.vue'
import EditGroupsDialog from '@/components/monitor/EditGroupsDialog.vue'
import ProbeLogsDialog from '@/components/monitor/ProbeLogsDialog.vue'
import RatioFeedPanel from '@/components/monitor/RatioFeedPanel.vue'
import RatioHistoryDialog, { type RatioHistoryTarget } from '@/components/monitor/RatioHistoryDialog.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import { SiteLanguage } from '@/config/locale'
import { CHANNEL_KIND_LIST, RatioFilter, RatioSortBy, SortDir, channelKindLabel } from '@/config/monitor'
import { currentLanguage } from '@/i18n'
import {
  DEFAULT_PAGE_SIZE,
  type PageSize,
  computeGlobalKpi,
  transitionErrorOnlyView,
  transitionKpiRatioFilter,
} from '@/lib/monitorFeed'
import { buildHomeUrl, extractSitePrefill, navigateExternal, type SitePrefill } from '@/lib/redirect'
import { useAuth } from '@/stores/auth'
import { useToast } from '@/stores/toast'

const { t } = useI18n()
const toast = useToast()
const auth = useAuth()
const route = useRoute()
const router = useRouter()

const sites = ref<FollowedSiteItem[]>([])
const enabledChannelCount = ref(0)
const followsLastProbeAt = ref(0)
const channels = ref<ChannelItem[]>([])

const ratioItems = ref<TodayRatioItem[]>([])
const ratioCounts = ref<TodayRatioCounts>({ changed: 0, up: 0, down: 0, all: 0, exceeded: 0, missing: 0 })
const ratioTotal = ref(0)
const bizDate = ref('')
const yesterdayDate = ref('')
const ratiosLastProbeAt = ref(0)

const selectedSiteId = ref<string | null>(null)
const selectedFilter = ref<RatioFilter>(RatioFilter.Changed)
const sortBy = ref<RatioSortBy>(RatioSortBy.Default)
const sortDir = ref<SortDir>(SortDir.Desc)
const errorOnlyView = ref(false)
const searchQuery = ref('')
const currentPage = ref(1)
const pageSize = ref<PageSize>(DEFAULT_PAGE_SIZE)

const loadingFollows = ref(true)
const loadingRatios = ref(true)
const refreshingAll = ref(false)
const probingSiteId = ref<string | null>(null)

// Dialog state (弹窗状态)
const addDialogOpen = ref(false)
const addPrefill = ref<SitePrefill | null>(null)
const preserveAddState = ref(false)
const returnToAddOnChannelsClose = ref(false)
const channelsDialogOpen = ref(false)
const channelsInitialExpand = ref(false)
const alertsDialogOpen = ref(false)
const alertsInitialSiteId = ref<string | null>(null)
const probesSiteId = ref<string | null>(null)
const accountDialogOpen = ref(false)
const editingSiteId = ref<string | null>(null)
const historyTarget = ref<RatioHistoryTarget | null>(null)
const deletingSite = ref<FollowedSiteItem | null>(null)
const deletingBusy = ref(false)
const loggingOut = ref(false)

let ratiosSeq = 0

const selectedSite = computed(() => sites.value.find((s) => s.id === selectedSiteId.value) ?? null)
const editingSite = computed(() => sites.value.find((s) => s.id === editingSiteId.value) ?? null)
const probesSite = computed(() => sites.value.find((s) => s.id === probesSiteId.value) ?? null)
const effectiveLastProbeAt = computed(() => ratiosLastProbeAt.value || followsLastProbeAt.value)
const accountDisplay = computed(() => auth.user?.nickname || auth.user?.email || '')
const accountInitial = computed(() => {
  const first = Array.from(accountDisplay.value.trim())[0]
  return first ? first.toUpperCase() : '?'
})

// Aggregate global KPI metrics across all watched sites independently of table filters
// (跨全站汇总顶部 KPI 指标，不受表格筛选或搜索词影响)
const globalKpi = computed(() => computeGlobalKpi(sites.value))

// Summarize active channel kinds (e.g. WeCom · Telegram) for the fourth KPI card (动态拼接已启用渠道类型摘要)
const enabledChannelSummary = computed(() => {
  const activeKinds = new Set(channels.value.filter((c) => c.enabled).map((c) => c.kind))
  const ordered = CHANNEL_KIND_LIST.filter((kind) => activeKinds.has(kind)).map((kind) =>
    channelKindLabel(kind),
  )
  if (ordered.length > 0) return ordered.join(' · ')
  if (enabledChannelCount.value > 0) {
    return t('monitor.kpi.channelsConfigured', { n: enabledChannelCount.value })
  }
  return t('monitor.kpi.clickToSetup')
})

const isChinese = computed(() => currentLanguage() === SiteLanguage.Chinese)
const homeHref = computed(() => (isChinese.value ? '/' : '/en'))
const sitesHref = computed(() => (isChinese.value ? '/sites' : '/en/sites'))
const reportsHref = computed(() => (isChinese.value ? '/reports' : '/en/reports'))
const guideHref = computed(() => (isChinese.value ? '/guide' : '/en/guide'))
const deployHref = computed(() => (isChinese.value ? '/deploy' : '/en/deploy'))

async function loadFollows() {
  loadingFollows.value = true
  try {
    const resp = await listFollows()
    sites.value = resp.sites
    enabledChannelCount.value = resp.enabled_channel_count
    followsLastProbeAt.value = resp.last_probe_at
    auth.setProxyConfigured(resp.proxy_configured)
    if (selectedSiteId.value && !resp.sites.some((s) => s.id === selectedSiteId.value)) {
      selectedSiteId.value = null
      currentPage.value = 1
    }
  } catch (e) {
    toast.error(e)
  } finally {
    loadingFollows.value = false
  }
}

// Fetch server-filtered and server-paginated today ratios matching unified pagination contract
// (按站点、方向、搜索词与统一分页参数拉取服务端今日对比明细与全量筛选计数)
async function loadRatios() {
  const seq = ++ratiosSeq
  loadingRatios.value = true
  try {
    const resp = await listTodayRatios({
      site_id: selectedSiteId.value ?? undefined,
      filter: selectedFilter.value,
      q: searchQuery.value.trim() || undefined,
      sort_by: sortBy.value,
      sort_dir: sortDir.value,
      page: currentPage.value,
      page_size: pageSize.value,
    })
    if (seq !== ratiosSeq) return
    const totalPages = Math.max(1, Math.ceil(resp.total / Math.max(1, resp.page_size)))
    if (resp.total > 0 && currentPage.value > totalPages) {
      currentPage.value = totalPages
      void loadRatios()
      return
    }
    ratioItems.value = resp.items
    ratioCounts.value = resp.counts
    ratioTotal.value = resp.total
    bizDate.value = resp.biz_date
    yesterdayDate.value = resp.yesterday_date
    ratiosLastProbeAt.value = resp.last_probe_at
  } catch (e) {
    if (seq !== ratiosSeq) return
    toast.error(e)
  } finally {
    if (seq === ratiosSeq) loadingRatios.value = false
  }
}

async function loadChannels() {
  try {
    const resp = await listChannels()
    channels.value = resp.items
    enabledChannelCount.value = resp.items.filter((c) => c.enabled).length
  } catch (e) {
    toast.error(e)
  }
}

async function refreshWorkspace() {
  await Promise.all([loadFollows(), loadRatios()])
}

async function handleGlobalRefresh() {
  if (refreshingAll.value) return
  refreshingAll.value = true
  try {
    await Promise.all([loadFollows(), loadRatios(), loadChannels()])
    toast.success(t('monitor.page.refreshedToast'))
  } finally {
    refreshingAll.value = false
  }
}

function consumePrefillFromRoute() {
  const prefill = extractSitePrefill(route.query)
  if (!prefill) return
  addPrefill.value = prefill
  preserveAddState.value = false
  addDialogOpen.value = true
  void router.replace({ path: '/app', query: {} })
}

onMounted(() => {
  if (!auth.loaded && auth.token) {
    void auth.load().catch(() => {
      // 401 handler signs out and redirects to /login (401 拦截器会自动清会话并跳转登录页)
    })
  }
  void Promise.all([loadFollows(), loadRatios(), loadChannels()])
  consumePrefillFromRoute()
})

watch(
  () => route.query,
  () => {
    consumePrefillFromRoute()
  },
)

function handleSelectSite(siteId: string | null) {
  if (selectedSiteId.value === siteId) return
  selectedSiteId.value = siteId
  currentPage.value = 1
  void loadRatios()
}

function handleSelectFilter(filter: RatioFilter) {
  errorOnlyView.value = false
  if (selectedFilter.value === filter) return
  selectedFilter.value = filter
  currentPage.value = 1
  void loadRatios()
}

function handleSortChange(nextBy: RatioSortBy, nextDir: SortDir) {
  if (sortBy.value === nextBy && sortDir.value === nextDir) return
  sortBy.value = nextBy
  sortDir.value = nextDir
  currentPage.value = 1
  void loadRatios()
}

function handleErrorOnlyViewChange(enabled: boolean) {
  const { next, shouldReloadRatios } = transitionErrorOnlyView(
    {
      selectedSiteId: selectedSiteId.value,
      selectedFilter: selectedFilter.value,
      currentPage: currentPage.value,
      errorOnlyView: errorOnlyView.value,
    },
    enabled,
  )
  errorOnlyView.value = next.errorOnlyView
  selectedSiteId.value = next.selectedSiteId
  currentPage.value = next.currentPage
  if (shouldReloadRatios) {
    void loadRatios()
  }
}

function handleKpiRatioFilter(filter: RatioFilter) {
  if (sites.value.length === 0) return
  const { next, shouldReloadRatios } = transitionKpiRatioFilter(
    {
      selectedSiteId: selectedSiteId.value,
      selectedFilter: selectedFilter.value,
      currentPage: currentPage.value,
      errorOnlyView: errorOnlyView.value,
    },
    filter,
  )
  errorOnlyView.value = next.errorOnlyView
  selectedSiteId.value = next.selectedSiteId
  selectedFilter.value = next.selectedFilter
  currentPage.value = next.currentPage
  if (shouldReloadRatios) {
    void loadRatios()
  }
}

function handleKpiErrorSites() {
  if (sites.value.length === 0) return
  const { next, shouldReloadRatios } = transitionErrorOnlyView(
    {
      selectedSiteId: selectedSiteId.value,
      selectedFilter: selectedFilter.value,
      currentPage: currentPage.value,
      errorOnlyView: errorOnlyView.value,
    },
    !errorOnlyView.value,
    true,
  )
  errorOnlyView.value = next.errorOnlyView
  selectedSiteId.value = next.selectedSiteId
  currentPage.value = next.currentPage
  if (shouldReloadRatios) {
    void loadRatios()
  }
}

function openAlertsDialog(siteId: string | null = null) {
  alertsInitialSiteId.value = siteId
  alertsDialogOpen.value = true
}

function openProbesDialog(site: FollowedSiteItem) {
  probesSiteId.value = site.id
}

function handleSearchChange(query: string) {
  if (searchQuery.value === query) return
  searchQuery.value = query
  currentPage.value = 1
  void loadRatios()
}

function handlePageSizeChange(size: PageSize) {
  if (pageSize.value === size) return
  pageSize.value = size
  currentPage.value = 1
  void loadRatios()
}

function handlePageChange(page: number) {
  const totalPages = Math.max(1, Math.ceil(ratioTotal.value / pageSize.value))
  const bounded = Math.min(Math.max(1, Math.trunc(page)), totalPages)
  if (currentPage.value === bounded) return
  currentPage.value = bounded
  void loadRatios()
}

function openAddDialog(preserve = false) {
  if (!preserve) addPrefill.value = null
  preserveAddState.value = preserve
  addDialogOpen.value = true
}

function handleAddDialogClose() {
  addDialogOpen.value = false
  if (!returnToAddOnChannelsClose.value) {
    addPrefill.value = null
  }
}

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

function openChannelsDialog(expandForm = false) {
  channelsInitialExpand.value = expandForm
  channelsDialogOpen.value = true
}

function handleJumpToChannelsFromAdd() {
  returnToAddOnChannelsClose.value = true
  addDialogOpen.value = false
  openChannelsDialog(true)
}

function handleChannelsClosed() {
  channelsDialogOpen.value = false
  if (returnToAddOnChannelsClose.value) {
    returnToAddOnChannelsClose.value = false
    openAddDialog(true)
  }
}

async function handleChannelsChanged() {
  await Promise.all([loadChannels(), loadFollows()])
}

async function handleSiteCreated() {
  await refreshWorkspace()
}

async function handleSiteUpdated() {
  await refreshWorkspace()
}

function openHistoryDialog(item: TodayRatioItem) {
  historyTarget.value = {
    site_id: item.site_id,
    site_host: item.site_host,
    protocol: item.protocol,
    group_key: item.group_key,
    display_name: item.display_name,
    previous_name: item.previous_name,
    group_status: item.group_status,
    alert_threshold_micros: item.alert_threshold_micros,
    threshold_exceeded: item.threshold_exceeded,
  }
}

async function handleSiteDeleted(siteId: string) {
  if (selectedSiteId.value === siteId) {
    selectedSiteId.value = null
    currentPage.value = 1
  }
  if (editingSiteId.value === siteId) editingSiteId.value = null
  if (probesSiteId.value === siteId) probesSiteId.value = null
  if (historyTarget.value?.site_id === siteId) historyTarget.value = null
  await refreshWorkspace()
}

async function handleProbeSite(site: FollowedSiteItem) {
  if (probingSiteId.value) return
  probingSiteId.value = site.id
  try {
    const resp = await probeFollowSite(site.id)
    if (resp.alerts_triggered > 0) {
      const alertsPart = t(
        'monitor.sites.probeAlertPart',
        { alerts: resp.alerts_triggered },
        resp.alerts_triggered,
      )
      toast.success(
        t(
          'monitor.sites.probeSuccessWithAlerts',
          {
            host: resp.site.host,
            count: resp.group_count,
            alertsPart,
          },
          resp.group_count,
        ),
      )
    } else {
      toast.success(
        t(
          'monitor.sites.probeSuccess',
          {
            host: resp.site.host,
            count: resp.group_count,
          },
          resp.group_count,
        ),
      )
    }
    await refreshWorkspace()
  } catch (e) {
    toast.error(e)
    await loadFollows()
  } finally {
    probingSiteId.value = null
  }
}

async function confirmDeleteSite() {
  const site = deletingSite.value
  if (!site || deletingBusy.value) return
  deletingBusy.value = true
  try {
    await deleteFollow(site.id)
    toast.success(t('monitor.sites.deletedToast', { host: site.host }))
    deletingSite.value = null
    await handleSiteDeleted(site.id)
  } catch (e) {
    toast.error(e)
  } finally {
    deletingBusy.value = false
  }
}
</script>

<template>
  <div class="flex min-h-dvh flex-col bg-canvas text-ink">
    <a
      href="#main-content"
      class="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:rounded-control focus:bg-primary focus:px-4 focus:py-2.5 focus:text-sm focus:font-semibold focus:text-primary-fg"
    >
      {{ t('monitor.page.skipToMain') }}
    </a>

    <!-- Symmetric Sticky Top Header Bar -->
    <header class="sticky top-0 z-20 h-[60px] border-b border-line bg-header-bg backdrop-blur-md">
      <div
        class="mx-auto flex h-full w-full max-w-[1180px] items-center justify-between gap-2 px-4 sm:gap-4 sm:px-6"
      >
        <!-- Brand Link & Admin Console Entry -->
        <div class="flex min-w-0 items-center gap-1.5 sm:gap-2.5">
          <a
            :href="homeHref"
            class="group -ml-1 flex min-w-0 cursor-pointer items-center gap-2 rounded-control py-1 pr-1.5 pl-1 no-underline transition-colors hover:bg-surface-hover focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:gap-2.5 sm:pr-2.5"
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
            v-if="auth.isAdmin"
            to="/app/admin"
            class="inline-flex min-h-10 shrink-0 items-center gap-1.5 rounded-control border border-primary-border bg-primary-soft px-2.5 text-sm font-semibold whitespace-nowrap text-primary-active transition-colors hover:border-primary hover:bg-primary-tint focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:min-h-9"
            :aria-label="t('monitor.page.adminLinkAria')"
            :title="t('monitor.page.adminLink')"
          >
            <ShieldCheck class="size-4 shrink-0" aria-hidden="true" />
            <span class="hidden sm:inline">{{ t('monitor.page.adminLink') }}</span>
          </RouterLink>
        </div>

        <!-- Header Right Actions -->
        <div class="flex shrink-0 items-center gap-1 sm:gap-2">
          <!-- Alert History Entry -->
          <button
            type="button"
            class="hidden min-h-9 cursor-pointer items-center gap-1.5 rounded-full border border-line-strong bg-surface px-2.5 text-sm font-semibold whitespace-nowrap text-ink transition-colors hover:border-line-hover hover:bg-surface-hover focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:inline-flex sm:px-3"
            :aria-label="t('monitor.page.alertsHistoryAria')"
            :title="t('monitor.page.alertsHistory')"
            @click="openAlertsDialog(selectedSiteId)"
          >
            <BellRing class="size-4 shrink-0 text-muted" aria-hidden="true" />
            <span class="hidden md:inline">{{ t('monitor.page.alertsHistory') }}</span>
          </button>

          <button
            type="button"
            class="hidden min-h-9 cursor-pointer items-center gap-1.5 rounded-full border border-line-strong bg-surface px-2.5 text-sm font-semibold whitespace-nowrap text-ink transition-colors hover:border-line-hover hover:bg-surface-hover focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:inline-flex sm:px-3.5"
            :aria-label="
              enabledChannelCount > 0
                ? t('monitor.page.channelsAriaActive', { n: enabledChannelCount })
                : t('monitor.page.channelsAriaOff')
            "
            @click="openChannelsDialog(false)"
          >
            <span
              class="status-dot"
              :class="{ 'status-dot-muted': enabledChannelCount === 0 }"
              aria-hidden="true"
            />
            <span class="hidden md:inline">
              {{
                enabledChannelCount > 0
                  ? t('monitor.page.channelsActive', { n: enabledChannelCount })
                  : t('monitor.page.channelsOff')
              }}
            </span>
            <span class="inline-flex items-center gap-1 md:hidden" aria-hidden="true">
              <Bell class="size-4 text-muted" />
              <span class="font-mono tabular-nums">{{ enabledChannelCount }}</span>
            </span>
          </button>

          <!-- Clickable Account Pill (opens AccountDialog on desktop & mobile) -->
          <button
            v-if="accountDisplay"
            type="button"
            class="inline-flex min-h-10 max-w-48 cursor-pointer items-center gap-2 rounded-full border border-line bg-surface-subtle p-1 text-sm font-medium text-ink-secondary transition-colors hover:border-line-strong hover:bg-surface-hover hover:text-ink focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:min-h-9 lg:pr-3 lg:pl-1.5"
            :title="t('monitor.page.accountSettingsTitle', { account: auth.user?.email || accountDisplay })"
            :aria-label="t('monitor.page.accountSettingsAria')"
            @click="accountDialogOpen = true"
          >
            <span
              class="grid size-7 shrink-0 place-items-center rounded-full border border-primary-border bg-primary-soft text-sm font-bold text-primary-active sm:size-6"
              aria-hidden="true"
            >
              {{ accountInitial }}
            </span>
            <span class="hidden truncate lg:inline">{{ accountDisplay }}</span>
            <Settings class="hidden size-3.5 shrink-0 text-muted lg:inline" aria-hidden="true" />
          </button>

          <div class="flex items-center gap-0.5">
            <LangSwitch />
            <ThemeSwitch />
          </div>

          <button
            type="button"
            class="btn btn-primary btn-sm px-2.5 sm:px-3.5"
            :aria-label="t('monitor.page.addFollow')"
            @click="openAddDialog(false)"
          >
            <Plus class="size-4 shrink-0" aria-hidden="true" />
            <span class="hidden sm:inline">{{ t('monitor.page.addFollow') }}</span>
          </button>

          <button
            type="button"
            class="icon-btn"
            :disabled="loggingOut"
            :aria-label="t('monitor.page.logout')"
            :title="t('monitor.page.logout')"
            @click="handleLogout"
          >
            <LogOut class="size-4 shrink-0" aria-hidden="true" />
          </button>
        </div>
      </div>
    </header>

    <!-- Main Centered Full-Width Workspace -->
    <main id="main-content" class="mx-auto w-full max-w-[1180px] flex-1 px-4 pt-5 pb-7 sm:px-6">
      <!-- Page Head (title and summary aligned on one baseline) -->
      <div class="mb-4 flex flex-wrap items-center justify-between gap-3.5">
        <div class="flex min-w-0 flex-wrap items-baseline gap-x-3.5 gap-y-1">
          <h1 class="text-2xl font-bold tracking-tight text-ink">
            {{ t('monitor.page.title') }}
          </h1>
          <p class="text-sm text-ink-secondary">
            <i18n-t keypath="monitor.page.summaryCompactSites" :plural="sites.length" tag="span">
              <template #sites>
                <strong class="font-bold text-ink tabular-nums">{{ sites.length }}</strong>
              </template>
            </i18n-t>
            <span aria-hidden="true"> · </span>
            <i18n-t keypath="monitor.page.summaryCompactChanged" :plural="globalKpi.changed" tag="span">
              <template #changed>
                <strong class="font-bold text-primary-active tabular-nums">{{ globalKpi.changed }}</strong>
              </template>
            </i18n-t>
          </p>
          <span v-if="accountDisplay" class="truncate text-sm text-muted lg:hidden" :title="auth.user?.email">
            {{ t('monitor.page.accountLabel', { account: accountDisplay }) }}
          </span>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <!-- Mobile-only Alert History & Channels entries (< 640px) -->
          <button
            type="button"
            class="inline-flex min-h-10 cursor-pointer items-center gap-1.5 rounded-full border border-line-strong bg-surface px-3 text-sm font-semibold whitespace-nowrap text-ink transition-colors hover:border-line-hover hover:bg-surface-hover focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:hidden"
            @click="openAlertsDialog(selectedSiteId)"
          >
            <BellRing class="size-4 shrink-0 text-muted" aria-hidden="true" />
            <span>{{ t('monitor.page.alertsHistory') }}</span>
          </button>

          <button
            type="button"
            class="inline-flex min-h-10 cursor-pointer items-center gap-2 rounded-full border border-line-strong bg-surface px-3.5 text-sm font-semibold whitespace-nowrap text-ink transition-colors hover:border-line-hover hover:bg-surface-hover focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:hidden"
            :aria-label="
              enabledChannelCount > 0
                ? t('monitor.page.channelsAriaActive', { n: enabledChannelCount })
                : t('monitor.page.channelsAriaOff')
            "
            @click="openChannelsDialog(false)"
          >
            <span
              class="status-dot"
              :class="{ 'status-dot-muted': enabledChannelCount === 0 }"
              aria-hidden="true"
            />
            <Bell class="size-4 shrink-0 text-muted" aria-hidden="true" />
            <span>
              {{
                enabledChannelCount > 0
                  ? t('monitor.page.channelsActive', { n: enabledChannelCount })
                  : t('monitor.page.channelsOff')
              }}
            </span>
          </button>

          <!-- Global Workspace Refresh Button -->
          <button
            type="button"
            class="btn btn-secondary btn-sm rounded-full"
            :disabled="refreshingAll"
            :aria-label="t('monitor.page.refreshAllAria')"
            @click="handleGlobalRefresh"
          >
            <RefreshCw
              class="size-4 shrink-0"
              :class="{ 'animate-spin': refreshingAll }"
              aria-hidden="true"
            />
            <span>{{ refreshingAll ? t('monitor.page.refreshingAll') : t('monitor.page.refreshAll') }}</span>
          </button>

          <div
            class="inline-flex min-h-10 items-center gap-2 rounded-full border border-line bg-surface px-3.5 text-sm font-medium text-ink-secondary sm:min-h-9"
          >
            <Clock class="size-4 shrink-0 text-primary" aria-hidden="true" />
            <span>{{ t('monitor.page.cadenceShort') }}</span>
          </div>
        </div>
      </div>

      <!-- Unified 6-Card Interactive KPI Strip (2 cols mobile / 3 cols tablet / 6 cols desktop) -->
      <section
        class="card mb-4 grid grid-cols-2 overflow-hidden sm:grid-cols-3 lg:grid-cols-6"
        :aria-label="t('monitor.kpi.ariaLabel')"
      >
        <!-- KPI 1: Watched Sites / All -->
        <button
          type="button"
          class="flex cursor-pointer flex-col justify-between gap-2 border-r border-b border-line px-4 py-3.5 text-left transition-colors hover:bg-primary-tint focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none focus-visible:ring-inset lg:border-b-0"
          :class="{
            'bg-primary-tint ring-2 ring-primary ring-inset':
              sites.length > 0 && !errorOnlyView && selectedFilter === RatioFilter.All,
          }"
          :aria-pressed="sites.length > 0 && !errorOnlyView && selectedFilter === RatioFilter.All"
          @click="handleKpiRatioFilter(RatioFilter.All)"
        >
          <div class="flex w-full items-center justify-between gap-1.5 text-sm font-semibold text-muted">
            <span class="truncate">{{ t('monitor.kpi.sitesTitle') }}</span>
            <Globe class="size-4 shrink-0" aria-hidden="true" />
          </div>
          <div class="flex w-full flex-wrap items-baseline justify-between gap-x-2 gap-y-0.5">
            <span class="text-2xl leading-tight font-bold tracking-tight text-ink tabular-nums">
              {{ sites.length }}
            </span>
            <span class="truncate text-sm text-muted tabular-nums">
              {{
                sites.length > 0
                  ? t('monitor.kpi.groupsCount', { count: globalKpi.totalGroups }, globalKpi.totalGroups)
                  : t('monitor.kpi.pendingAdd')
              }}
            </span>
          </div>
        </button>

        <!-- KPI 2: Moved Today -->
        <button
          type="button"
          class="flex cursor-pointer flex-col justify-between gap-2 border-b border-line px-4 py-3.5 text-left transition-colors hover:bg-primary-tint focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none focus-visible:ring-inset sm:border-r lg:border-b-0"
          :class="{
            'bg-primary-tint ring-2 ring-primary ring-inset':
              sites.length > 0 && !errorOnlyView && selectedFilter === RatioFilter.Changed,
          }"
          :aria-pressed="sites.length > 0 && !errorOnlyView && selectedFilter === RatioFilter.Changed"
          @click="handleKpiRatioFilter(RatioFilter.Changed)"
        >
          <div class="flex w-full items-center justify-between gap-1.5 text-sm font-semibold text-muted">
            <span class="truncate">{{ t('monitor.kpi.changedTitle') }}</span>
            <Activity class="size-4 shrink-0" aria-hidden="true" />
          </div>
          <div class="flex w-full flex-wrap items-baseline justify-between gap-x-2 gap-y-0.5">
            <span class="text-2xl leading-tight font-bold tracking-tight text-primary-active tabular-nums">
              {{ globalKpi.changed }}
            </span>
            <span class="truncate text-sm text-muted tabular-nums">
              {{ t('monitor.kpi.changedBreakdown', { up: globalKpi.up, down: globalKpi.down }) }}
            </span>
          </div>
        </button>

        <!-- KPI 3: Over Cap -->
        <button
          type="button"
          class="flex cursor-pointer flex-col justify-between gap-2 border-r border-b border-line px-4 py-3.5 text-left transition-colors hover:bg-primary-tint focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none focus-visible:ring-inset sm:border-r-0 lg:border-r lg:border-b-0"
          :class="{
            'bg-primary-tint ring-2 ring-primary ring-inset':
              sites.length > 0 && !errorOnlyView && selectedFilter === RatioFilter.Exceeded,
          }"
          :aria-pressed="sites.length > 0 && !errorOnlyView && selectedFilter === RatioFilter.Exceeded"
          @click="handleKpiRatioFilter(RatioFilter.Exceeded)"
        >
          <div class="flex w-full items-center justify-between gap-1.5 text-sm font-semibold text-muted">
            <span class="truncate">{{ t('monitor.kpi.exceededTitle') }}</span>
            <AlertOctagon class="size-4 shrink-0" aria-hidden="true" />
          </div>
          <div class="flex w-full flex-wrap items-baseline justify-between gap-x-2 gap-y-0.5">
            <span
              class="text-2xl leading-tight font-bold tracking-tight tabular-nums"
              :class="globalKpi.exceeded > 0 ? 'text-danger-ink' : 'text-ink'"
            >
              {{ globalKpi.exceeded }}
            </span>
            <span class="truncate text-sm text-muted">
              {{ globalKpi.exceeded > 0 ? t('monitor.kpi.needReview') : t('monitor.kpi.allHealthy') }}
            </span>
          </div>
        </button>

        <!-- KPI 4: Missing / Delisted -->
        <button
          type="button"
          class="flex cursor-pointer flex-col justify-between gap-2 border-b border-line px-4 py-3.5 text-left transition-colors hover:bg-primary-tint focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none focus-visible:ring-inset sm:border-r sm:border-b-0"
          :class="{
            'bg-primary-tint ring-2 ring-primary ring-inset':
              sites.length > 0 && !errorOnlyView && selectedFilter === RatioFilter.Missing,
          }"
          :aria-pressed="sites.length > 0 && !errorOnlyView && selectedFilter === RatioFilter.Missing"
          @click="handleKpiRatioFilter(RatioFilter.Missing)"
        >
          <div class="flex w-full items-center justify-between gap-1.5 text-sm font-semibold text-muted">
            <span class="truncate">{{ t('monitor.kpi.missingTitle') }}</span>
            <AlertTriangle class="size-4 shrink-0" aria-hidden="true" />
          </div>
          <div class="flex w-full flex-wrap items-baseline justify-between gap-x-2 gap-y-0.5">
            <span
              class="text-2xl leading-tight font-bold tracking-tight tabular-nums"
              :class="globalKpi.missing > 0 ? 'text-warning-ink' : 'text-ink'"
            >
              {{ globalKpi.missing }}
            </span>
            <span class="truncate text-sm text-muted">
              {{ globalKpi.missing > 0 ? t('monitor.kpi.needReview') : t('monitor.kpi.allHealthy') }}
            </span>
          </div>
        </button>

        <!-- KPI 5: Error Sites -->
        <button
          type="button"
          class="flex cursor-pointer flex-col justify-between gap-2 border-r border-line px-4 py-3.5 text-left transition-colors hover:bg-primary-tint focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none focus-visible:ring-inset"
          :class="{
            'bg-danger-soft/65 ring-2 ring-danger ring-inset': sites.length > 0 && errorOnlyView,
          }"
          :aria-pressed="sites.length > 0 && errorOnlyView"
          @click="handleKpiErrorSites"
        >
          <div class="flex w-full items-center justify-between gap-1.5 text-sm font-semibold text-muted">
            <span class="truncate">{{ t('monitor.kpi.errorSitesTitle') }}</span>
            <WifiOff class="size-4 shrink-0" aria-hidden="true" />
          </div>
          <div class="flex w-full flex-wrap items-baseline justify-between gap-x-2 gap-y-0.5">
            <span
              class="text-2xl leading-tight font-bold tracking-tight tabular-nums"
              :class="globalKpi.errorSites > 0 ? 'text-danger-ink' : 'text-ink'"
            >
              {{ globalKpi.errorSites }}
            </span>
            <span class="truncate text-sm text-muted">
              {{ globalKpi.errorSites > 0 ? t('monitor.kpi.checkProbes') : t('monitor.kpi.allHealthy') }}
            </span>
          </div>
        </button>

        <!-- KPI 6: Alert Channels (opens ChannelsDialog) -->
        <button
          type="button"
          class="flex cursor-pointer flex-col justify-between gap-2 px-4 py-3.5 text-left transition-colors hover:bg-primary-tint focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none focus-visible:ring-inset"
          :aria-label="t('monitor.kpi.channelsCardAria', { n: enabledChannelCount })"
          @click="openChannelsDialog(false)"
        >
          <div class="flex w-full items-center justify-between gap-1.5 text-sm font-semibold text-muted">
            <span class="truncate">{{ t('monitor.kpi.channelsTitle') }}</span>
            <Bell class="size-4 shrink-0" aria-hidden="true" />
          </div>
          <div class="flex w-full flex-wrap items-baseline justify-between gap-x-2 gap-y-0.5">
            <span
              class="text-2xl leading-tight font-bold tracking-tight tabular-nums"
              :class="enabledChannelCount > 0 ? 'text-success-ink' : 'text-ink'"
            >
              {{ enabledChannelCount }}
            </span>
            <span class="truncate text-sm text-muted">
              {{ enabledChannelSummary }}
            </span>
          </div>
        </button>
      </section>

      <!-- Initial Loading Shell -->
      <section
        v-if="loadingFollows && sites.length === 0"
        class="card px-6 py-16 text-center text-sm text-muted"
      >
        {{ t('common.loading') }}
      </section>

      <!-- Single Centered Onboarding Canvas (0 Watched Sites) -->
      <section v-else-if="sites.length === 0" class="card">
        <div class="flex flex-col items-center px-6 py-11 text-center sm:px-8 sm:py-12">
          <div
            class="mb-4 grid size-14 place-items-center rounded-2xl border border-primary-border bg-primary-soft text-primary-active"
            aria-hidden="true"
          >
            <svg
              width="26"
              height="26"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.8"
              stroke-linecap="round"
            >
              <circle cx="12" cy="12" r="9" stroke-opacity="0.35" />
              <circle cx="12" cy="12" r="5" stroke-opacity="0.65" />
              <path d="M12 12 18.5 5.5" />
              <circle cx="18.5" cy="5.5" r="2" fill="currentColor" />
              <circle cx="12" cy="12" r="1.8" fill="currentColor" />
            </svg>
          </div>

          <h2 class="text-xl font-bold tracking-tight text-ink">
            {{ t('monitor.empty.title') }}
          </h2>
          <p class="mt-2 max-w-lg text-base leading-relaxed text-ink-secondary">
            {{ t('monitor.empty.desc') }}
          </p>

          <div class="mt-5 flex flex-wrap items-center justify-center gap-2.5">
            <button type="button" class="btn btn-primary" @click="openAddDialog(false)">
              <Plus class="size-4 shrink-0" aria-hidden="true" />
              <span>{{ t('monitor.empty.addFirstBtn') }}</span>
            </button>
            <button type="button" class="btn btn-secondary" @click="openChannelsDialog(false)">
              <Bell class="size-4 shrink-0" aria-hidden="true" />
              <span>{{ t('monitor.empty.setupChannelsBtn') }}</span>
            </button>
          </div>

          <!-- 3-Column Onboarding Steps -->
          <div
            class="mt-8 grid w-full max-w-[860px] grid-cols-1 gap-4 border-t border-line pt-6 text-left md:grid-cols-3"
          >
            <div class="flex flex-col gap-1.5 rounded-xl border border-line bg-surface-subtle p-4">
              <span
                class="mb-1 grid size-7 place-items-center rounded-lg border border-primary-border bg-primary-soft font-mono text-sm font-bold text-primary-active"
              >
                01
              </span>
              <h3 class="text-base font-bold text-ink">{{ t('monitor.empty.step1Title') }}</h3>
              <p class="text-sm leading-relaxed text-muted">{{ t('monitor.empty.step1Desc') }}</p>
            </div>

            <div class="flex flex-col gap-1.5 rounded-xl border border-line bg-surface-subtle p-4">
              <span
                class="mb-1 grid size-7 place-items-center rounded-lg border border-primary-border bg-primary-soft font-mono text-sm font-bold text-primary-active"
              >
                02
              </span>
              <h3 class="text-base font-bold text-ink">{{ t('monitor.empty.step2Title') }}</h3>
              <p class="text-sm leading-relaxed text-muted">{{ t('monitor.empty.step2Desc') }}</p>
            </div>

            <div class="flex flex-col gap-1.5 rounded-xl border border-line bg-surface-subtle p-4">
              <span
                class="mb-1 grid size-7 place-items-center rounded-lg border border-primary-border bg-primary-soft font-mono text-sm font-bold text-primary-active"
              >
                03
              </span>
              <h3 class="text-base font-bold text-ink">{{ t('monitor.empty.step3Title') }}</h3>
              <p class="text-sm leading-relaxed text-muted">{{ t('monitor.empty.step3Desc') }}</p>
            </div>
          </div>
        </div>
      </section>

      <!-- Full-Width Ratio Monitor Ledger (Populated State) -->
      <RatioFeedPanel
        v-else
        :items="ratioItems"
        :counts="ratioCounts"
        :total="ratioTotal"
        :page="currentPage"
        :page-size="pageSize"
        :search-query="searchQuery"
        :sites="sites"
        :biz-date="bizDate"
        :yesterday-date="yesterdayDate"
        :last-probe-at="effectiveLastProbeAt"
        :filter="selectedFilter"
        :sort-by="sortBy"
        :sort-dir="sortDir"
        :error-only-view="errorOnlyView"
        :selected-site="selectedSite"
        :loading="loadingRatios"
        :probing-site-id="probingSiteId"
        @update:filter="handleSelectFilter"
        @update:search-query="handleSearchChange"
        @update:page="handlePageChange"
        @update:page-size="handlePageSizeChange"
        @update:sort="handleSortChange"
        @update:error-only-view="handleErrorOnlyViewChange"
        @select-site="handleSelectSite"
        @edit-site="editingSiteId = $event"
        @probe-site="handleProbeSite"
        @delete-site="deletingSite = $event"
        @open-history="openHistoryDialog"
        @open-probes="openProbesDialog"
        @open-alerts="openAlertsDialog"
        @open-add="openAddDialog(false)"
      />
    </main>

    <!-- Single-Row Clean Footer Matching Official Website -->
    <footer class="mt-auto w-full border-t border-line bg-surface" :aria-label="t('monitor.page.footerAria')">
      <div
        class="mx-auto flex w-full max-w-[1180px] flex-wrap items-center justify-between gap-x-6 gap-y-3 px-4 py-4 text-sm text-muted sm:px-6"
      >
        <div class="flex flex-wrap items-center gap-2.5">
          <span class="inline-flex items-center gap-2 font-semibold text-ink-secondary">
            <span class="size-2 shrink-0 rounded-full bg-primary" aria-hidden="true" />
            <span>{{ t('monitor.page.footerBrand') }}</span>
          </span>
          <span class="text-line-strong" aria-hidden="true">|</span>
          <span>{{ t('monitor.page.footerLicense') }}</span>
          <span class="text-line-strong" aria-hidden="true">|</span>
          <span>{{ t('monitor.page.footerNoKey') }}</span>
        </div>

        <nav
          class="flex flex-wrap items-center gap-x-4.5 gap-y-2"
          :aria-label="t('monitor.page.footerNavAria')"
        >
          <a
            :href="sitesHref"
            class="font-medium text-muted no-underline transition-colors hover:text-primary-active focus-visible:rounded-md focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
          >
            {{ t('monitor.page.footerSites') }}
          </a>
          <a
            :href="reportsHref"
            class="font-medium text-muted no-underline transition-colors hover:text-primary-active focus-visible:rounded-md focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
          >
            {{ t('monitor.page.footerReports') }}
          </a>
          <a
            :href="guideHref"
            class="font-medium text-muted no-underline transition-colors hover:text-primary-active focus-visible:rounded-md focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
          >
            {{ t('monitor.page.footerGuide') }}
          </a>
          <a
            :href="deployHref"
            class="font-medium text-muted no-underline transition-colors hover:text-primary-active focus-visible:rounded-md focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
          >
            {{ t('monitor.page.footerDeploy') }}
          </a>
          <a
            href="https://github.com/origincoder-org/ratiowatch"
            target="_blank"
            rel="noopener noreferrer"
            class="inline-flex min-h-8 items-center gap-1.5 rounded-full border border-line bg-surface-subtle px-3 font-medium text-ink-secondary no-underline transition-colors hover:border-primary-border hover:bg-primary-tint hover:text-primary-active"
          >
            <svg width="14" height="14" viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
              <path d="M10 2.2 12.4 7l5.3.8-3.8 3.7.9 5.3L10 14.3 5.2 16.8l.9-5.3L2.3 7.8 7.6 7 10 2.2Z" />
            </svg>
            <span class="font-mono">{{ t('monitor.page.footerGithub') }}</span>
          </a>
        </nav>
      </div>
    </footer>

    <!-- Modals (all via BaseDialog) -->
    <AddSiteDialog
      :open="addDialogOpen"
      :channels="channels"
      :proxy-configured="auth.proxyConfigured"
      :prefill="addPrefill"
      :preserve-state="preserveAddState"
      @close="handleAddDialogClose"
      @created="handleSiteCreated"
      @open-channels="handleJumpToChannelsFromAdd"
    />

    <EditGroupsDialog
      :open="!!editingSite"
      :site="editingSite"
      :channels="channels"
      :proxy-configured="auth.proxyConfigured"
      @close="editingSiteId = null"
      @updated="handleSiteUpdated"
      @deleted="handleSiteDeleted"
    />

    <ChannelsDialog
      :open="channelsDialogOpen"
      :channels="channels"
      :initial-expand-form="channelsInitialExpand"
      @close="handleChannelsClosed"
      @changed="handleChannelsChanged"
    />

    <RatioHistoryDialog :open="!!historyTarget" :target="historyTarget" @close="historyTarget = null" />

    <AlertHistoryDialog
      :open="alertsDialogOpen"
      :sites="sites"
      :initial-site-id="alertsInitialSiteId"
      @close="alertsDialogOpen = false"
    />

    <ProbeLogsDialog :open="!!probesSite" :site="probesSite" @close="probesSiteId = null" />

    <AccountDialog :open="accountDialogOpen" @close="accountDialogOpen = false" />

    <ConfirmDialog
      :open="!!deletingSite"
      :title="t('monitor.sites.unfollowTitle')"
      :description="t('monitor.sites.unfollowDesc', { host: deletingSite?.host ?? '' })"
      :confirm-text="t('monitor.sites.unfollowConfirm')"
      danger
      :busy="deletingBusy"
      @close="deletingSite = null"
      @confirm="confirmDeleteSite"
    />
  </div>
</template>
