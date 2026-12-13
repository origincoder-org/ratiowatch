import { api } from './client'
import type { UserProfile } from './me'

// Mirrors POST /api/auth/register, /api/auth/login, /api/auth/logout (对应后端认证接口)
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

export const register = (req: RegisterReq) => api.post<AuthResp>('/auth/register', req)
export const login = (req: LoginReq) => api.post<AuthResp>('/auth/login', req)
export const logout = () => api.post<Record<string, never>>('/auth/logout', {})
