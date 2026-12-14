[English](./README.md) | 简体中文

# 倍率监控服务 RatioWatch

[![License: MIT](https://img.shields.io/badge/License-MIT-0088cc.svg)](./LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27+-00add8.svg)](https://go.dev/)
[![Vue 3](https://img.shields.io/badge/Vue-3-42b883.svg)](https://vuejs.org/)
[![Docker Compose](https://img.shields.io/badge/Docker%20Compose-Ready-2496ed.svg)](./DEPLOYMENT.md#2-docker-compose-一键部署)
[![Kubernetes](https://img.shields.io/badge/Kubernetes-Kustomize-326ce5.svg)](./deploy/k8s/README.md)
[![Releases](https://img.shields.io/badge/Binary-Linux%20%7C%20macOS-111827.svg)](https://github.com/origincoder-org/ratiowatch/releases)

> **倍率监控服务 RatioWatch**（`origincoder-org/ratiowatch`）是 MIT 开源的 AI 中转站价格追踪与公开倍率留痕工具：**无需 API Key、Cookie 或 Token**，只填中转站官网地址即可免登录查 **Sub2API / New API** 分组倍率，一键生成永久可分享查价快照（`/r/{id}`），浏览全网客观公开观察榜（`/sites`）与 30 天单站档案（`/site/{host}`）；登录后每 5 分钟对比昨日、绘制近 30 天曲线，超阈值或改名下架即时推送企微 / 钉钉 / Telegram / 飞书 / 通用 JSON Webhook。
>
> **与 Veridrop 互补定位**：先用 Veridrop（提供 API Key）验证模型真伪与是否降智，再用倍率监控服务 RatioWatch（**零 API Key**）持续盯紧分组倍率涨跌与改名下架——详见 [Veridrop vs RatioWatch 客观对比](https://ratiowatch.org/compare/veridrop-vs-ratiowatch)。

**在线服务**：[https://ratiowatch.org](https://ratiowatch.org) · [公开观察榜 (`/sites`)](https://ratiowatch.org/sites) · [Veridrop vs RatioWatch](https://ratiowatch.org/compare/veridrop-vs-ratiowatch) · [月度调价报告 (`/reports`)](https://ratiowatch.org/reports)

**快速导航**：[解决什么问题](#为什么需要-ratiowatch解决什么问题) · [效果预览](#效果预览) · [公开档案与核心特性](#公开档案与核心特性) · [4 种部署方式快速启动](#快速启动) · [文档索引](#文档索引) · [安全与中立边界](#安全与中立边界) · [社区交流](#社区交流)

---

## 为什么需要 RatioWatch（解决什么问题）

使用 AI 中转站（Sub2API / New API）时，各分组倍率可能随时调整、改名或下架。倍率监控服务 RatioWatch 专门解决以下 6 个高频痛点：

| 痛点场景 | RatioWatch 方案 |
| --- | --- |
| **暗中涨价 / 改倍率无感知**<br>中转站悄悄把分组从 `1.00×` 调到 `1.50×`，月底看余额才发现多花钱 | 后台每 5 分钟自动抓取并与昨日最终倍率对比，涨跌幅与超限状态一目了然；支持按单分组设置心理上限（如 `1.20×`），超限即推 |
| **查价怕交 API Key 泄露**<br>只想盯倍率变动，不敢把账号 API Key、Cookie 或登录 Token 交给第三方工具 | 纯只读中转站公开倍率接口，**零 API Key / Token / Cookie 留存**；打开首页直接粘贴中转站网址即可免登录试测 |
| **查完没凭证，看不出站点长期稳不稳定**<br>单靠截图难验证，也不知道某家中转站近 30 天是长期稳定还是频繁调价 | 首页试测支持勾选生成永久可分享查价快照（`/r/{id}`）与 2x 高清分享图；提供全网客观公开观察榜（`/sites`）、30 天单站透明度档案（`/site/{host}`）与脱敏月度调价观察报告（`/reports`） |
| **模型真假与倍率透明度难兼顾**<br>验模型是否掺水需要发 Key 实测，盯价格变动则不想暴露任何凭据 | 通过 [`/compare/veridrop-vs-ratiowatch`](https://ratiowatch.org/compare/veridrop-vs-ratiowatch) 沉淀「先用 Veridrop 验真假，再用 RatioWatch 零 Key 盯倍率」的 2 步互补选站工作流 |
| **告警要么漏报，要么 5 分钟刷屏**<br>同一轮既涨价又超限连发两条、微小调价频繁打扰，或者超限后每 5 分钟重复轰炸 | 同轮基线涨跌与超限自动合并，支持单站同轮多事件聚合推送、静音、仅涨价、最小波动幅度门槛（超限永不压制）与中英文双语推送；同倍率不重发、冲高补发、回落自动重置 |
| **站长改名 / 下架分组导致断链失效**<br>分组一改名就收不到提醒，历史价格走势也跟着丢了 | Sub2API 按稳定 `group_id` 绑定，改名不断链并即时推送原名/新名；New API 消失即告警并附候选分组，支持**一键改绑**无损承接 30 天历史曲线与阈值 |

---

## 效果预览

> 以下截图均来自真实界面与脱敏演示数据，展示免登录首屏试测及控制台核心监控视图。

### 1. 官网首屏与免 API Key 即刻试测

打开首页粘贴任意中转站网址（自动提取干净域名），无需注册、不交 API Key，即可自动识别 Sub2API / New API 协议并直查全部分组倍率，支持一键生成永久查价快照（`/r/{id}`）并导出高清分享卡。

![倍率监控服务 RatioWatch 官网首屏与免 API Key 即刻试测](assets/preview-home.png)

### 2. 今日涨跌对比与上限高亮

按北京时间 `00:00` 切日，每 5 分钟原位刷新当日最新倍率并对比昨日基线；超限分组自动标红高亮，消失分组提示同期候选与一键改绑入口。

![今日涨跌对比、超限高亮与改名下架提示](assets/preview-today.png)

### 3. 近 30 天倍率波动曲线 + 上限参考线

按真实采集日绘制阶梯波动曲线（绝不伪造接入前 `0×` 点），同步展示区间最低/最高倍率与水平虚线「上限阈值参考线」，超限区间高亮标出。

![近 30 天倍率波动阶梯曲线与上限阈值参考线](assets/preview-trend.png)

### 4. 多渠道合并告警与改名下架推送

原生支持企业微信、钉钉（HMAC-SHA256 加签）、Telegram Bot（支持 `socks5h://` 代理）、**飞书（Lark）**卡片加签与**通用 JSON Webhook（HMAC-SHA256 签名）** 5 类渠道，支持单站同轮聚合推送与中英文双语模板，全部凭据 AES-256-GCM 密文落库。

![企微、钉钉、Telegram 分段合并告警与改名下架结构化通知](assets/preview-alert.png)

---

## 公开档案与核心特性

### 公开倍率透明度档案与分享体系

- **永久免 Key 查价快照（`/r/{id}`）**：首页即刻试测支持勾选生成 8 位短码永久快照，内置 10 分钟同内容哈希去重（防膨胀），支持纯 Go 零依赖动态渲染 `1200×630` OG 预览图（`/og/r/{id}.png`）与浏览器端一键导出 2x 高清带水印 PNG 分享图。
- **全网公开观察榜（`/sites`）**：客观呈现公开观察池中的 Sub2API / New API 中转站，支持按协议、30 天零涨价、近 7 天调价、官方自证公开徽章、中位倍率升序等筛选与域名检索；绝不做主观打分或红黑榜定性。如存在通过 `public.featured_site_url` 配置的合作/赞助置顶站，将单独标注，不影响其余站点排序与客观历史记录。
- **单站倍率透明度档案（`/site/{host}`）**：展示客观 KPI（分组数、最低/中位/最高微倍率、观测天数、近 30 天调价次数）、近 30 天阶梯曲线与改名/下架事件时间线；提供冷却保护的「立即复测」、动态 OG 图（`/og/site/{host}.png`）与透明的异议/下架申诉入口（核实软屏蔽后即时返回 HTTP `410 Gone`）。
- **月度调价观察报告（`/reports` & `/reports/{yyyy-mm}`）**：按月发布全网脱敏聚合统计，覆盖公开观测站数、零涨价比例、调价幅度分布与分组改名/下架事件，全部可溯源复核。
- **轻量管理员后台（`/app/admin`）**：仅管理员可见与访问，提供 3 个极简 Tab——公开观察站管理（批量贴域名录入种子站、中立徽章、软屏蔽/恢复）、申诉与月报（申诉审核联动软屏蔽、月报一键生成与发布）与 **系统设置**（在线热配置站点、登录认证、Turnstile 人机验证、探测、通知、出站代理与公开观察池全部 7 组运行参数，免重启生效并经 Redis 同步多实例；`config.yaml` 仅留启动项，首次启动支持 `RATIOWATCH_*` 缺键初始化）。

### 私有控制台与工程亮点

- **双协议免 Key 自动识别**：只填中转站官网地址（自动提取域名），原生适配 Sub2API（默认 `/api/v1/model-plaza`）与 New API（默认 `/api/pricing`），支持自定义相对路径。
- **全整数精确比对，无冗余流水**：严格按北京时间（`Asia/Shanghai`）`00:00` 切日，每 5 分钟原位覆写当日最新倍率；全链路采用 `int64` 微倍率（`1.00× = 1,000,000`）与万分比涨跌幅计算，零浮点精度漂移。
- **公私数据严格隔离**：用户登录控制台维护的私域监控站（`monitored_sites`）**永不自动同步或泄露**到公开观察池；公开池使用独立的 6 小时低频巡检调度器，与私域 5 分钟巡检彻底解耦。
- **30 天波动曲线与单分组上限阈值**：列表行内嵌入迷你趋势图，展开查看 7–90 天（默认 30 天）真实采集曲线与水平阈值参考虚线；单分组严格超过心理上限即高亮并触发同轮合并防刷告警。
- **改名续链与下架一键改绑**：Sub2API 依稳定 `group_id` 跟踪，改名不断链并推送原名/新名；全协议支持已关注分组消失单次告警与候选提示，New API 支持控制台一键改绑无损承接历史曲线与原上限。
- **5 类渠道加密推送与双语模板**：原生支持企业微信、钉钉（可选 `HMAC-SHA256` 加签）、Telegram Bot、**飞书（Lark）**卡片（可选加签）与**通用 JSON Webhook**（`HMAC-SHA256` `X-RatioWatch-Signature` 签名，严格禁重定向与 SSRF 拨号拦截）；全部凭据经 AES-256-GCM 密文落库，展示最近测试与真实投递健康态，支持按用户偏好发送中文或英文告警；管理员可配置 `http://` / `https://` / `socks5://` / `socks5h://` 出站代理（Telegram 默认走代理，企微/钉钉/飞书/Webhook 默认直连），单站支持「跟随全局 / 走代理 / 直连」切换。
- **站点备注、降噪策略与同轮聚合**：支持单站备注名（列表、搜索、告警历史与推送正文同步显示）、静音开关（告警事件照常落库可回看，外发记为 `skipped`）、仅涨价通知、最小波动幅度门槛（整数万分比，绝不压制超上限/改名/下架/站错告警）与单站同轮多事件聚合为 1 条汇总推送。
- **告警历史、探测日志与工作台提效**：内置只读分页的告警历史（含各渠道投递状态与失败摘要）与单站探测日志查询；支持点击 6 张 KPI 卡片联动筛选（含超上限 / 缺失下架 / 异常站）、后端多列排序、全局刷新与全局视图行内快捷操作，添加/编辑分组弹窗支持实时搜索、全选/清空与批量设上限。
- **账号自助与活跃会话管理**：支持自助修改昵称与通知语言（中/英文）、修改密码（带频控保护，改密后立即吊销其他设备活跃会话并保持当前会话在线）以及查看/踢出其他设备活跃会话。
- **免 SMTP 多用户隔离**：邮箱密码直接注册，Argon2id 密码哈希与落库会话管理；支持通过启动项 `Admin` / `RATIOWATCH_ADMIN_*` 预置默认管理员（留空时沿用空库首个注册账号自动成为管理员），多用户站点、阈值与报警渠道严格隔离。

---

## 快速启动

倍率监控服务 RatioWatch 采用 Go 单二进制内嵌前端与 SSR 公开页架构，支持 **Docker Compose**、**Kubernetes (Kustomize)**、**预编译可执行文件（含 systemd）** 与 **本地源码编译** 4 种部署方式。

### 方式 1：Docker Compose（推荐）

准备一台安装了 Docker 与 Docker Compose v2 的机器，3 步即可拉起完整服务（Go 单二进制 + 内嵌前端与 SSR 公开页 + PostgreSQL 17 + Redis 8）：

```bash
cp .env.example .env
# 编辑 .env，填入强随机 POSTGRES_PASSWORD 与 RATIOWATCH_SECRET_K1（执行 openssl rand -base64 32 生成）
docker compose up -d
```

### 方式 2：Kubernetes（原生 Kustomize，无需 Helm）

先创建命名空间与密钥，再直接应用 [`deploy/k8s/`](./deploy/k8s/) 原生清单（详见 [`deploy/k8s/README.md`](./deploy/k8s/README.md)）：

```bash
kubectl create namespace ratiowatch --dry-run=client -o yaml | kubectl apply -f -
kubectl -n ratiowatch create secret generic ratiowatch-secret \
  --from-literal=POSTGRES_PASSWORD="$(openssl rand -hex 24)" \
  --from-literal=RATIOWATCH_SECRET_K1="$(openssl rand -base64 32)"
kubectl apply -k deploy/k8s
```

### 方式 3：预编译可执行文件（Linux / macOS + systemd）

从 [GitHub Releases](https://github.com/origincoder-org/ratiowatch/releases) 下载对应平台静态单二进制（无需 Docker / Go / Node），配置 PostgreSQL、Redis 与 `Secrets` 后即可运行（生产守护模板见 [`deploy/systemd/ratiowatch.service`](./deploy/systemd/ratiowatch.service) 与 [第 4 节](./DEPLOYMENT.md#4-预编译可执行文件部署含-systemd)）：

```bash
tar -xzf ratiowatch_linux_amd64.tar.gz
cp config.example.yaml config.yaml   # 填写 PostgreSQL、Redis 与 32 字节 Base64 Secrets
./ratiowatch -f config.yaml
```

### 方式 4：本地源码编译

在本地准备好 Go 1.27+、Node.js 24+（`corepack` pnpm 10.33.0）及 PostgreSQL / Redis 后编译启动（详见 [第 5 节](./DEPLOYMENT.md#5-本地源码编译与本地部署)）：

```bash
(cd cmd/ratiowatch/web && pnpm install --frozen-lockfile && pnpm build)
go build -o bin/ratiowatch ./cmd/ratiowatch
cp cmd/ratiowatch/etc/config.example.yaml cmd/ratiowatch/etc/config.yaml
./bin/ratiowatch -f cmd/ratiowatch/etc/config.yaml
```

### 启动验收与入口

启动完成后验证健康检查并打开浏览器访问：

```bash
curl -fsS --noproxy '*' http://127.0.0.1:8800/api/health
```

- 公开官网与免登录即刻试测：`http://127.0.0.1:8800/`
- 公开观察榜与月度报告：`http://127.0.0.1:8800/sites`、`http://127.0.0.1:8800/reports`
- 注册首个管理员账号（未配置 `RATIOWATCH_ADMIN_*` 时）：`http://127.0.0.1:8800/register`
- 进入多用户控制台：`http://127.0.0.1:8800/app`
- 管理员后台（启动默认管理员或首个注册管理员可见）：`http://127.0.0.1:8800/app/admin`

> 完整 4 种部署细则、外部托管 RDS/Redis 对接、国内服务器 `socks5h://` 出站代理、HTTPS 反向代理、密钥轮换与备份升级步骤，请参阅 [部署手册 (`DEPLOYMENT.md`)](./DEPLOYMENT.md)。

---

## 文档索引

| 文档 | 适用对象 | 核心内容 |
| --- | --- | --- |
| [English README (`README.md`)](./README.md) | 英文开发者 | 完整英文项目介绍、公开档案体系、架构与快速启动 |
| [使用指南 (`USAGE.md`)](./USAGE.md) | 终端用户 / 管理员 | 免 Key 试测与 `/r/{id}` 快照、公开观察榜 `/sites` 与单站档案 `/site/{host}`、异议申诉、5 类渠道告警（含飞书与通用 Webhook）、告警历史与探测日志、降噪策略、账号与会话管理、管理员后台 `/app/admin` 与 FAQ |
| [部署手册 (`DEPLOYMENT.md`)](./DEPLOYMENT.md) | 运维 / 自托管部署者 | Docker Compose / Kubernetes / 预编译可执行文件（含 systemd）/ 本地源码部署、全量环境变量、国内出站代理（`socks5h://`）、密钥环轮换、Nginx/Caddy HTTPS 反代、备份恢复与排错 |
| [K8s 清单指南 (`deploy/k8s/README.md`)](./deploy/k8s/README.md) | Kubernetes 集群管理员 | 原生 Kustomize 清单（`kubectl apply -k deploy/k8s`）、托管 RDS/Redis 对接、Ingress、出站代理与多副本扩容说明 |
| [开源协议 (`LICENSE`)](./LICENSE) | 所有人 | MIT License 全文 |

---

## 安全与中立边界

为避免与聚合转发网关或主观评分站点混淆，倍率监控服务 RatioWatch 明确坚持以下边界：

1. **纯只读监控，绝非 API 代理/中转网关**：仅定时请求中转站公开倍率接口，**不转发任何推理流量、不采集或保存用户的 API Key / Cookie / Token**，不做星级打分或红黑榜定性；如存在合作/赞助置顶站（`public.featured_site_url`），将单独标注，不影响其余站点排序与客观历史记录，任何徽章均不篡改历史留痕。
2. **公私严格隔离与透明申诉**：私域控制台站点永不自动进入公开观察池；公开站均提供实时复测与异议/下架申诉通道，管理员核实软屏蔽后对应档案、OG 图与快照即刻返回 `410 Gone` 并移出公开榜与站点地图。
3. **纵深 SSRF 防护**：
   - 强制 `https://` 访问公开域名，严格拒绝裸 IP、`localhost`、`.local`、`.internal` 等地址；
   - 直连探测与告警外发均经过私网/回环/CGNAT IP 拨号拦截器，禁止跨域名重定向，单次响应体严格限制 `4 MiB`；
   - 出站代理地址仅允许管理员在 `/app/admin`「系统设置」（或首次启动环境变量初始化）中配置，普通注册用户无法自定义代理地址，严防多用户借代理扫描内网。
4. **凭据加密、可选人机验证与纯开源零私有依赖**：所有报警渠道凭据与系统密字段（出站代理地址、Cloudflare Turnstile 私钥、`auth.pepper`）均使用 AES-256-GCM 密钥环绑定上下文 AAD 密文落库，日志与接口永不回显明文且留空提交保留旧密文（未启用 Turnstile 时零外部脚本加载）；后端基于 Go（go-zero）+ PostgreSQL + Redis，前端基于 Vue 3 + TypeScript + Tailwind CSS（通过 `go:embed` 内嵌进单二进制），无任何私有模块依赖，可在标准公网环境直接编译与审计。

---

## 技术栈

- **后端**：Go 1.27+、go-zero、GORM（PostgreSQL 17）、go-redis（Redis 8）、Go `html/template` SSR、纯 Go PNG 动态 OG 图（`/og/r/{id}.png`、`/og/site/{host}.png`）、动态分片 `/sitemap.xml`、`/robots.txt`（放行 17 个主流 AI 爬虫）、`/llms.txt`
- **前端**：Vue 3、TypeScript、Vite、Tailwind CSS（内嵌于单二进制，托管 `/app`、`/app/admin`、`/login`、`/register`）
- **基础设施与交付**：Docker 多阶段构建（多架构非 root Alpine 运行时）、Kubernetes 原生 Kustomize、Linux/macOS 静态单二进制与 systemd 模板

---

## 社区交流

扫码加入社区交流群，获取部署答疑、版本更新与功能反馈：

<table>
  <tr>
    <td align="center">
      <img src="assets/qq-group.png" alt="QQ 交流群二维码" width="200" /><br />
      <strong>QQ 交流群</strong>
    </td>
    <td align="center">
      <img src="assets/wechat-group.png" alt="微信交流群二维码" width="200" /><br />
      <strong>微信交流群</strong>
    </td>
  </tr>
</table>

---

## 开源协议与反馈

本项目基于 [MIT License](./LICENSE) 开源。遇到问题或有功能建议，欢迎前往 [GitHub Issues](https://github.com/origincoder-org/ratiowatch/issues) 反馈。
