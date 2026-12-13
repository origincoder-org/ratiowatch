# 前端（web）

倍率监控服务 RatioWatch 多用户控制台单页应用（SPA）。技术栈：Vue 3.5 + Vite + TypeScript（strict）+ Tailwind CSS 4 + Pinia + vue-router + vue-i18n + axios，图标用 `lucide-vue-next`。不引 UI 组件库，基础组件放 `src/components/ui/`，全站遵循 `>= 14px` 最小计算字号与亮/暗双主题语义 token（`src/style.css`）。

> 公开官网与文档页（`/`、`/guide`、`/deploy`、`/en`、`/en/guide`、`/en/deploy`）及机器与社区资源入口（`/robots.txt`、`/sitemap.xml`、`/llms.txt`、`/og-cover.png`、`/qq-group.png`、`/wechat-group.png`）由 Go SSR 直接渲染；本 SPA 承载 `/app`、`/login`、`/register` 三个核心应用路由及 404 兜底页。

## 命令

```bash
pnpm install     # 只用 pnpm，加依赖后提交 pnpm-lock.yaml
pnpm dev         # :3000，/api 代理到 VITE_DEV_PROXY_TARGET（vite.config.ts 默认 http://localhost:8888；连本地 ratiowatch 后端请设为 http://localhost:8800）
pnpm typecheck   # vue-tsc -b
pnpm lint        # eslint + prettier + 字号检查（scripts/check-font-size.mjs，强制 >= 14px）
pnpm test        # vitest：微倍率与万分比、曲线几何、重定向守卫、时间、枚举配置、中英文词条与 vue-i18n 编译守卫
pnpm build       # 产物 dist/（并保留 dist/.gitkeep）
```

提交前：`pnpm typecheck && pnpm lint && pnpm test && pnpm build`。

## 与 Go 侧的关系

Go 二进制通过 `//go:embed all:dist` 打包本目录的 `dist/`。**`dist/` 不入库（只留 `dist/.gitkeep`），Go 侧编译前必须先在本目录执行 `pnpm install --frozen-lockfile && pnpm build`**，没有构建产物时 `/app`、`/login`、`/register` 请求拿不到前端资源。开发时不用 embed，直接 `pnpm dev`。

## 页面与路由概览

- **登录页 `/login`（`src/views/LoginView.vue`）**：邮箱 + 密码登录，支持密码显隐、双语与亮暗主题切换、已登录自动跳转 `/app`，并透传安全校验后的 `redirect` 与官网试测预填参数（`host`/`protocol`/`ratio_path`）。
- **注册页 `/register`（`src/views/RegisterView.vue`）**：免 SMTP 邮箱密码自助注册（8–72 字节密码校验），注册完成后直达 `/app` 并支持自动拉起官网试测站点预填弹窗。
- **主控制台 `/app`（`src/views/MonitorView.vue`，需登录鉴权）**：采用通栏居中监控台布局，支持中/英文切换（`LangSwitch`）与亮/暗主题切换（`ThemeSwitch`），全站计算字号 `>= 14px`，适配桌面 `1400×860` 与手机 `375×812`：
  - **对称顶栏与单行页脚**：左侧品牌区点击直接返回官网首页；右侧收口报警渠道状态胶囊、账号胶囊、语言/主题切换、「添加关注」主按钮与退出登录；底栏展示品牌、开源许可与官网文档/部署/GitHub 入口。
  - **通栏 4 等分 KPI 指标条与 0 站点引导画布**：顶部通栏分隔卡片展示关注站点、今日异动、超限或消失、报警渠道（可直达配置）；0 站点空态展示单一居中引导画布与 3 步骤说明。
  - **全宽倍率对比表（`RatioFeedPanel.vue`）**：顶部统一单行工具栏集成了 300ms 防抖服务端搜索（`q`）、可搜索站点下拉选择器与 `有变化`（默认）/ `上涨` / `下跌` / `全部` 四态筛选计数；选中单站展示上下文操作条（立即探测 / 管理分组 / 取消关注及错误摘要）；桌面端 7 列降噪表（分组 / 站点 / 协议〔Sub2API · New API · 自定义〕/ 上限 / 昨日→今日 / 30 天趋势 / 涨跌幅），移动端切卡片堆叠布局（0 横向滚动）；底部采用服务端统一分页（默认 `page=1`、`page_size=20`，支持 `20 / 50 / 100` 切换）。
  - **四个交互弹窗（均基于 `BaseDialog.vue`）**：
    1. `AddSiteDialog.vue`：支持粘贴完整 URL 智能提取域名与 `auto` 协议自动识别、按分组填写可选上限倍率、选择单站代理模式（全局代理启用时显示）与绑定报警渠道。
    2. `EditGroupsDialog.vue`：编辑站点已关注分组、单分组上限阈值、协议/路径/代理模式与绑定渠道；对 New API 消失分组提供一键改绑承接 30 天历史与原阈值，对 Sub2API 下架分组提供清晰下架提示与移除入口。
    3. `RatioHistoryDialog.vue`：点击迷你图打开，支持 `7 / 30 / 90` 天窗口切换（切窗口失败自动回滚选中态并可重试）、汇总指标卡、Y 轴刻度与虚线精准对齐、水平上限阈值虚线与可悬停/触控/键盘导航的 SVG 波动曲线。
    4. `ChannelsDialog.vue`：企微 / 钉钉（含选填加签）/ Telegram 报警渠道脱敏管理、启停切换与实时测试推送。
