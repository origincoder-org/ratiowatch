<script setup lang="ts">
import { ArrowRight, BellRing, ChevronDown, ChevronUp, RefreshCw } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { listAlerts, type AlertDeliveryItem, type AlertEventItem } from '@/api/alerts'
import { isApiError } from '@/api/client'
import type { FollowedSiteItem } from '@/api/follows'
import BaseDialog from '@/components/ui/BaseDialog.vue'
import {
  ALERT_KIND_FILTER_LIST,
  AlertKind,
  DELIVERY_STATUS_FILTER_LIST,
  DeliveryStatus,
  alertKindLabel,
  alertKindTone,
  channelKindLabel,
  channelKindTone,
  deliveryStatusLabel,
  deliveryStatusTone,
  protocolLabel,
} from '@/config/monitor'
import { formatRelativeTime, formatTime } from '@/lib/format'
import { DEFAULT_PAGE_SIZE, buildPageTokens, computePaginationMeta } from '@/lib/monitorFeed'
import { formatDeltaBps, formatRatioMicros } from '@/lib/ratio'

const props = withDefaults(
  defineProps<{
    open: boolean
    sites: FollowedSiteItem[]
    initialSiteId?: string | null
  }>(),
  { initialSiteId: null },
)

const emit = defineEmits<{
  close: []
}>()

const { t } = useI18n()

const siteFilter = ref('')
const kindFilter = ref<AlertKind>(AlertKind.All)
const deliveryStatusFilter = ref<DeliveryStatus>(DeliveryStatus.All)
const page = ref(1)
const pageSize = DEFAULT_PAGE_SIZE

const items = ref<AlertEventItem[]>([])
const total = ref(0)
const loading = ref(false)
const loadError = ref('')
const expandedIds = ref<Set<string>>(new Set())

let reqSeq = 0

const pagination = computed(() => computePaginationMeta(total.value, page.value, pageSize))
const pageTokens = computed(() => buildPageTokens(pagination.value.page, pagination.value.totalPages))

function isExpanded(id: string): boolean {
  return expandedIds.value.has(id)
}

function toggleDeliveries(id: string) {
  const next = new Set(expandedIds.value)
  if (next.has(id)) {
    next.delete(id)
  } else {
    next.add(id)
  }
  expandedIds.value = next
}

function summarizeDeliveries(deliveries: readonly AlertDeliveryItem[]) {
  let sent = 0
  let failed = 0
  let pending = 0
  let skipped = 0
  for (const d of deliveries) {
    if (d.status === DeliveryStatus.Sent) sent++
    else if (d.status === DeliveryStatus.Failed) failed++
    else if (d.status === DeliveryStatus.Pending) pending++
    else if (d.status === DeliveryStatus.Skipped) skipped++
  }
  return { sent, failed, pending, skipped }
}

async function fetchAlerts() {
  const seq = ++reqSeq
  loading.value = true
  loadError.value = ''
  try {
    const resp = await listAlerts({
      site_id: siteFilter.value || undefined,
      kind: kindFilter.value,
      delivery_status: deliveryStatusFilter.value,
      page: page.value,
      page_size: pageSize,
    })
    if (seq !== reqSeq) return
    items.value = resp.items ?? []
    total.value = resp.total ?? 0
    // Auto-expand events that have failed deliveries so errors are immediately visible (有投递失败时默认展开明细)
    const autoExpand = new Set<string>()
    for (const ev of items.value) {
      if ((ev.deliveries ?? []).some((d) => d.status === DeliveryStatus.Failed)) {
        autoExpand.add(ev.id)
      }
    }
    expandedIds.value = autoExpand
  } catch (e) {
    if (seq !== reqSeq) return
    loadError.value = isApiError(e) ? e.message : String(e)
  } finally {
    if (seq === reqSeq) loading.value = false
  }
}

watch(
  () => [props.open, props.initialSiteId] as const,
  ([isOpen, nextSiteId]) => {
    if (!isOpen) {
      reqSeq++
      return
    }
    siteFilter.value = nextSiteId ?? ''
    kindFilter.value = AlertKind.All
    deliveryStatusFilter.value = DeliveryStatus.All
    page.value = 1
    void fetchAlerts()
  },
)

function handleFilterChange() {
  page.value = 1
  void fetchAlerts()
}

function goToPage(target: number) {
  const bounded = Math.min(Math.max(1, target), pagination.value.totalPages)
  if (bounded === page.value) return
  page.value = bounded
  void fetchAlerts()
}
</script>

