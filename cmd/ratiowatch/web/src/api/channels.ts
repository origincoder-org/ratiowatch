import type { ChannelKind } from '@/config/monitor'
import { api } from './client'

export type ChannelDeliveryStatus = '' | 'pending' | 'sent' | 'failed' | 'skipped'

export interface ChannelItem {
  id: string // 报警渠道 ID
  kind: ChannelKind // 渠道类型（wecom / dingtalk / telegram / feishu / webhook）
  name: string // 渠道备注名称
  masked_target: string // 脱敏后的推送目标摘要
  has_secret: boolean // 是否已配置加签密钥（钉钉 / 飞书 / Webhook）
  enabled: boolean // 是否启用
  last_test_at: number // 最近一次测试发送时间（Unix 秒，0 表示暂无）
  last_test_error: string // 最近一次测试失败摘要
  last_delivery_at: number // 最近一次真实告警投递时间（Unix 秒，0 表示暂无）
  last_delivery_status: ChannelDeliveryStatus // 最近一次真实告警投递状态（空串表示暂无）
  last_delivery_error: string // 最近一次真实告警投递失败或跳过摘要
  created_at: number // 创建时间（Unix 秒）
  updated_at: number // 更新时间（Unix 秒）
}

export interface ChannelListResp {
  items: ChannelItem[] // 报警渠道列表
}

export interface CreateChannelReq {
  kind: ChannelKind // 渠道类型
  name: string // 渠道备注名称
  webhook_url?: string // 企微 / 钉钉 / 飞书 / 通用 Webhook 地址
  secret?: string // 钉钉 / 飞书 / Webhook 选填加签密钥
  bot_token?: string // Telegram Bot Token
  chat_id?: string // Telegram Chat ID
  enabled: boolean // 创建后是否立即启用
}

export interface UpdateChannelReq {
  name?: string // 可选更新备注名称
  webhook_url?: string // 可选更新 Webhook 地址
  secret?: string // 可选更新加签密钥（钉钉 / 飞书 / Webhook）
  clear_secret?: boolean // 是否清除已配置的加签密钥
  bot_token?: string // 可选更新 Telegram Bot Token
  chat_id?: string // 可选更新 Telegram Chat ID
  enabled?: boolean // 可选更新启停状态
}

export interface ChannelResp {
  channel: ChannelItem // 脱敏后的报警渠道详情
}

export interface ChannelDeleteResp {
  ok: boolean // 是否删除成功
}

export interface ChannelTestResp {
  ok: boolean // 测试消息是否发送成功
  sent_at: number // 发送完成时间（Unix 秒）
}

export const listChannels = () => api.get<ChannelListResp>('/channels')

export const createChannel = (req: CreateChannelReq) => api.post<ChannelResp>('/channels', req)

export const updateChannel = (id: string, req: UpdateChannelReq) =>
  api.patch<ChannelResp>(`/channels/${encodeURIComponent(id)}`, req)

export const deleteChannel = (id: string) =>
  api.delete<ChannelDeleteResp>(`/channels/${encodeURIComponent(id)}`)

export const testChannel = (id: string) =>
  api.post<ChannelTestResp>(`/channels/${encodeURIComponent(id)}/test`)
