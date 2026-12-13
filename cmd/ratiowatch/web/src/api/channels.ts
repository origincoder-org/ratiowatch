import type { ChannelKind } from '@/config/monitor'
import { api } from './client'

export interface ChannelItem {
  id: string // 报警渠道 ID
  kind: ChannelKind // 渠道类型（wecom / dingtalk / telegram）
  name: string // 渠道备注名称
  masked_target: string // 脱敏后的推送目标摘要
  has_secret: boolean // 是否已配置加签密钥（钉钉）
  enabled: boolean // 是否启用
  last_test_at: number // 最近一次测试发送时间（Unix 秒）
  last_test_error: string // 最近一次测试失败摘要
  created_at: number // 创建时间（Unix 秒）
  updated_at: number // 更新时间（Unix 秒）
}

export interface ChannelListResp {
  items: ChannelItem[] // 报警渠道列表
}

export interface CreateChannelReq {
  kind: ChannelKind // 渠道类型
  name: string // 渠道备注名称
  webhook_url?: string // 企业微信 / 钉钉 Webhook 地址
  secret?: string // 钉钉选填加签密钥
  bot_token?: string // Telegram Bot Token
  chat_id?: string // Telegram Chat ID
  enabled: boolean // 创建后是否立即启用
}

export interface UpdateChannelReq {
  name?: string // 可选更新备注名称
  webhook_url?: string // 可选更新 Webhook 地址
  secret?: string // 可选更新钉钉加签密钥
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
