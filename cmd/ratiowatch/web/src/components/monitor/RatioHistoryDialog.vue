<script setup lang="ts">
import { RefreshCw } from 'lucide-vue-next'
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { isApiError } from '@/api/client'
import { getRatioHistory, type RatioHistoryResp, type RatioTrendPoint } from '@/api/ratios'
import BaseDialog from '@/components/ui/BaseDialog.vue'
import {
  GroupStatus,
  RatioDirection,
  type Protocol,
  directionPillTone,
  directionTextTone,
  formatDirectionDelta,
  groupStatusLabel,
  groupStatusTone,
  protocolLabel,
  protocolTone,
} from '@/config/monitor'
import { buildChartGeometry, findNearestPointIndex, type ChartDimensions } from '@/lib/chart'
import { formatMonthDay } from '@/lib/format'
import { formatRatioMicros } from '@/lib/ratio'
import { useToast } from '@/stores/toast'

export interface RatioHistoryTarget {
  site_id: string
  site_host: string
  protocol: Protocol
  group_key: string
  display_name: string
  previous_name?: string
  group_status?: GroupStatus
  alert_threshold_micros?: number
  threshold_exceeded?: boolean
}

const props = defineProps<{
  open: boolean
  target: RatioHistoryTarget | null
}>()

const emit = defineEmits<{
  close: []
}>()

const { t } = useI18n()
const toast = useToast()
const gradId = useId()

const DAY_OPTIONS = [7, 30, 90] as const
type DayWindow = (typeof DAY_OPTIONS)[number]

const CHART_DIMS: ChartDimensions = {
  width: 560,
  height: 180,
  padTop: 12,
  padBottom: 12,
  padLeft: 8,
  padRight: 8,
}

const days = ref<DayWindow>(30)
const lastLoadedDays = ref<DayWindow | null>(null)
const failedDays = ref<DayWindow | null>(null)
const history = ref<RatioHistoryResp | null>(null)
const loading = ref(false)
const errorMsg = ref('')
const activeIndex = ref(-1)
const plotRef = ref<HTMLElement | null>(null)

let reqSeq = 0

const points = computed<RatioTrendPoint[]>(() => history.value?.points ?? [])

const thresholdMicros = computed(
  () => history.value?.alert_threshold_micros ?? props.target?.alert_threshold_micros ?? 0,
)
const thresholdExceeded = computed(
  () => history.value?.threshold_exceeded ?? props.target?.threshold_exceeded ?? false,
)

const geometry = computed(() =>
  buildChartGeometry(
    points.value.map((p) => ({ value: p.ratio_micros, label: p.biz_date })),
    CHART_DIMS,
    thresholdMicros.value > 0 ? { thresholdValue: thresholdMicros.value } : undefined,
  ),
)

const hasExceededPoints = computed(
  () => thresholdMicros.value > 0 && points.value.some((p) => p.ratio_micros > thresholdMicros.value),
)

const activePointExceeded = computed(
  () =>
    thresholdMicros.value > 0 &&
    activePoint.value !== null &&
    activePoint.value.ratio_micros > thresholdMicros.value,
)

const activePoint = computed<RatioTrendPoint | null>(() => {
  const list = points.value
  if (list.length === 0) return null
  const idx = activeIndex.value >= 0 && activeIndex.value < list.length ? activeIndex.value : list.length - 1
  return list[idx] ?? null
})

const activePlotPoint = computed(() => {
  const list = geometry.value.points
  if (list.length === 0) return null
  const idx = activeIndex.value >= 0 && activeIndex.value < list.length ? activeIndex.value : list.length - 1
  return list[idx] ?? null
})

const resolvedActiveIndex = computed(() => {
  const len = points.value.length
  if (len === 0) return -1
  return activeIndex.value >= 0 && activeIndex.value < len ? activeIndex.value : len - 1
})

