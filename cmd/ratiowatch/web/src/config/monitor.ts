import { t } from '@/i18n'
import { formatDeltaBps } from '@/lib/ratio'

// Upstream relay protocols supported by RatioWatch (支持的站点协议枚举)
export const Protocol = {
  Sub2API: 'sub2api',
  NewAPI: 'newapi',
} as const
export type Protocol = (typeof Protocol)[keyof typeof Protocol]

export const PROTOCOL_LIST: readonly Protocol[] = [Protocol.Sub2API, Protocol.NewAPI]

// Protocols accepted by POST /api/sites/preview, including auto detection (试测接口支持的协议，含自动识别)
export const PreviewProtocol = {
  Auto: 'auto',
  Sub2API: Protocol.Sub2API,
  NewAPI: Protocol.NewAPI,
} as const
export type PreviewProtocol = (typeof PreviewProtocol)[keyof typeof PreviewProtocol]

export const PREVIEW_PROTOCOL_LIST: readonly PreviewProtocol[] = [
  PreviewProtocol.Auto,
  PreviewProtocol.Sub2API,
  PreviewProtocol.NewAPI,
]

export function isPreviewProtocol(value: string): value is PreviewProtocol {
  return (
    value === PreviewProtocol.Auto || value === PreviewProtocol.Sub2API || value === PreviewProtocol.NewAPI
  )
}

export function previewProtocolLabel(protocol: string): string {
  if (protocol === PreviewProtocol.Auto) return t('config.monitor.protocol.auto')
  return protocolLabel(protocol)
}

export function previewProtocolHint(protocol: PreviewProtocol): string {
  if (protocol === PreviewProtocol.Auto) return t('config.monitor.protocolHint.auto')
  return protocolDefaultPath(protocol)
}

// Per-site outbound proxy access mode (单站接口访问方式枚举)
export const ProxyMode = {
  Auto: 'auto',
  Proxy: 'proxy',
  Direct: 'direct',
} as const
export type ProxyMode = (typeof ProxyMode)[keyof typeof ProxyMode]

export const PROXY_MODE_LIST: readonly ProxyMode[] = [ProxyMode.Auto, ProxyMode.Proxy, ProxyMode.Direct]

export function isProxyMode(value: string): value is ProxyMode {
  return value === ProxyMode.Auto || value === ProxyMode.Proxy || value === ProxyMode.Direct
}

export function proxyModeLabel(mode: string): string {
  switch (mode) {
    case ProxyMode.Auto:
      return t('config.monitor.proxyMode.auto')
    case ProxyMode.Proxy:
      return t('config.monitor.proxyMode.proxy')
    case ProxyMode.Direct:
      return t('config.monitor.proxyMode.direct')
    default:
      return t('config.monitor.proxyMode.unknown')
  }
}

export const PROTOCOL_DEFAULT_PATH: Record<Protocol, string> = {
  [Protocol.Sub2API]: '/api/v1/model-plaza',
  [Protocol.NewAPI]: '/api/pricing',
}

export function protocolDefaultPath(protocol: Protocol): string {
  return PROTOCOL_DEFAULT_PATH[protocol] ?? PROTOCOL_DEFAULT_PATH[Protocol.NewAPI]
}

export function protocolLabel(protocol: string): string {
  switch (protocol) {
    case Protocol.Sub2API:
      return t('config.monitor.protocol.sub2api')
    case Protocol.NewAPI:
      return t('config.monitor.protocol.newapi')
    default:
      return t('config.monitor.protocol.unknown')
  }
}

export function protocolTone(protocol: string): string {
  if (protocol === Protocol.Sub2API) {
    return 'border-primary-border bg-primary-soft text-primary-active'
  }
  if (protocol === Protocol.NewAPI) {
    return 'border-info-border bg-info-soft text-info-ink'
  }
  return 'border-neutral-border bg-neutral-soft text-neutral-ink'
}

// Protocol badge tone for the console ledger protocol column, highlighting custom ratio paths in amber
// (控制台协议列徽标色调：自定义接口路径用琥珀色突出，否则沿用 Sub2API / New API 协议色调)
export function protocolColumnTone(protocol: string, isCustomPath: boolean): string {
  if (isCustomPath) {
    return 'border-warning-border bg-warning-soft text-warning-ink'
  }
  return protocolTone(protocol)
}

