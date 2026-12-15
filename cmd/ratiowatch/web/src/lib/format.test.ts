import { describe, expect, it } from 'vitest'
import {
  computeRelativeTimeParts,
  formatClockTime,
  formatDate,
  formatMonthDay,
  formatTime,
  summarizeUserAgent,
  utf8ByteLength,
} from './format'

describe('format', () => {
  it.each([
    [0, '-', '-', '-'],
    [1759289985, '2025-10-01 11:39:45', '2025-10-01', '11:39'],
    [1759247999, '2025-09-30 23:59:59', '2025-09-30', '23:59'], // Beijing day boundary (北京时间日界)
    [1759248000, '2025-10-01 00:00:00', '2025-10-01', '00:00'],
  ])('%s', (sec, time, date, clock) => {
    expect(formatTime(sec)).toBe(time)
    expect(formatDate(sec)).toBe(date)
    expect(formatClockTime(sec)).toBe(clock)
  })

  it.each([
    ['2026-12-11', '12-11'],
    ['2026-01-05', '01-05'],
    ['', '-'],
    ['invalid', 'invalid'],
  ])('formatMonthDay(%s) -> %s', (input, want) => {
    expect(formatMonthDay(input)).toBe(want)
  })

  it('computes relative time buckets deterministically', () => {
    const now = 1_760_000_000
    expect(computeRelativeTimeParts(0, now)).toEqual({ kind: 'none', value: 0 })
    expect(computeRelativeTimeParts(now - 15, now)).toEqual({ kind: 'justNow', value: 0 })
    expect(computeRelativeTimeParts(now - 300, now)).toEqual({ kind: 'minutes', value: 5 })
    expect(computeRelativeTimeParts(now - 7200, now)).toEqual({ kind: 'hours', value: 2 })
    expect(computeRelativeTimeParts(now - 172_800, now)).toEqual({ kind: 'days', value: 2 })
  })

  it('measures UTF-8 byte lengths accurately for passwords', () => {
    expect(utf8ByteLength('abc12345')).toBe(8)
    expect(utf8ByteLength('密码1234')).toBe(10)
  })

  it('summarizes common browser and CLI User-Agent strings', () => {
    expect(
      summarizeUserAgent(
        'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 Chrome/134.0.0.0 Safari/537.36',
      ),
    ).toBe('Chrome · macOS')
    expect(
      summarizeUserAgent(
        'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Version/18.0 Mobile Safari/604.1',
      ),
    ).toBe('Safari · iOS')
    expect(summarizeUserAgent('curl/8.7.1')).toBe('curl')
    expect(summarizeUserAgent('')).toBe('-')
  })
})
