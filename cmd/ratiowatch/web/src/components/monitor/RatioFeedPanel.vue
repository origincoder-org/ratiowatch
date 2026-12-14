<script setup lang="ts">
import { AlertTriangle, ArrowRight, ChevronDown, Pencil, RefreshCw, Search, Trash2, X } from 'lucide-vue-next'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { FollowedSiteItem } from '@/api/follows'
import type { TodayRatioCounts, TodayRatioItem } from '@/api/ratios'
import RatioSparkline from '@/components/monitor/RatioSparkline.vue'
import {
  GroupStatus,
  Protocol,
  RATIO_FILTER_LIST,
  RatioDirection,
  RatioFilter,
  SiteStatus,
  directionPillTone,
  directionTextTone,
  formatDirectionDelta,
  groupStatusLabel,
  groupStatusTone,
  protocolColumnTone,
  protocolLabel,
  ratioFilterLabel,
  siteStatusLabel,
} from '@/config/monitor'
import { formatClockTime, formatMonthDay } from '@/lib/format'
import {
  PAGE_SIZE_OPTIONS,
  type PageSize,
  buildPageTokens,
  computePaginationMeta,
  selectErrorSites,
} from '@/lib/monitorFeed'
import { formatRatioMicros } from '@/lib/ratio'

const SEARCH_DEBOUNCE_MS = 300
const MAX_VISIBLE_ERROR_SITES = 3

const props = defineProps<{
  items: TodayRatioItem[]
  counts: TodayRatioCounts
  total: number
  page: number
  pageSize: PageSize
  searchQuery: string
  sites: FollowedSiteItem[]
  bizDate: string
  yesterdayDate: string
  lastProbeAt: number
  filter: RatioFilter
  selectedSite: FollowedSiteItem | null
  loading: boolean
  probingSiteId: string | null
}>()

const emit = defineEmits<{
  'update:filter': [filter: RatioFilter]
  'update:searchQuery': [query: string]
  'update:page': [page: number]
  'update:pageSize': [pageSize: PageSize]
  selectSite: [siteId: string | null]
  editSite: [siteId: string]
  probeSite: [site: FollowedSiteItem]
  deleteSite: [site: FollowedSiteItem]
  openHistory: [item: TodayRatioItem]
  openAdd: []
}>()

const { t } = useI18n()

const localSearch = ref(props.searchQuery)
const siteMenuOpen = ref(false)
const siteMenuQuery = ref('')
const errorSitesExpanded = ref(false)

const sitePickerRef = ref<HTMLElement | null>(null)
const siteTriggerRef = ref<HTMLButtonElement | null>(null)
const siteSearchInputRef = ref<HTMLInputElement | null>(null)

let searchDebounceTimer: ReturnType<typeof setTimeout> | null = null

function clearSearchTimer() {
  if (searchDebounceTimer !== null) {
    clearTimeout(searchDebounceTimer)
    searchDebounceTimer = null
  }
}

watch(
  () => props.searchQuery,
  (next) => {
    if (next !== localSearch.value) {
      clearSearchTimer()
      localSearch.value = next
    }
  },
)

function handleSearchInput() {
  clearSearchTimer()
  const value = localSearch.value
  searchDebounceTimer = setTimeout(() => {
    searchDebounceTimer = null
    emit('update:searchQuery', value)
  }, SEARCH_DEBOUNCE_MS)
}

function flushSearchNow() {
  clearSearchTimer()
  emit('update:searchQuery', localSearch.value)
}

function clearSearch() {
  clearSearchTimer()
  localSearch.value = ''
  emit('update:searchQuery', '')
}

const totalWatchedGroups = computed(() =>
  props.sites.reduce((sum, site) => sum + site.followed_groups.length, 0),
)

const errorSites = computed(() => selectErrorSites(props.sites))
const visibleErrorSites = computed(() =>
  errorSitesExpanded.value ? errorSites.value : errorSites.value.slice(0, MAX_VISIBLE_ERROR_SITES),
)

watch(
  () => errorSites.value.length,
  (len) => {
    if (len <= MAX_VISIBLE_ERROR_SITES) {
      errorSitesExpanded.value = false
    }
  },
)

const menuSites = computed(() => {
  const needle = siteMenuQuery.value.trim().toLowerCase()
  if (!needle) return props.sites
  return props.sites.filter((s) => {
    if (s.host.toLowerCase().includes(needle)) return true
    if (s.protocol.toLowerCase().includes(needle)) return true
    if (protocolLabel(s.protocol).toLowerCase().includes(needle)) return true
    if (
      s.is_custom_path &&
      (t('monitor.feed.protocolCustom').toLowerCase().includes(needle) || 'custom'.includes(needle))
    ) {
      return true
    }
    return false
  })
})

const pagination = computed(() => computePaginationMeta(props.total, props.page, props.pageSize))
const pageTokens = computed(() => buildPageTokens(pagination.value.page, pagination.value.totalPages))

function siteNeedsAttention(site: FollowedSiteItem): boolean {
  return (
    site.status === SiteStatus.Error ||
    site.missing_count > 0 ||
    site.followed_groups.some((g) => g.threshold_exceeded)
  )
}

function filterCount(f: RatioFilter): number {
  switch (f) {
    case RatioFilter.Changed:
      return props.counts.changed
    case RatioFilter.Up:
      return props.counts.up
    case RatioFilter.Down:
      return props.counts.down
    case RatioFilter.All:
      return props.counts.all
  }
}

function protocolDisplayText(item: TodayRatioItem): string {
  return item.is_custom_path ? t('monitor.feed.protocolCustom') : protocolLabel(item.protocol)
}

function protocolDisplayTitle(item: TodayRatioItem): string | undefined {
  if (!item.is_custom_path) return undefined
  return `${protocolLabel(item.protocol)} · ${item.ratio_path}`
}