const displayHost = computed(() => history.value?.site_host ?? props.target?.site_host ?? '')
const displayGroup = computed(() => history.value?.display_name ?? props.target?.display_name ?? '')
const displayPrevName = computed(() => history.value?.previous_name ?? props.target?.previous_name ?? '')
const displayProtocol = computed(() => history.value?.protocol ?? props.target?.protocol ?? '')
const displayStatus = computed(
  () => history.value?.group_status ?? props.target?.group_status ?? GroupStatus.Active,
)

// Chart accent tracks period direction via CSS design tokens (曲线主色随区间涨跌语义切换，自动兼容暗色)
const chartToneClass = computed(() => {
  const dir = history.value?.period_direction ?? RatioDirection.Flat
  if (points.value.length <= 1) return 'text-primary'
  switch (dir) {
    case RatioDirection.Up:
      return 'text-up-fg'
    case RatioDirection.Down:
      return 'text-down-fg'
    default:
      return 'text-primary'
  }
})

const activeDotBgClass = computed(() => {
  if (activePointExceeded.value) return 'bg-danger'
  const dir = history.value?.period_direction ?? RatioDirection.Flat
  if (points.value.length <= 1) return 'bg-primary'
  switch (dir) {
    case RatioDirection.Up:
      return 'bg-up-fg'
    case RatioDirection.Down:
      return 'bg-down-fg'
    default:
      return 'bg-primary'
  }
})

const regularDotBgClass = computed(() => {
  const dir = history.value?.period_direction ?? RatioDirection.Flat
  if (points.value.length <= 1) return 'bg-primary'
  switch (dir) {
    case RatioDirection.Up:
      return 'bg-up-fg'
    case RatioDirection.Down:
      return 'bg-down-fg'
    default:
      return 'bg-primary'
  }
})

function isPointExceeded(value: number): boolean {
  return thresholdMicros.value > 0 && value > thresholdMicros.value
}

const xTickPoints = computed(() =>
  geometry.value.xTickIndices
    .map((idx) => geometry.value.points[idx])
    .filter((p): p is NonNullable<typeof p> => !!p),
)

const yGuidePercents = computed(() => {
  const topPct = (CHART_DIMS.padTop / CHART_DIMS.height) * 100
  const bottomPct = ((CHART_DIMS.height - CHART_DIMS.padBottom) / CHART_DIMS.height) * 100
  const midPct = (topPct + bottomPct) / 2
  return [topPct, midPct, bottomPct]
})

function pctX(x: number): string {
  return `${(x / CHART_DIMS.width) * 100}%`
}

function pctY(y: number): string {
  return `${(y / CHART_DIMS.height) * 100}%`
}

function dayOptionLabel(opt: DayWindow): string {
  if (opt === 7) return t('monitor.historyDialog.days7')
  if (opt === 90) return t('monitor.historyDialog.days90')
  return t('monitor.historyDialog.days30')
}

async function loadHistory(requestedDays: DayWindow = days.value) {
  const target = props.target
  if (!target) return

  const seq = ++reqSeq
  loading.value = true
  errorMsg.value = ''
  failedDays.value = null
  try {
    const resp = await getRatioHistory({
      site_id: target.site_id,
      group_key: target.group_key,
      days: requestedDays,
    })
    // Discard stale responses when toggling 7D/30D/90D or switching groups (丢弃过期响应防竞态)
    if (seq !== reqSeq) return
    history.value = resp
    lastLoadedDays.value = requestedDays
    days.value = requestedDays
    activeIndex.value = resp.points.length > 0 ? resp.points.length - 1 : -1
  } catch (e) {
    if (seq !== reqSeq) return
    errorMsg.value = isApiError(e) ? e.message : String(e)
    failedDays.value = requestedDays
    // Roll back highlighted day button to the last loaded window so button state matches rendered data
    // (切天数失败时将按钮选中态回滚至上一个成功窗口，避免高亮与展示区间不一致)
    if (history.value && lastLoadedDays.value !== null) {
      days.value = lastLoadedDays.value
    }
    toast.error(e)
  } finally {
    if (seq === reqSeq) loading.value = false
  }
}

