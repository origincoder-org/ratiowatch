import { describe, expect, it } from 'vitest'
import { SiteStatus } from '@/config/monitor'
import {
  DEFAULT_PAGE_SIZE,
  PAGE_SIZE_OPTIONS,
  buildPageTokens,
  computePaginationMeta,
  selectErrorSites,
} from './monitorFeed'

describe('monitorFeed helpers', () => {
  it('enforces minimum page size of 20 with 20 / 50 / 100 options', () => {
    expect(DEFAULT_PAGE_SIZE).toBe(20)
    expect(PAGE_SIZE_OPTIONS).toEqual([20, 50, 100])
  })

  it('computes pagination bounds and clamps out-of-range pages', () => {
    // Page sizes below 20 are clamped up to 20 (低于 20 的页大小自动兜底到 20)
    expect(computePaginationMeta(45, 1, 8)).toEqual({
      page: 1,
      pageSize: 20,
      total: 45,
      totalPages: 3,
      start: 1,
      end: 20,
    })

    expect(computePaginationMeta(45, 99, 20)).toEqual({
      page: 3,
      pageSize: 20,
      total: 45,
      totalPages: 3,
      start: 41,
      end: 45,
    })

    expect(computePaginationMeta(0, 2, 20)).toEqual({
      page: 1,
      pageSize: 20,
      total: 0,
      totalPages: 1,
      start: 0,
      end: 0,
    })
  })

  it('builds compact page tokens with ellipses', () => {
    expect(buildPageTokens(1, 1)).toEqual([1])
    expect(buildPageTokens(3, 5)).toEqual([1, 2, 3, 4, 5])
    expect(buildPageTokens(1, 10)).toEqual([1, 2, 'ellipsis', 10])
    expect(buildPageTokens(5, 10)).toEqual([1, 'ellipsis', 4, 5, 6, 'ellipsis', 10])
    expect(buildPageTokens(10, 10)).toEqual([1, 'ellipsis', 9, 10])
  })

  it('filters error sites and orders by fail_streak descending then host ascending', () => {
    const sites = [
      { id: '1', host: 'ok.example.com', status: SiteStatus.Active, fail_streak: 0 },
      { id: '2', host: 'zeta.example.com', status: SiteStatus.Error, fail_streak: 2 },
      { id: '3', host: 'alpha.example.com', status: SiteStatus.Error, fail_streak: 5 },
      { id: '4', host: 'beta.example.com', status: SiteStatus.Error, fail_streak: 2 },
    ]
    expect(selectErrorSites(sites).map((s) => s.id)).toEqual(['3', '4', '2'])
    expect(selectErrorSites([sites[0]!])).toEqual([])
  })
})
