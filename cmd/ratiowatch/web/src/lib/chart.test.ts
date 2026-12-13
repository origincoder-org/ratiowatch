import { describe, expect, it } from 'vitest'
import { RatioDirection } from '@/config/monitor'
import { buildChartGeometry, findNearestPointIndex, inferTrendDirection, type ChartDimensions } from './chart'

const DIMS: ChartDimensions = {
  width: 560,
  height: 180,
  padTop: 12,
  padBottom: 12,
  padLeft: 8,
  padRight: 8,
}

describe('buildChartGeometry', () => {
  it('handles empty array cleanly', () => {
    const g = buildChartGeometry([], DIMS)
    expect(g.points).toEqual([])
    expect(g.linePath).toBe('')
    expect(g.areaPath).toBe('')
    expect(g.yTicks).toEqual([])
    expect(g.xTickIndices).toEqual([])
    expect(g.isFlat).toBe(true)
  })

  it('centers single point with horizontal baseline', () => {
    const g = buildChartGeometry([{ value: 1_000_000, label: '2026-12-11' }], DIMS)
    expect(g.isFlat).toBe(true)
    expect(g.points).toHaveLength(1)
    expect(g.points[0]!.x).toBe(280)
    expect(g.points[0]!.y).toBe(90)
    expect(g.linePath).toBe('M 8 90 L 552 90')
    expect(g.areaPath).toContain('Z')
    expect(g.yTicks).toEqual([1_100_000, 1_000_000, 900_000])
    expect(g.xTickIndices).toEqual([0])
  })

  it('keeps flat multi-point line centered horizontally across plot width', () => {
    const g = buildChartGeometry(
      [
        { value: 850_000, label: '2026-12-09' },
        { value: 850_000, label: '2026-12-10' },
        { value: 850_000, label: '2026-12-11' },
      ],
      DIMS,
    )
    expect(g.isFlat).toBe(true)
    expect(g.points.map((p) => p.x)).toEqual([8, 280, 552])
    expect(g.points.map((p) => p.y)).toEqual([90, 90, 90])
    expect(g.xTickIndices).toEqual([0, 1, 2])
  })

  it('handles all-zero flat series without negative domain', () => {
    const g = buildChartGeometry(
      [
        { value: 0, label: '2026-12-10' },
        { value: 0, label: '2026-12-11' },
      ],
      DIMS,
    )
    expect(g.domainMin).toBe(0)
    expect(g.domainMax).toBe(100_000)
    expect(g.points[0]!.y).toBe(168)
    expect(g.xTickIndices).toEqual([0, 1])
  })

  it('normalizes multi-point fluctuating series and builds closed area path', () => {
    const g = buildChartGeometry(
      [
        { value: 800_000, label: '2026-12-01' },
        { value: 1_000_000, label: '2026-12-05' },
        { value: 900_000, label: '2026-12-08' },
        { value: 1_200_000, label: '2026-12-11' },
      ],
      DIMS,
    )
    expect(g.isFlat).toBe(false)
    expect(g.minValue).toBe(800_000)
    expect(g.maxValue).toBe(1_200_000)
    expect(g.domainMin).toBe(760_000)
    expect(g.domainMax).toBe(1_240_000)
    // Higher ratio must sit higher (smaller y coordinate) (更高倍率对应更小的 y 坐标)
    expect(g.points[3]!.y).toBeLessThan(g.points[1]!.y)
    expect(g.points[1]!.y).toBeLessThan(g.points[2]!.y)
    expect(g.points[2]!.y).toBeLessThan(g.points[0]!.y)
    expect(g.linePath.startsWith('M 8 ')).toBe(true)
    expect(g.areaPath.endsWith('L 8 168 Z')).toBe(true)
    expect(g.yTicks).toEqual([1_240_000, 1_000_000, 760_000])
    expect(g.xTickIndices).toEqual([0, 1, 3])
    expect(g.thresholdY).toBeNull()
  })

  it('includes threshold value in Y domain and places threshold line above flat lower points', () => {
    const g = buildChartGeometry(
      [
        { value: 1_000_000, label: '2026-12-10' },
        { value: 1_000_000, label: '2026-12-11' },
      ],
      DIMS,
      { thresholdValue: 1_200_000 },
    )
    expect(g.domainMax).toBeGreaterThan(1_200_000)
    expect(g.domainMin).toBeLessThan(1_000_000)
    expect(g.thresholdY).not.toBeNull()
    expect(g.thresholdY!).toBeLessThan(g.points[0]!.y)
    expect(g.thresholdY!).toBeGreaterThanOrEqual(DIMS.padTop)
  })

  it('positions threshold line between normal and exceeded data points', () => {
    const g = buildChartGeometry(
      [
        { value: 1_000_000, label: '2026-12-09' },
        { value: 1_500_000, label: '2026-12-11' },
      ],
      DIMS,
      { thresholdValue: 1_200_000 },
    )
    expect(g.thresholdY).not.toBeNull()
    expect(g.points[1]!.y).toBeLessThan(g.thresholdY!)
    expect(g.thresholdY!).toBeLessThan(g.points[0]!.y)
  })
})

describe('findNearestPointIndex', () => {
  it('returns -1 for empty list and nearest index for plotted points', () => {
    expect(findNearestPointIndex([], 100)).toBe(-1)
    const g = buildChartGeometry(
      [
        { value: 800_000, label: '2026-12-09' },
        { value: 900_000, label: '2026-12-10' },
        { value: 1_000_000, label: '2026-12-11' },
      ],
      DIMS,
    )
    expect(findNearestPointIndex(g.points, 0)).toBe(0)
    expect(findNearestPointIndex(g.points, 250)).toBe(1)
    expect(findNearestPointIndex(g.points, 500)).toBe(2)
  })
})

describe('inferTrendDirection', () => {
  it('infers up, down, and flat from ordered points', () => {
    expect(inferTrendDirection([])).toBe(RatioDirection.Flat)
    expect(inferTrendDirection([{ ratio_micros: 1_000_000 }])).toBe(RatioDirection.Flat)
    expect(inferTrendDirection([{ ratio_micros: 800_000 }, { ratio_micros: 1_000_000 }])).toBe(
      RatioDirection.Up,
    )
    expect(inferTrendDirection([{ ratio_micros: 1_000_000 }, { ratio_micros: 750_000 }])).toBe(
      RatioDirection.Down,
    )
    expect(inferTrendDirection([{ ratio_micros: 1_000_000 }, { ratio_micros: 1_000_000 }])).toBe(
      RatioDirection.Flat,
    )
  })
})