async function toggleSiteMenu() {
  siteMenuOpen.value = !siteMenuOpen.value
  siteMenuQuery.value = ''
  if (siteMenuOpen.value) {
    await nextTick()
    siteSearchInputRef.value?.focus()
  }
}

function closeSiteMenu(restoreFocus = false) {
  if (!siteMenuOpen.value) return
  siteMenuOpen.value = false
  siteMenuQuery.value = ''
  if (restoreFocus) {
    siteTriggerRef.value?.focus()
  }
}

function pickSite(siteId: string | null) {
  closeSiteMenu()
  emit('selectSite', siteId)
}

function handleAddFromPicker() {
  closeSiteMenu()
  emit('openAdd')
}

function handlePageSizeChange(e: Event) {
  const val = Number((e.target as HTMLSelectElement).value)
  if ((PAGE_SIZE_OPTIONS as readonly number[]).includes(val)) {
    emit('update:pageSize', val as PageSize)
  }
}

function goToPage(targetPage: number) {
  const bounded = Math.min(Math.max(1, targetPage), pagination.value.totalPages)
  emit('update:page', bounded)
}

function onDocumentPointerDown(e: MouseEvent) {
  if (!siteMenuOpen.value) return
  const root = sitePickerRef.value
  if (root && !root.contains(e.target as Node)) {
    closeSiteMenu()
  }
}

function onDocumentKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && siteMenuOpen.value) {
    e.preventDefault()
    closeSiteMenu(true)
  }
}

onMounted(() => {
  document.addEventListener('mousedown', onDocumentPointerDown)
  document.addEventListener('keydown', onDocumentKeydown)
})

onBeforeUnmount(() => {
  clearSearchTimer()
  document.removeEventListener('mousedown', onDocumentPointerDown)
  document.removeEventListener('keydown', onDocumentKeydown)
})

const activeQuery = computed(() => props.searchQuery.trim())
const hasSearchQuery = computed(() => activeQuery.value.length > 0)
const hasFlatInScope = computed(() => props.counts.all > 0 && props.filter !== RatioFilter.All)

const emptyTitle = computed(() => {
  if (hasSearchQuery.value) return t('monitor.feed.emptySearchTitle')
  if (props.selectedSite) {
    return hasFlatInScope.value
      ? t('monitor.feed.emptySiteFlatTitle', { host: props.selectedSite.host })
      : t('monitor.feed.emptySiteNoMatchTitle', { host: props.selectedSite.host })
  }
  return t('monitor.feed.emptyFilteredTitle')
})

const emptyDesc = computed(() => {
  if (hasSearchQuery.value) return t('monitor.feed.emptySearchDesc')
  return hasFlatInScope.value ? t('monitor.feed.emptyHasFlatDesc') : t('monitor.feed.emptyGeneralDesc')
})
</script>

