import type { SiteLanguage } from '@/config/locale'
import { api } from './client'

// Mirrors the backend contract GET /api/me & PATCH /api/me (对应后端获取与更新个人档案接口)
export interface UserProfile {
  id: string // 用户 ID
  email: string // 邮箱
  nickname: string // 昵称
  notify_lang?: SiteLanguage // 通知推送语言（zh / en）
  status: string // 账号状态（active / disabled）
  role?: string // 账号角色（admin / user / member）
  created_at?: number // 注册时间，Unix 秒（选填）
}

export interface MeResp {
  user: UserProfile // 当前登录用户信息
  proxy_configured: boolean // 服务端是否已配置并启用全局出站代理
}

export interface UpdateMeReq {
  nickname?: string // 可选更新昵称（trim 后最多 64 字符）
  notify_lang?: SiteLanguage // 可选更新通知推送语言（zh / en）
}

export const getMe = () => api.get<MeResp>('/me')
export const updateMe = (req: UpdateMeReq) => api.patch<MeResp>('/me', req)
