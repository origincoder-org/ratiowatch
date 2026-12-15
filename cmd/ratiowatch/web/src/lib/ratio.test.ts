import { describe, expect, it } from 'vitest'
import {
  extractSiteMonogram,
  formatDeltaBps,
  formatPercentInputFromBps,
  formatRatioMicros,
  normalizeHostInput,
  parsePercentInputToBps,
} from './ratio'

describe('formatRatioMicros', () => {
  it.each([
    [1_000_000, '1.00×'],
    [850_000, '0.85×'],
    [75_000, '0.075×'],
    [10_000, '0.01×'],
    [2_500, '0.0025×'],
    [1, '0.000001×'],
    [0, '0.00×'],
    [1_500_000, '1.50×'],
    [1_350_000, '1.35×'],
    [10_000_000, '10.00×'],
    [12_345_000, '12.345×'],
    [-250_000, '-0.25×'],
    [Number.NaN, '-'],
  ])('%s -> %s', (micros, want) => {
    expect(formatRatioMicros(micros)).toBe(want)
  })
})

describe('formatDeltaBps', () => {
  it.each([
    [1760, '+17.6%', '▲ 17.6%'],
    [-2500, '-25%', '▼ 25%'],
    [0, '0%', '0%'],
    [100, '+1%', '▲ 1%'],
    [125, '+1.25%', '▲ 1.25%'],
    [-5, '-0.05%', '▼ 0.05%'],
    [50, '+0.5%', '▲ 0.5%'],
    [1580, '+15.8%', '▲ 15.8%'],
    [1000, '+10%', '▲ 10%'],
    [10000, '+100%', '▲ 100%'],
    [Number.POSITIVE_INFINITY, '-', '-'],
  ])('%s -> sign=%s, arrow=%s', (bps, wantSign, wantArrow) => {
    expect(formatDeltaBps(bps)).toBe(wantSign)
    expect(formatDeltaBps(bps, 'arrow')).toBe(wantArrow)
  })
})

describe('host helpers', () => {
  it.each([
    ['https://Relay.Example.IO/api/pricing?foo=1', 'relay.example.io'],
    ['  http://api.site.cc:8443/v1  ', 'api.site.cc:8443'],
    ['one.zhizhu.ai', 'one.zhizhu.ai'],
    ['', ''],
  ])('normalizeHostInput(%s) -> %s', (input, want) => {
    expect(normalizeHostInput(input)).toBe(want)
  })

  it.each([
    ['relay.moongate.io', 'M'],
    ['api.pixelhub.cc', 'P'],
    ['one.zhizhu.ai', 'Z'],
    ['example.com', 'E'],
    ['', 'R'],
  ])('extractSiteMonogram(%s) -> %s', (host, want) => {
    expect(extractSiteMonogram(host)).toBe(want)
  })
})

describe('min_delta_bps percent helpers', () => {
  it.each([
    ['', { valid: true, bps: 0 }],
    ['  ', { valid: true, bps: 0 }],
    ['0', { valid: true, bps: 0 }],
    ['0.00', { valid: true, bps: 0 }],
    ['5', { valid: true, bps: 500 }],
    ['0.5', { valid: true, bps: 50 }],
    ['12.34', { valid: true, bps: 1234 }],
    ['1000', { valid: true, bps: 100_000 }],
    ['1000.00', { valid: true, bps: 100_000 }],
    ['1000.01', { valid: false, bps: 0 }],
    ['-5', { valid: false, bps: 0 }],
    ['1.234', { valid: false, bps: 0 }],
    ['abc', { valid: false, bps: 0 }],
  ])('parsePercentInputToBps(%s) -> %o', (input, want) => {
    expect(parsePercentInputToBps(input)).toEqual(want)
  })

  it.each([
    [0, ''],
    [-100, ''],
    [Number.NaN, ''],
    [500, '5'],
    [50, '0.5'],
    [125, '1.25'],
    [100_000, '1000'],
  ])('formatPercentInputFromBps(%s) -> %s', (bps, want) => {
    expect(formatPercentInputFromBps(bps)).toBe(want)
  })
})
