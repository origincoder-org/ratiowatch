import type { GroupStatus, Protocol, ProxyMode, RatioDirection, SiteStatus } from '@/config/monitor'
import { api } from './client'
import type { PreviewGroupItem } from './sites'

export interface FollowedGroupBrief {
  id: string // 关注分组记录 ID
  group_key: string // 分组唯一键
  upstream_group_id: number // 上游分组整型 ID
  display_name: string // 当前分组展示名
  previous_name: string // 改名前的原名称（无则为空）
  status: GroupStatus // 分组状态（active / missing）
  today_ratio_micros: number // 今日最新微倍率
  baseline_ratio_micros: number // 对比基线微倍率
  delta_bps: number // 涨跌幅万分比
  direction: RatioDirection // 涨跌方向（up / down / flat）
  has_yesterday_baseline: boolean // 是否具备昨日基线
  alert_threshold_micros: number // 分组上限微倍率（0 表示未设）
  threshold_exceeded: boolean // 当前倍率是否严格超过上限
}

export interface FollowedSiteItem {
  id: string // 关注站点 ID
  host: string // 站点域名
  protocol: Protocol // 站点协议（sub2api / newapi）
  ratio_path: string // 生效的倍率接口路径
  is_custom_path: boolean // 是否自定义路径
  proxy_mode: ProxyMode // 单站出站代理模式（auto / proxy / direct）
  status: SiteStatus // 站点探测状态（active / error）
  fail_streak: number // 连续探测失败次数
  last_ok_at: number // 最近一次探测成功时间（Unix 秒）
  last_probe_at: number // 最近一次探测时间（Unix 秒）
  last_error: string // 最近一次脱敏错误摘要
  channel_ids: string[] // 绑定的报警渠道 ID 列表
  followed_groups: FollowedGroupBrief[] // 已关注的分组摘要列表
  latest_groups: PreviewGroupItem[] // 最近一次采集到的全部分组快照
  rep_delta_bps: number // 站点代表涨跌幅万分比
  rep_direction: RatioDirection // 站点代表涨跌方向
  missing_count: number // 缺失态关注分组数量
  remark: string // 站点备注名（选填，最多 64 字符）
  muted: boolean // 站点静音开关（开启后事件仍落库但不外发）
  notify_only_increase: boolean // 仅涨价通知开关
  min_delta_bps: number // 最小波动幅度门槛（万分比，0 表示不过滤）
  aggregate_alerts: boolean // 单站同轮多条告警聚合推送开关
}

export interface FollowListResp {
  enabled_channel_count: number // 当前已启用报警渠道数量
  last_probe_at: number // 全局最近探测时间（Unix 秒）
  proxy_configured: boolean // 服务端是否已配置并启用全局出站代理
  sites: FollowedSiteItem[] // 已关注站点列表
}

export interface FollowGroupInput {
  group_key: string // 分组唯一键
  upstream_group_id?: number // 上游分组整型 ID（选填）
  display_name: string // 分组展示名称
  alert_threshold_micros?: number | null // 可选分组上限微倍率（未填、0 或 null 表示不限）
}

export interface CreateFollowReq {
  host: string // 站点域名
  protocol: Protocol // 站点协议
  ratio_path?: string // 可选自定义倍率接口路径
  proxy_mode?: ProxyMode // 可选出站代理访问方式（auto / proxy / direct）
  groups: FollowGroupInput[] // 勾选关注的分组列表
  channel_ids: string[] // 勾选绑定的报警渠道 ID 列表
  remark?: string // 可选站点备注名（trim 后最多 64 字符）
  muted?: boolean // 可选站点静音开关（省略默认 false）
  notify_only_increase?: boolean // 可选仅涨价通知开关（省略默认 false）
  min_delta_bps?: number // 可选最小波动门槛万分比（0..100000，省略默认 0）
  aggregate_alerts?: boolean // 可选单站同轮聚合推送开关（省略默认 true）
}

