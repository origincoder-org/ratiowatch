<script setup lang="ts">
import { Activity, RefreshCw } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { isApiError } from '@/api/client'
import {
  listFollowProbes,
  type FollowedSiteItem,
  type ProbeLogItem,
  type ProbeSuccessFilter,
} from '@/api/follows'
import BaseDialog from '@/components/ui/BaseDialog.vue'
import { probeTriggerLabel } from '@/config/monitor'
import { formatRelativeTime, formatTime } from '@/lib/format'
import { DEFAULT_PAGE_SIZE, buildPageTokens, computePaginationMeta } from '@/lib/monitorFeed'

const props = defineProps<{
  open: boolean
  site: FollowedSiteItem | null
}>()

const emit = defineEmits<{
  close: []
}>()

const { t } = useI18n()

const SUCCESS_FILTERS: readonly ProbeSuccessFilter[] = ['all', 'true', 'false']

const successFilter = ref<ProbeSuccessFilter>('all')
const page = ref(1)
const pageSize = DEFAULT_PAGE_SIZE

const items = ref<ProbeLogItem[]>([])
const total = ref(0)
const resolvedHost = ref('')
const resolvedRemark = ref('')
const loading = ref(false)
const loadError = ref('')

let reqSeq = 0

const pagination = computed(() => computePaginationMeta(total.value, page.value, pageSize))
const pageTokens = computed(() => buildPageTokens(pagination.value.page, pagination.value.totalPages))
const displayHost = computed(() => resolvedHost.value || props.site?.host || '')
const displayRemark = computed(() => resolvedRemark.value || props.site?.remark || '')

function filterLabel(f: ProbeSuccessFilter): string {
  if (f === 'true') return t('monitor.probesDialog.filterSuccess')
  if (f === 'false') return t('monitor.probesDialog.filterFailed')
  return t('monitor.probesDialog.filterAll')
}

async function fetchProbes() {
  const siteId = props.site?.id
  if (!siteId) return
  const seq = ++reqSeq
  loading.value = true
  loadError.value = ''
  try {
    const resp = await listFollowProbes(siteId, {
      success: successFilter.value,
      page: page.value,
      page_size: pageSize,
    })
    if (seq !== reqSeq) return
    resolvedHost.value = resp.site_host || props.site?.host || ''
    resolvedRemark.value = resp.site_remark || ''
    items.value = resp.items ?? []
    total.value = resp.total ?? 0
  } catch (e) {
    if (seq !== reqSeq) return
    loadError.value = isApiError(e) ? e.message : String(e)
  } finally {
    if (seq === reqSeq) loading.value = false
  }
}

watch(
  () => [props.open, props.site?.id] as const,
  ([isOpen, siteId]) => {
    if (!isOpen || !siteId) {
      reqSeq++
      return
    }
    successFilter.value = 'all'
    page.value = 1
    resolvedHost.value = props.site?.host ?? ''
    resolvedRemark.value = props.site?.remark ?? ''
    void fetchProbes()
  },
)

function selectFilter(next: ProbeSuccessFilter) {
  if (successFilter.value === next) return
  successFilter.value = next
  page.value = 1
  void fetchProbes()
}

function goToPage(target: number) {
  const bounded = Math.min(Math.max(1, target), pagination.value.totalPages)
  if (bounded === page.value) return
  page.value = bounded
  void fetchProbes()
}
</script>