watch(
  () => [props.open, props.target?.site_id, props.target?.group_key] as const,
  ([isOpen]) => {
    if (!isOpen || !props.target) {
      reqSeq++
      loading.value = false
      return
    }
    days.value = 30
    lastLoadedDays.value = null
    failedDays.value = null
    history.value = null
    errorMsg.value = ''
    activeIndex.value = -1
    void loadHistory(30)
  },
  { immediate: true },
)

function selectDays(next: DayWindow) {
  if (days.value === next && !failedDays.value) return
  days.value = next
  void loadHistory(next)
}

function retryLoad() {
  const targetDays = failedDays.value ?? days.value
  days.value = targetDays
  void loadHistory(targetDays)
}

function updateIndexFromClientX(clientX: number) {
  const el = plotRef.value
  if (!el || geometry.value.points.length === 0) return
  const rect = el.getBoundingClientRect()
  if (rect.width <= 0) return
  const relX = Math.min(Math.max(clientX - rect.left, 0), rect.width)
  const svgX = (relX / rect.width) * CHART_DIMS.width
  const idx = findNearestPointIndex(geometry.value.points, svgX)
  if (idx >= 0) activeIndex.value = idx
}

function onPointerMove(e: MouseEvent) {
  updateIndexFromClientX(e.clientX)
}

function onPlotClick(e: MouseEvent) {
  updateIndexFromClientX(e.clientX)
}

function onTouchUpdate(e: TouchEvent) {
  const touch = e.touches[0]
  if (touch) updateIndexFromClientX(touch.clientX)
}

function onChartKeydown(e: KeyboardEvent) {
  const len = points.value.length
  if (len === 0) return
  const cur = resolvedActiveIndex.value
  if (e.key === 'ArrowLeft') {
    e.preventDefault()
    activeIndex.value = Math.max(0, cur - 1)
  } else if (e.key === 'ArrowRight') {
    e.preventDefault()
    activeIndex.value = Math.min(len - 1, cur + 1)
  } else if (e.key === 'Home') {
    e.preventDefault()
    activeIndex.value = 0
  } else if (e.key === 'End') {
    e.preventDefault()
    activeIndex.value = len - 1
  }
}
</script>

