import type {
  PublicAppealStatus,
  PublicAppealType,
  PublicBadgeKind,
  PublicReportStatus,
  PublicSiteStatus,
  PublicSourceKind,
} from '@/config/admin'
import type { Protocol } from '@/config/monitor'
import { api } from './client'

// Mirrors GET /api/admin/public/sites (对应管理员公开观察站分页筛选接口)
export interface ListAdminPublicSitesParams {
  page?: number
  page_size?: number
  status?: PublicSiteStatus
  badge?: PublicBadgeKind
  protocol?: Protocol
  q?: string
}

export interface AdminPublicSiteItem {
  id: string // 公开观察站 UUID
  host: string // 站点域名
  protocol: Protocol // 协议类型（sub2api / newapi）
  ratio_path: string // 倍率接口路径
  status: PublicSiteStatus // 状态（10=活跃 / 20=暂不可达 / 30=已屏蔽）
  source_kind: PublicSourceKind // 入池来源（10=首页试测 / 20=管理员录入 / 30=站长自证）
  verified_badge: PublicBadgeKind // 透明徽章（0=无 / 10=官方自证公开 / 20=社区赞助）
  official_url: string // 脱敏官方链接
  observed_days: number // 累计公开观测天数
  indexable: boolean // 是否满足入索引与进 sitemap 条件
  group_count: number // 最新分组数
  min_ratio_micros: number // 最低微倍率（int64）
  median_ratio_micros: number // 中位微倍率（int64）
  max_ratio_micros: number // 最高微倍率（int64）
  changes_30d: number // 近 30 天调价次数
  max_hike_bps_30d: number // 近 30 天最大单次涨幅（万分比 bps）
  rename_count_30d: number // 近 30 天改名次数
  remove_count_30d: number // 近 30 天下架次数
  fail_streak: number // 连续探测失败次数
  last_ok_at: number // 最近成功采样时间（Unix 秒）
  last_probe_at: number // 最近探测时间（Unix 秒）
  blocked_reason: string // 软屏蔽原因
  blocked_by: string // 屏蔽操作人
  blocked_at: number // 屏蔽时间（Unix 秒）
  created_at: number // 创建时间（Unix 秒）
  updated_at: number // 更新时间（Unix 秒）
}

export interface AdminPublicSiteStats {
  total: number // 公开站总数
  active: number // 活跃观测中
  unreachable: number // 连续失败暂不可达
  blocked: number // 已软屏蔽（410）
  verified: number // 官方自证公开站
  indexed: number // 已入索引与 sitemap
}

export interface ListAdminPublicSitesResp {
  items: AdminPublicSiteItem[]
  total: number
  page: number
  page_size: number
  stats: AdminPublicSiteStats
  index_min_days?: number
}

// Mirrors POST /api/admin/public/sites (批量录入种子站，逐条 SSRF 校验并实时探测)
export interface BatchCreateAdminPublicSitesReq {
  hosts: string[] // 域名或 https:// 网址列表
  protocol?: string // 可选指定协议（默认 auto）
}

export interface BatchCreateAdminPublicSiteResult {
  input: string // 原始输入行
  host?: string // 归一化后域名
  site_id?: string // 成功落库的公开站 ID
  protocol?: string // 识别出的协议
  group_count?: number // 探测到的分组数
  ok: boolean // 该条是否成功
  action?: string // created / revived / updated
  error?: string // 失败或 SSRF 拦截原因
  ref_code?: number // 业务错误号
}

export interface BatchCreateAdminPublicSitesResp {
  results: BatchCreateAdminPublicSiteResult[]
  created_count: number
  updated_count: number
  failed_count: number
}

// Mirrors PATCH /api/admin/public/sites/:id (更新徽章、官方链接或执行软屏蔽/恢复)
export interface UpdateAdminPublicSiteReq {
  verified_badge?: PublicBadgeKind
  official_url?: string
  status?: PublicSiteStatus
  blocked_reason?: string
}

export interface UpdateAdminPublicSiteResp {
  site: AdminPublicSiteItem
}

// Mirrors GET /api/admin/public/appeals (管理员查看异议/下架/官方自证申诉队列)
export interface ListAdminAppealsParams {
  status?: PublicAppealStatus
  page?: number
  page_size?: number
}

export interface AdminAppealItem {
  id: string // 申诉单 UUID
  host: string // 申诉涉及的公开站域名
  appeal_type: PublicAppealType // 10=数据异议 / 20=申请下架 / 30=官方自证
  reason: string // 申诉正文说明
  contact: string // 权益方联系方式
  status: PublicAppealStatus // 10=待处理 / 20=已采纳 / 30=已驳回
  handled_by: string // 处理人
  handle_note: string // 处理备注
  handled_at: number // 处理时间（Unix 秒）
  created_at: number // 提交时间（Unix 秒）
  updated_at: number // 更新时间（Unix 秒）
}

export interface ListAdminAppealsResp {
  items: AdminAppealItem[]
  total: number
  pending_count: number
}