<template>
  <BaseDialog
    :open="open && !!site"
    :title="t('monitor.probesDialog.title')"
    :description="
      displayRemark
        ? t('monitor.probesDialog.descWithRemark', { host: displayHost, remark: displayRemark })
        : t('monitor.probesDialog.desc', { host: displayHost })
    "
    width="lg"
    close-on-mask
    @close="emit('close')"
  >
    <div class="flex flex-col gap-4">
      <!-- Filter Pills & Refresh -->
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div
          class="flex flex-wrap items-center gap-1.5"
          role="group"
          :aria-label="t('monitor.probesDialog.filterAria')"
        >
          <button
            v-for="f in SUCCESS_FILTERS"
            :key="f"
            type="button"
            class="inline-flex min-h-9 cursor-pointer items-center rounded-full border px-3.5 text-sm font-semibold transition-colors focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
            :class="
              successFilter === f
                ? 'border-primary bg-primary-soft text-primary-active'
                : 'border-line-strong bg-surface text-ink-secondary hover:bg-surface-hover hover:text-ink'
            "
            :aria-pressed="successFilter === f"
            @click="selectFilter(f)"
          >
            {{ filterLabel(f) }}
          </button>
        </div>

        <button type="button" class="btn btn-secondary btn-sm" :disabled="loading" @click="fetchProbes">
          <RefreshCw class="size-4" :class="{ 'animate-spin': loading }" aria-hidden="true" />
          <span>{{ t('monitor.probesDialog.refresh') }}</span>
        </button>
      </div>

      <!-- Error Notice -->
      <div
        v-if="loadError"
        role="alert"
        class="flex flex-wrap items-center justify-between gap-2 rounded-row border border-danger-border bg-danger-soft px-3.5 py-2.5 text-sm text-danger-ink"
      >
        <span class="min-w-0 break-words">{{ loadError }}</span>
        <button type="button" class="btn btn-secondary btn-sm" @click="fetchProbes">
          {{ t('monitor.probesDialog.retry') }}
        </button>
      </div>

      <!-- Loading -->
      <div
        v-else-if="loading && items.length === 0"
        class="rounded-row border border-line bg-surface-subtle px-4 py-10 text-center text-sm text-muted"
      >
        {{ t('common.loading') }}
      </div>

      <!-- Empty -->
      <div
        v-else-if="items.length === 0"
        class="flex flex-col items-center gap-2 rounded-row border border-dashed border-line-strong bg-surface-subtle px-4 py-10 text-center"
      >
        <Activity class="size-6 text-muted" aria-hidden="true" />
        <p class="text-base font-semibold text-ink">{{ t('monitor.probesDialog.emptyTitle') }}</p>
        <p class="max-w-md text-sm text-muted">{{ t('monitor.probesDialog.emptyDesc') }}</p>
      </div>

      <template v-else>
        <!-- Desktop Table (>= 640px) -->
        <div
          class="hidden overflow-x-auto rounded-row border border-line sm:block"
          :class="{ 'opacity-60': loading }"
          tabindex="0"
          role="region"
          :aria-label="t('monitor.probesDialog.title')"
        >
          <table class="w-full border-collapse text-sm">
            <thead>
              <tr class="border-b border-line bg-surface-subtle text-left text-muted">
                <th scope="col" class="px-3 py-2.5 font-semibold whitespace-nowrap">
                  {{ t('monitor.probesDialog.colTime') }}
                </th>
                <th scope="col" class="px-3 py-2.5 font-semibold whitespace-nowrap">
                  {{ t('monitor.probesDialog.colSource') }}
                </th>
                <th scope="col" class="px-3 py-2.5 font-semibold whitespace-nowrap">
                  {{ t('monitor.probesDialog.colResult') }}
                </th>
                <th scope="col" class="px-3 py-2.5 font-semibold whitespace-nowrap">
                  {{ t('monitor.probesDialog.colHttp') }}
                </th>
                <th scope="col" class="px-3 py-2.5 text-right font-semibold whitespace-nowrap">
                  {{ t('monitor.probesDialog.colGroups') }}
                </th>
                <th scope="col" class="px-3 py-2.5 text-right font-semibold whitespace-nowrap">
                  {{ t('monitor.probesDialog.colDuration') }}
                </th>
              </tr>
            </thead>
            <tbody class="divide-y divide-line">
              <tr v-for="log in items" :key="log.id" class="bg-surface hover:bg-surface-subtle">
                <td class="px-3 py-2.5 align-top">
                  <div class="font-mono whitespace-nowrap text-ink tabular-nums">
                    {{ formatTime(log.created_at) }}
                  </div>
                  <div v-if="log.error_message" class="mt-1 text-sm break-words text-danger-ink">
                    {{ log.error_message }}
                  </div>
                </td>
                <td class="px-3 py-2.5 align-top whitespace-nowrap text-ink-secondary">
                  {{ probeTriggerLabel(log.trigger_source) }}
                </td>
                <td class="px-3 py-2.5 align-top whitespace-nowrap">
                  <span
                    class="inline-flex min-h-6 items-center rounded-badge border px-2 text-sm font-semibold"
                    :class="
                      log.success
                        ? 'border-success-border bg-success-soft text-success-ink'
                        : 'border-danger-border bg-danger-soft text-danger-ink'
                    "
                  >
                    {{
                      log.success
                        ? t('monitor.probesDialog.statusSuccess')
                        : t('monitor.probesDialog.statusFailed')
                    }}
                  </span>
                </td>
                <td class="px-3 py-2.5 align-top font-mono whitespace-nowrap text-ink-secondary tabular-nums">
                  {{ log.http_status > 0 ? log.http_status : '—' }}
                </td>
                <td
                  class="px-3 py-2.5 text-right align-top font-mono whitespace-nowrap text-ink tabular-nums"
                >
                  {{ log.group_count }}
                </td>
                <td
                  class="px-3 py-2.5 text-right align-top font-mono whitespace-nowrap text-ink-secondary tabular-nums"
                >
                  {{ t('monitor.probesDialog.durationMs', { ms: log.duration_ms }) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- Mobile Stacked Cards (< 640px) -->
        <ul class="flex flex-col gap-2.5 sm:hidden" :class="{ 'opacity-60': loading }" role="list">
          <li
            v-for="log in items"
            :key="`m:${log.id}`"
            class="flex flex-col gap-2 rounded-row border border-line bg-surface p-3 text-sm"
          >
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span
                class="inline-flex min-h-6 items-center rounded-badge border px-2 text-sm font-semibold"
                :class="
                  log.success
                    ? 'border-success-border bg-success-soft text-success-ink'
                    : 'border-danger-border bg-danger-soft text-danger-ink'
                "
              >
                {{
                  log.success
                    ? t('monitor.probesDialog.statusSuccess')
                    : t('monitor.probesDialog.statusFailed')
                }}
              </span>
              <span
                class="font-mono text-sm text-muted tabular-nums"
                :title="formatRelativeTime(log.created_at)"
              >
                {{ formatTime(log.created_at) }}
              </span>
            </div>

            <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-ink-secondary tabular-nums">
              <span>{{ probeTriggerLabel(log.trigger_source) }}</span>
              <span class="font-mono">HTTP {{ log.http_status > 0 ? log.http_status : '—' }}</span>
              <span>{{ t('monitor.probesDialog.groupsShort', { n: log.group_count }) }}</span>
              <span class="font-mono">{{
                t('monitor.probesDialog.durationMs', { ms: log.duration_ms })
              }}</span>
            </div>

            <p v-if="log.error_message" class="text-sm break-words text-danger-ink">
              {{ log.error_message }}
            </p>
          </li>
        </ul>
      </template>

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
          <template v-for="(tok, idx) in pageTokens" :key="tok === 'ellipsis' ? `pe-${idx}` : `pp-${tok}`">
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
      <span class="text-sm text-muted">{{ t('monitor.probesDialog.readonlyHint') }}</span>
    </template>
    <template #footer>
      <button type="button" class="btn btn-secondary" @click="emit('close')">
        {{ t('common.close') }}
      </button>
    </template>
  </BaseDialog>
</template>
