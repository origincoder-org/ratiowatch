import { describe, expect, it } from 'vitest'
import {
  MAX_RATIO_MICROS,
  extractHostDetails,
  formatRatioInputFromMicros,
  parseRatioInputToMicros,
} from './ratio'

describe('parseRatioInputToMicros', () => {
  it('treats empty or whitespace-only input as valid clear', () => {
    expect(parseRatioInputToMicros('')).toEqual({ valid: true, micros: null })
    expect(parseRatioInputToMicros('   \t  ')).toEqual({ valid: true, micros: null })
  })

  it.each([
    ['1', 1_000_000],
    ['1.2', 1_200_000],
    ['1.20', 1_200_000],
    [' 0.85 ', 850_000],
    ['0.000001', 1],
    ['001.250000', 1_250_000],
    ['12.345678', 12_345_678],
    ['10000', MAX_RATIO_MICROS],
    ['10000.000000', MAX_RATIO_MICROS],
    ['0.1', 100_000],
    ['0.2', 200_000],
    ['0.3', 300_000],
    ['1.15', 1_150_000],
  ])('parses valid decimal %s -> %d without float drift', (input, micros) => {
    expect(parseRatioInputToMicros(input)).toEqual({ valid: true, micros })
  })

  it.each([
    '0',
    '0.0',
    '0.000000',
    '-1',
    '-0.5',
    '+1.2',
    '1.',
    '.5',
    '1.2345678',
    '10000.000001',
    '10001',
    '9999999999999999999999',
    '1e2',
    '1.2×',
    '1.2x',
    'abc',
    '1 .2',
    '1,20',
  ])('rejects invalid or out-of-range input %s', (input) => {
    expect(parseRatioInputToMicros(input)).toEqual({ valid: false, micros: null })
  })
})

describe('formatRatioInputFromMicros', () => {
  it.each([
    [0, ''],
    [-100, ''],
    [Number.NaN, ''],
    [1_200_000, '1.20'],
    [1_255_000, '1.255'],
    [1, '0.000001'],
    [MAX_RATIO_MICROS, '10000.00'],
  ])('formats %s -> %s', (micros, want) => {
    expect(formatRatioInputFromMicros(micros)).toBe(want)
  })
})

describe('extractHostDetails', () => {
  it('extracts host from full URL and flags stripped parts', () => {
    expect(extractHostDetails('https://relay.example.com/keys')).toEqual({
      host: 'relay.example.com',
      stripped: true,
    })
    expect(extractHostDetails('https://relay.example.com:8443/dashboard?tab=1#top')).toEqual({
      host: 'relay.example.com:8443',
      stripped: true,
    })
    expect(extractHostDetails('relay.example.com/pricing')).toEqual({
      host: 'relay.example.com',
      stripped: true,
    })
    expect(extractHostDetails('relay.example.com')).toEqual({
      host: 'relay.example.com',
      stripped: false,
    })
    expect(extractHostDetails('')).toEqual({
      host: '',
      stripped: false,
    })
  })
})