export function protocolBindHint(protocol: string): string {
  switch (protocol) {
    case Protocol.Sub2API:
      return t('config.monitor.protocolBindHint.sub2api')
    case Protocol.NewAPI:
      return t('config.monitor.protocolBindHint.newapi')
    default:
      return t('config.monitor.protocolBindHint.unknown')
  }
}

// Site health status (站点探测状态枚举)
export const SiteStatus = {
  Active: 'active',
  Error: 'error',
} as const
export type SiteStatus = (typeof SiteStatus)[keyof typeof SiteStatus]

export function siteStatusLabel(status: string): string {
  switch (status) {
    case SiteStatus.Active:
      return t('config.monitor.siteStatus.active')
    case SiteStatus.Error:
      return t('config.monitor.siteStatus.error')
    default:
      return t('config.monitor.siteStatus.unknown')
  }
}

export function siteStatusTone(status: string): string {
  if (status === SiteStatus.Error) {
    return 'border-danger-border bg-danger-soft text-danger-ink'
  }
  if (status === SiteStatus.Active) {
    return 'border-success-border bg-success-soft text-success-ink'
  }
  return 'border-neutral-border bg-neutral-soft text-neutral-ink'
}

// Watched group lifecycle status (关注分组状态枚举)
export const GroupStatus = {
  Active: 'active',
  Missing: 'missing',
} as const
export type GroupStatus = (typeof GroupStatus)[keyof typeof GroupStatus]

export function groupStatusLabel(status: string): string {
  switch (status) {
    case GroupStatus.Active:
      return t('config.monitor.groupStatus.active')
    case GroupStatus.Missing:
      return t('config.monitor.groupStatus.missing')
    default:
      return t('config.monitor.groupStatus.unknown')
  }
}

export function groupStatusTone(status: string): string {
  if (status === GroupStatus.Missing) {
    return 'border-danger-border bg-danger-soft text-danger-ink'
  }
  if (status === GroupStatus.Active) {
    return 'border-success-border bg-success-soft text-success-ink'
  }
  return 'border-neutral-border bg-neutral-soft text-neutral-ink'
}

// Ratio comparison direction (倍率涨跌方向枚举)
export const RatioDirection = {
  Up: 'up',
  Down: 'down',
  Flat: 'flat',
} as const
export type RatioDirection = (typeof RatioDirection)[keyof typeof RatioDirection]

export function directionPillTone(direction: string): string {
  switch (direction) {
    case RatioDirection.Up:
      return 'border-up-border bg-up-bg text-up-fg font-mono'
    case RatioDirection.Down:
      return 'border-down-border bg-down-bg text-down-fg font-mono'
    default:
      return 'border-neutral-border bg-neutral-soft text-neutral-ink font-sans'
  }
}

export function directionTextTone(direction: string): string {
  switch (direction) {
    case RatioDirection.Up:
      return 'text-up-fg font-mono font-bold'
    case RatioDirection.Down:
      return 'text-down-fg font-mono font-bold'
    default:
      return 'text-muted font-sans font-medium'
  }
}

// Format a ratio delta consistently across site rows and comparison feed (统一格式化涨跌展示文本，兼容 0× 基准上涨)
export function formatDirectionDelta(deltaBps: number, direction: RatioDirection): string {
  if (direction === RatioDirection.Flat) return t('config.monitor.direction.flat')
  if (deltaBps === 0) {
    return direction === RatioDirection.Up
      ? t('config.monitor.direction.upFromZero')
      : t('config.monitor.direction.downToZero')
  }
  return formatDeltaBps(deltaBps, 'arrow')
}

// Alert channel kinds (报警渠道类型枚举)
export const ChannelKind = {
  Wecom: 'wecom',
  DingTalk: 'dingtalk',
  Feishu: 'feishu',
  Telegram: 'telegram',
  Webhook: 'webhook',
} as const
export type ChannelKind = (typeof ChannelKind)[keyof typeof ChannelKind]

export const CHANNEL_KIND_LIST: readonly ChannelKind[] = [
  ChannelKind.Wecom,
  ChannelKind.DingTalk,
  ChannelKind.Feishu,
  ChannelKind.Telegram,
  ChannelKind.Webhook,
]