<template>
  <BaseDialog
    :open="open"
    :title="t('monitor.alertsDialog.title')"
    :description="t('monitor.alertsDialog.desc')"
    width="lg"
    close-on-mask
    @close="emit('close')"
  >
    <div class="flex flex-col gap-4">
      <!-- Filter Bar -->
      <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-3">
        <select
          v-model="siteFilter"
          class="input rw-select min-h-10"
          :aria-label="t('monitor.alertsDialog.siteFilterAria')"
          @change="handleFilterChange"
        >
          <option value="">{{ t('monitor.alertsDialog.allSites') }}</option>
          <option v-for="s in sites" :key="s.id" :value="s.id">
            {{ s.remark ? `${s.host} (${s.remark})` : s.host }}
          </option>
        </select>

        <select
          v-model="kindFilter"
          class="input rw-select min-h-10"
          :aria-label="t('monitor.alertsDialog.kindFilterAria')"
          @change="handleFilterChange"
        >
          <option v-for="k in ALERT_KIND_FILTER_LIST" :key="k" :value="k">
            {{ alertKindLabel(k) }}
          </option>
        </select>

        <div class="flex items-center gap-2">
          <select
            v-model="deliveryStatusFilter"
            class="input rw-select min-h-10 min-w-0 flex-1"
            :aria-label="t('monitor.alertsDialog.deliveryFilterAria')"
            @change="handleFilterChange"
          >
            <option v-for="st in DELIVERY_STATUS_FILTER_LIST" :key="st" :value="st">
              {{ deliveryStatusLabel(st) }}
            </option>
          </select>
          <button
            type="button"
            class="icon-btn border border-line-strong bg-surface"
            :disabled="loading"
            :title="t('monitor.alertsDialog.refresh')"
            :aria-label="t('monitor.alertsDialog.refresh')"
            @click="fetchAlerts"
          >
            <RefreshCw class="size-4" :class="{ 'animate-spin': loading }" aria-hidden="true" />
          </button>
        </div>
      </div>

      <!-- Error Notice -->
      <div
        v-if="loadError"
        role="alert"
        class="flex flex-wrap items-center justify-between gap-2 rounded-row border border-danger-border bg-danger-soft px-3.5 py-2.5 text-sm text-danger-ink"
      >
        <span class="min-w-0 break-words">{{ loadError }}</span>
        <button type="button" class="btn btn-secondary btn-sm" @click="fetchAlerts">
          {{ t('monitor.alertsDialog.retry') }}
        </button>
      </div>

      <!-- Loading Shell -->
      <div
        v-else-if="loading && items.length === 0"
        class="rounded-row border border-line bg-surface-subtle px-4 py-10 text-center text-sm text-muted"
      >
        {{ t('common.loading') }}
      </div>

      <!-- Empty State -->
      <div
        v-else-if="items.length === 0"
        class="flex flex-col items-center gap-2 rounded-row border border-dashed border-line-strong bg-surface-subtle px-4 py-10 text-center"
      >
        <BellRing class="size-6 text-muted" aria-hidden="true" />
        <p class="text-base font-semibold text-ink">{{ t('monitor.alertsDialog.emptyTitle') }}</p>
        <p class="max-w-md text-sm text-muted">{{ t('monitor.alertsDialog.emptyDesc') }}</p>
      </div>

      <!-- Alert Event Cards -->
      <ul v-else class="flex flex-col gap-3" :class="{ 'opacity-60': loading }" role="list">
        <li
          v-for="ev in items"
          :key="ev.id"
          class="flex flex-col gap-2.5 rounded-row border border-line bg-surface p-3.5"
        >
          <!-- Row Top: Kind Badge + Site + Timestamp -->
          <div class="flex flex-wrap items-start justify-between gap-2">
            <div class="flex min-w-0 flex-wrap items-center gap-2">
              <span
                class="inline-flex min-h-6 shrink-0 items-center rounded-badge border px-2 text-sm font-semibold whitespace-nowrap"
                :class="alertKindTone(ev.kind)"
              >
                {{ alertKindLabel(ev.kind) }}
              </span>
              <span class="font-mono text-sm font-semibold break-all text-ink">{{ ev.site_host }}</span>
              <span
                v-if="ev.site_remark"
                class="inline-flex min-h-6 items-center rounded-badge border border-line bg-surface-subtle px-2 text-sm font-medium text-ink-secondary"
              >
                {{ ev.site_remark }}
              </span>
              <span v-if="ev.site_protocol" class="text-sm text-muted">
                {{ protocolLabel(ev.site_protocol) }}
              </span>
            </div>

            <span
              class="shrink-0 font-mono text-sm whitespace-nowrap text-muted tabular-nums"
              :title="formatRelativeTime(ev.triggered_at)"
            >
              {{ formatTime(ev.triggered_at) }}
            </span>
          </div>

          <!-- Row Middle: Group & Ratio Change Detail -->
          <div class="flex flex-wrap items-center gap-x-3 gap-y-1.5 text-sm">
            <span v-if="ev.group_name" class="font-semibold text-ink">{{ ev.group_name }}</span>

            <template v-if="ev.kind === AlertKind.RatioChanged || ev.kind === AlertKind.ThresholdExceeded">
              <span class="inline-flex items-center gap-1.5 font-mono tabular-nums">
                <span class="text-muted">{{ formatRatioMicros(ev.baseline_ratio_micros) }}</span>
                <ArrowRight class="size-3.5 shrink-0 text-muted" aria-hidden="true" />
                <span class="font-bold text-ink">{{ formatRatioMicros(ev.today_ratio_micros) }}</span>
              </span>
              <span
                v-if="ev.delta_bps !== 0"
                class="font-mono font-bold tabular-nums"
                :class="ev.delta_bps > 0 ? 'text-up-fg' : 'text-down-fg'"
              >
                {{ formatDeltaBps(ev.delta_bps, 'arrow') }}
              </span>
              <span
                v-else-if="ev.baseline_ratio_micros === 0 && ev.today_ratio_micros > 0"
                class="font-mono font-bold text-up-fg"
              >
                {{ t('monitor.alertsDialog.zeroToNonZero') }}
              </span>
              <span
                v-if="ev.threshold_ratio_micros > 0"
                class="inline-flex min-h-6 items-center rounded-badge border border-danger-border bg-danger-soft px-2 font-mono text-sm font-semibold text-danger-ink tabular-nums"
              >
                {{
                  t('monitor.alertsDialog.thresholdBadge', {
                    limit: formatRatioMicros(ev.threshold_ratio_micros),
                  })
                }}
              </span>
            </template>

            <template v-else-if="ev.kind === AlertKind.GroupRenamed">
              <span class="inline-flex flex-wrap items-center gap-1.5 text-ink-secondary">
                <span class="line-through opacity-75">{{ ev.previous_name || '-' }}</span>
                <ArrowRight class="size-3.5 shrink-0 text-muted" aria-hidden="true" />
                <span class="font-semibold text-ink">{{ ev.group_name }}</span>
              </span>
            </template>

            <template v-else-if="ev.kind === AlertKind.GroupMissing">
              <span class="text-ink-secondary">
                {{
                  t('monitor.alertsDialog.missingBaseline', {
                    ratio: formatRatioMicros(ev.baseline_ratio_micros),
                  })
                }}
              </span>
            </template>

            <template v-else-if="ev.kind === AlertKind.SiteError">
              <span class="text-danger-ink">{{ t('monitor.alertsDialog.siteErrorNote') }}</span>
            </template>
          </div>

          <!-- Row Bottom: Collapsible Channel Deliveries -->
          <div class="border-t border-line pt-2">
            <div v-if="(ev.deliveries ?? []).length === 0" class="text-sm text-muted">
              {{ t('monitor.alertsDialog.noDeliveries') }}
            </div>

            <template v-else>
              <button
                type="button"
                class="flex w-full cursor-pointer flex-wrap items-center justify-between gap-2 rounded-lg px-2 py-1 text-left text-sm transition-colors hover:bg-surface-hover focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
                :aria-expanded="isExpanded(ev.id)"
                @click="toggleDeliveries(ev.id)"
              >
                <span class="flex flex-wrap items-center gap-2 font-medium text-ink-secondary">
                  <span>
                    {{
                      t(
                        'monitor.alertsDialog.deliveriesToggle',
                        { count: ev.deliveries.length },
                        ev.deliveries.length,
                      )
                    }}
                  </span>
                  <span
                    v-if="summarizeDeliveries(ev.deliveries).sent > 0"
                    class="inline-flex min-h-6 items-center rounded-badge border border-success-border bg-success-soft px-2 text-sm font-semibold text-success-ink tabular-nums"
                  >
                    {{
                      t('monitor.alertsDialog.deliverySentCount', {
                        n: summarizeDeliveries(ev.deliveries).sent,
                      })
                    }}
                  </span>
                  <span
                    v-if="summarizeDeliveries(ev.deliveries).failed > 0"
                    class="inline-flex min-h-6 items-center rounded-badge border border-danger-border bg-danger-soft px-2 text-sm font-semibold text-danger-ink tabular-nums"
                  >
                    {{
                      t('monitor.alertsDialog.deliveryFailedCount', {
                        n: summarizeDeliveries(ev.deliveries).failed,
                      })
                    }}
                  </span>
                  <span
                    v-if="summarizeDeliveries(ev.deliveries).skipped > 0"
                    class="inline-flex min-h-6 items-center rounded-badge border border-warning-border bg-warning-soft px-2 text-sm font-semibold text-warning-ink tabular-nums"
                  >
                    {{
                      t('monitor.alertsDialog.deliverySkippedCount', {
                        n: summarizeDeliveries(ev.deliveries).skipped,
                      })
                    }}
                  </span>
                  <span
                    v-if="summarizeDeliveries(ev.deliveries).pending > 0"
                    class="inline-flex min-h-6 items-center rounded-badge border border-primary-border bg-primary-soft px-2 text-sm font-semibold text-primary-active tabular-nums"
                  >
                    {{
                      t('monitor.alertsDialog.deliveryPendingCount', {
                        n: summarizeDeliveries(ev.deliveries).pending,
                      })
                    }}
                  </span>
                </span>
                <ChevronUp v-if="isExpanded(ev.id)" class="size-4 shrink-0 text-muted" aria-hidden="true" />
                <ChevronDown v-else class="size-4 shrink-0 text-muted" aria-hidden="true" />
              </button>

              <ul v-if="isExpanded(ev.id)" class="mt-2 flex flex-col gap-1.5 pl-1" role="list">
                <li
                  v-for="d in ev.deliveries"
                  :key="d.id"
                  class="flex flex-col gap-1.5 rounded-lg border border-line bg-surface-subtle px-3 py-2 text-sm"
                >
                  <div class="flex flex-wrap items-center justify-between gap-2">
                    <div class="flex min-w-0 flex-wrap items-center gap-2">
                      <span
                        class="inline-flex min-h-6 shrink-0 items-center rounded-badge border px-2 text-sm font-semibold"
                        :class="channelKindTone(d.channel_kind)"
                      >
                        {{ channelKindLabel(d.channel_kind) }}
                      </span>
                      <span class="font-semibold text-ink">{{ d.channel_name || '-' }}</span>
                      <span
                        v-if="d.channel_deleted"
                        class="inline-flex min-h-6 items-center rounded-badge border border-neutral-border bg-neutral-soft px-2 text-sm text-muted"
                      >
                        {{ t('monitor.alertsDialog.channelDeletedBadge') }}
                      </span>
                    </div>

                    <div class="flex flex-wrap items-center gap-2">
                      <span
                        class="inline-flex min-h-6 items-center rounded-badge border px-2 text-sm font-semibold"
                        :class="deliveryStatusTone(d.status)"
                      >
                        {{ deliveryStatusLabel(d.status) }}
                      </span>
                      <span class="font-mono text-sm text-muted tabular-nums">
                        {{ t('monitor.alertsDialog.attemptsLabel', { n: d.attempts }) }}
                      </span>
                    </div>
                  </div>

                  <div class="flex flex-wrap items-center justify-between gap-2 text-sm text-muted">
                    <span class="truncate font-mono">{{ d.masked_target || '-' }}</span>
                    <span class="shrink-0 font-mono tabular-nums">
                      {{ formatTime(d.sent_at || d.created_at) }}
                    </span>
                  </div>

                  <p
                    v-if="d.last_error"
                    class="text-sm break-words"
                    :class="d.status === DeliveryStatus.Failed ? 'text-danger-ink' : 'text-warning-ink'"
                  >
                    {{ d.last_error }}
                  </p>
                </li>
              </ul>
            </template>
          </div>
        </li>
      </ul>

      <!-- Pagination -->
      <div
        v-if="total > 0"
        class="flex flex-wrap items-center justify-between gap-3 border-t border-line pt-3 text-sm text-muted"
      >
        <span class="tabular-nums">
          {{
            t('monitor.feed.pagerSummary', {
              start: pagination.start,
              end: pagination.end,
              total: pagination.total,
            })
          }}
        </span>
        <nav
          v-if="pagination.totalPages > 1"
          class="flex flex-wrap items-center gap-1.5"
          :aria-label="t('monitor.feed.pagerNavAria')"
        >
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="pagination.page <= 1 || loading"
            @click="goToPage(pagination.page - 1)"
          >
            {{ t('monitor.feed.pagerPrev') }}
          </button>
          <template v-for="(tok, idx) in pageTokens" :key="tok === 'ellipsis' ? `ae-${idx}` : `ap-${tok}`">
            <span v-if="tok === 'ellipsis'" class="px-1.5 text-muted" aria-hidden="true">…</span>
            <button
              v-else
              type="button"
              class="inline-flex min-h-9 min-w-9 cursor-pointer items-center justify-center rounded-lg border px-2 font-mono text-sm font-semibold tabular-nums transition-colors"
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
            class="btn btn-secondary btn-sm"
            :disabled="pagination.page >= pagination.totalPages || loading"
            @click="goToPage(pagination.page + 1)"
          >
            {{ t('monitor.feed.pagerNext') }}
          </button>
        </nav>
      </div>
    </div>

    <template #footer-left>
      <span class="text-sm text-muted">{{ t('monitor.alertsDialog.readonlyHint') }}</span>
    </template>
    <template #footer>
      <button type="button" class="btn btn-secondary" @click="emit('close')">
        {{ t('common.close') }}
      </button>
    </template>
  </BaseDialog>
</template>
