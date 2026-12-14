import type { AlertKind, ChannelKind, DeliveryStatus, Protocol } from '@/config/monitor'
import { api } from './client'

// Mirrors GET /api/alerts contract in cmd/ratiowatch/internal/types/types.go (对应后端只读告警历史接口)
export interface AlertDeliveryItem {
  id: string // 投递记录 ID
  channel_id: string // 报警渠道 ID
  channel_kind: ChannelKind | string // 渠道类型（wecom / dingtalk / telegram / feishu / webhook）
  channel_name: string // 渠道名称（已软删渠道仍回显历史名）
  masked_target: string // 脱敏后的推送目标摘要
  channel_deleted: boolean // 渠道是否已软删
  status: Exclude<DeliveryStatus, 'all'> | string // 投递状态（pending / sent / failed / skipped）
  attempts: number // 尝试投递次数
  sent_at: number // 投递成功时间（Unix 秒，0 表示未发送）
  last_error: string // 失败或跳过脱敏原因摘要
  created_at: number // 记录创建时间（Unix 秒）
}

export interface AlertEventItem {
  id: string // 告警事件 ID
  site_id: string // 所属监控站点 ID
  site_host: string // 所属站点域名
  site_remark: string // 所属站点备注名
  site_protocol: Protocol | string // 所属站点协议（sub2api / newapi）
  biz_date: string // 北京时间业务日（YYYY-MM-DD）
  group_key: string // 分组绑定键
  kind: Exclude<AlertKind, 'all'> | string // 告警类型
  group_name: string // 触发时分组名
  previous_name: string // 原分组名（改名告警有效）
  baseline_ratio_micros: number // 对比基线微倍率
  today_ratio_micros: number // 触发时最新微倍率
  threshold_ratio_micros: number // 触发超限告警当时生效的上限微倍率（0 表示无）
  delta_bps: number // 涨跌幅万分比
  has_yesterday_baseline: boolean // 是否命中昨日基线
  triggered_at: number // 告警触发时间（Unix 秒）
  deliveries: AlertDeliveryItem[] // 关联的各渠道投递记录列表
}

export interface ListAlertsQuery {
  site_id?: string // 可选按站点 ID 过滤
  kind?: AlertKind // 可选按告警类型过滤
  delivery_status?: DeliveryStatus // 可选按投递状态过滤
  page?: number // 页码（默认 1）
  page_size?: number // 每页条数（默认 20，最大 100）
}

export interface ListAlertsResp {
  items: AlertEventItem[] // 告警事件列表
  total: number // 命中的总条数
  page: number // 当前页码
  page_size: number // 每页条数
}

export const listAlerts = (query?: ListAlertsQuery) =>
  api.get<ListAlertsResp>('/alerts', {
    site_id: query?.site_id || undefined,
    kind: query?.kind || undefined,
    delivery_status: query?.delivery_status || undefined,
    page: query?.page,
    page_size: query?.page_size,
  })
