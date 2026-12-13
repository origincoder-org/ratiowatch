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
  Telegram: 'telegram',
} as const
export type ChannelKind = (typeof ChannelKind)[keyof typeof ChannelKind]

export const CHANNEL_KIND_LIST: readonly ChannelKind[] = [
  ChannelKind.Wecom,
  ChannelKind.DingTalk,
  ChannelKind.Telegram,
]

export function channelKindLabel(kind: string): string {
  switch (kind) {
    case ChannelKind.Wecom:
      return t('config.monitor.channelKind.wecom')
    case ChannelKind.DingTalk:
      return t('config.monitor.channelKind.dingtalk')
    case ChannelKind.Telegram:
      return t('config.monitor.channelKind.telegram')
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
    case ChannelKind.Telegram:
      return 'border-info-border bg-info-soft text-info-ink'
    default:
      return 'border-neutral-border bg-neutral-soft text-neutral-ink'
  }
}

// Today ratio feed filter options (今日倍率涨跌筛选项枚举)
export const RatioFilter = {
  Changed: 'changed',
  Up: 'up',
  Down: 'down',
  All: 'all',
} as const
export type RatioFilter = (typeof RatioFilter)[keyof typeof RatioFilter]

export const RATIO_FILTER_LIST: readonly RatioFilter[] = [
  RatioFilter.Changed,
  RatioFilter.Up,
  RatioFilter.Down,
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
    case RatioFilter.All:
      return t('config.monitor.ratioFilter.all')
  }
}
