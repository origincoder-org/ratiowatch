import { GroupStatus, RatioDirection, RatioFilter, RatioSortBy, SiteStatus, SortDir } from '@/config/monitor'

// Supported server-backed page sizes for the ratio comparison table; minimum is 20
// (倍率对比表统一分页档位，与全系统默认 20 条/页对齐)
export const PAGE_SIZE_OPTIONS = [20, 50, 100] as const
export type PageSize = (typeof PAGE_SIZE_OPTIONS)[number]
export const DEFAULT_PAGE_SIZE: PageSize = 20

export interface PaginationMeta {
  page: number
  pageSize: number
  total: number
  totalPages: number
  start: number
  end: number
}

export type PageToken = number | 'ellipsis'

// Compute 1-based display bounds and total page count from server pagination fields
// (根据服务端返回的 total/page/page_size 计算页数与展示起止序号)
export function computePaginationMeta(total: number, page: number, pageSize: number): PaginationMeta {
  const safeTotal = Number.isFinite(total) && total > 0 ? Math.trunc(total) : 0
  const safeSize =
    Number.isFinite(pageSize) && pageSize >= DEFAULT_PAGE_SIZE ? Math.trunc(pageSize) : DEFAULT_PAGE_SIZE
  const totalPages = Math.max(1, Math.ceil(safeTotal / safeSize))
  const safePage = Number.isFinite(page) ? Math.min(Math.max(1, Math.trunc(page)), totalPages) : 1
  if (safeTotal === 0) {
    return {
      page: 1,
      pageSize: safeSize,
      total: 0,
      totalPages: 1,
      start: 0,
      end: 0,
    }
  }
  const start = (safePage - 1) * safeSize + 1
  const end = Math.min(safeTotal, safePage * safeSize)
  return {
    page: safePage,
    pageSize: safeSize,
    total: safeTotal,
    totalPages,
    start,
    end,
  }
}

// Build compact page button tokens with ellipses for large page counts (生成带省略号的紧凑页码序列)
export function buildPageTokens(currentPage: number, totalPages: number): PageToken[] {
  const total = Math.max(1, Math.trunc(totalPages))
  if (total <= 7) {
    return Array.from({ length: total }, (_, i) => i + 1)
  }
  const cur = Math.min(Math.max(1, Math.trunc(currentPage)), total)
  const tokens: PageToken[] = [1]
  const windowStart = Math.max(2, cur - 1)
  const windowEnd = Math.min(total - 1, cur + 1)

  if (windowStart > 2) tokens.push('ellipsis')
  for (let p = windowStart; p <= windowEnd; p++) {
    tokens.push(p)
  }
  if (windowEnd < total - 1) tokens.push('ellipsis')
  tokens.push(total)
  return tokens
}

export interface ErrorSiteLike {
  status: SiteStatus
  fail_streak: number
  host: string
}

// Extract sites currently in error state, ordered by highest consecutive failure streak first
// (筛选采集异常站点，按连续失败次数降序、域名升序排列，优先暴露持续失联站点)
export function selectErrorSites<T extends ErrorSiteLike>(sites: readonly T[]): T[] {
  return sites
    .filter((site) => site.status === SiteStatus.Error)
    .slice()
    .sort((a, b) => b.fail_streak - a.fail_streak || a.host.localeCompare(b.host))
}

export interface SortState {
  sortBy: RatioSortBy
  sortDir: SortDir
}

// Default initial direction per sortable column: text columns ascend first, numeric/time columns descend first
// (各排序列首次点击默认方向：文本列优先升序，数值与时间列优先降序)
export function defaultSortDirFor(column: RatioSortBy): SortDir {
  if (column === RatioSortBy.Site || column === RatioSortBy.Group) {
    return SortDir.Asc
  }
  return SortDir.Desc
}

// Cycle sort state on table header click: initial dir -> opposite dir -> default priority order
// (表头点击循环切换排序态：默认方向 → 反向 → 恢复默认优先级)
export function nextSortState(current: SortState, clicked: RatioSortBy): SortState {
  if (clicked === RatioSortBy.Default) {
    return { sortBy: RatioSortBy.Default, sortDir: SortDir.Desc }
  }
  const initialDir = defaultSortDirFor(clicked)
  if (current.sortBy !== clicked) {
    return { sortBy: clicked, sortDir: initialDir }
  }
  if (current.sortDir === initialDir) {
    return { sortBy: clicked, sortDir: initialDir === SortDir.Asc ? SortDir.Desc : SortDir.Asc }
  }
  return { sortBy: RatioSortBy.Default, sortDir: SortDir.Desc }
}

