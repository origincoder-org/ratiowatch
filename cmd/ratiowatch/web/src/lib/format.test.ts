import { describe, expect, it } from 'vitest'
import { formatClockTime, formatDate, formatMonthDay, formatTime } from './format'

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
})