export function channelKindLabel(kind: string): string {
  switch (kind) {
    case ChannelKind.Wecom:
      return t('config.monitor.channelKind.wecom')
    case ChannelKind.DingTalk:
      return t('config.monitor.channelKind.dingtalk')
    case ChannelKind.Feishu:
      return t('config.monitor.channelKind.feishu')
    case ChannelKind.Telegram:
      return t('config.monitor.channelKind.telegram')
    case ChannelKind.Webhook:
      return t('config.monitor.channelKind.webhook')
    default:
      return t('config.monitor.channelKind.unknown')
  }
}

export function channelKindTone(kind: string): string {
  switch (kind) {
    case ChannelKind.Wecom:
      return 'border-success-border bg-success-soft text-success-ink'
    case ChannelKind.DingTalk:
      return 'border-primary-border bg-primary-soft text-primary-active'
    case ChannelKind.Feishu:
      return 'border-info-border bg-info-soft text-info-ink'
    case ChannelKind.Telegram:
      return 'border-info-border bg-info-soft text-info-ink'
    case ChannelKind.Webhook:
      return 'border-warning-border bg-warning-soft text-warning-ink'
    default:
      return 'border-neutral-border bg-neutral-soft text-neutral-ink'
  }
}

// Today ratio feed filter options (今日倍率涨跌筛选项枚举)
export const RatioFilter = {
  Changed: 'changed',
  Up: 'up',
  Down: 'down',
  Exceeded: 'exceeded',
  Missing: 'missing',
  All: 'all',
} as const
export type RatioFilter = (typeof RatioFilter)[keyof typeof RatioFilter]

export const RATIO_FILTER_LIST: readonly RatioFilter[] = [
  RatioFilter.Changed,
  RatioFilter.Up,
  RatioFilter.Down,
  RatioFilter.Exceeded,
  RatioFilter.Missing,
  RatioFilter.All,
]

export function ratioFilterLabel(filter: RatioFilter): string {
  switch (filter) {
    case RatioFilter.Changed:
      return t('config.monitor.ratioFilter.changed')
    case RatioFilter.Up:
      return t('config.monitor.ratioFilter.up')
    case RatioFilter.Down:
      return t('config.monitor.ratioFilter.down')
    case RatioFilter.Exceeded:
      return t('config.monitor.ratioFilter.exceeded')
    case RatioFilter.Missing:
      return t('config.monitor.ratioFilter.missing')
    case RatioFilter.All:
      return t('config.monitor.ratioFilter.all')
  }
}

// Server-side sort fields for GET /api/ratios/today (今日倍率表服务端排序字段枚举)
export const RatioSortBy = {
  Default: 'default',
  Site: 'site',
  Group: 'group',
  TodayRatio: 'today_ratio',
  DeltaBps: 'delta_bps',
  UpdatedAt: 'updated_at',
} as const
export type RatioSortBy = (typeof RatioSortBy)[keyof typeof RatioSortBy]

export const RATIO_SORT_BY_LIST: readonly RatioSortBy[] = [
  RatioSortBy.Default,
  RatioSortBy.Site,
  RatioSortBy.Group,
  RatioSortBy.TodayRatio,
  RatioSortBy.DeltaBps,
  RatioSortBy.UpdatedAt,
]

export function ratioSortByLabel(sortBy: RatioSortBy): string {
  switch (sortBy) {
    case RatioSortBy.Default:
      return t('config.monitor.sortBy.default')
    case RatioSortBy.Site:
      return t('config.monitor.sortBy.site')
    case RatioSortBy.Group:
      return t('config.monitor.sortBy.group')
    case RatioSortBy.TodayRatio:
      return t('config.monitor.sortBy.todayRatio')
    case RatioSortBy.DeltaBps:
      return t('config.monitor.sortBy.deltaBps')
    case RatioSortBy.UpdatedAt:
      return t('config.monitor.sortBy.updatedAt')
  }
}

export const SortDir = {
  Asc: 'asc',
  Desc: 'desc',
} as const
export type SortDir = (typeof SortDir)[keyof typeof SortDir]

// Alert event kinds for GET /api/alerts (告警事件类型枚举)
export const AlertKind = {
  All: 'all',
  RatioChanged: 'ratio_changed',
  ThresholdExceeded: 'threshold_exceeded',
  GroupRenamed: 'group_renamed',
  GroupMissing: 'group_missing',
  SiteError: 'site_error',
} as const
export type AlertKind = (typeof AlertKind)[keyof typeof AlertKind]

