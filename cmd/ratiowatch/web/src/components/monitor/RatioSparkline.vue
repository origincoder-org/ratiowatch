<script setup lang="ts">
import { computed, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import type { RatioTrendPoint } from '@/api/ratios'
import { RatioDirection } from '@/config/monitor'
import { buildChartGeometry, inferTrendDirection, type ChartDimensions } from '@/lib/chart'

const props = defineProps<{
  points: readonly RatioTrendPoint[]
  direction?: RatioDirection
  thresholdMicros?: number
  label: string
  compact?: boolean
}>()

const emit = defineEmits<{
  click: []
}>()

const { t } = useI18n()
const gradId = useId()

const SPARK_DIMS: ChartDimensions = {
  width: 88,
  height: 28,
  padTop: 4,
  padBottom: 4,
  padLeft: 3,
  padRight: 3,
}

const effectiveDirection = computed<RatioDirection>(
  () => props.direction ?? inferTrendDirection(props.points),
)

const geometry = computed(() =>
  buildChartGeometry(
    props.points.map((p) => ({ value: p.ratio_micros, label: p.biz_date })),
    SPARK_DIMS,
    props.thresholdMicros && props.thresholdMicros > 0
      ? { thresholdValue: props.thresholdMicros }
      : undefined,
  ),
)

// Color the SVG via currentColor using design tokens so light & dark themes stay consistent (通过令牌着色自动适配亮暗主题)
const toneClass = computed(() => {
  if (props.points.length === 0) return 'text-muted'
  if (props.points.length === 1) return 'text-primary'
  switch (effectiveDirection.value) {
    case RatioDirection.Up:
      return 'text-up-fg'
    case RatioDirection.Down:
      return 'text-down-fg'
    default:
      return 'text-primary'
  }
})

const lastPoint = computed(() =>
  geometry.value.points.length > 0 ? geometry.value.points[geometry.value.points.length - 1] : null,
)
</script>

<template>
  <button
    type="button"
    class="group inline-flex min-h-9 shrink-0 cursor-pointer items-center justify-center gap-2 rounded-control border text-sm font-medium text-ink-secondary transition-colors hover:border-primary-border hover:bg-primary-tint hover:text-primary-active focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
    :class="
      compact ? 'border-transparent bg-transparent px-1 py-1' : 'border-line bg-surface-subtle px-2.5 py-1'
    "
    :aria-label="label"
    :title="label"
    @click="emit('click')"
  >
    <svg
      :width="SPARK_DIMS.width"
      :height="SPARK_DIMS.height"
      :viewBox="`0 0 ${SPARK_DIMS.width} ${SPARK_DIMS.height}`"
      fill="none"
      class="shrink-0 overflow-visible"
      :class="toneClass"
      aria-hidden="true"
    >
      <defs>
        <linearGradient :id="gradId" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="currentColor" stop-opacity="0.22" />
          <stop offset="100%" stop-color="currentColor" stop-opacity="0.01" />
        </linearGradient>
      </defs>

      <!-- Optional threshold reference dashed line -->
      <line
        v-if="geometry.thresholdY !== null"
        :x1="SPARK_DIMS.padLeft"
        :y1="geometry.thresholdY"
        :x2="SPARK_DIMS.width - SPARK_DIMS.padRight"
        :y2="geometry.thresholdY"
        class="text-danger"
        stroke="currentColor"
        stroke-opacity="0.75"
        stroke-width="1.2"
        stroke-dasharray="3 2.5"
      />

      <!-- Empty state: calm dashed baseline -->
      <line
        v-if="geometry.points.length === 0"
        :x1="SPARK_DIMS.padLeft"
        :y1="SPARK_DIMS.height / 2"
        :x2="SPARK_DIMS.width - SPARK_DIMS.padRight"
        :y2="SPARK_DIMS.height / 2"
        stroke="currentColor"
        stroke-opacity="0.45"
        stroke-width="1.5"
        stroke-dasharray="3 3"
        stroke-linecap="round"
      />

      <!-- Single snapshot: soft horizontal guide + center dot -->
      <template v-else-if="geometry.points.length === 1 && lastPoint">
        <path
          :d="geometry.linePath"
          stroke="currentColor"
          stroke-opacity="0.35"
          stroke-width="1.5"
          stroke-dasharray="3 3"
          stroke-linecap="round"
        />
        <circle :cx="lastPoint.x" :cy="lastPoint.y" r="3" fill="currentColor" />
      </template>

      <!-- Multi-point curve: soft gradient area + stroke + endpoint dot -->
      <template v-else-if="lastPoint">
        <path :d="geometry.areaPath" :fill="`url(#${gradId})`" />
        <path
          :d="geometry.linePath"
          stroke="currentColor"
          stroke-width="1.75"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
        <circle :cx="lastPoint.x" :cy="lastPoint.y" r="2.5" fill="currentColor" />
      </template>
    </svg>

    <span v-if="!compact" class="whitespace-nowrap">{{ t('monitor.feed.sparklineShort') }}</span>
  </button>
</template>
