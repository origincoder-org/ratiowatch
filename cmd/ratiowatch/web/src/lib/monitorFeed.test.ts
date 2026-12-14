import { describe, expect, it } from 'vitest'
import { GroupStatus, RatioDirection, RatioFilter, RatioSortBy, SiteStatus, SortDir } from '@/config/monitor'
import {
  DEFAULT_PAGE_SIZE,
  PAGE_SIZE_OPTIONS,
  buildPageTokens,
  computeGlobalKpi,
  computePaginationMeta,
  defaultSortDirFor,
  nextSortState,
  selectErrorSites,
  transitionErrorOnlyView,
  transitionKpiRatioFilter,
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

  it('cycles table header sort states cleanly between initial dir, opposite dir, and default', () => {
    expect(defaultSortDirFor(RatioSortBy.Site)).toBe(SortDir.Asc)
    expect(defaultSortDirFor(RatioSortBy.Group)).toBe(SortDir.Asc)
    expect(defaultSortDirFor(RatioSortBy.DeltaBps)).toBe(SortDir.Desc)
    expect(defaultSortDirFor(RatioSortBy.TodayRatio)).toBe(SortDir.Desc)
    expect(defaultSortDirFor(RatioSortBy.UpdatedAt)).toBe(SortDir.Desc)

    const s1 = nextSortState({ sortBy: RatioSortBy.Default, sortDir: SortDir.Desc }, RatioSortBy.DeltaBps)
    expect(s1).toEqual({ sortBy: RatioSortBy.DeltaBps, sortDir: SortDir.Desc })
    const s2 = nextSortState(s1, RatioSortBy.DeltaBps)
    expect(s2).toEqual({ sortBy: RatioSortBy.DeltaBps, sortDir: SortDir.Asc })
    const s3 = nextSortState(s2, RatioSortBy.DeltaBps)
    expect(s3).toEqual({ sortBy: RatioSortBy.Default, sortDir: SortDir.Desc })

    const s4 = nextSortState(s1, RatioSortBy.Site)
    expect(s4).toEqual({ sortBy: RatioSortBy.Site, sortDir: SortDir.Asc })
  })

  it('aggregates global KPI counts including exceeded, missing, and error sites', () => {
    const kpi = computeGlobalKpi([
      {
        status: SiteStatus.Active,
        followed_groups: [
          { status: GroupStatus.Active, direction: RatioDirection.Up, threshold_exceeded: true },
          { status: GroupStatus.Active, direction: RatioDirection.Down, threshold_exceeded: false },
          { status: GroupStatus.Active, direction: RatioDirection.Flat, threshold_exceeded: true },
          { status: GroupStatus.Missing, direction: RatioDirection.Flat, threshold_exceeded: false },
        ],
      },
      {
        status: SiteStatus.Error,
        followed_groups: [
          { status: GroupStatus.Active, direction: RatioDirection.Flat, threshold_exceeded: false },
        ],
      },
    ])
    expect(kpi).toEqual({
      totalGroups: 5,
      changed: 4,
      up: 1,
      down: 1,
      exceeded: 2,
      missing: 1,
      exceededOrMissing: 3,
      errorSites: 1,
    })
  })

  it('reloads ratios and resets page when clearing a selected site via error-only view', () => {
    const enteringFromSite = transitionErrorOnlyView(
      {
        selectedSiteId: 'site-1',
        selectedFilter: RatioFilter.Changed,
        currentPage: 3,
        errorOnlyView: false,
      },
      true,
    )
    expect(enteringFromSite).toEqual({
      next: {
        selectedSiteId: null,
        selectedFilter: RatioFilter.Changed,
        currentPage: 1,
        errorOnlyView: true,
      },
      shouldReloadRatios: true,
    })

    // Toggling off when already on all-sites does not trigger redundant reload (全站态退出异常站无需重复拉取)
    const exitingAllSites = transitionErrorOnlyView(enteringFromSite.next, false)
    expect(exitingAllSites).toEqual({
      next: {
        selectedSiteId: null,
        selectedFilter: RatioFilter.Changed,
        currentPage: 1,
        errorOnlyView: false,
      },
      shouldReloadRatios: false,
    })

    // KPI error toggle explicitly clearing a selected site reloads even when toggling off
    const kpiToggleClearingSite = transitionErrorOnlyView(
      {
        selectedSiteId: 'site-2',
        selectedFilter: RatioFilter.All,
        currentPage: 2,
        errorOnlyView: true,
      },
      false,
      true,
    )
    expect(kpiToggleClearingSite.next.selectedSiteId).toBeNull()
    expect(kpiToggleClearingSite.next.currentPage).toBe(1)
    expect(kpiToggleClearingSite.shouldReloadRatios).toBe(true)
  })

  it('reloads ratios when clicking the same KPI filter from page > 1', () => {
    const sameFilterPage2 = transitionKpiRatioFilter(
      {
        selectedSiteId: null,
        selectedFilter: RatioFilter.Changed,
        currentPage: 2,
        errorOnlyView: false,
      },
      RatioFilter.Changed,
    )
    expect(sameFilterPage2).toEqual({
      next: {
        selectedSiteId: null,
        selectedFilter: RatioFilter.Changed,
        currentPage: 1,
        errorOnlyView: false,
      },
      shouldReloadRatios: true,
    })

    const sameFilterPage1 = transitionKpiRatioFilter(sameFilterPage2.next, RatioFilter.Changed)
    expect(sameFilterPage1.shouldReloadRatios).toBe(false)
  })
})
