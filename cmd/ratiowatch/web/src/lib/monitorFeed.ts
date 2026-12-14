import { SiteStatus } from '@/config/monitor'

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
