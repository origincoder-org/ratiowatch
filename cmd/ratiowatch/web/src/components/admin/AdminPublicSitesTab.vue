<script setup lang="ts">
import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ChevronUp,
  ExternalLink,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  ShieldAlert,
  ShieldCheck,
} from 'lucide-vue-next'
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  batchCreateAdminPublicSites,
  listAdminPublicSites,
  updateAdminPublicSite,
  type AdminPublicSiteItem,
  type AdminPublicSiteStats,
  type BatchCreateAdminPublicSiteResult,
} from '@/api/admin'
import BaseDialog from '@/components/ui/BaseDialog.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import {
  PUBLIC_BADGE_LIST,
  PublicBadgeKind,
  PublicSiteStatus,
  parseBatchHostLines,
  publicBadgeLabel,
  publicBadgeTone,
  publicSiteStatusLabel,
  publicSiteStatusTone,
  publicSourceLabel,
} from '@/config/admin'
import { SiteLanguage } from '@/config/locale'
import { PROTOCOL_LIST, Protocol, protocolLabel, protocolTone } from '@/config/monitor'
import { currentLanguage } from '@/i18n'
import { formatDate, formatTime } from '@/lib/format'
import { formatDeltaBps, formatRatioMicros } from '@/lib/ratio'
import { useToast } from '@/stores/toast'

const { t } = useI18n()
const toast = useToast()

const PAGE_SIZE = 20

const items = ref<AdminPublicSiteItem[]>([])
const total = ref(0)
const page = ref(1)
const indexMinDays = ref(3)
const stats = ref<AdminPublicSiteStats>({
  total: 0,
  active: 0,
  unreachable: 0,
  blocked: 0,
  verified: 0,
  indexed: 0,
})
const loading = ref(true)

// Filters & search state (筛选与搜索状态)
type StatusFilter = 'all' | PublicSiteStatus
type BadgeFilter = 'all' | PublicBadgeKind
type ProtocolFilter = 'all' | Protocol

const statusFilter = ref<StatusFilter>('all')
const badgeFilter = ref<BadgeFilter>('all')
const protocolFilter = ref<ProtocolFilter>('all')
const searchInput = ref('')
const appliedQuery = ref('')

// Collapsible batch seed drawer state (可折叠批量录入种子站表单)
const seedDrawerOpen = ref(false)
const seedHostsText = ref('')
const seedSubmitting = ref(false)
const seedResults = ref<BatchCreateAdminPublicSiteResult[] | null>(null)
const seedSummary = ref<{ created: number; updated: number; failed: number } | null>(null)

// Badge & official URL edit dialog state (徽章与官方链接编辑弹窗)
const editingBadgeSite = ref<AdminPublicSiteItem | null>(null)
const badgeFormValue = ref<PublicBadgeKind>(PublicBadgeKind.None)
const officialUrlInput = ref('')
const badgeFormError = ref('')
const badgeSaving = ref(false)

// Soft block (410) dialog state (软屏蔽 410 弹窗)
const blockingSite = ref<AdminPublicSiteItem | null>(null)
const blockReasonInput = ref('')
const blockReasonError = ref('')
const blockSubmitting = ref(false)

// Restore active dialog state (恢复活跃确认弹窗)
const restoringSite = ref<AdminPublicSiteItem | null>(null)
const restoreSubmitting = ref(false)

let fetchSeq = 0
let searchTimer: ReturnType<typeof setTimeout> | null = null

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)))
const isChinese = computed(() => currentLanguage() === SiteLanguage.Chinese)

function publicProfileHref(host: string): string {
  const encoded = encodeURIComponent(host)
  return isChinese.value ? `/site/${encoded}` : `/en/site/${encoded}`
}

function isSiteIndexable(site: AdminPublicSiteItem): boolean {
  if (site.status === PublicSiteStatus.Blocked) return false
  if (typeof site.indexable === 'boolean') return site.indexable
  return site.observed_days >= indexMinDays.value || site.verified_badge === PublicBadgeKind.OfficialVerified
}

async function loadSites() {
  const seq = ++fetchSeq
  loading.value = true
  try {
    const resp = await listAdminPublicSites({
      page: page.value,
      page_size: PAGE_SIZE,
      status: statusFilter.value === 'all' ? undefined : statusFilter.value,
      badge: badgeFilter.value === 'all' ? undefined : badgeFilter.value,
      protocol: protocolFilter.value === 'all' ? undefined : protocolFilter.value,
      q: appliedQuery.value || undefined,
    })
    if (seq !== fetchSeq) return
    items.value = resp.items ?? []
    total.value = resp.total ?? 0
    if (resp.stats) stats.value = resp.stats
    if (resp.index_min_days && resp.index_min_days > 0) {
      indexMinDays.value = resp.index_min_days
    }
  } catch (e) {
    if (seq !== fetchSeq) return
    toast.error(e)
  } finally {
    if (seq === fetchSeq) loading.value = false
  }
}

onMounted(() => {
  void loadSites()
})

watch([statusFilter, badgeFilter, protocolFilter], () => {
  page.value = 1
  void loadSites()
})