// Mirrors PATCH /api/admin/public/appeals/:id (处理申诉，支持采纳并联动屏蔽 410)
export interface HandleAdminAppealReq {
  status: typeof PublicAppealStatus.Accepted | typeof PublicAppealStatus.Rejected
  handle_note: string
  block_site?: boolean
}

export interface HandleAdminAppealResp {
  appeal: AdminAppealItem
}

// Mirrors GET/POST/PATCH /api/admin/public/reports (月度调价观察报告草稿生成与发布管理)
export interface AdminMonthlyReportItem {
  id: string // 报告 UUID
  month_key: string // YYYY-MM 月份键
  status: PublicReportStatus // 10=草稿 / 20=已发布
  observed_site_count: number // 观测公开站数
  total_snapshot_count: number // 公开快照总数
  zero_hike_site_count: number // 零涨价站点数
  hike_event_count: number // 涨价事件数
  drop_event_count: number // 降价事件数
  rename_event_count: number // 改名事件数
  remove_event_count: number // 下架事件数
  max_hike_bps: number // 最大单次涨幅（万分比 bps）
  summary_zh: string // 中文客观摘要
  summary_en: string // 英文客观摘要
  published_at: number // 发布时间（Unix 秒，0 表示未发布）
  created_at: number // 创建时间（Unix 秒）
  updated_at: number // 更新时间（Unix 秒）
}

export interface ListAdminReportsResp {
  items: AdminMonthlyReportItem[]
}

export interface GenerateAdminReportReq {
  month: string // YYYY-MM
}

export interface AdminReportResp {
  report: AdminMonthlyReportItem
}

export interface UpdateAdminReportStatusReq {
  status: PublicReportStatus
}

// Mirrors GET /api/admin/settings & PATCH /api/admin/settings/:group (热配置清单与按组保存)
export type AdminSettingFieldType = 'string' | 'int' | 'bool' | 'json'

export interface AdminSettingField {
  id: string // 完整设置键，如 site.public_url
  key: string // 组内字段名，如 public_url
  label: string // 字段名称
  hint: string // 字段说明
  type: AdminSettingFieldType // 字段类型（string / int / bool / json）
  secret: boolean // 是否加密敏感字段（永不回显明文）
  required: boolean // 开启分组时是否必填
  immutable: boolean // 是否不可修改（如 auth.pepper）
  default_value: string // 默认值字符串
  value: string // 非 Secret 字段当前值；Secret 字段永为空串
  is_set: boolean // 是否已设置值（Secret 字段仅凭此与 masked_value 展示）
  masked_value?: string // Secret 字段脱敏摘要（如 socks5h://***:1080）
}

export interface AdminSettingGroup {
  name: string // site / auth / turnstile / probe / notify / proxy / public
  label: string // 分组名称
  configured: boolean // 分组当前是否已启用/配置完成
  fields: AdminSettingField[]
}

export interface AdminGetSettingsResp {
  groups: AdminSettingGroup[]
}

export interface AdminUpdateSettingsGroupReq {
  values: Record<string, string>
}

export interface AdminUpdateSettingsGroupResp {
  group: AdminSettingGroup
}

export const listAdminPublicSites = (params?: ListAdminPublicSitesParams) =>
  api.get<ListAdminPublicSitesResp>('/admin/public/sites', {
    page: params?.page,
    page_size: params?.page_size,
    status: params?.status,
    badge: params?.badge,
    protocol: params?.protocol,
    q: params?.q,
  })

export const batchCreateAdminPublicSites = (payload: BatchCreateAdminPublicSitesReq) =>
  api.post<BatchCreateAdminPublicSitesResp>('/admin/public/sites', payload)

export const updateAdminPublicSite = (id: string, payload: UpdateAdminPublicSiteReq) =>
  api.patch<UpdateAdminPublicSiteResp>(`/admin/public/sites/${encodeURIComponent(id)}`, payload)

export const listAdminAppeals = (params?: ListAdminAppealsParams) =>
  api.get<ListAdminAppealsResp>('/admin/public/appeals', {
    status: params?.status,
    page: params?.page,
    page_size: params?.page_size,
  })

export const handleAdminAppeal = (id: string, payload: HandleAdminAppealReq) =>
  api.patch<HandleAdminAppealResp>(`/admin/public/appeals/${encodeURIComponent(id)}`, payload)

export const listAdminReports = () => api.get<ListAdminReportsResp>('/admin/public/reports')

export const generateAdminReport = (month: string) =>
  api.post<AdminReportResp>('/admin/public/reports/generate', { month } satisfies GenerateAdminReportReq)

export const updateAdminReportStatus = (month: string, status: PublicReportStatus) =>
  api.patch<AdminReportResp>(`/admin/public/reports/${encodeURIComponent(month)}`, {
    status,
  } satisfies UpdateAdminReportStatusReq)

export const getAdminSettings = () => api.get<AdminGetSettingsResp>('/admin/settings')

export const updateAdminSettingsGroup = (group: string, values: Record<string, string>) =>
  api.patch<AdminUpdateSettingsGroupResp>(`/admin/settings/${encodeURIComponent(group)}`, {
    values,
  } satisfies AdminUpdateSettingsGroupReq)
