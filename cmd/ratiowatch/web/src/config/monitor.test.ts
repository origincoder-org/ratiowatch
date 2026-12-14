import { describe, expect, it } from 'vitest'
import {
  AlertKind,
  CHANNEL_KIND_LIST,
  ChannelKind,
  DeliveryStatus,
  GroupStatus,
  PreviewProtocol,
  ProbeTriggerSource,
  Protocol,
  ProxyMode,
  RATIO_FILTER_LIST,
  RatioDirection,
  RatioFilter,
  RatioSortBy,
  SiteStatus,
  alertKindLabel,
  channelKindLabel,
  deliveryStatusLabel,
  formatDirectionDelta,
  groupStatusLabel,
  isPreviewProtocol,
  isProxyMode,
  previewProtocolLabel,
  probeTriggerLabel,
  protocolDefaultPath,
  protocolLabel,
  proxyModeLabel,
  ratioFilterLabel,
  ratioSortByLabel,
  siteStatusLabel,
} from './monitor'

describe('monitor config', () => {
  it('resolves protocol default paths', () => {
    expect(protocolDefaultPath(Protocol.Sub2API)).toBe('/api/v1/model-plaza')
    expect(protocolDefaultPath(Protocol.NewAPI)).toBe('/api/pricing')
  })

  it('handles unknown enum values safely', () => {
    expect(protocolLabel('other')).not.toBe('')
    expect(previewProtocolLabel(PreviewProtocol.Auto)).not.toBe('')
    expect(isPreviewProtocol('auto')).toBe(true)
    expect(isPreviewProtocol('other')).toBe(false)
    expect(proxyModeLabel(ProxyMode.Auto)).not.toBe('')
    expect(proxyModeLabel(ProxyMode.Proxy)).not.toBe(proxyModeLabel(ProxyMode.Direct))
    expect(proxyModeLabel('other')).not.toBe('')
    expect(isProxyMode('direct')).toBe(true)
    expect(isProxyMode('socks')).toBe(false)
    expect(siteStatusLabel('other')).not.toBe('')
    expect(groupStatusLabel('other')).not.toBe('')
    expect(channelKindLabel('other')).not.toBe('')
    expect(protocolLabel(Protocol.Sub2API)).toBe('Sub2API')
    expect(protocolLabel(Protocol.NewAPI)).toBe('New API')
    expect(siteStatusLabel(SiteStatus.Active)).not.toBe(siteStatusLabel(SiteStatus.Error))
    expect(groupStatusLabel(GroupStatus.Active)).not.toBe(groupStatusLabel(GroupStatus.Missing))
    expect(channelKindLabel(ChannelKind.Telegram)).toBe('Telegram')
    expect(CHANNEL_KIND_LIST).toContain(ChannelKind.Feishu)
    expect(CHANNEL_KIND_LIST).toContain(ChannelKind.Webhook)
    expect(channelKindLabel(ChannelKind.Feishu)).not.toBe('')
    expect(channelKindLabel(ChannelKind.Webhook)).not.toBe('')
    expect(RATIO_FILTER_LIST).toContain(RatioFilter.Exceeded)
    expect(RATIO_FILTER_LIST).toContain(RatioFilter.Missing)
    expect(ratioFilterLabel(RatioFilter.Exceeded)).not.toBe('')
    expect(ratioFilterLabel(RatioFilter.Missing)).not.toBe('')
    expect(ratioSortByLabel(RatioSortBy.UpdatedAt)).not.toBe('')
    expect(alertKindLabel(AlertKind.ThresholdExceeded)).not.toBe('')
    expect(alertKindLabel('other')).not.toBe('')
    expect(deliveryStatusLabel(DeliveryStatus.Sent)).not.toBe('')
    expect(deliveryStatusLabel('other')).not.toBe('')
    expect(probeTriggerLabel(ProbeTriggerSource.Manual)).not.toBe('')
    expect(probeTriggerLabel('other')).not.toBe('')
  })

  it('formats direction delta including 0x baseline jump', () => {
    expect(formatDirectionDelta(1760, RatioDirection.Up)).toBe('▲ 17.6%')
    expect(formatDirectionDelta(-2500, RatioDirection.Down)).toBe('▼ 25%')
    expect(formatDirectionDelta(0, RatioDirection.Flat)).not.toBe('0%')
    expect(formatDirectionDelta(0, RatioDirection.Up)).toContain('▲')
    expect(formatDirectionDelta(0, RatioDirection.Down)).toContain('▼')
  })
})