watch(searchInput, (val) => {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    const next = val.trim()
    if (next !== appliedQuery.value) {
      appliedQuery.value = next
      page.value = 1
      void loadSites()
    }
  }, 300)
})

function triggerImmediateSearch() {
  if (searchTimer) clearTimeout(searchTimer)
  appliedQuery.value = searchInput.value.trim()
  page.value = 1
  void loadSites()
}

function goPage(nextPage: number) {
  if (nextPage < 1 || nextPage > totalPages.value || nextPage === page.value) return
  page.value = nextPage
  void loadSites()
}

async function submitBatchSeeds() {
  if (seedSubmitting.value) return
  const hosts = parseBatchHostLines(seedHostsText.value)
  if (hosts.length === 0) {
    toast.error(t('admin.sites.seedEmptyError'))
    return
  }
  seedSubmitting.value = true
  try {
    const resp = await batchCreateAdminPublicSites({ hosts })
    seedResults.value = resp.results ?? []
    seedSummary.value = {
      created: resp.created_count ?? 0,
      updated: resp.updated_count ?? 0,
      failed: resp.failed_count ?? 0,
    }
    toast.success(
      t('admin.sites.seedDoneToast', {
        created: seedSummary.value.created,
        updated: seedSummary.value.updated,
        failed: seedSummary.value.failed,
      }),
    )
    if (seedSummary.value.created > 0 || seedSummary.value.updated > 0) {
      await loadSites()
    }
  } catch (e) {
    toast.error(e)
  } finally {
    seedSubmitting.value = false
  }
}

function openBadgeDialog(site: AdminPublicSiteItem) {
  editingBadgeSite.value = site
  badgeFormValue.value = site.verified_badge
  officialUrlInput.value = site.official_url || ''
  badgeFormError.value = ''
}

function closeBadgeDialog() {
  if (badgeSaving.value) return
  editingBadgeSite.value = null
  badgeFormError.value = ''
}

async function saveBadgeAndOfficialUrl() {
  const site = editingBadgeSite.value
  if (!site || badgeSaving.value) return
  const trimmedUrl = officialUrlInput.value.trim()
  if (trimmedUrl && !/^https:\/\/\S+$/i.test(trimmedUrl)) {
    badgeFormError.value = t('admin.sites.officialUrlInvalid')
    return
  }
  badgeFormError.value = ''
  badgeSaving.value = true
  try {
    const resp = await updateAdminPublicSite(site.id, {
      verified_badge: badgeFormValue.value,
      official_url: trimmedUrl,
    })
    if (resp.site) {
      items.value = items.value.map((row) => (row.id === resp.site.id ? resp.site : row))
    }
    toast.success(t('admin.sites.badgeSavedToast', { host: site.host }))
    editingBadgeSite.value = null
    await loadSites()
  } catch (e) {
    toast.error(e)
  } finally {
    badgeSaving.value = false
  }
}

function openBlockDialog(site: AdminPublicSiteItem) {
  blockingSite.value = site
  blockReasonInput.value = site.blocked_reason || ''
  blockReasonError.value = ''
}

function closeBlockDialog() {
  if (blockSubmitting.value) return
  blockingSite.value = null
  blockReasonError.value = ''
}

async function confirmBlockSite() {
  const site = blockingSite.value
  if (!site || blockSubmitting.value) return
  const reason = blockReasonInput.value.trim()
  if (!reason) {
    blockReasonError.value = t('admin.sites.blockReasonRequired')
    return
  }
  blockReasonError.value = ''
  blockSubmitting.value = true
  try {
    await updateAdminPublicSite(site.id, {
      status: PublicSiteStatus.Blocked,
      blocked_reason: reason,
    })
    toast.success(t('admin.sites.blockedToast', { host: site.host }))
    blockingSite.value = null
    await loadSites()
  } catch (e) {
    toast.error(e)
  } finally {
    blockSubmitting.value = false
  }
}

async function confirmRestoreSite() {
  const site = restoringSite.value
  if (!site || restoreSubmitting.value) return
  restoreSubmitting.value = true
  try {
    await updateAdminPublicSite(site.id, {
      status: PublicSiteStatus.Active,
    })
    toast.success(t('admin.sites.restoredToast', { host: site.host }))
    restoringSite.value = null
    await loadSites()
  } catch (e) {
    toast.error(e)
  } finally {
    restoreSubmitting.value = false
  }
}

defineExpose({ reload: loadSites })
</script>

