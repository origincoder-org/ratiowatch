import { api } from './client'
import { updateMe, type MeResp, type UpdateMeReq, type UserProfile } from './me'

export { updateMe, type MeResp, type UpdateMeReq }

// Mirrors auth & self-service endpoints in cmd/ratiowatch/internal/types/types.go (对应后端认证与账号自助接口)
export interface RegisterReq {
  email: string // 注册邮箱
  password: string // 登录密码（8–72 字节）
  nickname?: string // 选填昵称
}

export interface LoginReq {
  email: string // 登录邮箱
  password: string // 登录密码
}

export interface AuthResp {
  token: string // 会话访问令牌
  expires_at: number // 会话过期时间（Unix 秒）
  user: UserProfile // 当前登录用户信息
  proxy_configured: boolean // 服务端是否已配置并启用全局出站代理
}

export interface ChangePasswordReq {
  current_password: string // 当前登录密码
  new_password: string // 新登录密码（8–72 字节，不可与当前密码相同）
}

export interface ChangePasswordResp {
  ok: boolean // 是否修改成功
  revoked_session_count: number // 本次同步吊销的其他设备会话数
}

export interface SessionItem {
  id: string // 会话 ID
  ip: string // 登录来源 IP
  user_agent: string // 登录客户端 User-Agent
  created_at: number // 创建时间（Unix 秒）
  last_seen_at: number // 最近活跃时间（Unix 秒，0 表示暂无）
  expires_at: number // 会话过期时间（Unix 秒）
  is_current: boolean // 是否为当前正在使用的会话
}

export interface ListSessionsResp {
  items: SessionItem[] // 活跃会话列表（按最近活跃时间倒序）
}

export interface RevokeSessionResp {
  ok: boolean // 是否吊销成功
}

export const register = (req: RegisterReq) => api.post<AuthResp>('/auth/register', req)
export const login = (req: LoginReq) => api.post<AuthResp>('/auth/login', req)
export const logout = () => api.post<Record<string, never>>('/auth/logout', {})
export const changePassword = (req: ChangePasswordReq) =>
  api.post<ChangePasswordResp>('/auth/change-password', req)
export const listSessions = () => api.get<ListSessionsResp>('/auth/sessions')
export const revokeSession = (id: string) =>
  api.delete<RevokeSessionResp>(`/auth/sessions/${encodeURIComponent(id)}`)
