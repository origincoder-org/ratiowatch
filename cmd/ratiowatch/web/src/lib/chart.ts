import { RatioDirection } from '@/config/monitor'

// Pure geometry utilities for SVG sparklines and 30-day ratio trend charts.
// All data values are integer ratio_micros; only final SVG viewport coordinates are rounded decimals.
// (纯 SVG 迷你曲线与 30 天波动图几何计算；数据值保持整数微倍率，仅最终视图坐标取两位小数)

export interface ChartInputPoint {
  value: number // Integer ratio_micros (整数微倍率)
  label: string // Date label YYYY-MM-DD (业务日标签)
}

export interface ChartPlotPoint {
  index: number
  x: number
  y: number
  value: number
  label: string
}

export interface ChartDimensions {
  width: number
  height: number
  padTop: number
  padBottom: number
  padLeft: number
  padRight: number
}

export interface ChartOptions {
  thresholdValue?: number // Optional positive upper threshold in integer ratio_micros (可选上限阈值微倍率)
}

export interface ChartGeometry extends ChartDimensions {
  minValue: number
  maxValue: number
  domainMin: number
  domainMax: number
  isFlat: boolean
  points: ChartPlotPoint[]
  linePath: string
  areaPath: string
  yTicks: number[]
  xTickIndices: number[]
  thresholdY: number | null
}

const roundCoord = (n: number): number => Math.round(n * 100) / 100

// Compute domain, plotted coordinates, SVG line/area paths, axis ticks, and optional threshold reference line Y
// (计算坐标归一化、路径、刻度与可选上限阈值参考线纵坐标)
export function buildChartGeometry(
  input: readonly ChartInputPoint[],
  dims: ChartDimensions,
  options?: ChartOptions,
): ChartGeometry {
  const { width, height, padTop, padBottom, padLeft, padRight } = dims
  const plotW = Math.max(width - padLeft - padRight, 1)
  const plotH = Math.max(height - padTop - padBottom, 1)
  const baseY = roundCoord(height - padBottom)
  const threshold =
    options?.thresholdValue !== undefined &&
    Number.isFinite(options.thresholdValue) &&
    options.thresholdValue > 0
      ? Math.trunc(options.thresholdValue)
      : null

  if (input.length === 0) {
    return {
      ...dims,
      minValue: 0,
      maxValue: 0,
      domainMin: 0,
      domainMax: 0,
      isFlat: true,
      points: [],
      linePath: '',
      areaPath: '',
      yTicks: [],
      xTickIndices: [],
      thresholdY: null,
    }
  }

  let minValue = input[0]!.value
  let maxValue = input[0]!.value
  for (let i = 1; i < input.length; i++) {
    const v = input[i]!.value
    if (v < minValue) minValue = v
    if (v > maxValue) maxValue = v
  }

  const isFlat = input.length === 1 || minValue === maxValue
  const rangeMin = threshold !== null ? Math.min(minValue, threshold) : minValue
  const rangeMax = threshold !== null ? Math.max(maxValue, threshold) : maxValue

  // Determine vertical domain with gentle headroom so lines and thresholds never touch the border (预留上下呼吸边距)
  let domainMin: number
  let domainMax: number
  if (rangeMin === rangeMax) {
    if (rangeMin > 0) {
      const margin = Math.max(Math.trunc(rangeMin / 10), 10_000)
      domainMin = Math.max(0, rangeMin - margin)
      domainMax = rangeMin + margin
    } else if (rangeMin === 0) {
      domainMin = 0
      domainMax = 100_000
    } else {
      const margin = Math.max(Math.trunc(Math.abs(rangeMin) / 10), 10_000)
      domainMin = rangeMin - margin
      domainMax = rangeMin + margin
    }
  } else {
    const span = rangeMax - rangeMin
    const margin = Math.max(Math.trunc(span / 10), 1)
    domainMin = rangeMin >= 0 ? Math.max(0, rangeMin - margin) : rangeMin - margin
    domainMax = rangeMax + margin
  }

  const domainSpan = Math.max(domainMax - domainMin, 1)
  const mapY = (val: number): number => {
    if (rangeMin === rangeMax && rangeMin > 0) {
      return roundCoord(padTop + plotH / 2)
    }
    const ratio = (val - domainMin) / domainSpan
    return roundCoord(padTop + plotH * (1 - ratio))
  }

  const points: ChartPlotPoint[] = input.map((pt, index) => {
    const x =
      input.length === 1
        ? roundCoord(padLeft + plotW / 2)
        : roundCoord(padLeft + (plotW * index) / (input.length - 1))
    return {
      index,
      x,
      y: mapY(pt.value),
      value: pt.value,
      label: pt.label,
    }
  })

  let linePath: string
  let areaPath: string
  if (points.length === 1) {
    // Draw a soft horizontal reference line across the chart for a single snapshot (单点时绘制水平基线)
    const y = points[0]!.y
    const xStart = roundCoord(padLeft)
    const xEnd = roundCoord(width - padRight)
    linePath = `M ${xStart} ${y} L ${xEnd} ${y}`
    areaPath = `M ${xStart} ${y} L ${xEnd} ${y} L ${xEnd} ${baseY} L ${xStart} ${baseY} Z`
  } else {
    linePath = points.map((p, i) => `${i === 0 ? 'M' : 'L'} ${p.x} ${p.y}`).join(' ')
    const first = points[0]!
    const last = points[points.length - 1]!
    areaPath = `${linePath} L ${last.x} ${baseY} L ${first.x} ${baseY} Z`
  }

  const midTick = Math.trunc((domainMax + domainMin) / 2)
  const yTicks = [domainMax, midTick, domainMin]

  let xTickIndices: number[]
  if (points.length === 1) {
    xTickIndices = [0]
  } else if (points.length === 2) {
    xTickIndices = [0, 1]
  } else {
    xTickIndices = [0, Math.floor((points.length - 1) / 2), points.length - 1]
  }

  return {
    ...dims,
    minValue,
    maxValue,
    domainMin,
    domainMax,
    isFlat,
    points,
    linePath,
    areaPath,
    yTicks,
    xTickIndices,
    thresholdY: threshold !== null ? mapY(threshold) : null,
  }
}

// Find the closest plotted point index for hover/click/touch interaction (按横向坐标定位最近的数据点)
export function findNearestPointIndex(points: readonly ChartPlotPoint[], svgX: number): number {
  if (points.length === 0) return -1
  let bestIdx = 0
  let bestDist = Math.abs(points[0]!.x - svgX)
  for (let i = 1; i < points.length; i++) {
    const dist = Math.abs(points[i]!.x - svgX)
    if (dist < bestDist) {
      bestDist = dist
      bestIdx = i
    }
  }
  return bestIdx
}

// Infer net period direction from ordered trend points (按首尾点推导区间净涨跌方向)
export function inferTrendDirection(points: readonly { ratio_micros: number }[]): RatioDirection {
  if (points.length < 2) return RatioDirection.Flat
  const first = points[0]!.ratio_micros
  const last = points[points.length - 1]!.ratio_micros
  if (last > first) return RatioDirection.Up
  if (last < first) return RatioDirection.Down
  return RatioDirection.Flat
}