export interface UpdateFollowReq {
  protocol?: Protocol // 可选更新站点协议
  ratio_path?: string // 可选更新倍率接口路径
  proxy_mode?: ProxyMode // 可选更新出站代理访问方式（auto / proxy / direct）
  channel_ids?: string[] // 可选更新绑定报警渠道 ID 列表
  update_channels?: boolean // 是否显式覆盖更新绑定渠道
  remark?: string // 可选更新站点备注名（trim 后最多 64 字符）
  muted?: boolean // 可选更新站点静音开关
  notify_only_increase?: boolean // 可选更新仅涨价通知开关
  min_delta_bps?: number // 可选更新最小波动门槛万分比（0..100000）
  aggregate_alerts?: boolean // 可选更新单站同轮聚合推送开关
}

export interface GroupRebindInput {
  from_group_key: string // 原缺失分组唯一键
  to_group_key: string // 目标候选分组唯一键
  to_display_name: string // 目标候选分组展示名
}

export interface UpdateFollowGroupsReq {
  groups: FollowGroupInput[] // 调整后的关注分组列表
  rebinds?: GroupRebindInput[] // 可选的 newapi 缺失分组一键改绑列表
}

export interface FollowSiteResp {
  site: FollowedSiteItem // 关注站点详情
}

export interface FollowDeleteResp {
  ok: boolean // 是否删除成功
}

export interface ProbeSiteResp {
  site: FollowedSiteItem // 探测后最新的站点详情
  group_count: number // 本次采集到的分组总数
  alerts_triggered: number // 本次新触发的告警条数
  probed_at: number // 本次探测完成时间（Unix 秒）
}

export type ProbeSuccessFilter = 'all' | 'true' | 'false'

export interface ListFollowProbesQuery {
  success?: ProbeSuccessFilter // 探测结果筛选（all / true / false）
  page?: number // 页码（默认 1）
  page_size?: number // 每页条数（默认 20，最大 100）
}

export interface ProbeLogItem {
  id: string // 探测日志 ID
  site_id: string // 所属关注站点 ID
  trigger_source: string // 触发来源（schedule / manual / create）
  http_status: number // 上游 HTTP 状态码
  success: boolean // 探测是否成功
  group_count: number // 解析到的分组总数
  duration_ms: number // 探测耗时（毫秒）
  error_message: string // 失败原因脱敏摘要
  created_at: number // 探测记录时间（Unix 秒）
}

export interface ListFollowProbesResp {
  site_id: string // 所属关注站点 ID
  site_host: string // 所属站点域名
  site_remark: string // 所属站点备注名
  items: ProbeLogItem[] // 探测日志列表
  total: number // 命中的总条数
  page: number // 当前页码
  page_size: number // 每页条数
}

export const listFollows = () => api.get<FollowListResp>('/follows')

export const createFollow = (req: CreateFollowReq) => api.post<FollowSiteResp>('/follows', req)

export const updateFollow = (id: string, req: UpdateFollowReq) =>
  api.patch<FollowSiteResp>(`/follows/${encodeURIComponent(id)}`, req)

export const deleteFollow = (id: string) => api.delete<FollowDeleteResp>(`/follows/${encodeURIComponent(id)}`)

export const updateFollowGroups = (id: string, req: UpdateFollowGroupsReq) =>
  api.patch<FollowSiteResp>(`/follows/${encodeURIComponent(id)}/groups`, req)

export const probeFollowSite = (id: string) =>
  api.post<ProbeSiteResp>(`/follows/${encodeURIComponent(id)}/probe`)

export const listFollowProbes = (id: string, query?: ListFollowProbesQuery) =>
  api.get<ListFollowProbesResp>(`/follows/${encodeURIComponent(id)}/probes`, {
    success: query?.success || undefined,
    page: query?.page,
    page_size: query?.page_size,
  })