- **兜底页 `/:pathMatch(.*)*`（`src/views/NotFoundView.vue`）**：未匹配路径友好提示与返回入口。

## 目录

```
src/
├── api/          auth.ts、sites.ts、follows.ts、ratios.ts、channels.ts（逐字段对照后端契约）；client.ts 为唯一 axios 实例并附带 Accept-Language 与 Bearer 会话令牌
├── components/   monitor/（控制台面板、迷你图与 4 个业务弹窗）、ui/（BaseDialog、ConfirmDialog、ToastHost）、LangSwitch、ThemeSwitch
├── config/       monitor.ts（协议/代理模式/状态/方向/筛选/渠道枚举常量与样式）、locale.ts、theme.ts
├── i18n/         zh.ts 是 key 的唯一来源，en.ts 类型与它严格同形（i18n.test.ts 同构与编译守卫）
├── lib/          ratio.ts（整数微倍率、URL 域名提取与万分比格式化）、chart.ts（波动曲线与阈值线几何计算）、redirect.ts（同源重定向与首页预填守卫）、format.ts（时间）
├── router/       路由配置（/app、/login、/register 与 NotFoundView，含登录态与 guestOnly 守卫及双语标题同步）
├── stores/       Pinia：auth（会话令牌与用户信息）、toast（全局提示）、theme（亮暗主题）
├── views/        MonitorView.vue、LoginView.vue、RegisterView.vue、NotFoundView.vue
└── style.css     Tailwind v4 @theme 语义 token（亮/暗两套）与通用按钮/表单/卡片类
```

## 后端契约（共 19 条路由，含 18 条业务接口）

全部接口路径与字段定义以 `cmd/ratiowatch/desc/*.api` 为准。全部 `/api/*` 请求均由 `src/api/client.ts` 自动附带 `Accept-Language` 头；登录后自动附带 `Authorization: Bearer <token>`。倍率字段全为 `int64` 微倍率 `ratio_micros`（`1.00× = 1_000_000`），涨跌幅全为 `int64` 万分比 `delta_bps`（`+1.00% = +100`），时间戳为 Unix 秒。

- **探活（1）**：`GET /api/health`
- **账号认证（4）**：`POST /api/auth/register`、`POST /api/auth/login`、`POST /api/auth/logout`、`GET /api/me`
- **站点试测预览（1）**：`POST /api/sites/preview`
- **关注管理（6）**：`GET /api/follows`、`POST /api/follows`、`PATCH /api/follows/:id`、`DELETE /api/follows/:id`、`PATCH /api/follows/:id/groups`、`POST /api/follows/:id/probe`
- **对比与波动曲线（2）**：`GET /api/ratios/today`、`GET /api/ratios/history`
- **报警渠道全脱敏（5）**：`GET /api/channels`、`POST /api/channels`、`PATCH /api/channels/:id`、`DELETE /api/channels/:id`、`POST /api/channels/:id/test`