export const ALERT_KIND_FILTER_LIST: readonly AlertKind[] = [
  AlertKind.All,
  AlertKind.RatioChanged,
  AlertKind.ThresholdExceeded,
  AlertKind.GroupRenamed,
  AlertKind.GroupMissing,
  AlertKind.SiteError,
]

export function alertKindLabel(kind: string): string {
  switch (kind) {
    case AlertKind.All:
      return t('config.monitor.alertKind.all')
    case AlertKind.RatioChanged:
      return t('config.monitor.alertKind.ratioChanged')
    case AlertKind.ThresholdExceeded:
      return t('config.monitor.alertKind.thresholdExceeded')
    case AlertKind.GroupRenamed:
      return t('config.monitor.alertKind.groupRenamed')
    case AlertKind.GroupMissing:
      return t('config.monitor.alertKind.groupMissing')
    case AlertKind.SiteError:
      return t('config.monitor.alertKind.siteError')
    default:
      return t('config.monitor.alertKind.unknown')
  }
}

export function alertKindTone(kind: string): string {
  switch (kind) {
    case AlertKind.ThresholdExceeded:
    case AlertKind.GroupMissing:
    case AlertKind.SiteError:
      return 'border-danger-border bg-danger-soft text-danger-ink'
    case AlertKind.GroupRenamed:
      return 'border-warning-border bg-warning-soft text-warning-ink'
    case AlertKind.RatioChanged:
      return 'border-primary-border bg-primary-soft text-primary-active'
    default:
      return 'border-neutral-border bg-neutral-soft text-neutral-ink'
  }
}

// Alert delivery statuses for GET /api/alerts & ChannelItem.last_delivery_status (告警投递状态枚举)
export const DeliveryStatus = {
  All: 'all',
  Pending: 'pending',
  Sent: 'sent',
  Failed: 'failed',
  Skipped: 'skipped',
} as const
export type DeliveryStatus = (typeof DeliveryStatus)[keyof typeof DeliveryStatus]

export const DELIVERY_STATUS_FILTER_LIST: readonly DeliveryStatus[] = [
  DeliveryStatus.All,
  DeliveryStatus.Sent,
  DeliveryStatus.Failed,
  DeliveryStatus.Pending,
  DeliveryStatus.Skipped,
]

export function deliveryStatusLabel(status: string): string {
  switch (status) {
    case DeliveryStatus.All:
      return t('config.monitor.deliveryStatus.all')
    case DeliveryStatus.Pending:
      return t('config.monitor.deliveryStatus.pending')
    case DeliveryStatus.Sent:
      return t('config.monitor.deliveryStatus.sent')
    case DeliveryStatus.Failed:
      return t('config.monitor.deliveryStatus.failed')
    case DeliveryStatus.Skipped:
      return t('config.monitor.deliveryStatus.skipped')
    default:
      return t('config.monitor.deliveryStatus.unknown')
  }
}

export function deliveryStatusTone(status: string): string {
  switch (status) {
    case DeliveryStatus.Sent:
      return 'border-success-border bg-success-soft text-success-ink'
    case DeliveryStatus.Failed:
      return 'border-danger-border bg-danger-soft text-danger-ink'
    case DeliveryStatus.Pending:
      return 'border-primary-border bg-primary-soft text-primary-active'
    case DeliveryStatus.Skipped:
      return 'border-warning-border bg-warning-soft text-warning-ink'
    default:
      return 'border-neutral-border bg-neutral-soft text-neutral-ink'
  }
}

// Probe trigger sources for GET /api/follows/:id/probes (探测日志触发来源枚举)
export const ProbeTriggerSource = {
  Schedule: 'schedule',
  Manual: 'manual',
  Create: 'create',
} as const
export type ProbeTriggerSource = (typeof ProbeTriggerSource)[keyof typeof ProbeTriggerSource]

export function probeTriggerLabel(source: string): string {
  switch (source) {
    case ProbeTriggerSource.Schedule:
      return t('config.monitor.probeTrigger.schedule')
    case ProbeTriggerSource.Manual:
      return t('config.monitor.probeTrigger.manual')
    case ProbeTriggerSource.Create:
      return t('config.monitor.probeTrigger.create')
    default:
      return t('config.monitor.probeTrigger.unknown')
  }
}