<template>
  <section class="flex flex-col gap-5" :aria-label="t('admin.tabs.sites')">
    <!-- 4 Top Stat Capsules -->
    <div class="grid grid-cols-2 gap-3.5 lg:grid-cols-4" :aria-label="t('admin.sites.statsAria')">
      <div class="card flex min-w-0 flex-col gap-1.5 p-4 sm:px-5">
        <span class="text-sm font-semibold text-ink-secondary">{{ t('admin.sites.statTotal') }}</span>
        <span class="font-mono text-2xl font-bold text-ink tabular-nums">{{ stats.total }}</span>
        <span class="text-sm text-muted">{{ t('admin.sites.statTotalHint') }}</span>
      </div>

      <div class="card flex min-w-0 flex-col gap-1.5 p-4 sm:px-5">
        <span class="text-sm font-semibold text-ink-secondary">{{ t('admin.sites.statActive') }}</span>
        <span class="font-mono text-2xl font-bold text-success-ink tabular-nums">{{ stats.active }}</span>
        <span class="text-sm text-muted">
          {{ t('admin.sites.statActiveHint', { count: stats.indexed }) }}
        </span>
      </div>

      <div class="card flex min-w-0 flex-col gap-1.5 p-4 sm:px-5">
        <span class="text-sm font-semibold text-ink-secondary">{{ t('admin.sites.statBlocked') }}</span>
        <span class="font-mono text-2xl font-bold text-danger-ink tabular-nums">{{ stats.blocked }}</span>
        <span class="text-sm text-muted">{{ t('admin.sites.statBlockedHint') }}</span>
      </div>

      <div class="card flex min-w-0 flex-col gap-1.5 p-4 sm:px-5">
        <span class="text-sm font-semibold text-ink-secondary">{{ t('admin.sites.statVerified') }}</span>
        <span class="font-mono text-2xl font-bold text-primary-active tabular-nums">{{
          stats.verified
        }}</span>
        <span class="text-sm text-muted">{{ t('admin.sites.statVerifiedHint') }}</span>
      </div>
    </div>

    <!-- Filter & Search Toolbar (Two clean rows so chips wrap horizontally and search stays wide) -->
    <div class="card flex flex-col gap-3 p-4">
      <div class="flex flex-wrap items-center justify-between gap-2.5">
        <!-- Status Chips -->
        <div
          class="flex flex-wrap items-center gap-1.5"
          role="group"
          :aria-label="t('admin.sites.filterStatusAria')"
        >
          <button
            type="button"
            class="inline-flex min-h-10 cursor-pointer items-center rounded-control border px-3 text-sm font-semibold whitespace-nowrap transition-colors sm:min-h-9"
            :class="
              statusFilter === 'all'
                ? 'border-primary-border bg-primary-soft text-primary-active'
                : 'border-line-strong bg-surface-subtle text-ink-secondary hover:bg-surface-hover hover:text-ink'
            "
            :aria-pressed="statusFilter === 'all'"
            @click="statusFilter = 'all'"
          >
            {{ t('admin.sites.filterAllStatus') }}
          </button>
          <button
            type="button"
            class="inline-flex min-h-10 cursor-pointer items-center rounded-control border px-3 text-sm font-semibold whitespace-nowrap transition-colors sm:min-h-9"
            :class="
              statusFilter === PublicSiteStatus.Active
                ? 'border-primary-border bg-primary-soft text-primary-active'
                : 'border-line-strong bg-surface-subtle text-ink-secondary hover:bg-surface-hover hover:text-ink'
            "
            :aria-pressed="statusFilter === PublicSiteStatus.Active"
            @click="statusFilter = PublicSiteStatus.Active"
          >
            {{ t('config.admin.siteStatus.active') }}
          </button>
          <button
            type="button"
            class="inline-flex min-h-10 cursor-pointer items-center rounded-control border px-3 text-sm font-semibold whitespace-nowrap transition-colors sm:min-h-9"
            :class="
              statusFilter === PublicSiteStatus.Unreachable
                ? 'border-primary-border bg-primary-soft text-primary-active'
                : 'border-line-strong bg-surface-subtle text-ink-secondary hover:bg-surface-hover hover:text-ink'
            "
            :aria-pressed="statusFilter === PublicSiteStatus.Unreachable"
            @click="statusFilter = PublicSiteStatus.Unreachable"
          >
            {{ t('config.admin.siteStatus.unreachable') }}
          </button>
          <button
            type="button"
            class="inline-flex min-h-10 cursor-pointer items-center rounded-control border px-3 text-sm font-semibold whitespace-nowrap transition-colors sm:min-h-9"
            :class="
              statusFilter === PublicSiteStatus.Blocked
                ? 'border-primary-border bg-primary-soft text-primary-active'
                : 'border-line-strong bg-surface-subtle text-ink-secondary hover:bg-surface-hover hover:text-ink'
            "
            :aria-pressed="statusFilter === PublicSiteStatus.Blocked"
            @click="statusFilter = PublicSiteStatus.Blocked"
          >
            {{ t('admin.sites.filterBlocked') }}
          </button>
        </div>

        <div class="flex shrink-0 items-center gap-2">
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="loading"
            :aria-label="t('admin.sites.refreshAria')"
            @click="loadSites"
          >
            <RefreshCw class="size-4" :class="{ 'animate-spin': loading }" aria-hidden="true" />
            <span class="hidden sm:inline">{{ t('admin.sites.refresh') }}</span>
          </button>

          <button
            type="button"
            class="btn btn-primary btn-sm"
            :aria-expanded="seedDrawerOpen"
            @click="seedDrawerOpen = !seedDrawerOpen"
          >
            <Plus v-if="!seedDrawerOpen" class="size-4" aria-hidden="true" />
            <ChevronUp v-else class="size-4" aria-hidden="true" />
            <span>{{ t('admin.sites.batchAddBtn') }}</span>
          </button>
        </div>
      </div>

      <div class="flex flex-col gap-2.5 sm:flex-row sm:flex-wrap sm:items-center">
        <div class="grid grid-cols-2 gap-2 sm:flex sm:items-center">
          <!-- Badge Filter -->
          <select
            v-model="badgeFilter"
            class="input rw-select min-h-10 w-full sm:min-h-9 sm:w-auto sm:min-w-[168px]"
            :aria-label="t('admin.sites.filterBadgeAria')"
          >
            <option value="all">{{ t('admin.sites.filterAllBadges') }}</option>
            <option v-for="badge in PUBLIC_BADGE_LIST" :key="badge" :value="badge">
              {{ publicBadgeLabel(badge) }}
            </option>
          </select>

          <!-- Protocol Filter -->
          <select
            v-model="protocolFilter"
            class="input rw-select min-h-10 w-full sm:min-h-9 sm:w-auto sm:min-w-[148px]"
            :aria-label="t('admin.sites.filterProtocolAria')"
          >
            <option value="all">{{ t('admin.sites.filterAllProtocols') }}</option>
            <option v-for="proto in PROTOCOL_LIST" :key="proto" :value="proto">
              {{ protocolLabel(proto) }}
            </option>
          </select>
        </div>

        <!-- Search Box -->
        <div class="relative w-full sm:min-w-[320px] sm:flex-1 lg:max-w-[400px]">
          <Search
            class="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted"
            aria-hidden="true"
          />
          <input
            v-model="searchInput"
            type="search"
            class="input min-h-10 pl-9 sm:min-h-9"
            :placeholder="t('admin.sites.searchPlaceholder')"
            :aria-label="t('admin.sites.searchAria')"
            @keydown.enter.prevent="triggerImmediateSearch"
          />
        </div>
      </div>
    </div>

    <!-- Collapsible Batch Seed Import Drawer -->
    <div
      v-if="seedDrawerOpen"
      class="card flex flex-col gap-3.5 border-primary-border p-4 sm:p-5"
      :aria-label="t('admin.sites.seedDrawerTitle')"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="text-base font-bold text-ink">{{ t('admin.sites.seedDrawerTitle') }}</h2>
        <button type="button" class="btn btn-secondary btn-sm" @click="seedDrawerOpen = false">
          <ChevronDown class="size-4" aria-hidden="true" />
          <span>{{ t('admin.sites.collapseForm') }}</span>
        </button>
      </div>

      <label for="admin-seed-hosts" class="text-sm leading-relaxed text-ink-secondary">
        {{ t('admin.sites.seedInputHint') }}
      </label>

      <textarea
        id="admin-seed-hosts"
        v-model="seedHostsText"
        rows="4"
        class="input min-h-[112px] py-2.5 font-mono leading-relaxed"
        :placeholder="t('admin.sites.seedPlaceholder')"
        :disabled="seedSubmitting"
      />

      <div class="flex flex-wrap items-center justify-between gap-3">
        <span class="text-sm text-muted">{{ t('admin.sites.seedFooterHint') }}</span>
        <div class="flex items-center gap-2">
          <button
            v-if="seedHostsText.trim() || seedResults"
            type="button"
            class="btn btn-ghost btn-sm"
            :disabled="seedSubmitting"
            @click="
              () => {
                seedHostsText = ''
                seedResults = null
                seedSummary = null
              }
            "
          >
            {{ t('admin.sites.seedClear') }}
          </button>
          <button
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="seedSubmitting"
            @click="submitBatchSeeds"
          >
            {{ seedSubmitting ? t('admin.sites.seedSubmitting') : t('admin.sites.seedSubmit') }}
          </button>
        </div>
      </div>

      <!-- Per-item Batch Import Results -->
      <div
        v-if="seedResults && seedSummary"
        class="flex flex-col gap-2.5 rounded-row border border-line bg-surface-subtle p-3.5"
        role="status"
        aria-live="polite"
      >
        <div class="flex flex-wrap items-center justify-between gap-2 text-sm font-semibold text-ink">
          <span>{{ t('admin.sites.seedResultHeading') }}</span>
          <span class="font-mono text-sm text-ink-secondary tabular-nums">
            {{
              t('admin.sites.seedResultSummary', {
                created: seedSummary.created,
                updated: seedSummary.updated,
                failed: seedSummary.failed,
              })
            }}
          </span>
        </div>

        <ul class="flex flex-col gap-2">
          <li
            v-for="(res, idx) in seedResults"
            :key="`${res.input}-${idx}`"
            class="flex flex-wrap items-center justify-between gap-2 rounded-control border px-3 py-2 text-sm"
            :class="
              res.ok
                ? 'border-success-border bg-success-soft text-success-ink'
                : 'border-danger-border bg-danger-soft text-danger-ink'
            "
          >
            <div class="flex min-w-0 flex-wrap items-center gap-2">
              <span class="font-mono font-semibold break-words">{{ res.host || res.input }}</span>
              <span v-if="res.ok && res.protocol" class="badge">
                {{ protocolLabel(res.protocol) }}
              </span>
              <span v-if="res.ok && typeof res.group_count === 'number'" class="font-mono tabular-nums">
                {{ t('admin.sites.groupCount', { count: res.group_count }, res.group_count) }}
              </span>
            </div>
            <span class="text-sm font-medium">
              <template v-if="res.ok">
                {{
                  res.action === 'revived'
                    ? t('admin.sites.seedActionRevived')
                    : res.action === 'updated'
                      ? t('admin.sites.seedActionUpdated')
                      : t('admin.sites.seedActionCreated')
                }}
              </template>
              <template v-else>
                {{ res.error || t('admin.sites.seedActionFailed') }}
                <span v-if="res.ref_code" class="font-mono">({{ res.ref_code }})</span>
              </template>
            </span>
          </li>
        </ul>
      </div>
    </div>

    <!-- Public Sites Table (Desktop) & Card List (Mobile) -->
    <div class="card overflow-hidden">
      <div v-if="loading && items.length === 0" class="px-5 py-10 text-center text-sm text-muted">
        {{ t('common.loading') }}
      </div>

      <div v-else-if="items.length === 0" class="flex flex-col items-center gap-2 px-5 py-12 text-center">
        <p class="text-base font-semibold text-ink">{{ t('admin.sites.emptyTitle') }}</p>
        <p class="text-sm text-muted">{{ t('admin.sites.emptyDesc') }}</p>
      </div>

      <template v-else>
        <!-- Desktop Table -->
        <div class="hidden overflow-x-auto lg:block">
          <table class="w-full border-collapse text-left text-sm" :aria-label="t('admin.sites.tableAria')">
            <thead>
              <tr class="border-b border-line bg-surface-band text-ink-secondary">
                <th class="min-w-[300px] px-4 py-3 font-semibold whitespace-nowrap">
                  {{ t('admin.sites.colSite') }}
                </th>
                <th class="px-4 py-3 font-semibold whitespace-nowrap">{{ t('admin.sites.colObserve') }}</th>
                <th class="px-4 py-3 font-semibold whitespace-nowrap">
                  {{ t('admin.sites.colChanges30d') }}
                </th>
                <th class="px-4 py-3 font-semibold whitespace-nowrap">{{ t('admin.sites.colBadge') }}</th>
                <th class="px-4 py-3 font-semibold whitespace-nowrap">{{ t('admin.sites.colActions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="site in items"
                :key="site.id"
                class="border-b border-line align-middle last:border-b-0"
                :class="
                  site.status === PublicSiteStatus.Blocked ? 'bg-danger-soft/40' : 'hover:bg-surface-hover/50'
                "
              >
                <!-- Host & Protocol -->
                <td class="min-w-[300px] px-4 py-3.5">
                  <div class="flex min-w-0 flex-col gap-1">
                    <div class="flex items-center gap-2">
                      <a
                        :href="publicProfileHref(site.host)"
                        target="_blank"
                        rel="noopener noreferrer"
                        :title="site.host"
                        class="inline-flex max-w-[340px] items-center gap-1 font-mono text-base font-bold text-ink transition-colors hover:text-primary-active"
                      >
                        <span class="truncate">{{ site.host }}</span>
                        <ExternalLink class="size-3.5 shrink-0 text-muted" aria-hidden="true" />
                      </a>
                    </div>
                    <div class="flex flex-wrap items-center gap-2 text-sm text-muted">
                      <span class="badge" :class="protocolTone(site.protocol)">
                        {{ protocolLabel(site.protocol) }}
                      </span>
                      <span>{{
                        t('admin.sites.groupCount', { count: site.group_count }, site.group_count)
                      }}</span>
                      <span v-if="site.group_count > 0" class="font-mono tabular-nums">
                        {{ formatRatioMicros(site.min_ratio_micros) }}–{{
                          formatRatioMicros(site.max_ratio_micros)
                        }}
                      </span>
                      <span>· {{ publicSourceLabel(site.source_kind) }}</span>
                    </div>
                    <p
                      v-if="site.status === PublicSiteStatus.Blocked && site.blocked_reason"
                      class="mt-0.5 text-sm text-danger-ink"
                    >
                      {{ t('admin.sites.blockedReasonPrefix', { reason: site.blocked_reason }) }}
                    </p>
                  </div>
                </td>

                <!-- Observation & Index Status -->
                <td class="px-4 py-3.5 whitespace-nowrap">
                  <div class="flex flex-col items-start gap-1.5">
                    <span class="font-mono font-bold text-ink tabular-nums">
                      {{ t('admin.sites.observedDays', { days: site.observed_days }, site.observed_days) }}
                    </span>
                    <span
                      v-if="site.status === PublicSiteStatus.Blocked"
                      class="badge border-danger-border bg-danger-soft text-danger-ink"
                    >
                      {{ t('admin.sites.indexBlocked') }}
                    </span>
                    <span
                      v-else-if="isSiteIndexable(site)"
                      class="badge border-success-border bg-success-soft text-success-ink"
                    >
                      {{ t('admin.sites.indexIndexed') }}
                    </span>
                    <span v-else class="badge border-warning-border bg-warning-soft text-warning-ink">
                      {{ t('admin.sites.indexThin', { days: indexMinDays }) }}
                    </span>
                  </div>
                </td>

                <!-- 30d Changes -->
                <td class="px-4 py-3.5 whitespace-nowrap">
                  <div class="flex flex-col gap-1">
                    <span
                      class="font-mono font-bold tabular-nums"
                      :class="
                        site.max_hike_bps_30d > 0
                          ? 'text-danger-ink'
                          : site.changes_30d === 0
                            ? 'text-success-ink'
                            : 'text-ink'
                      "
                    >
                      <template v-if="site.changes_30d === 0">
                        {{ t('admin.sites.zeroChanges') }}
                      </template>
                      <template v-else-if="site.max_hike_bps_30d > 0">
                        {{
                          t(
                            'admin.sites.changesWithHike',
                            {
                              count: site.changes_30d,
                              hike: formatDeltaBps(site.max_hike_bps_30d, 'sign'),
                            },
                            site.changes_30d,
                          )
                        }}
                      </template>
                      <template v-else>
                        {{ t('admin.sites.changesCount', { count: site.changes_30d }, site.changes_30d) }}
                      </template>
                    </span>
                    <span class="text-sm text-muted">
                      {{
                        t('admin.sites.renameRemoveSummary', {
                          rename: site.rename_count_30d,
                          remove: site.remove_count_30d,
                        })
                      }}
                    </span>
                  </div>
                </td>

                <!-- Badge & Official URL -->
                <td class="px-4 py-3.5">
                  <div class="flex max-w-[220px] flex-col items-start gap-1.5">
                    <div class="flex flex-wrap items-center gap-2">
                      <span class="badge" :class="publicBadgeTone(site.verified_badge)">
                        {{ publicBadgeLabel(site.verified_badge) }}
                      </span>
                      <button
                        type="button"
                        class="btn-link"
                        :aria-label="t('admin.sites.editBadgeAria', { host: site.host })"
                        @click="openBadgeDialog(site)"
                      >
                        <Pencil class="size-3.5" aria-hidden="true" />
                        <span>{{ t('common.edit') }}</span>
                      </button>
                    </div>
                    <a
                      v-if="site.official_url"
                      :href="site.official_url"
                      target="_blank"
                      rel="noopener noreferrer"
                      class="max-w-full truncate font-mono text-sm text-muted underline-offset-2 hover:text-primary-active hover:underline"
                      :title="site.official_url"
                    >
                      {{ site.official_url }}
                    </a>
                    <span v-else class="text-sm text-muted">{{ t('admin.sites.noOfficialUrl') }}</span>
                  </div>
                </td>

                <!-- Status & Block/Restore Action -->
                <td class="px-4 py-3.5 whitespace-nowrap">
                  <div class="flex flex-col items-start gap-2">
                    <div class="flex flex-wrap items-center gap-2">
                      <span class="badge" :class="publicSiteStatusTone(site.status)">
                        {{ publicSiteStatusLabel(site.status) }} ({{ site.status }})
                      </span>
                      <button
                        v-if="site.status !== PublicSiteStatus.Blocked"
                        type="button"
                        class="btn btn-sm border-danger-border bg-danger-soft text-danger-ink hover:border-danger"
                        @click="openBlockDialog(site)"
                      >
                        <ShieldAlert class="size-4" aria-hidden="true" />
                        <span>{{ t('admin.sites.softBlockBtn') }}</span>
                      </button>
                      <button
                        v-else
                        type="button"
                        class="btn btn-sm border-success-border bg-success-soft text-success-ink hover:border-success"
                        @click="restoringSite = site"
                      >
                        <ShieldCheck class="size-4" aria-hidden="true" />
                        <span>{{ t('admin.sites.restoreBtn') }}</span>
                      </button>
                    </div>
                    <span
                      v-if="site.status === PublicSiteStatus.Blocked && site.blocked_at"
                      class="text-sm text-muted"
                    >
                      {{
                        t('admin.sites.blockedByMeta', {
                          actor: site.blocked_by || 'admin',
                          date: formatDate(site.blocked_at),
                        })
                      }}
                    </span>
                    <span v-else-if="site.last_ok_at" class="font-mono text-sm text-muted">
                      {{ t('admin.sites.lastOkMeta', { time: formatTime(site.last_ok_at) }) }}
                    </span>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- Mobile Responsive Cards -->
        <div class="flex flex-col divide-y divide-line lg:hidden">
          <article
            v-for="site in items"
            :key="site.id"
            class="flex flex-col gap-3 p-4"
            :class="site.status === PublicSiteStatus.Blocked ? 'bg-danger-soft/40' : ''"
          >
            <div class="flex flex-wrap items-start justify-between gap-2">
              <div class="flex min-w-0 flex-1 flex-col gap-1">
                <a
                  :href="publicProfileHref(site.host)"
                  target="_blank"
                  rel="noopener noreferrer"
                  :title="site.host"
                  class="inline-flex max-w-full items-center gap-1 font-mono text-base font-bold break-words text-ink"
                >
                  <span class="min-w-0 break-words">{{ site.host }}</span>
                  <ExternalLink class="size-3.5 shrink-0 text-muted" aria-hidden="true" />
                </a>
                <div class="flex flex-wrap items-center gap-1.5 text-sm text-muted">
                  <span class="badge" :class="protocolTone(site.protocol)">
                    {{ protocolLabel(site.protocol) }}
                  </span>
                  <span>{{
                    t('admin.sites.groupCount', { count: site.group_count }, site.group_count)
                  }}</span>
                  <span v-if="site.group_count > 0" class="font-mono tabular-nums">
                    {{ formatRatioMicros(site.min_ratio_micros) }}–{{
                      formatRatioMicros(site.max_ratio_micros)
                    }}
                  </span>
                </div>
              </div>
              <span class="badge shrink-0" :class="publicSiteStatusTone(site.status)">
                {{ publicSiteStatusLabel(site.status) }} ({{ site.status }})
              </span>
            </div>

            <div
              class="grid grid-cols-2 gap-2.5 rounded-row border border-line bg-surface-subtle p-3 text-sm"
            >
              <div class="flex flex-col gap-1">
                <span class="text-muted">{{ t('admin.sites.colObserve') }}</span>
                <span class="font-mono font-bold text-ink tabular-nums">
                  {{ t('admin.sites.observedDays', { days: site.observed_days }, site.observed_days) }}
                </span>
                <span
                  v-if="site.status === PublicSiteStatus.Blocked"
                  class="badge self-start border-danger-border bg-danger-soft text-danger-ink"
                >
                  {{ t('admin.sites.indexBlocked') }}
                </span>
                <span
                  v-else-if="isSiteIndexable(site)"
                  class="badge self-start border-success-border bg-success-soft text-success-ink"
                >
                  {{ t('admin.sites.indexIndexed') }}
                </span>
                <span v-else class="badge self-start border-warning-border bg-warning-soft text-warning-ink">
                  {{ t('admin.sites.indexThin', { days: indexMinDays }) }}
                </span>
              </div>

              <div class="flex flex-col gap-1">
                <span class="text-muted">{{ t('admin.sites.colChanges30d') }}</span>
                <span
                  class="font-mono font-bold tabular-nums"
                  :class="site.max_hike_bps_30d > 0 ? 'text-danger-ink' : 'text-ink'"
                >
                  <template v-if="site.changes_30d === 0">{{ t('admin.sites.zeroChanges') }}</template>
                  <template v-else-if="site.max_hike_bps_30d > 0">
                    {{
                      t(
                        'admin.sites.changesWithHike',
                        {
                          count: site.changes_30d,
                          hike: formatDeltaBps(site.max_hike_bps_30d, 'sign'),
                        },
                        site.changes_30d,
                      )
                    }}
                  </template>
                  <template v-else>
                    {{ t('admin.sites.changesCount', { count: site.changes_30d }, site.changes_30d) }}
                  </template>
                </span>
                <span class="text-muted">
                  {{
                    t('admin.sites.renameRemoveSummary', {
                      rename: site.rename_count_30d,
                      remove: site.remove_count_30d,
                    })
                  }}
                </span>
              </div>
            </div>

            <p
              v-if="site.status === PublicSiteStatus.Blocked && site.blocked_reason"
              class="text-sm text-danger-ink"
            >
              {{ t('admin.sites.blockedReasonPrefix', { reason: site.blocked_reason }) }}
            </p>

            <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
              <div class="flex flex-wrap items-center gap-2">
                <span class="badge" :class="publicBadgeTone(site.verified_badge)">
                  {{ publicBadgeLabel(site.verified_badge) }}
                </span>
                <button type="button" class="btn btn-secondary btn-sm" @click="openBadgeDialog(site)">
                  <Pencil class="size-3.5" aria-hidden="true" />
                  <span>{{ t('admin.sites.editBadgeShort') }}</span>
                </button>
              </div>

              <button
                v-if="site.status !== PublicSiteStatus.Blocked"
                type="button"
                class="btn btn-sm border-danger-border bg-danger-soft text-danger-ink"
                @click="openBlockDialog(site)"
              >
                <ShieldAlert class="size-4" aria-hidden="true" />
                <span>{{ t('admin.sites.softBlockBtn') }}</span>
              </button>
              <button
                v-else
                type="button"
                class="btn btn-sm border-success-border bg-success-soft text-success-ink"
                @click="restoringSite = site"
              >
                <ShieldCheck class="size-4" aria-hidden="true" />
                <span>{{ t('admin.sites.restoreBtn') }}</span>
              </button>
            </div>
          </article>
        </div>

        <!-- Pagination Bar -->
        <div
          v-if="total > PAGE_SIZE"
          class="flex flex-wrap items-center justify-between gap-3 border-t border-line bg-surface-band px-4 py-3 text-sm"
        >
          <span class="text-ink-secondary tabular-nums">
            {{ t('admin.sites.paginationSummary', { page, totalPages, total }, total) }}
          </span>
          <div class="flex items-center gap-2">
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="page <= 1 || loading"
              @click="goPage(page - 1)"
            >
              <ChevronLeft class="size-4" aria-hidden="true" />
              <span>{{ t('admin.sites.prevPage') }}</span>
            </button>
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="page >= totalPages || loading"
              @click="goPage(page + 1)"
            >
              <span>{{ t('admin.sites.nextPage') }}</span>
              <ChevronRight class="size-4" aria-hidden="true" />
            </button>
          </div>
        </div>
      </template>
    </div>

    <!-- Edit Badge & Official URL Dialog -->
    <BaseDialog
      :open="!!editingBadgeSite"
      :title="t('admin.sites.badgeDialogTitle')"
      :description="editingBadgeSite ? t('admin.sites.badgeDialogDesc', { host: editingBadgeSite.host }) : ''"
      width="sm"
      @close="closeBadgeDialog"
    >
      <div class="flex flex-col gap-4">
        <div class="flex flex-col gap-1.5">
          <label for="admin-edit-badge-select" class="text-sm font-semibold text-ink">
            {{ t('admin.sites.badgeFieldLabel') }}
          </label>
          <select
            id="admin-edit-badge-select"
            v-model.number="badgeFormValue"
            class="input rw-select"
            :disabled="badgeSaving"
          >
            <option v-for="badge in PUBLIC_BADGE_LIST" :key="badge" :value="badge">
              {{ badge }} · {{ publicBadgeLabel(badge) }}
            </option>
          </select>
          <p class="text-sm text-muted">{{ t('admin.sites.badgeNeutralHint') }}</p>
        </div>

        <div class="flex flex-col gap-1.5">
          <label for="admin-edit-official-url" class="text-sm font-semibold text-ink">
            {{ t('admin.sites.officialUrlLabel') }}
          </label>
          <input
            id="admin-edit-official-url"
            v-model="officialUrlInput"
            type="url"
            class="input font-mono"
            :placeholder="t('admin.sites.officialUrlPlaceholder')"
            :disabled="badgeSaving"
          />
          <p v-if="badgeFormError" class="text-sm font-medium text-danger-ink">{{ badgeFormError }}</p>
          <p v-else class="text-sm text-muted">{{ t('admin.sites.officialUrlHint') }}</p>
        </div>
      </div>

      <template #footer>
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          :disabled="badgeSaving"
          @click="closeBadgeDialog"
        >
          {{ t('common.cancel') }}
        </button>
        <button
          type="button"
          class="btn btn-primary btn-sm"
          :disabled="badgeSaving"
          @click="saveBadgeAndOfficialUrl"
        >
          {{ badgeSaving ? t('admin.sites.saving') : t('common.save') }}
        </button>
      </template>
    </BaseDialog>

    <!-- Soft Block (410) Dialog -->
    <BaseDialog
      :open="!!blockingSite"
      :title="t('admin.sites.blockDialogTitle')"
      :description="blockingSite ? t('admin.sites.blockDialogDesc', { host: blockingSite.host }) : ''"
      width="sm"
      @close="closeBlockDialog"
    >
      <div class="flex flex-col gap-3">
        <p
          class="rounded-control border border-danger-border bg-danger-soft px-3.5 py-2.5 text-sm text-danger-ink"
        >
          {{ t('admin.sites.blockDialogWarning') }}
        </p>
        <div class="flex flex-col gap-1.5">
          <label for="admin-block-reason" class="text-sm font-semibold text-ink">
            {{ t('admin.sites.blockReasonLabel') }}
          </label>
          <textarea
            id="admin-block-reason"
            v-model="blockReasonInput"
            rows="3"
            class="input min-h-[88px] py-2"
            :placeholder="t('admin.sites.blockReasonPlaceholder')"
            :disabled="blockSubmitting"
          />
          <p v-if="blockReasonError" class="text-sm font-medium text-danger-ink">{{ blockReasonError }}</p>
        </div>
      </div>

      <template #footer>
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          :disabled="blockSubmitting"
          @click="closeBlockDialog"
        >
          {{ t('common.cancel') }}
        </button>
        <button
          type="button"
          class="btn btn-danger btn-sm"
          :disabled="blockSubmitting"
          @click="confirmBlockSite"
        >
          {{ blockSubmitting ? t('admin.sites.blocking') : t('admin.sites.blockConfirmBtn') }}
        </button>
      </template>
    </BaseDialog>

    <!-- Restore Active Confirm Dialog -->
    <ConfirmDialog
      :open="!!restoringSite"
      :title="t('admin.sites.restoreDialogTitle')"
      :description="restoringSite ? t('admin.sites.restoreDialogDesc', { host: restoringSite.host }) : ''"
      :confirm-text="t('admin.sites.restoreConfirmBtn')"
      :busy="restoreSubmitting"
      @close="restoringSite = null"
      @confirm="confirmRestoreSite"
    />
  </section>
</template>