<template>
  <BaseDialog
    :open="open && !!target"
    :title="t('monitor.historyDialog.title')"
    :description="t('monitor.historyDialog.desc')"
    width="lg"
    close-on-mask
    @close="emit('close')"
  >
    <div v-if="target" class="flex flex-col gap-3">
      <!-- Context Header + 7D / 30D / 90D Window Switch -->
      <div
        class="flex flex-wrap items-center justify-between gap-2.5 rounded-row border border-line bg-surface-subtle px-3.5 py-2"
      >
        <div class="flex min-w-0 flex-wrap items-center gap-2">
          <span
            class="inline-flex min-h-6 shrink-0 items-center rounded-md border px-2 font-mono text-sm font-semibold"
            :class="protocolTone(displayProtocol)"
          >
            {{ protocolLabel(displayProtocol) }}
          </span>
          <span class="font-mono text-base font-semibold break-all text-ink">{{ displayHost }}</span>
          <span
            class="inline-flex min-h-6 items-center rounded-badge border border-neutral-border bg-neutral-soft px-2.5 text-sm font-semibold text-ink-secondary"
          >
            {{ displayGroup }}
          </span>
          <span
            v-if="thresholdMicros > 0 && thresholdExceeded"
            class="inline-flex min-h-6 items-center rounded-badge border border-danger-border bg-danger-soft px-2 font-mono text-sm font-bold whitespace-nowrap text-danger-ink tabular-nums"
          >
            {{ t('monitor.feed.thresholdExceeded', { limit: formatRatioMicros(thresholdMicros) }) }}
          </span>
          <span
            v-else-if="thresholdMicros > 0"
            class="inline-flex min-h-6 items-center rounded-badge border border-line-strong bg-surface px-2 font-mono text-sm font-medium whitespace-nowrap text-ink-secondary tabular-nums"
          >
            {{ t('monitor.feed.thresholdCap', { limit: formatRatioMicros(thresholdMicros) }) }}
          </span>
          <span
            v-if="displayPrevName"
            class="inline-flex min-h-6 items-center rounded-md border border-dashed border-line-strong bg-surface px-2 text-sm text-muted"
          >
            {{ t('monitor.feed.prevName', { name: displayPrevName }) }}
          </span>
          <span
            v-if="displayStatus === GroupStatus.Missing"
            class="inline-flex min-h-6 items-center rounded-badge border px-2 text-sm font-semibold"
            :class="groupStatusTone(displayStatus)"
          >
            {{ groupStatusLabel(displayStatus) }}
          </span>
        </div>

        <div
          class="inline-flex shrink-0 items-center gap-1 rounded-full border border-line-strong bg-surface p-0.5"
          role="group"
          :aria-label="t('monitor.historyDialog.rangeAria')"
        >
          <button
            v-for="opt in DAY_OPTIONS"
            :key="opt"
            type="button"
            class="min-h-8 cursor-pointer rounded-full px-3 text-sm font-semibold whitespace-nowrap transition-colors focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
            :class="
              days === opt
                ? 'bg-primary text-primary-fg'
                : 'text-ink-secondary hover:bg-surface-hover hover:text-ink'
            "
            :aria-pressed="days === opt"
            @click="selectDays(opt)"
          >
            {{ dayOptionLabel(opt) }}
          </button>
        </div>
      </div>

      <!-- Loading State -->
      <div v-if="loading && !history" class="flex items-center justify-center gap-2 py-12 text-sm text-muted">
        <RefreshCw class="size-4 animate-spin text-primary" aria-hidden="true" />
        <span>{{ t('common.loading') }}</span>
      </div>

      <!-- Error State -->
      <div
        v-else-if="errorMsg && !history"
        class="flex flex-col items-center gap-3 rounded-card border border-danger-border bg-danger-soft px-4 py-8 text-center"
      >
        <p class="text-sm font-medium text-danger-ink">{{ errorMsg }}</p>
        <button type="button" class="btn btn-secondary btn-sm" @click="retryLoad">
          {{ t('monitor.historyDialog.retry') }}
        </button>
      </div>

      <!-- History Data -->
      <template v-else-if="history">
        <!-- Inline switch-window error alert with direct retry while keeping previous curve visible -->
        <div
          v-if="errorMsg"
          role="alert"
          class="flex flex-wrap items-center justify-between gap-2.5 rounded-row border border-danger-border bg-danger-soft px-3.5 py-2.5 text-sm text-danger-ink"
        >
          <span class="min-w-0 flex-1 font-medium">
            {{
              failedDays
                ? t('monitor.historyDialog.switchFailed', {
                    days: dayOptionLabel(failedDays),
                    error: errorMsg,
                  })
                : errorMsg
            }}
          </span>
          <button
            type="button"
            class="btn btn-secondary btn-sm shrink-0"
            :disabled="loading"
            @click="retryLoad"
          >
            {{ t('monitor.historyDialog.retry') }}
          </button>
        </div>

        <!-- 4 Summary KPI Cards (Desktop 4-col, Mobile 2x2) -->
        <div class="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
          <div class="flex flex-col gap-0.5 rounded-row border border-line bg-surface px-3 py-2">
            <span class="text-sm font-medium text-muted">{{ t('monitor.historyDialog.statLatest') }}</span>
            <span class="font-mono text-lg font-bold text-ink tabular-nums">
              {{ points.length > 0 ? formatRatioMicros(history.latest_ratio_micros) : '-' }}
            </span>
          </div>

          <div class="flex flex-col gap-0.5 rounded-row border border-line bg-surface px-3 py-2">
            <span class="text-sm font-medium text-muted">
              {{ t('monitor.historyDialog.statMin', { days: history.days }) }}
            </span>
            <span class="font-mono text-lg font-bold text-ink tabular-nums">
              {{ points.length > 0 ? formatRatioMicros(history.min_ratio_micros) : '-' }}
            </span>
          </div>

          <div class="flex flex-col gap-0.5 rounded-row border border-line bg-surface px-3 py-2">
            <span class="text-sm font-medium text-muted">
              {{ t('monitor.historyDialog.statMax', { days: history.days }) }}
            </span>
            <span class="font-mono text-lg font-bold text-ink tabular-nums">
              {{ points.length > 0 ? formatRatioMicros(history.max_ratio_micros) : '-' }}
            </span>
          </div>

          <div class="flex flex-col gap-0.5 rounded-row border border-line bg-surface px-3 py-2">
            <span class="text-sm font-medium text-muted">
              {{ t('monitor.historyDialog.statChange', { days: history.days }) }}
            </span>
            <span
              class="text-lg tabular-nums"
              :class="
                points.length > 0
                  ? directionTextTone(history.period_direction)
                  : 'font-mono font-bold text-muted'
              "
            >
              {{
                points.length > 0
                  ? formatDirectionDelta(history.period_delta_bps, history.period_direction)
                  : '-'
              }}
            </span>
          </div>
        </div>

        <!-- Empty History State -->
        <div
          v-if="points.length === 0"
          class="flex flex-col items-center gap-2 rounded-card border border-dashed border-line-strong bg-surface-subtle px-5 py-10 text-center"
        >
          <p class="text-base font-semibold text-ink">{{ t('monitor.historyDialog.emptyTitle') }}</p>
          <p class="max-w-md text-sm text-muted">{{ t('monitor.historyDialog.emptyDesc') }}</p>
        </div>

        <!-- Interactive SVG Trend Chart (All labels rendered in HTML >= 14px, zero <text> inside SVG) -->
        <div
          v-else
          class="flex flex-col gap-2.5 rounded-card border border-line bg-surface-subtle p-3 transition-opacity sm:p-3.5"
          :class="{ 'opacity-60': loading }"
        >
          <!-- Fixed Top Readout Bar (strictly >= 14px, wraps safely on 375px mobile) -->
          <div
            v-if="activePoint"
            class="flex flex-wrap items-center justify-between gap-2 border-b border-line pb-2 text-sm"
            aria-live="polite"
          >
            <div class="flex flex-wrap items-center gap-2.5">
              <span class="font-mono font-semibold text-ink tabular-nums">{{ activePoint.biz_date }}</span>
              <span
                class="font-mono text-base font-bold tabular-nums"
                :class="activePointExceeded ? 'text-danger-ink' : 'text-ink'"
              >
                {{ formatRatioMicros(activePoint.ratio_micros) }}
              </span>
              <span
                v-if="activePointExceeded"
                class="inline-flex min-h-6 items-center rounded-badge border border-danger-border bg-danger-soft px-2 font-mono text-sm font-bold whitespace-nowrap text-danger-ink tabular-nums"
              >
                {{ t('monitor.feed.thresholdExceeded', { limit: formatRatioMicros(thresholdMicros) }) }}
              </span>
            </div>
            <span
              v-if="resolvedActiveIndex === 0 && activePoint.direction === RatioDirection.Flat"
              class="inline-flex min-h-7 items-center rounded-full border border-neutral-border bg-neutral-soft px-2.5 text-sm font-semibold text-neutral-ink"
            >
              {{ t('monitor.historyDialog.firstRecord') }}
            </span>
            <span
              v-else
              class="inline-flex min-h-7 items-center rounded-full border px-2.5 text-sm font-bold whitespace-nowrap tabular-nums"
              :class="directionPillTone(activePoint.direction)"
            >
              {{ formatDirectionDelta(activePoint.delta_bps, activePoint.direction) }}
            </span>
          </div>

          <!-- Plot Grid: HTML Y-axis ticks (>= 14px, positioned via yGuidePercents to match dashed lines) + SVG curve -->
          <div class="flex items-start gap-2">
            <div
              class="relative h-40 w-16 shrink-0 font-mono text-sm text-muted tabular-nums select-none sm:h-44 sm:w-20"
              aria-hidden="true"
            >
              <span
                v-for="(tick, idx) in geometry.yTicks"
                :key="idx"
                class="absolute right-0 -translate-y-1/2 leading-none whitespace-nowrap"
                :style="{ top: `${yGuidePercents[idx] ?? 0}%` }"
              >
                {{ formatRatioMicros(tick) }}
              </span>
            </div>

            <div class="flex min-w-0 flex-1 flex-col">
              <div
                ref="plotRef"
                tabindex="0"
                role="img"
                :aria-label="
                  thresholdMicros > 0
                    ? t('monitor.historyDialog.chartAriaWithThreshold', {
                        group: displayGroup,
                        days: history.days,
                        limit: formatRatioMicros(thresholdMicros),
                      })
                    : t('monitor.historyDialog.chartAria', { group: displayGroup, days: history.days })
                "
                class="relative h-40 w-full cursor-crosshair rounded-lg bg-surface ring-1 ring-line focus-visible:ring-2 focus-visible:ring-primary focus-visible:outline-none sm:h-44"
                @mousemove="onPointerMove"
                @click="onPlotClick"
                @touchstart.passive="onTouchUpdate"
                @touchmove.passive="onTouchUpdate"
                @keydown="onChartKeydown"
              >
                <!-- Horizontal Dashed Guide Lines (pure CSS positioning matching SVG domain) -->
                <div
                  v-for="(pct, idx) in yGuidePercents"
                  :key="idx"
                  class="pointer-events-none absolute right-2 left-2 border-t border-dashed border-line"
                  :style="{ top: `${pct}%` }"
                  aria-hidden="true"
                />

                <!-- Pure SVG Area + Line (non-scaling-stroke keeps 2px crisp across viewports; zero <text>) -->
                <svg
                  :viewBox="`0 0 ${CHART_DIMS.width} ${CHART_DIMS.height}`"
                  preserveAspectRatio="none"
                  fill="none"
                  class="block size-full"
                  :class="chartToneClass"
                  aria-hidden="true"
                >
                  <defs>
                    <linearGradient :id="gradId" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stop-color="currentColor" stop-opacity="0.2" />
                      <stop offset="100%" stop-color="currentColor" stop-opacity="0.01" />
                    </linearGradient>
                  </defs>

                  <path :d="geometry.areaPath" :fill="`url(#${gradId})`" />
                  <line
                    v-if="geometry.thresholdY !== null"
                    :x1="CHART_DIMS.padLeft"
                    :y1="geometry.thresholdY"
                    :x2="CHART_DIMS.width - CHART_DIMS.padRight"
                    :y2="geometry.thresholdY"
                    class="text-danger"
                    stroke="currentColor"
                    stroke-width="2"
                    stroke-dasharray="6 4"
                    vector-effect="non-scaling-stroke"
                  />
                  <path
                    :d="geometry.linePath"
                    stroke="currentColor"
                    stroke-width="2.2"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    vector-effect="non-scaling-stroke"
                    :stroke-dasharray="points.length === 1 ? '4 4' : undefined"
                    :stroke-opacity="points.length === 1 ? 0.5 : 1"
                  />
                </svg>

                <!-- Upper Cap Reference Line Label (strictly >= 14px HTML pill, auto-flips near top edge) -->
                <span
                  v-if="geometry.thresholdY !== null && thresholdMicros > 0"
                  class="pointer-events-none absolute right-2 inline-flex min-h-6 items-center rounded-badge border border-danger-border bg-danger-soft px-2 font-mono text-sm font-semibold whitespace-nowrap text-danger-ink tabular-nums"
                  :class="
                    geometry.thresholdY < CHART_DIMS.height * 0.28
                      ? 'translate-y-1.5'
                      : '-mt-1 -translate-y-full'
                  "
                  :style="{ top: pctY(geometry.thresholdY) }"
                  aria-hidden="true"
                >
                  {{
                    t('monitor.historyDialog.thresholdLineLabel', {
                      limit: formatRatioMicros(thresholdMicros),
                    })
                  }}
                </span>

                <!-- Over-threshold highlighted points (always visible across all 30 days) -->
                <template v-for="pt in geometry.points" :key="`pt-${pt.index}`">
                  <span
                    v-if="isPointExceeded(pt.value) && pt.index !== resolvedActiveIndex"
                    class="pointer-events-none absolute size-2.5 -translate-x-1/2 -translate-y-1/2 rounded-full border border-surface bg-danger ring-2 ring-danger/25"
                    :style="{ left: pctX(pt.x), top: pctY(pt.y) }"
                    aria-hidden="true"
                  />
                  <span
                    v-else-if="
                      geometry.points.length <= 14 &&
                      !isPointExceeded(pt.value) &&
                      pt.index !== resolvedActiveIndex
                    "
                    class="pointer-events-none absolute size-2 -translate-x-1/2 -translate-y-1/2 rounded-full border border-surface opacity-70 transition-opacity"
                    :class="regularDotBgClass"
                    :style="{ left: pctX(pt.x), top: pctY(pt.y) }"
                    aria-hidden="true"
                  />
                </template>

                <!-- Active Vertical Reference Line + Highlighted Circular Point -->
                <template v-if="activePlotPoint">
                  <span
                    class="pointer-events-none absolute top-2 bottom-2 -translate-x-1/2 border-l border-dashed border-primary-border"
                    :style="{ left: pctX(activePlotPoint.x) }"
                    aria-hidden="true"
                  />
                  <span
                    class="pointer-events-none absolute size-3.5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-surface shadow-sm"
                    :class="activeDotBgClass"
                    :style="{ left: pctX(activePlotPoint.x), top: pctY(activePlotPoint.y) }"
                    aria-hidden="true"
                  />
                </template>
              </div>

              <!-- HTML X-Axis Date Labels (strictly >= 14px) -->
              <div
                class="mt-1.5 flex items-center font-mono text-sm text-muted tabular-nums select-none"
                :class="xTickPoints.length === 1 ? 'justify-center' : 'justify-between'"
                aria-hidden="true"
              >
                <span v-for="tp in xTickPoints" :key="tp.index">
                  {{ formatMonthDay(tp.label) }}
                </span>
              </div>
            </div>
          </div>

          <!-- Threshold Reference Legend -->
          <div
            v-if="thresholdMicros > 0"
            class="flex flex-wrap items-center gap-x-4 gap-y-1.5 border-t border-line pt-2 text-sm text-muted"
          >
            <span class="inline-flex items-center gap-2">
              <span class="w-5 border-t-2 border-dashed border-danger" aria-hidden="true" />
              <span>
                {{ t('monitor.historyDialog.thresholdLegend') }}
                <strong class="font-mono font-semibold text-danger-ink tabular-nums">
                  ({{ formatRatioMicros(thresholdMicros) }})
                </strong>
              </span>
            </span>
            <span v-if="hasExceededPoints" class="inline-flex items-center gap-1.5">
              <span class="size-2.5 rounded-full bg-danger ring-2 ring-danger/25" aria-hidden="true" />
              <span>{{ t('monitor.historyDialog.exceededPointLegend') }}</span>
            </span>
          </div>

          <!-- Single-day calm note -->
          <p
            v-if="points.length === 1"
            class="rounded-control border border-primary-border bg-primary-tint px-3 py-1.5 text-sm text-ink-secondary"
          >
            {{ t('monitor.historyDialog.singleDayNote') }}
          </p>
        </div>
      </template>
    </div>

    <template #footer-left>
      <span v-if="history && history.start_date && history.end_date" class="text-sm text-muted tabular-nums">
        {{
          t(
            'monitor.historyDialog.footerRange',
            {
              start: history.start_date,
              end: history.end_date,
              count: points.length,
            },
            points.length,
          )
        }}
      </span>
    </template>

    <template #footer>
      <button type="button" class="btn btn-primary" @click="emit('close')">
        {{ t('common.close') }}
      </button>
    </template>
  </BaseDialog>
</template>
