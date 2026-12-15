import type {
  GroupStatus,
  Protocol,
  RatioDirection,
  RatioFilter,
  RatioSortBy,
  SortDir,
} from '@/config/monitor'
import { api } from './client'
import type { PreviewGroupItem } from './sites'

export interface RatioTrendPoint {
  biz_date: string // 北京时间业务日（YYYY-MM-DD）
  ratio_micros: number // 当日最终微倍率整数（1.00× = 1_000_000）
  delta_bps: number // 相对前一记录点的涨跌幅万分比
  direction: RatioDirection // 相对前一记录点的涨跌方向（up / down / flat）
}

export interface TodayRatioCounts {
  changed: number // 今日有涨跌变化、超上限与缺失态的分组总数
  up: number // 今日上涨的分组数
  down: number // 今日下跌的分组数
  all: number // 全部关注分组数
  exceeded: number // 超过设定上限的活跃分组数
  missing: number // 缺失态关注分组数
}

export interface TodayRatioItem {
  site_id: string // 所属关注站点 ID
  site_host: string // 所属站点域名
  site_remark: string // 所属站点备注名
  site_muted: boolean // 所属站点是否已静音
  protocol: Protocol // 站点协议（sub2api / newapi）
  ratio_path: string // 生效倍率接口路径
  is_custom_path: boolean // 是否自定义路径
  group_id: string // 关注分组记录 ID
  group_key: string // 分组唯一键
  display_name: string // 当前分组展示名
  previous_name: string // 改名前的原名称
  group_status: GroupStatus // 分组状态（active / missing）
  baseline_ratio_micros: number // 基线微倍率
  today_ratio_micros: number // 今日最新微倍率
  delta_bps: number // 涨跌幅万分比
  direction: RatioDirection // 涨跌方向（up / down / flat）
  has_yesterday_baseline: boolean // 是否具备昨日基线
  alert_threshold_micros: number // 分组上限微倍率（0 表示未设）
  threshold_exceeded: boolean // 当前倍率是否严格超过上限
  updated_at: number // 最近覆盖更新时间（Unix 秒）
  candidates: PreviewGroupItem[] // 该站同期未关注的候选分组列表（供一键改绑）
  recent_points: RatioTrendPoint[] // 近 30 天每日快照点（升序）
}

export interface TodayRatiosResp {
  biz_date: string // 今日北京时间业务日（YYYY-MM-DD）
  yesterday_date: string // 昨日北京时间业务日（YYYY-MM-DD）
  last_probe_at: number // 最近探测时间（Unix 秒）
  counts: TodayRatioCounts // 各筛选项计数
  items: TodayRatioItem[] // 今日倍率对比明细列表
  total: number // 当前筛选条件命中的分组总数
  page: number // 当前页码
  page_size: number // 每页条数
}

export interface TodayRatiosQuery {
  site_id?: string // 可选按站点 ID 过滤
  filter?: RatioFilter // 筛选方向（changed / up / down / all / exceeded / missing）
  q?: string // 可选搜索关键词（站点域名、站点备注、分组名、原名或协议）
  sort_by?: RatioSortBy // 服务端排序字段
  sort_dir?: SortDir // 服务端排序方向
  page?: number // 页码（从 1 开始，默认 1）
  page_size?: number // 每页条数（默认 20，最大 100）
}

export interface RatioHistoryQuery {
  site_id: string // 所属关注站点 ID
  group_key: string // 分组唯一键
  days?: number // 查询天数（默认 30，支持 7 / 30 / 90）
}

export interface RatioHistoryResp {
  site_id: string // 所属关注站点 ID
  site_host: string // 所属站点域名
  protocol: Protocol // 站点协议（sub2api / newapi）
  group_key: string // 分组唯一键
  display_name: string // 当前分组展示名
  previous_name: string // 改名前的原名称
  group_status: GroupStatus // 分组状态（active / missing）
  days: number // 实际查询天数窗口
  start_date: string // 区间起始业务日（YYYY-MM-DD）
  end_date: string // 区间结束业务日（YYYY-MM-DD）
  latest_ratio_micros: number // 区间最新微倍率
  min_ratio_micros: number // 区间最低微倍率
  max_ratio_micros: number // 区间最高微倍率
  period_delta_bps: number // 区间累计涨跌幅万分比
  period_direction: RatioDirection // 区间累计涨跌方向（up / down / flat）
  alert_threshold_micros: number // 分组上限微倍率（0 表示未设）
  threshold_exceeded: boolean // 当前倍率是否严格超过上限
  points: RatioTrendPoint[] // 区间每日快照点（升序）
}

export const listTodayRatios = (query?: TodayRatiosQuery) =>
  api.get<TodayRatiosResp>('/ratios/today', {
    site_id: query?.site_id || undefined,
    filter: query?.filter || undefined,
    q: query?.q?.trim() || undefined,
    sort_by: query?.sort_by || undefined,
    sort_dir: query?.sort_dir || undefined,
    page: query?.page,
    page_size: query?.page_size,
  })

export const getRatioHistory = (params: RatioHistoryQuery) =>
  api.get<RatioHistoryResp>('/ratios/history', {
    site_id: params.site_id,
    group_key: params.group_key,
    days: params.days,
  })