<template>
  <section class="card" :aria-label="t('monitor.feed.title')">
    <!-- Responsive Toolbar: Stacked Rows on Mobile, Single Row on Desktop -->
    <div
      class="flex flex-col gap-3 border-b border-line px-4 py-3.5 sm:px-5 lg:flex-row lg:items-center lg:justify-between"
    >
      <div class="flex w-full flex-col gap-2.5 sm:flex-row sm:items-center lg:min-w-0 lg:flex-1">
        <!-- Debounced Server Search Input -->
        <div class="relative w-full sm:min-w-56 sm:flex-1 lg:max-w-80">
          <Search
            class="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted"
            aria-hidden="true"
          />
          <input
            v-model="localSearch"
            type="search"
            class="min-h-10 w-full rounded-control border border-line-strong bg-surface-subtle pr-9 pl-9 text-sm text-ink transition-colors placeholder:text-muted focus:border-primary focus:bg-surface focus:ring-2 focus:ring-primary/20 focus:outline-none sm:min-h-9 [&::-webkit-search-cancel-button]:hidden [&::-webkit-search-cancel-button]:appearance-none [&::-webkit-search-decoration]:hidden"
            :placeholder="t('monitor.feed.searchPlaceholder')"
            :aria-label="t('monitor.feed.searchAria')"
            @input="handleSearchInput"
            @keydown.enter="flushSearchNow"
          />
          <button
            v-if="localSearch"
            type="button"
            class="absolute top-1/2 right-1.5 inline-grid size-7 -translate-y-1/2 cursor-pointer place-items-center rounded-md text-muted transition-colors hover:bg-surface-hover hover:text-ink focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
            :aria-label="t('monitor.feed.clearSearchAria')"
            @click="clearSearch"
          >
            <X class="size-4" aria-hidden="true" />
          </button>
        </div>

        <!-- Searchable Site Selector Popover -->
        <div ref="sitePickerRef" class="relative w-full sm:w-auto sm:max-w-64 sm:shrink-0">
          <button
            ref="siteTriggerRef"
            type="button"
            class="inline-flex min-h-10 w-full max-w-full cursor-pointer items-center justify-between gap-2 rounded-control border px-3 text-sm font-semibold whitespace-nowrap transition-colors focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:min-h-9 sm:w-auto sm:justify-start"
            :class="
              selectedSite
                ? 'border-primary bg-primary-soft text-primary-active'
                : 'border-line-strong bg-surface text-ink hover:border-line-hover hover:bg-surface-hover'
            "
            aria-haspopup="dialog"
            :aria-expanded="siteMenuOpen"
            @click="toggleSiteMenu"
          >
            <span class="flex min-w-0 items-center gap-2">
              <span
                class="status-dot"
                :class="
                  !selectedSite
                    ? errorSites.length > 0
                      ? 'status-dot-danger'
                      : 'status-dot-primary'
                    : siteNeedsAttention(selectedSite)
                      ? 'status-dot-danger'
                      : ''
                "
                aria-hidden="true"
              />
              <span class="truncate" :class="{ 'font-mono': !!selectedSite }">
                {{ selectedSite ? selectedSite.host : t('monitor.feed.allSitesBtn', { n: sites.length }) }}
              </span>
            </span>
            <ChevronDown
              class="size-4 shrink-0 transition-transform"
              :class="{ 'rotate-180': siteMenuOpen }"
              aria-hidden="true"
            />
          </button>

          <div
            v-if="siteMenuOpen"
            role="dialog"
            :aria-label="t('monitor.feed.sitePickerAria')"
            class="absolute top-[calc(100%+6px)] left-0 z-40 w-full max-w-[calc(100vw-32px)] overflow-hidden rounded-xl border border-line-strong bg-surface shadow-pop sm:w-84"
          >
            <div class="border-b border-line bg-surface-subtle p-2.5">
              <input
                ref="siteSearchInputRef"
                v-model="siteMenuQuery"
                type="search"
                class="min-h-9 w-full rounded-lg border border-line-strong bg-surface px-3 text-sm text-ink placeholder:text-muted focus:border-primary focus:ring-2 focus:ring-primary/20 focus:outline-none"
                :placeholder="t('monitor.feed.siteSearchPlaceholder')"
                :aria-label="t('monitor.feed.siteSearchPlaceholder')"
              />
            </div>

            <div class="flex max-h-72 flex-col gap-0.5 overflow-y-auto overscroll-contain p-1.5">
              <button
                type="button"
                class="flex w-full cursor-pointer items-center justify-between gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm transition-colors"
                :class="
                  !selectedSite
                    ? 'bg-primary-soft font-semibold text-primary-active'
                    : 'text-ink hover:bg-surface-hover'
                "
                @click="pickSite(null)"
              >
                <span class="font-semibold">{{ t('monitor.feed.allSitesLabel') }}</span>
                <span class="shrink-0 font-mono text-sm text-muted tabular-nums">
                  {{ t('monitor.feed.allSitesCount', { sites: sites.length }, sites.length) }} ·
                  {{ t('monitor.feed.allGroupsCount', { count: totalWatchedGroups }, totalWatchedGroups) }}
                </span>
              </button>

              <button
                v-for="site in menuSites"
                :key="site.id"
                type="button"
                class="flex w-full cursor-pointer items-center justify-between gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm transition-colors"
                :class="
                  selectedSite?.id === site.id
                    ? 'bg-primary-soft text-primary-active'
                    : 'text-ink hover:bg-surface-hover'
                "
                @click="pickSite(site.id)"
              >
                <span class="flex min-w-0 items-center gap-2">
                  <span
                    class="status-dot"
                    :class="{ 'status-dot-danger': siteNeedsAttention(site) }"
                    aria-hidden="true"
                  />
                  <span class="truncate font-mono font-semibold">{{ site.host }}</span>
                </span>
                <span
                  v-if="site.status === SiteStatus.Error"
                  class="shrink-0 text-sm font-semibold whitespace-nowrap text-danger-ink"
                >
                  {{ siteStatusLabel(site.status) }}
                </span>
                <span
                  v-else-if="site.missing_count > 0"
                  class="shrink-0 text-sm font-semibold whitespace-nowrap text-danger-ink"
                >
                  {{ groupStatusLabel(GroupStatus.Missing) }}
                </span>
                <span
                  v-else
                  class="shrink-0 text-sm whitespace-nowrap tabular-nums"
                  :class="directionTextTone(site.rep_direction)"
                >
                  {{ formatDirectionDelta(site.rep_delta_bps, site.rep_direction) }}
                </span>
              </button>

              <div v-if="menuSites.length === 0" class="px-3 py-5 text-center text-sm text-muted">
                {{ t('monitor.feed.siteSearchEmpty') }}
              </div>
            </div>

            <div
              class="flex items-center justify-between gap-2 border-t border-line bg-surface-band px-3 py-2 text-sm text-muted"
            >
              <span>{{ t('monitor.feed.sitePickerTotal', { n: sites.length }, sites.length) }}</span>
              <button type="button" class="btn-link px-1.5" @click="handleAddFromPicker">
                {{ t('monitor.feed.sitePickerAdd') }}
              </button>
            </div>
          </div>
        </div>
      </div>

      <!-- Direction Filter Pills (counts from server, unaffected by direction/pagination) -->
      <div
        class="flex w-full flex-wrap items-center gap-1.5 lg:w-auto lg:shrink-0"
        role="group"
        :aria-label="t('monitor.feed.filterAria')"
      >
        <button
          v-for="f in RATIO_FILTER_LIST"
          :key="f"
          type="button"
          class="inline-flex min-h-10 cursor-pointer items-center gap-1.5 rounded-full border px-3 text-sm font-semibold whitespace-nowrap transition-colors focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:min-h-9"
          :class="
            filter === f
              ? 'border-primary bg-primary-soft text-primary-active'
              : 'border-line-strong bg-surface text-ink-secondary hover:bg-surface-hover hover:text-ink'
          "
          :aria-pressed="filter === f"
          @click="emit('update:filter', f)"
        >
          <span>{{ ratioFilterLabel(f) }}</span>
          <span
            class="font-mono text-sm font-semibold tabular-nums"
            :class="filter === f ? 'text-primary-active' : 'text-muted'"
          >
            {{ filterCount(f) }}
          </span>
        </button>
      </div>
    </div>

    <!-- Selected Site Context Strip -->
    <template v-if="selectedSite">
      <div
        class="flex flex-wrap items-center justify-between gap-2.5 border-b border-line bg-primary-tint px-4 py-2.5 text-sm sm:px-5"
      >
        <div class="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1">
          <strong class="font-mono font-bold break-words text-primary-active">{{ selectedSite.host }}</strong>
          <span class="text-muted">
            {{
              selectedSite.last_probe_at
                ? t(
                    'monitor.feed.siteMetaSummary',
                    {
                      protocol: protocolLabel(selectedSite.protocol),
                      count: selectedSite.followed_groups.length,
                      time: formatClockTime(selectedSite.last_probe_at),
                    },
                    selectedSite.followed_groups.length,
                  )
                : t(
                    'monitor.feed.siteMetaPending',
                    {
                      protocol: protocolLabel(selectedSite.protocol),
                      count: selectedSite.followed_groups.length,
                    },
                    selectedSite.followed_groups.length,
                  )
            }}
          </span>
          <span
            v-if="selectedSite.is_custom_path"
            class="inline-flex items-center gap-1.5 font-mono text-sm text-warning-ink"
          >
            <span class="size-1.5 shrink-0 rounded-full bg-warning" aria-hidden="true" />
            <span>{{ t('monitor.sites.customPath', { path: selectedSite.ratio_path }) }}</span>
          </span>
          <button type="button" class="btn-link px-1" @click="emit('selectSite', null)">
            {{ t('monitor.feed.viewAllSites') }}
          </button>
        </div>

        <div class="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="probingSiteId !== null"
            @click="emit('probeSite', selectedSite)"
          >
            <RefreshCw
              class="size-4"
              :class="{ 'animate-spin': probingSiteId === selectedSite.id }"
              aria-hidden="true"
            />
            <span>{{
              probingSiteId === selectedSite.id ? t('monitor.sites.probing') : t('monitor.feed.probeNow')
            }}</span>
          </button>
          <button type="button" class="btn btn-secondary btn-sm" @click="emit('editSite', selectedSite.id)">
            <Pencil class="size-4" aria-hidden="true" />
            <span>{{ t('monitor.feed.manageGroups') }}</span>
          </button>
          <button
            type="button"
            class="icon-btn hover:bg-danger-soft hover:text-danger-ink"
            :title="t('monitor.sites.unfollow')"
            :aria-label="`${t('monitor.sites.unfollow')} ${selectedSite.host}`"
            @click="emit('deleteSite', selectedSite)"
          >
            <Trash2 class="size-4" aria-hidden="true" />
          </button>
        </div>
      </div>

      <!-- Probe Error Notice (preserved when selected site is in error state) -->
      <div
        v-if="selectedSite.status === SiteStatus.Error"
        role="alert"
        class="flex flex-wrap items-center gap-2 border-b border-danger-border bg-danger-soft px-4 py-2.5 text-sm text-danger-ink sm:px-5"
      >
        <AlertTriangle class="size-4 shrink-0" aria-hidden="true" />
        <span v-if="selectedSite.fail_streak > 0" class="font-semibold whitespace-nowrap">
          {{ t('monitor.sites.failStreak', { n: selectedSite.fail_streak }) }}
        </span>
        <span class="min-w-0 break-all">
          {{ selectedSite.last_error || t('monitor.feed.errorSiteNoDetail') }}
        </span>
      </div>
    </template>

    <!-- Global Error Sites Alert Strip (surfaces probe failures immediately in "All sites" view) -->
    <div
      v-else-if="errorSites.length > 0"
      role="alert"
      class="border-b border-danger-border bg-danger-soft px-4 py-3 text-sm text-danger-ink sm:px-5"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex min-w-0 items-center gap-2 font-semibold text-danger-ink">
          <AlertTriangle class="size-4 shrink-0" aria-hidden="true" />
          <span>
            {{ t('monitor.feed.errorSitesSummary', { count: errorSites.length }, errorSites.length) }}
          </span>
        </div>

        <button
          v-if="errorSites.length > MAX_VISIBLE_ERROR_SITES"
          type="button"
          class="inline-flex min-h-8 cursor-pointer items-center rounded-lg border border-danger-border bg-surface/85 px-2.5 text-sm font-semibold whitespace-nowrap text-danger-ink transition-colors hover:bg-surface focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
          :aria-expanded="errorSitesExpanded"
          @click="errorSitesExpanded = !errorSitesExpanded"
        >
          {{
            errorSitesExpanded
              ? t('monitor.feed.errorSitesCollapse')
              : t('monitor.feed.errorSitesExpand', { count: errorSites.length })
          }}
        </button>
      </div>

      <ul class="mt-2.5 flex flex-col gap-2" role="list">
        <li
          v-for="site in visibleErrorSites"
          :key="site.id"
          class="flex flex-col gap-2 rounded-row border border-danger-border/80 bg-surface/90 px-3 py-2 text-sm sm:flex-row sm:items-center sm:justify-between sm:gap-3"
        >
          <div class="flex min-w-0 flex-1 flex-col gap-1 sm:flex-row sm:items-center sm:gap-2.5">
            <div class="flex min-w-0 shrink-0 flex-wrap items-center gap-2">
              <span class="status-dot status-dot-danger" aria-hidden="true" />
              <strong class="font-mono font-semibold break-all text-ink">{{ site.host }}</strong>
              <span
                v-if="site.fail_streak > 0"
                class="inline-flex min-h-6 shrink-0 items-center rounded-badge border border-danger-border bg-danger-soft px-2 text-sm font-semibold whitespace-nowrap text-danger-ink tabular-nums"
              >
                {{ t('monitor.sites.failStreak', { n: site.fail_streak }) }}
              </span>
            </div>

            <p
              class="line-clamp-2 min-w-0 flex-1 text-sm break-words text-danger-ink sm:line-clamp-1"
              :title="site.last_error || undefined"
            >
              {{ site.last_error || t('monitor.feed.errorSiteNoDetail') }}
            </p>
          </div>

          <div class="flex shrink-0 flex-wrap items-center gap-1.5">
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :aria-label="t('monitor.feed.inspectSiteAria', { host: site.host })"
              @click="emit('selectSite', site.id)"
            >
              {{ t('monitor.feed.inspectSite') }}
            </button>
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="probingSiteId !== null"
              :aria-label="t('monitor.feed.probeSiteAria', { host: site.host })"
              @click="emit('probeSite', site)"
            >
              <RefreshCw
                class="size-4 shrink-0"
                :class="{ 'animate-spin': probingSiteId === site.id }"
                aria-hidden="true"
              />
              <span>{{
                probingSiteId === site.id ? t('monitor.sites.probing') : t('monitor.feed.probeNow')
              }}</span>
            </button>
          </div>
        </li>
      </ul>
    </div>

    <!-- Baseline Meta Strip -->
    <div
      class="flex flex-wrap items-center justify-between gap-2 border-b border-line bg-surface-band px-4 py-2.5 text-sm sm:px-5"
    >
      <span class="inline-flex flex-wrap items-center gap-x-2 gap-y-1 text-ink-secondary">
        <strong class="font-semibold text-ink">{{ t('monitor.feed.baselineTitle') }}</strong>
        <span v-if="bizDate && yesterdayDate" class="font-mono text-muted tabular-nums">
          {{
            t('monitor.feed.compareDates', {
              today: formatMonthDay(bizDate),
              yesterday: formatMonthDay(yesterdayDate),
            })
          }}
        </span>
        <span v-if="hasSearchQuery" class="font-semibold text-primary-active tabular-nums">
          · {{ t('monitor.feed.searchHit', { query: activeQuery, count: total }, total) }}
        </span>
      </span>

      <span class="inline-flex items-center gap-2 text-ink-secondary tabular-nums">
        <span class="sync-dot" aria-hidden="true" />
        <span>
          {{
            lastProbeAt
              ? t('monitor.feed.syncLatest', { time: formatClockTime(lastProbeAt) })
              : t('monitor.feed.syncWaiting')
          }}
        </span>
      </span>
    </div>

    <!-- Table / Mobile Stacked Body -->
    <div aria-live="polite">
      <div v-if="loading && items.length === 0" class="px-5 py-12 text-center text-sm text-muted">
        {{ t('common.loading') }}
      </div>

      <!-- Empty Filter / Search Result -->
      <div v-else-if="items.length === 0" class="flex flex-col items-center gap-2 px-5 py-12 text-center">
        <p class="text-base font-semibold text-ink">{{ emptyTitle }}</p>
        <p class="max-w-md text-sm leading-relaxed text-muted">{{ emptyDesc }}</p>
        <div class="mt-2 flex flex-wrap items-center justify-center gap-2">
          <button v-if="hasSearchQuery" type="button" class="btn btn-secondary btn-sm" @click="clearSearch">
            {{ t('monitor.feed.clearSearchBtn') }}
          </button>
          <button
            v-if="selectedSite"
            type="button"
            class="btn btn-secondary btn-sm"
            @click="emit('selectSite', null)"
          >
            {{ t('monitor.feed.viewAllSites') }}
          </button>
          <button
            v-if="filter !== RatioFilter.All"
            type="button"
            class="btn btn-secondary btn-sm"
            @click="emit('update:filter', RatioFilter.All)"
          >
            {{ t('monitor.feed.switchToAll') }}
          </button>
        </div>
      </div>

      <template v-else>
        <!-- Desktop 7-Column Clean Table ("One thing per cell", >= 1024px) -->
        <div
          class="hidden overflow-x-auto transition-opacity lg:block"
          :class="{ 'opacity-60': loading }"
          tabindex="0"
          role="region"
          :aria-label="t('monitor.feed.title')"
        >
          <table class="w-full table-fixed border-collapse text-sm">
            <caption class="sr-only">
              {{
                t('monitor.feed.title')
              }}
            </caption>
            <colgroup>
              <col class="w-[19%]" />
              <col class="w-[22%]" />
              <col class="w-[11%]" />
              <col class="w-[10%]" />
              <col class="w-[16%]" />
              <col class="w-[11%]" />
              <col class="w-[11%]" />
            </colgroup>
            <thead>
              <tr class="border-b border-line bg-surface-subtle text-left text-muted">
                <th scope="col" class="py-2.5 pr-3 pl-5 font-semibold whitespace-nowrap">
                  {{ t('monitor.feed.colGroup') }}
                </th>
                <th scope="col" class="px-3 py-2.5 font-semibold whitespace-nowrap">
                  {{ t('monitor.feed.colSite') }}
                </th>
                <th scope="col" class="px-3 py-2.5 font-semibold whitespace-nowrap">
                  {{ t('monitor.feed.colProtocol') }}
                </th>
                <th scope="col" class="px-3 py-2.5 font-semibold whitespace-nowrap">
                  {{ t('monitor.feed.colCap') }}
                </th>
                <th scope="col" class="px-3 py-2.5 font-semibold whitespace-nowrap">
                  {{ t('monitor.feed.colRatio') }}
                </th>
                <th scope="col" class="px-3 py-2.5 text-center font-semibold whitespace-nowrap">
                  {{ t('monitor.feed.colTrend') }}
                </th>
                <th scope="col" class="py-2.5 pr-5 pl-3 text-right font-semibold whitespace-nowrap">
                  {{ t('monitor.feed.colDelta') }}
                </th>
              </tr>
            </thead>
            <tbody class="divide-y divide-line">
              <tr
                v-for="item in items"
                :key="`${item.site_id}:${item.group_id}`"
                class="transition-colors"
                :class="
                  item.threshold_exceeded
                    ? 'bg-danger-row hover:bg-danger-soft/75'
                    : 'bg-surface hover:bg-surface-subtle'
                "
              >
                <!-- Col 1: Group Name (+ optional rename or missing action) -->
                <th scope="row" class="py-3 pr-3 pl-5 text-left align-middle font-normal">
                  <div class="truncate text-base font-semibold text-ink" :title="item.display_name">
                    {{ item.display_name }}
                  </div>
                  <div
                    v-if="item.previous_name"
                    class="mt-0.5 truncate text-sm text-muted"
                    :title="t('monitor.feed.prevNameTooltip')"
                  >
                    {{ t('monitor.feed.prevName', { name: item.previous_name }) }}
                  </div>
                  <div
                    v-else-if="item.group_status === GroupStatus.Missing"
                    class="mt-0.5 flex flex-wrap items-center gap-1 text-sm text-danger-ink"
                  >
                    <span>
                      {{
                        item.protocol === Protocol.Sub2API
                          ? t('monitor.feed.delistedShort')
                          : item.candidates.length > 0
                            ? t(
                                'monitor.feed.missingCandidatesShort',
                                { n: item.candidates.length },
                                item.candidates.length,
                              )
                            : t('monitor.feed.missingNoCandidateShort')
                      }}
                    </span>
                    <span aria-hidden="true">·</span>
                    <button
                      type="button"
                      class="btn-link min-h-6 px-1"
                      @click="emit('editSite', item.site_id)"
                    >
                      {{
                        item.protocol === Protocol.Sub2API
                          ? t('monitor.feed.removeGroupAction')
                          : item.candidates.length > 0
                            ? t('monitor.feed.rebindAction')
                            : t('monitor.feed.manageGroups')
                      }}
                    </button>
                  </div>
                </th>

                <!-- Col 2: Site Host Only (click to filter site) -->
                <td class="px-3 py-3 align-middle">
                  <button
                    type="button"
                    class="group block max-w-full cursor-pointer rounded-md text-left focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
                    :title="t('monitor.feed.filterBySiteTitle', { host: item.site_host })"
                    @click="emit('selectSite', item.site_id)"
                  >
                    <div
                      class="truncate font-mono text-sm font-semibold text-ink transition-colors group-hover:text-primary-active"
                    >
                      {{ item.site_host }}
                    </div>
                  </button>
                </td>

                <!-- Col 3: Independent Protocol Column (Sub2API / New API / Custom) -->
                <td class="px-3 py-3 align-middle">
                  <span
                    class="inline-flex min-h-7 items-center rounded-badge border px-2.5 text-sm font-semibold whitespace-nowrap"
                    :class="[
                      protocolColumnTone(item.protocol, item.is_custom_path),
                      { 'font-mono': !item.is_custom_path },
                    ]"
                    :title="protocolDisplayTitle(item)"
                  >
                    {{ protocolDisplayText(item) }}
                  </span>
                </td>

                <!-- Col 4: Upper Cap -->
                <td class="px-3 py-3 align-middle">
                  <span
                    v-if="item.alert_threshold_micros > 0 && item.threshold_exceeded"
                    class="inline-flex items-center gap-1.5 font-mono text-sm font-bold whitespace-nowrap text-danger-ink tabular-nums"
                  >
                    <span class="size-1.5 shrink-0 rounded-full bg-danger" aria-hidden="true" />
                    <span>&gt; {{ formatRatioMicros(item.alert_threshold_micros) }}</span>
                  </span>
                  <span
                    v-else-if="item.alert_threshold_micros > 0"
                    class="font-mono text-sm whitespace-nowrap text-ink-secondary tabular-nums"
                  >
                    {{ formatRatioMicros(item.alert_threshold_micros) }}
                  </span>
                  <span v-else class="text-sm text-muted">—</span>
                </td>

                <!-- Col 5: Yesterday -> Today -->
                <td class="px-3 py-3 align-middle">
                  <div v-if="item.group_status === GroupStatus.Missing" class="text-sm text-muted">
                    <span>
                      {{
                        item.has_yesterday_baseline
                          ? t('monitor.feed.yesterdayTag')
                          : t('monitor.feed.firstDayTag')
                      }}
                    </span>
                    <span class="ml-1.5 font-mono font-medium text-ink-secondary tabular-nums">
                      {{ formatRatioMicros(item.baseline_ratio_micros) }}
                    </span>
                  </div>
                  <div v-else class="flex flex-col gap-0.5">
                    <div class="inline-flex items-center gap-1.5 whitespace-nowrap">
                      <span class="font-mono text-sm text-muted tabular-nums">
                        {{ formatRatioMicros(item.baseline_ratio_micros) }}
                      </span>
                      <ArrowRight class="size-3.5 shrink-0 text-muted" aria-hidden="true" />
                      <span
                        class="font-mono text-base tabular-nums"
                        :class="
                          item.threshold_exceeded
                            ? 'font-bold text-danger-ink'
                            : item.direction === RatioDirection.Flat
                              ? 'font-semibold text-ink-secondary'
                              : 'font-bold text-ink'
                        "
                      >
                        {{ formatRatioMicros(item.today_ratio_micros) }}
                      </span>
                    </div>
                    <span v-if="!item.has_yesterday_baseline" class="text-sm text-primary-active">
                      {{ t('monitor.feed.firstDayTag') }}
                    </span>
                  </div>
                </td>

                <!-- Col 6: 30D Trend Sparkline -->
                <td class="px-3 py-3 text-center align-middle">
                  <RatioSparkline
                    compact
                    :points="item.recent_points ?? []"
                    :threshold-micros="item.alert_threshold_micros"
                    :label="
                      t('monitor.feed.sparklineAria', {
                        host: item.site_host,
                        group: item.display_name,
                      })
                    "
                    @click="emit('openHistory', item)"
                  />
                </td>

                <!-- Col 7: Clean Delta Pill (exact sync time available on hover tooltip) -->
                <td
                  class="py-3 pr-5 pl-3 text-right align-middle"
                  :title="t('monitor.feed.updatedTooltip', { time: formatClockTime(item.updated_at) })"
                >
                  <span
                    v-if="item.group_status === GroupStatus.Missing"
                    class="inline-flex min-h-7 min-w-20 items-center justify-center rounded-full border px-2.5 text-sm font-bold whitespace-nowrap"
                    :class="groupStatusTone(item.group_status)"
                  >
                    {{
                      item.protocol === Protocol.Sub2API
                        ? t('monitor.feed.delistedBadge')
                        : groupStatusLabel(item.group_status)
                    }}
                  </span>
                  <span
                    v-else
                    class="inline-flex min-h-7 min-w-20 items-center justify-center rounded-full border px-2.5 text-sm font-bold whitespace-nowrap tabular-nums"
                    :class="directionPillTone(item.direction)"
                  >
                    {{ formatDirectionDelta(item.delta_bps, item.direction) }}
                  </span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- Mobile & Tablet Stacked Card Rows (< 1024px, zero horizontal scroll) -->
        <ul
          class="divide-y divide-line transition-opacity lg:hidden"
          :class="{ 'opacity-60': loading }"
          role="list"
        >
          <li
            v-for="item in items"
            :key="`m:${item.site_id}:${item.group_id}`"
            class="flex flex-col gap-2.5 px-4 py-4 transition-colors"
            :class="
              item.threshold_exceeded
                ? 'bg-danger-row hover:bg-danger-soft/75'
                : 'bg-surface hover:bg-surface-subtle'
            "
          >
            <!-- Top Row: Group & Site + Protocol on left, Delta Pill on right -->
            <div class="flex items-start justify-between gap-3">
              <div class="min-w-0 flex-1">
                <div class="text-base font-semibold break-words text-ink">{{ item.display_name }}</div>
                <div class="mt-1 flex flex-wrap items-center gap-2">
                  <button
                    type="button"
                    class="max-w-full cursor-pointer text-left font-mono text-sm font-semibold break-words text-ink-secondary transition-colors hover:text-primary-active"
                    @click="emit('selectSite', item.site_id)"
                  >
                    {{ item.site_host }}
                  </button>
                  <span
                    class="inline-flex min-h-6 items-center rounded-badge border px-2 text-sm font-semibold whitespace-nowrap"
                    :class="[
                      protocolColumnTone(item.protocol, item.is_custom_path),
                      { 'font-mono': !item.is_custom_path },
                    ]"
                    :title="protocolDisplayTitle(item)"
                  >
                    {{ protocolDisplayText(item) }}
                  </span>
                </div>
              </div>

              <div
                class="shrink-0"
                :title="t('monitor.feed.updatedTooltip', { time: formatClockTime(item.updated_at) })"
              >
                <span
                  v-if="item.group_status === GroupStatus.Missing"
                  class="inline-flex min-h-7 min-w-20 items-center justify-center rounded-full border px-2.5 text-sm font-bold whitespace-nowrap"
                  :class="groupStatusTone(item.group_status)"
                >
                  {{
                    item.protocol === Protocol.Sub2API
                      ? t('monitor.feed.delistedBadge')
                      : groupStatusLabel(item.group_status)
                  }}
                </span>
                <span
                  v-else
                  class="inline-flex min-h-7 min-w-20 items-center justify-center rounded-full border px-2.5 text-sm font-bold whitespace-nowrap tabular-nums"
                  :class="directionPillTone(item.direction)"
                >
                  {{ formatDirectionDelta(item.delta_bps, item.direction) }}
                </span>
              </div>
            </div>

            <!-- Middle Meta: Cap / Previous Name / Missing Action -->
            <div
              v-if="
                item.alert_threshold_micros > 0 ||
                item.previous_name ||
                item.group_status === GroupStatus.Missing
              "
              class="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm"
            >
              <span
                v-if="item.alert_threshold_micros > 0 && item.threshold_exceeded"
                class="inline-flex items-center gap-1.5 font-mono font-bold text-danger-ink tabular-nums"
              >
                <span class="size-1.5 shrink-0 rounded-full bg-danger" aria-hidden="true" />
                <span>
                  {{
                    t('monitor.feed.thresholdExceeded', {
                      limit: formatRatioMicros(item.alert_threshold_micros),
                    })
                  }}
                </span>
              </span>
              <span
                v-else-if="item.alert_threshold_micros > 0"
                class="font-mono text-ink-secondary tabular-nums"
              >
                {{
                  t('monitor.feed.thresholdCap', {
                    limit: formatRatioMicros(item.alert_threshold_micros),
                  })
                }}
              </span>
              <span v-if="item.previous_name" class="text-muted">
                {{ t('monitor.feed.prevName', { name: item.previous_name }) }}
              </span>
              <span
                v-if="item.group_status === GroupStatus.Missing"
                class="inline-flex flex-wrap items-center gap-1 text-danger-ink"
              >
                <span>
                  {{
                    item.protocol === Protocol.Sub2API
                      ? t('monitor.feed.delistedShort')
                      : item.candidates.length > 0
                        ? t(
                            'monitor.feed.missingCandidatesShort',
                            { n: item.candidates.length },
                            item.candidates.length,
                          )
                        : t('monitor.feed.missingNoCandidateShort')
                  }}
                </span>
                <span aria-hidden="true">·</span>
                <button type="button" class="btn-link min-h-6 px-1" @click="emit('editSite', item.site_id)">
                  {{
                    item.protocol === Protocol.Sub2API
                      ? t('monitor.feed.removeGroupAction')
                      : item.candidates.length > 0
                        ? t('monitor.feed.rebindAction')
                        : t('monitor.feed.manageGroups')
                  }}
                </button>
              </span>
            </div>

            <!-- Bottom Row: Yesterday -> Today + 30D Sparkline -->
            <div class="flex flex-wrap items-center justify-between gap-2.5 pt-0.5">
              <div v-if="item.group_status === GroupStatus.Missing" class="text-sm text-muted">
                <span>
                  {{
                    item.has_yesterday_baseline
                      ? t('monitor.feed.yesterdayTag')
                      : t('monitor.feed.firstDayTag')
                  }}
                </span>
                <span class="ml-1.5 font-mono font-medium text-ink-secondary tabular-nums">
                  {{ formatRatioMicros(item.baseline_ratio_micros) }}
                </span>
              </div>
              <div v-else class="flex flex-wrap items-center gap-1.5 text-sm">
                <span class="text-muted">
                  {{
                    item.has_yesterday_baseline
                      ? t('monitor.feed.yesterdayTag')
                      : t('monitor.feed.firstDayTag')
                  }}
                </span>
                <span class="font-mono text-muted tabular-nums">
                  {{ formatRatioMicros(item.baseline_ratio_micros) }}
                </span>
                <ArrowRight class="size-3.5 shrink-0 text-muted" aria-hidden="true" />
                <span
                  class="font-mono text-base tabular-nums"
                  :class="
                    item.threshold_exceeded
                      ? 'font-bold text-danger-ink'
                      : item.direction === RatioDirection.Flat
                        ? 'font-semibold text-ink-secondary'
                        : 'font-bold text-ink'
                  "
                >
                  {{ formatRatioMicros(item.today_ratio_micros) }}
                </span>
              </div>

              <RatioSparkline
                compact
                :points="item.recent_points ?? []"
                :threshold-micros="item.alert_threshold_micros"
                :label="
                  t('monitor.feed.sparklineAria', {
                    host: item.site_host,
                    group: item.display_name,
                  })
                "
                @click="emit('openHistory', item)"
              />
            </div>
          </li>
        </ul>

        <!-- Unified Server Pagination Footer (default 20, options 20 / 50 / 100) -->
        <div
          v-if="total > 0"
          class="flex flex-wrap items-center justify-between gap-3 rounded-b-card border-t border-line bg-surface-band px-4 py-2.5 text-sm text-muted sm:px-5"
        >
          <div class="flex flex-wrap items-center gap-3">
            <span class="tabular-nums">
              {{
                t('monitor.feed.pagerSummary', {
                  start: pagination.start,
                  end: pagination.end,
                  total: pagination.total,
                })
              }}
            </span>

            <label class="inline-flex items-center gap-1.5">
              <span>{{ t('monitor.feed.pagerSizeLabel') }}</span>
              <select
                :value="pageSize"
                :aria-label="t('monitor.feed.pagerSizeAria')"
                class="rw-select min-h-10 cursor-pointer rounded-lg border border-line-strong bg-surface pl-3 text-sm font-semibold text-ink-secondary transition-colors hover:border-line-hover hover:text-ink focus:border-primary focus:ring-2 focus:ring-primary/20 focus:outline-none sm:min-h-8"
                @change="handlePageSizeChange"
              >
                <option v-for="size in PAGE_SIZE_OPTIONS" :key="size" :value="size">
                  {{ t('monitor.feed.pagerSizeOption', { size }) }}
                </option>
              </select>
            </label>
          </div>

          <nav class="flex flex-wrap items-center gap-1.5" :aria-label="t('monitor.feed.pagerNavAria')">
            <button
              type="button"
              class="inline-flex min-h-10 cursor-pointer items-center justify-center rounded-lg border border-line-strong bg-surface px-3 text-sm font-semibold text-ink-secondary transition-colors hover:bg-surface-hover hover:text-ink focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-45 sm:min-h-8 sm:px-2.5"
              :disabled="pagination.page <= 1"
              @click="goToPage(pagination.page - 1)"
            >
              {{ t('monitor.feed.pagerPrev') }}
            </button>

            <template v-for="(tok, idx) in pageTokens" :key="tok === 'ellipsis' ? `e-${idx}` : `p-${tok}`">
              <span
                v-if="tok === 'ellipsis'"
                class="inline-flex min-h-10 min-w-7 items-center justify-center text-sm text-muted select-none sm:min-h-8"
                aria-hidden="true"
              >
                …
              </span>
              <button
                v-else
                type="button"
                class="inline-flex min-h-10 min-w-10 cursor-pointer items-center justify-center rounded-lg border px-2 font-mono text-sm font-semibold tabular-nums transition-colors focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:min-h-8 sm:min-w-8"
                :class="
                  tok === pagination.page
                    ? 'border-primary bg-primary-soft text-primary-active'
                    : 'border-line-strong bg-surface text-ink-secondary hover:bg-surface-hover hover:text-ink'
                "
                :aria-current="tok === pagination.page ? 'page' : undefined"
                @click="goToPage(tok)"
              >
                {{ tok }}
              </button>
            </template>

            <button
              type="button"
              class="inline-flex min-h-10 cursor-pointer items-center justify-center rounded-lg border border-line-strong bg-surface px-3 text-sm font-semibold text-ink-secondary transition-colors hover:bg-surface-hover hover:text-ink focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-45 sm:min-h-8 sm:px-2.5"
              :disabled="pagination.page >= pagination.totalPages"
              @click="goToPage(pagination.page + 1)"
            >
              {{ t('monitor.feed.pagerNext') }}
            </button>
          </nav>
        </div>
      </template>
    </div>
  </section>
</template>
