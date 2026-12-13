import type { PreviewProtocol, Protocol, ProxyMode } from '@/config/monitor'
import { api } from './client'

export interface PreviewGroupItem {
  group_key: string // 分组唯一键（sub2api 为 id:<id>，newapi 为 name:<name>）
  upstream_group_id: number // 上游分组整型 ID（newapi 为 0）
  name: string // 分组名称
  ratio_micros: number // 当前微倍率整数（1.00× = 1_000_000）
}

export interface PreviewSiteReq {
  host: string // 站点域名或完整网址
  protocol: PreviewProtocol // 站点协议（auto / sub2api / newapi）
  ratio_path?: string // 可选自定义倍率接口相对路径
  proxy_mode?: ProxyMode // 可选出站代理访问方式（auto / proxy / direct）
}

export interface PreviewSiteResp {
  host: string // 归一化后的站点域名
  protocol: Protocol // 命中的站点协议（sub2api / newapi）
  ratio_path: string // 生效的倍率接口路径
  is_custom_path: boolean // 是否为自定义路径
  groups: PreviewGroupItem[] // 上游返回的分组与当前倍率列表
}

// Live preview upstream groups and current ratios before following (添加/编辑前实时预览上游分组与当前倍率)
export const previewSite = (req: PreviewSiteReq) => api.post<PreviewSiteResp>('/sites/preview', req)