export interface KpiGroupLike {
  status: GroupStatus
  direction: RatioDirection
  threshold_exceeded: boolean
}

export interface KpiSiteLike {
  status: SiteStatus
  followed_groups: readonly KpiGroupLike[]
}

export interface GlobalKpiSummary {
  totalGroups: number
  changed: number
  up: number
  down: number
  exceeded: number
  missing: number
  exceededOrMissing: number
  errorSites: number
}

// Aggregate global KPI metrics across all watched sites independently of active table filters
// (跨全站汇总顶部 KPI 指标，不受表格筛选或搜索词影响)
export function computeGlobalKpi(sites: readonly KpiSiteLike[]): GlobalKpiSummary {
  let totalGroups = 0
  let changed = 0
  let up = 0
  let down = 0
  let exceeded = 0
  let missing = 0
  let exceededOrMissing = 0
  let errorSites = 0

  for (const site of sites) {
    if (site.status === SiteStatus.Error) errorSites++
    for (const g of site.followed_groups) {
      totalGroups++
      const isMissing = g.status === GroupStatus.Missing
      if (isMissing) {
        missing++
        changed++
      } else {
        if (g.threshold_exceeded) exceeded++
        if (g.direction === RatioDirection.Up) {
          up++
          changed++
        } else if (g.direction === RatioDirection.Down) {
          down++
          changed++
        } else if (g.threshold_exceeded) {
          changed++
        }
      }

      if (isMissing || g.threshold_exceeded) {
        exceededOrMissing++
      }
    }
  }

  return { totalGroups, changed, up, down, exceeded, missing, exceededOrMissing, errorSites }
}

export interface WorkspaceFeedState {
  selectedSiteId: string | null
  selectedFilter: RatioFilter
  currentPage: number
  errorOnlyView: boolean
}

export interface WorkspaceFeedTransition {
  next: WorkspaceFeedState
  shouldReloadRatios: boolean
}

// Transition for entering/exiting the Error Sites view (filter pill or KPI card).
// Whenever an active single-site selection is cleared, reset page to 1 and reload ratios so returning never displays stale single-site rows.
// (切入/退出异常站视图的状态迁移：清空单站筛选时同步复位页码并重拉倍率，防止回切倍率表残留单站旧数据)
export function transitionErrorOnlyView(
  state: WorkspaceFeedState,
  enabled: boolean,
  clearSelectedSite = enabled,
): WorkspaceFeedTransition {
  const hadSelectedSite = state.selectedSiteId !== null
  if (clearSelectedSite && hadSelectedSite) {
    return {
      next: {
        ...state,
        errorOnlyView: enabled,
        selectedSiteId: null,
        currentPage: 1,
      },
      shouldReloadRatios: true,
    }
  }
  return {
    next: {
      ...state,
      errorOnlyView: enabled,
    },
    shouldReloadRatios: false,
  }
}

// Transition for clicking any global ratio KPI card (All / Changed / Exceeded / Missing).
// Clears single-site filter, exits error-only view, resets page to 1, and triggers a reload whenever site, filter, or page changed.
// (点击顶部全局倍率 KPI 卡片的状态迁移：清空单站、退出异常站并复位第 1 页；站点、筛选或页码任一变化均触发重拉)
export function transitionKpiRatioFilter(
  state: WorkspaceFeedState,
  targetFilter: RatioFilter,
): WorkspaceFeedTransition {
  const siteChanged = state.selectedSiteId !== null
  const filterChanged = state.selectedFilter !== targetFilter
  const pageChanged = state.currentPage !== 1
  return {
    next: {
      selectedSiteId: null,
      selectedFilter: targetFilter,
      currentPage: 1,
      errorOnlyView: false,
    },
    shouldReloadRatios: siteChanged || filterChanged || pageChanged,
  }
}
