# 倍率监控服务 RatioWatch 开源部署手册

本文档面向运维与自托管部署者，提供 **Docker Compose**、**Kubernetes (K8s)**、**预编译可执行文件（含 systemd）**、**本地源码编译** 四种完整部署方式，以及全量环境变量说明、国内服务器出站代理（`socks5h://`）配置、密钥环轮换、Nginx / Caddy HTTPS 反向代理、备份恢复与故障排查指南。

> 功能使用说明请参阅 [使用指南 (`USAGE.md`)](./USAGE.md)。Kubernetes 原生清单位于 [`deploy/k8s/`](./deploy/k8s/)。

---

## 目录

1. [环境要求与部署方式对比](#1-环境要求与部署方式对比)
2. [Docker Compose 一键部署](#2-docker-compose-一键部署)
3. [Kubernetes (K8s) 集群部署](#3-kubernetes-k8s-集群部署)
4. [预编译可执行文件部署（含 systemd）](#4-预编译可执行文件部署含-systemd)
5. [本地源码编译与本地部署](#5-本地源码编译与本地部署)
6. [配置分层与全量环境变量说明](#6-配置分层与全量环境变量说明)
7. [国内服务器出站代理专章](#7-国内服务器出站代理专章)
8. [密钥环 `Secrets` 生成与轮换指南](#8-密钥环-secrets-生成与轮换指南)
9. [Nginx / Caddy HTTPS 反向代理与规范域名配置](#9-nginx--caddy-https-反向代理与规范域名配置)
10. [安全架构与边界说明](#10-安全架构与边界说明)
11. [PostgreSQL 备份、恢复与版本升级](#11-postgresql-备份恢复与版本升级)
12. [故障排查清单](#12-故障排查清单)

---

## 1. 环境要求与部署方式对比

倍率监控服务采用 **Go 单二进制内嵌前端与 SSR 公开页** 架构，零私有模块依赖，依赖 PostgreSQL 与 Redis 运行，默认监听端口 `8800`：

| 部署方式 | 适用场景 | 最低要求 | 推荐配置 |
| --- | --- | --- | --- |
| **Docker Compose（推荐）** | 单机 VPS / 云主机快速自托管 | Docker Engine 24+、Docker Compose v2 (`docker compose`)、1 vCPU / 512 MB RAM | 1–2 vCPU / 1 GB RAM（内置 PG 17 + Redis 8） |
| **Kubernetes (K8s)** | 容器集群、云原生运维、多副本高可用 | Kubernetes 1.26+、`kubectl`（内置 Kustomize）、StorageClass（或外部托管 RDS/Redis） | 外部托管 PostgreSQL 17 + Redis 8 + Ingress TLS |
| **预编译可执行文件（含 systemd）** | 裸机 Linux / macOS、轻量服务器、免安装容器运行时 | Linux / macOS (`amd64` / `arm64`)、PostgreSQL 16+、Redis 7+ | Linux + `systemd` 守护 + PostgreSQL 17 + Redis 8 |
| **本地源码编译** | 二次开发、定制修改、无 Docker 本地验证 | Go 1.27+、Node.js 24+、pnpm 10.33.0 (`corepack`)、PostgreSQL 16+、Redis 7+ | Go 1.27 + Node 24 + PostgreSQL 17 + Redis 8 |

---

## 2. Docker Compose 一键部署

### 步骤 1：获取源码并创建 `.env`

```bash
git clone https://github.com/origincoder-org/ratiowatch.git
cd ratiowatch
cp .env.example .env
```

### 步骤 2：生成数据库密码与 32 字节密钥环主密钥

分别生成强随机数据库密码与 AES-256 密钥环主密钥（**必须为 32 字节随机数的 Base64 编码**）：

```bash
# 生成数据库密码（建议纯十六进制/字母数字，避免 DSN 特殊字符转义问题）
openssl rand -hex 24

# 生成 32 字节 Base64 加密主密钥（填入 RATIOWATCH_SECRET_K1）
openssl rand -base64 32
```

打开 `.env`，将上述两个值分别填入 `POSTGRES_PASSWORD` 与 `RATIOWATCH_SECRET_K1`。如有公网域名，建议一并填写 `RATIOWATCH_PUBLIC_URL`（例如 `https://ratiowatch.example.com`，末尾不带 `/`）。

### 步骤 3：构建并后台启动

```bash
docker compose up -d
```

`docker-compose.yml` 会依次拉起并健康检查 3 个容器：

- `postgres`（`postgres:17-alpine`，命名卷 `pg_data`，不对外暴露 5432 端口）
- `redis`（`redis:8-alpine`，开启 AOF 持久化，命名卷 `redis_data`，不对外暴露 6379 端口）
- `ratiowatch`（非 root 用户运行，内嵌前端与 SSR 公开页，首次启动自动建表并按 `RATIOWATCH_*` 初始化空缺系统设置）

### 步骤 4：验收健康检查与注册账号

```bash
# 1. 验证健康检查接口（应返回 HTTP 200）
curl -fsS -i --noproxy '*' http://127.0.0.1:8800/api/health

# 2. 验证官网 SSR 首屏直出（应返回 HTTP 200 且包含完整 HTML 与 <h1>）
curl -fsS --noproxy '*' http://127.0.0.1:8800/ | grep -o '<h1[^>]*>.*</h1>'

# 3. 查看容器状态与启动日志
docker compose ps
docker compose logs --tail=50 ratiowatch
```

验收通过后，在浏览器打开 `http://<服务器IP>:8800/` 点击注册创建账号（空库留空默认管理员配置时，首位注册用户自动成为管理员）。如希望启动时直接创建或提权指定默认管理员（例如配合 `RATIOWATCH_REGISTER_ENABLED=false` 私有化部署），可在 `.env` 中配置 `RATIOWATCH_ADMIN_EMAIL` 与 `RATIOWATCH_ADMIN_PASSWORD`（以及可选 `RATIOWATCH_ADMIN_NAME`，参见下文第 6 节）。若仅限个人或小团队私密使用，也可注册完成后直接进入 `/app/admin` →「**系统设置 → 登录认证**」关闭公开注册即刻热生效（无需重启）。

---

## 3. Kubernetes (K8s) 集群部署

仓库内置原生 Kustomize 清单（位于 [`deploy/k8s/`](./deploy/k8s/)，无需安装 Helm），支持直接通过 `kubectl apply -k deploy/k8s` 一键拉起完整环境（Namespace `ratiowatch`、ConfigMap、PostgreSQL 17 StatefulSet + 5Gi PVC、Redis 8 StatefulSet + 1Gi PVC、非 root Deployment 与 ClusterIP Service）。

### 3.1 前置准备：创建 Namespace 与 Secret

`deploy/k8s/kustomization.yaml` 有意不包含 Secret 文件，避免误将真实密钥提交到代码库。部署前请先在集群中创建 `ratiowatch-secret`（字段结构参见 [`deploy/k8s/secret.example.yaml`](./deploy/k8s/secret.example.yaml)）：

```bash
kubectl create namespace ratiowatch --dry-run=client -o yaml | kubectl apply -f -

kubectl -n ratiowatch create secret generic ratiowatch-secret \
  --from-literal=POSTGRES_PASSWORD="$(openssl rand -hex 24)" \
  --from-literal=RATIOWATCH_SECRET_K1="$(openssl rand -base64 32)"
```

> **务必离线备份 `RATIOWATCH_SECRET_K1`**：该主密钥用于 AES-256-GCM 静态加密数据库中的告警渠道凭据及 `settings` 表中的系统密字段（出站代理地址、Turnstile 私钥、首次启动持久化落库的 `auth.pepper`）；丢失后将无法解密既有凭据与系统密文。

### 3.2 一键部署与健康验收

```bash
# 使用原生 Kustomize 渲染并应用清单
kubectl apply -k deploy/k8s

# 观察 Pod 与卷就绪状态
kubectl -n ratiowatch get pods,svc,pvc
kubectl -n ratiowatch rollout status deployment/ratiowatch
```

待 `ratiowatch` Pod 变为 `Running (1/1)` 后，可通过 `port-forward` 在本机验收：

```bash
kubectl -n ratiowatch port-forward svc/ratiowatch 8800:8800
# 另一终端验证健康检查：
curl -fsS --noproxy '*' http://127.0.0.1:8800/api/health
```

> 镜像默认拉取 `ghcr.io/origincoder-org/ratiowatch:latest`（同时支持 `linux/amd64` 与 `linux/arm64`）。生产环境建议在 `deploy/k8s/deployment.yaml` 中锁定具体语义版本 tag（例如 `:v1.0.0`），或替换为团队自建私有镜像仓库地址。

### 3.3 对接外部托管 PostgreSQL (RDS) 与 Redis

生产集群推荐对接云厂商托管数据库与缓存服务，只需调整清单即可免去集群内有状态维护：

1. 在 `deploy/k8s/kustomization.yaml`（或你自己的 Kustomize overlay）中移除 `postgres.yaml` 与 `redis.yaml`。
2. 在 `deploy/k8s/deployment.yaml` 中修改数据库连接环境变量：
   - 将 `POSTGRES_HOST`、`POSTGRES_PORT`、`POSTGRES_USER`、`POSTGRES_DB` 指向外部 PostgreSQL；
   - 将 `POSTGRES_SSLMODE` 改为 `require`（或托管实例要求的 TLS 模式）；
   - 将 `REDIS_ADDR` 指向外部 Redis。
3. 若外部托管 Redis 启用了密码认证或 TLS：
   - 在 `ratiowatch-secret` 中新增 `REDIS_PASSWORD`（或完整连接串 `REDIS_URL`，如 `rediss://:password@host:6379/0`），并在 `deployment.yaml` 中通过 `secretKeyRef` 注入；
   - 在 `deploy/k8s/configmap.yaml` 的 `Redis` 段补充 `Password: "${REDIS_PASSWORD}"`、`TLS: true`，或直接改用 `URL: "${REDIS_URL}"`（注意：`URL` 与 `Addrs` 二选一，不能同时配置）。

### 3.4 启用 Ingress 与规范公网域名

1. 复制 Ingress 示例并修改域名与 TLS 证书名：
   ```bash
   cp deploy/k8s/ingress.example.yaml deploy/k8s/ingress.yaml
   ```
2. 在 `/app/admin` →「系统设置 → 站点」填写公网根地址（例如 `https://ratiowatch.example.com`，末尾不带 `/`）热生效，或首次启动前在 `deploy/k8s/deployment.yaml` 设置 `RATIOWATCH_PUBLIC_URL`，确保 SSR 公开页 `canonical`、`sitemap.xml`、`robots.txt`、`llms.txt`、OG 卡片与 Turnstile `hostname` 校验始终使用规范域名（服务端不采信转发头）。
3. 重新应用配置并部署 Ingress：
   ```bash
   kubectl apply -k deploy/k8s
   kubectl apply -f deploy/k8s/ingress.yaml
   ```

### 3.5 集群内国内出站代理

若集群运行在国内云上，推荐在注册首个管理员账号后直接于 `/app/admin` →「**系统设置 → 出站代理**」填写集群内代理 Service 地址（如 `socks5h://proxy-service.proxy-ns.svc.cluster.local:7890`）并开启保存，免重启热生效且密文落库。如需首次启动即初始化，也可向 `ratiowatch-secret` 写入可选键 `RATIOWATCH_PROXY_URL` 并在 `deploy/k8s/deployment.yaml` 设置 `RATIOWATCH_PROXY_ENABLED: "true"`（仅首次缺键写入，绝不覆盖后台已保存配置）。

### 3.6 多副本扩展与滚动升级安全说明

- **无状态应用层 + 分布式锁防重**：倍率监控服务不在容器本地落盘任何业务数据；`ConfigMap` 只存放启动项，站点/认证/Turnstile/探测/通知/代理/公开池全部 7 组运行配置（含首次启动加密落库的 `auth.pepper`）存放在 PostgreSQL `settings` 表中，管理员保存后通过 Redis 版本号自动在多副本间热同步；用户会话共享 PostgreSQL / Redis，且后台 5 分钟定时轮询对每个站点加 **Redis 分布式锁** 互斥探测，多副本同时运行不会重复探测或重复发送告警。
- **首次建表与水平扩容**：全新空库建议首次启动保持 `replicas: 1` 待自动建表就绪，随后即可安全水平扩容（`kubectl -n ratiowatch scale deployment/ratiowatch --replicas=2`）。
- **共享同一密钥环**：所有副本必须挂载同一份 `ratiowatch-secret`（特别是 `RATIOWATCH_SECRET_K1`）并连接同一个 PostgreSQL 与 Redis 实例。

---

## 4. 预编译可执行文件部署（含 systemd）

无需安装 Docker、Go 或 Node.js，直接从 GitHub Releases 下载与目标平台匹配的静态单二进制即可运行（内置全部 Vue 3 控制台资源与 SSR 公开页模板，提供 `linux/amd64`、`linux/arm64`、`darwin/amd64`、`darwin/arm64` 四个平台包）。

### 4.1 下载、校验与解压

以 `linux/amd64` 为例（按实际版本与架构替换 `VERSION`、`OS`、`ARCH`）：

```bash
VERSION=v1.0.0
OS=linux
ARCH=amd64

# 1. 下载发行压缩包与校验清单
curl -fLO "https://github.com/origincoder-org/ratiowatch/releases/download/${VERSION}/ratiowatch_${OS}_${ARCH}.tar.gz"
curl -fLO "https://github.com/origincoder-org/ratiowatch/releases/download/${VERSION}/checksums.txt"

# 2. 校验 SHA-256（Linux 使用 sha256sum，macOS 使用 shasum -a 256）
grep "ratiowatch_${OS}_${ARCH}.tar.gz" checksums.txt | sha256sum -c -

# 3. 解压（包含 ratiowatch、config.example.yaml、README.md、LICENSE）
tar -xzf "ratiowatch_${OS}_${ARCH}.tar.gz"
chmod +x ./ratiowatch
```

### 4.2 准备依赖并编写 `config.yaml`

确保目标主机已可访问 PostgreSQL 16+（已建空库，如 `CREATE DATABASE ratiowatch;`）和 Redis 7+，然后从示例复制配置文件：

```bash
cp config.example.yaml config.yaml
```

编辑 `config.yaml`：
- 将 `Mode` 改为 `pro`（生产模式关闭开发态调试验证码）；
- 填写 `Database.DSN` 中的数据库地址、用户名、密码与库名；
- 填写 `Redis.Addrs`（如本机多项目共用 Redis，指定独立 `Redis.DB` 桶；若带密码/TLS，可填写 `Password` / `TLS: true` 或改用 `URL: "rediss://..."`）；
- 执行 `openssl rand -base64 32` 生成 32 字节 Base64 主密钥填入 `Secrets.Keys.k1`。

> `config.yaml` **只存放启动项**（监听、日志、PostgreSQL、Redis、`Secrets`），并通过 go-zero `conf.UseEnv()` 支持 `${VAR}` 环境变量展开；站点、认证、Turnstile、探测、告警、代理与公开观察池全部 7 组运行配置均在管理员后台 `/app/admin`「系统设置」在线热配置，无需重启。

### 4.3 直接前台启动与验收

```bash
./ratiowatch -f config.yaml
```

新开终端验证健康检查与首页直出：

```bash
curl -fsS --noproxy '*' http://127.0.0.1:8800/api/health
curl -fsS --noproxy '*' http://127.0.0.1:8800/ | grep -o '<h1[^>]*>.*</h1>'
```

随后访问 `http://<服务器IP>:8800/` 点击注册创建账号。

### 4.4 生产级 `systemd` 守护部署（Linux）

仓库提供了加固后的 systemd unit 模板 [`deploy/systemd/ratiowatch.service`](./deploy/systemd/ratiowatch.service)（非 root 系统用户 `ratiowatch`，启用 `NoNewPrivileges`、`PrivateTmp`、`ProtectSystem=strict`、`ProtectHome=true`）：

```bash
# 1. 创建非 root 系统用户与目录
sudo useradd --system --home-dir /opt/ratiowatch --shell /sbin/nologin ratiowatch
sudo install -d -o ratiowatch -g ratiowatch -m 0750 /opt/ratiowatch /etc/ratiowatch

# 2. 安装二进制与配置文件
sudo install -o ratiowatch -g ratiowatch -m 0755 ./ratiowatch /opt/ratiowatch/ratiowatch
sudo install -o ratiowatch -g ratiowatch -m 0640 ./config.yaml /etc/ratiowatch/config.yaml

# 3. （可选）创建环境变量文件，用于 ${VAR} 展开与首次启动 RATIOWATCH_* 初始化（Seed-if-unset）
sudo tee /etc/ratiowatch/ratiowatch.env >/dev/null <<'EOF'
RATIOWATCH_PUBLIC_URL=https://ratiowatch.example.com
# 以下运行配置也可上线后在 /app/admin「系统设置」随时在线热修改（无需重启）：
# RATIOWATCH_PROXY_ENABLED=true
# RATIOWATCH_PROXY_URL=socks5h://127.0.0.1:7890
# RATIOWATCH_TURNSTILE_ENABLED=true
# RATIOWATCH_TURNSTILE_SITE_KEY=0x...
# RATIOWATCH_TURNSTILE_SECRET_KEY=0x...
EOF
sudo chown ratiowatch:ratiowatch /etc/ratiowatch/ratiowatch.env
sudo chmod 0600 /etc/ratiowatch/ratiowatch.env

# 4. 安装并启用 systemd 服务
sudo cp deploy/systemd/ratiowatch.service /etc/systemd/system/ratiowatch.service
sudo systemctl daemon-reload
sudo systemctl enable --now ratiowatch

# 5. 查看运行状态与实时日志
sudo systemctl status ratiowatch
sudo journalctl -u ratiowatch -f
```

---

## 5. 本地源码编译与本地部署

适合二次开发、自定义修改或在无 Docker 环境下从源码编译包含全部前端与 SSR 模板的静态单二进制（零私有依赖，标准公网环境即可编译）。

### 5.1 准备本地 PostgreSQL 与 Redis

可二选一：

- **方式 A（复用本机或已有服务）**：确保本地 PostgreSQL 16+ 已建库 `ratiowatch`、Redis 7+ 正在运行（多项目共用同一本机 Redis 时请分配独立 `Redis.DB` 桶）。
- **方式 B（仅用 Docker 启动数据库与 Redis）**：
  ```bash
  cp .env.example .env
  # 在 .env 中填入 POSTGRES_PASSWORD 与 RATIOWATCH_SECRET_K1
  docker compose up -d postgres redis
  ```
  > 若按方式 B 启动并在宿主机直跑 Go 二进制，请确保本地可通过端口访问容器内 PostgreSQL/Redis（或直接复用本机已暴露 5432 / 6379 的共享容器）。

### 5.2 构建内嵌前端与 Go 单二进制

使用标准 `pnpm` 与 `go build` 完成前端打包（输出至 `cmd/ratiowatch/web/dist` 并由 `go:embed` 内嵌）与 Go 编译：

```bash
(cd cmd/ratiowatch/web && pnpm install --frozen-lockfile && pnpm build)
go build -o bin/ratiowatch ./cmd/ratiowatch
```

如需指定版本信息并产出剥离符号表的静态单二进制，可按如下分步编译：

```bash
# 1. 构建内嵌 Vue 3 前端（输出到 cmd/ratiowatch/web/dist）
cd cmd/ratiowatch/web
corepack enable
corepack prepare pnpm@10.33.0 --activate
pnpm install --frozen-lockfile
pnpm build
cd ../../..

# 2. 静态编译 Go 单二进制
CGO_ENABLED=0 go build -trimpath \
  -ldflags "-s -w -X main.buildVersion=$(git describe --tags --always 2>/dev/null || echo dev)" \
  -o bin/ratiowatch ./cmd/ratiowatch
```

### 5.3 配置与启动验收

```bash
# 1. 复制并编辑本地配置文件（填写 PostgreSQL、Redis 与 32 字节 Base64 Secrets）
cp cmd/ratiowatch/etc/config.example.yaml cmd/ratiowatch/etc/config.yaml

# 2. 启动服务
./bin/ratiowatch -f cmd/ratiowatch/etc/config.yaml
```

新开终端执行健康检查验收：

```bash
curl -fsS --noproxy '*' http://127.0.0.1:8800/api/health
```

---

## 6. 配置分层与全量环境变量说明

倍率监控服务坚持极简配置分层：

- **启动项（`config.yaml`）**：仅保留 `Name`、`Host`、`Port`、`Mode`、`MaxBytes`、`Middlewares`、`Log`、`Database`、`Redis`、`Secrets` 与可选 `Admin`（默认管理员引导）；支持 `${VAR}` 占位符与 `RATIOWATCH_ADMIN_*` 环境变量覆盖，变更需重启。
- **7 组运行配置（PostgreSQL `settings` 表 + 后台热生效）**：站点（`site`）、登录认证（`auth`）、人机验证（`turnstile`）、探测采集（`probe`）、告警通知（`notify`）、出站代理（`proxy`）、公开观察池（`public`）统一在管理员后台 `/app/admin` →「**系统设置**」按组在线修改保存，**无需重启即刻热生效**，多副本通过 Redis 版本号自动同步。
- **环境变量初始化（Seed-if-unset）**：全部 `RATIOWATCH_*` 运行期变量**仅在首次启动且 `settings` 表缺少对应键时初始化写入一次**，绝不覆盖管理员在后台已保存的设置；敏感字段（`proxy.url`、`turnstile.secret_key`、`auth.pepper`）自动经 AES-256-GCM 加密后入库。

以下环境变量适用于 **Docker Compose（`.env`）**、**Kubernetes（`Deployment env` / `Secret`）**、**systemd（`/etc/ratiowatch/ratiowatch.env`）** 与 **本地源码部署**：

| 变量名 | 对应配置项 / `settings` 键 | 必填 | 默认值 | 说明 |
| --- | --- | :---: | --- | --- |
| `POSTGRES_HOST` | `Database.DSN` | K8s 使用 | `postgres` | PostgreSQL 主机地址（`deploy/k8s/configmap.yaml` 使用） |
| `POSTGRES_PORT` | `Database.DSN` | K8s 使用 | `5432` | PostgreSQL 端口（`deploy/k8s/configmap.yaml` 使用） |
| `POSTGRES_SSLMODE` | `Database.DSN` | K8s 使用 | `disable` | PostgreSQL SSL 模式（对接云托管 RDS 时设为 `require`） |
| `POSTGRES_USER` | `Database.DSN` | 否 | `ratiowatch` | PostgreSQL 用户名 |
| `POSTGRES_PASSWORD` | `Database.DSN` | **是** | 无 | PostgreSQL 密码，建议使用 `openssl rand -hex 24` 生成 |
| `POSTGRES_DB` | `Database.DSN` | 否 | `ratiowatch` | PostgreSQL 数据库名称 |
| `REDIS_ADDR` | `Redis.Addrs` | K8s 使用 | `redis:6379` | Redis `host:port` 地址（`deploy/k8s/configmap.yaml` 使用） |
| `RATIOWATCH_SECRET_K1` | `Secrets.Keys.k1` | **是** | 无 | 密钥环 `k1` 主密钥，必须为 32 字节随机数的 Base64 编码（`openssl rand -base64 32`） |
| `RATIOWATCH_ADMIN_EMAIL` | `Admin.Email`（启动项） | 否 | 空 | 可选默认管理员邮箱；与 `RATIOWATCH_ADMIN_PASSWORD` 均留空时沿用「空库首位注册用户自动成为管理员」，二者仅填其一会拒绝启动 |
| `RATIOWATCH_ADMIN_PASSWORD` | `Admin.Password`（启动项） | 否 | 空 | 可选默认管理员初始密码（8..72 字节合法 UTF-8，不裁剪首尾空格，严禁弱口令）；空库启动自动创建管理员，若该邮箱在库中已有未软删账号则仅提权并激活、**保留原密码不覆盖**，已软删账号则复活并写入新密码 |
| `RATIOWATCH_ADMIN_NAME` | `Admin.Name`（启动项） | 否 | `Admin` | 可选默认管理员显示名（不超过 64 字符，留空回退 `Admin`；仅在新建或软删复活时生效） |
| `RATIOWATCH_PORT` | Docker 端口映射 | 否 | `8800` | Docker Compose 宿主机监听端口（容器内部固定监听 `8800`） |
| `RATIOWATCH_PUBLIC_URL` | `site.public_url` | 否 | 空 | 规范公网根地址（如 `https://ratiowatch.example.com`，不带尾部 `/`），驱动 `canonical`、`sitemap.xml`、`robots.txt`、`llms.txt`、OG 卡片与 Turnstile `hostname` 核对；留空时自动回退当前请求域名 |
| `RATIOWATCH_MIRROR_URL` | `site.mirror_url` | 否 | 空 | 可选国内镜像站地址（不带尾部 `/`）；留空时官网页脚不显示镜像位 |
| `RATIOWATCH_REGISTER_ENABLED` | `auth.register_enabled` | 否 | `true` | 是否开放邮箱密码自助注册（`true` / `false`） |
| `RATIOWATCH_AUTH_SESSION_TTL_SECONDS` | `auth.session_ttl_seconds` | 否 | `2592000` | 会话有效期（秒，默认 30 天，范围 `1..31536000`） |
| `RATIOWATCH_AUTH_PEPPER` | `auth.pepper` | 否 | 启动派生 | 选填显式认证 Pepper（至少 32 字符）；留空时首次启动由 `Secrets.Keys` 稳定基础密钥经 `HMAC-SHA256` 派生并加密持久化进 `settings`（只读不可在线修改） |
| `RATIOWATCH_TURNSTILE_ENABLED` | `turnstile.enabled` | 否 | `false` | Turnstile 人机验证总开关（`true` / `false`）；开启时 `site_key` 与 `secret_key` 必填 |
| `RATIOWATCH_TURNSTILE_SITE_KEY` | `turnstile.site_key` | 否 | 空 | Cloudflare Turnstile 公开 Site Key（通过 `GET /api/auth/config` 下发给登录/注册弹框） |
| `RATIOWATCH_TURNSTILE_SECRET_KEY` | `turnstile.secret_key` | 否 | 空 | Cloudflare Turnstile 私钥（AES-256-GCM 加密存库，留空提交保留旧密文，绝不回传前端或写入日志） |
| `RATIOWATCH_TURNSTILE_USE_PROXY` | `turnstile.use_proxy` | 否 | `false` | Turnstile 服务端验签请求是否复用全局出站代理（国内服务器直连 Cloudflare 困难时可设为 `true`） |
| `RATIOWATCH_PROBE_ENABLED` | `probe.enabled` | 否 | `true` | 是否启用后台定时轮询（`true` / `false`，不影响手动探测） |
| `RATIOWATCH_PROBE_INTERVAL_SECONDS` | `probe.interval_seconds` | 否 | `300` | 定时拉取倍率间隔（秒，范围 `60..86400`） |
| `RATIOWATCH_PROBE_TIMEOUT_SECONDS` | `probe.timeout_seconds` | 否 | `15` | 单站上游探测请求超时（秒，范围 `3..60`） |
| `RATIOWATCH_PROBE_MAX_FAIL_STREAK` | `probe.max_fail_streak` | 否 | `3` | 单站连续失败标记为采集异常的阈值（范围 `1..20`） |
| `RATIOWATCH_NOTIFY_ENABLED` | `notify.enabled` | 否 | `true` | 是否启用定时告警外发（`false` 时仅记录 `skipped`，适合本地或预发演练） |
| `RATIOWATCH_PROXY_ENABLED` | `proxy.enabled` | 否 | `false` | 全局出站代理总开关（`true` / `false`）；开启时 `proxy.url` 必填 |
| `RATIOWATCH_PROXY_URL` | `proxy.url` | 否 | 空 | 全局出站代理地址（`http://`、`https://`、`socks5://`、`socks5h://`，AES-256-GCM 加密存库，界面脱敏回显 `scheme://***:port`） |
| `RATIOWATCH_PROXY_FOR_PROBE` | `proxy.for_probe` | 否 | `true` | 中转站 `auto` 模式探测默认是否走代理（`true` / `false`） |
| `RATIOWATCH_PROXY_FOR_TELEGRAM` | `proxy.for_telegram` | 否 | `true` | Telegram 告警是否走代理（`true` / `false`） |
| `RATIOWATCH_PROXY_FOR_ALL_NOTIFY` | `proxy.for_all_notify` | 否 | `false` | 是否令企微/钉钉等全部告警渠道也走代理（`true` / `false`） |
| `RATIOWATCH_PUBLIC_ENABLED` | `public.enabled` | 否 | `true` | 公开观察池、单站档案、快照与动态 OG 总开关 |
| `RATIOWATCH_PUBLIC_DEFAULT_PUBLISH_SNAPSHOT` | `public.default_publish_snapshot` | 否 | `true` | 首页免 Key 试测是否默认勾选「生成可分享公开快照」 |
| `RATIOWATCH_PUBLIC_PROBE_INTERVAL_SECONDS` | `public.probe_interval_seconds` | 否 | `21600` | 公开观察池后台低频巡检间隔秒数（`1800..86400`，默认 6 小时） |
| `RATIOWATCH_PUBLIC_RECHECK_COOLDOWN_SECONDS` | `public.recheck_cooldown_seconds` | 否 | `600` | 单站公开档案页「立即复测」冷却秒数（`60..3600`，默认 10 分钟） |
| `RATIOWATCH_PUBLIC_SNAPSHOT_RATE_LIMIT_PER_MIN` | `public.snapshot_rate_limit_per_min` | 否 | `10` | 单 IP 每分钟创建公开查价快照上限（`1..60`） |
| `RATIOWATCH_PUBLIC_INDEX_MIN_DAYS` | `public.index_min_days` | 否 | `3` | 单站档案入搜索引擎索引与 `sitemap.xml` 的最低观测天数（`1..30`） |

### 6.1 配置示例：关闭公开注册与开启 Cloudflare Turnstile

**推荐方式（免重启热生效）**：登录首个管理员账号，进入 `/app/admin` →「**系统设置**」：
- 在「**登录认证**」组关闭「开放公开注册」并保存；
- 在「**人机验证**」组打开开关、填入 Cloudflare Turnstile 的 `Site Key` 与 `Secret Key`（国内主机可勾选「验签走代理」）并保存；后续只改开关时私钥框留空即保留已有密文。

如需在首次启动空库时预置默认值，也可在 `.env` 中填写（Seed-if-unset，仅空缺时写入）：

```dotenv
# 仅限个人或小团队使用时关闭公开注册
RATIOWATCH_REGISTER_ENABLED=false

# 开启注册与登录 Cloudflare Turnstile 人机验证
RATIOWATCH_TURNSTILE_ENABLED=true
RATIOWATCH_TURNSTILE_SITE_KEY=0x4AAAAAAA...
RATIOWATCH_TURNSTILE_SECRET_KEY=0x4AAAAAAA...
# 若服务器在国内且已配置全局出站代理，可按需让验签请求也走代理：
# RATIOWATCH_TURNSTILE_USE_PROXY=true
```

> **Fail-Closed 安全语义**：若仅配置了 `site_key` 或 `secret_key` 其中之一、密文异常，或开启开关但缺少密钥，系统会自动进入**拒绝侧（Misconfigured）**：前端弹框提示配置不完整，服务端对注册与登录请求返回 `400017`（绝不静默放行）。未启用 Turnstile 时官网页面零外部 Cloudflare 脚本加载。

---

## 7. 国内服务器出站代理专章

当倍率监控服务部署在国内云主机时，部分海外中转站或 `api.telegram.org` 可能无法直连。服务原生支持由部署者统一配置出站代理，且与国内企微/钉钉直连互不冲突。

### 7.1 在线热配置与首次启动初始化

**推荐方式**：直接登录管理员后台 `/app/admin` →「**系统设置 → 出站代理**」开启开关、填写代理地址并保存，**免重启热生效**并同步全部副本；后续调整路由开关时留空代理地址框即可保留已加密的旧地址。

如需首次部署空库时通过 `.env`（或 K8s `Secret`/`Deployment`、systemd `ratiowatch.env`）自动初始化（Seed-if-unset）：

```dotenv
RATIOWATCH_PROXY_ENABLED=true
# 强烈推荐使用 socks5h://，由代理节点远端解析 DNS，避免本地 DNS 污染
# Docker Compose 访问宿主机代理用 host.docker.internal；裸机/systemd 直接用 127.0.0.1；K8s 用代理 Service 域名
RATIOWATCH_PROXY_URL=socks5h://host.docker.internal:7890
# 默认探测与 Telegram 走代理，企业微信和钉钉保持直连（延迟更低、更稳定）
RATIOWATCH_PROXY_FOR_PROBE=true
RATIOWATCH_PROXY_FOR_TELEGRAM=true
RATIOWATCH_PROXY_FOR_ALL_NOTIFY=false
```

若代理开启了鉴权，支持标准凭据格式：

```dotenv
RATIOWATCH_PROXY_URL=socks5h://proxyuser:proxypass@host.docker.internal:7890
```

> **配置变更提示**：`.env` 仅在首次启动且 `settings` 表无对应键时初始化一次；服务上线后，请直接在 `/app/admin` →「**系统设置 → 出站代理**」修改保存，无需重启即刻热生效。

### 7.2 为什么优先推荐 `socks5h://`？

- `socks5://` 会先在本机/容器（国内 DNS）解析目标域名再把 IP 交给代理，遇到被污染的域名（如 `api.telegram.org`）依然会连接失败；
- `socks5h://`（带 `h`）会把**域名原文**直接转发给远端代理节点解析，彻底绕过本地 DNS 污染。

### 7.3 连接宿主机 Clash / mihomo / v2ray

- **裸机 / systemd 部署**：代理监听 `127.0.0.1:7890` 即可，在 `/etc/ratiowatch/ratiowatch.env` 中直接填 `RATIOWATCH_PROXY_URL=socks5h://127.0.0.1:7890`，无需对外暴露代理端口。
- **Docker Compose 部署**：`docker-compose.yml` 已默认配置 `extra_hosts: ["host.docker.internal:host-gateway"]`，容器内可直接通过 `host.docker.internal` 访问宿主机端口：
  1. **代理端监听设置**：在宿主机 Clash / mihomo 中开启 `allow-lan: true`（或令 `mixed-port` / `socks-port` 监听 `0.0.0.0:7890` 或 Docker 网桥地址如 `172.17.0.1:7890`，**切勿将无密码代理端口暴露到公网网卡**）。
  2. **宿主机防火墙**：如启用了 `ufw` / `firewalld`，仅对 Docker 网桥网段（如 `172.16.0.0/12`）放行 `7890` 端口，禁止公网入站访问代理端口：
     ```bash
     # ufw 示例（按实际 Docker 网桥子网调整）
     sudo ufw allow from 172.16.0.0/12 to any port 7890 proto tcp
     ```
  3. **同网容器代理**：如果代理服务也跑在 Docker 中，将其加入同一个 Compose 网络后，直接填服务名即可（如 `socks5h://mihomo:7890`）。
- **Kubernetes 部署**：将代理部署为集群内 ClusterIP Service，按 `<svc>.<namespace>.svc.cluster.local:<port>` 写入 `ratiowatch-secret` 的 `RATIOWATCH_PROXY_URL`。

### 7.4 出口代理侧安全纵深建议（重要）

为防止任何潜在的 DNS 重绑定或代理穿透风险，倍率监控服务在走代理前仍会强制校验目标站点为合法公开域名（禁止裸 IP、`localhost`、`.local`、`.internal`）、强制 HTTPS 与 4 MiB 响应上限；但连接代理节点本身允许为本机或内网地址。**强烈建议在出口代理端同时配置私有网段拒绝规则**，形成双层纵深防御：

```yaml
# Clash / mihomo rules 示例：禁止代理客户端访问宿主机回环、云厂商元数据与私网网段
rules:
  - IP-CIDR,127.0.0.0/8,REJECT,no-resolve
  - IP-CIDR,10.0.0.0/8,REJECT,no-resolve
  - IP-CIDR,172.16.0.0/12,REJECT,no-resolve
  - IP-CIDR,192.168.0.0/16,REJECT,no-resolve
  - IP-CIDR,169.254.0.0/16,REJECT,no-resolve
  - IP-CIDR,100.64.0.0/10,REJECT,no-resolve
  - IP-CIDR6,::1/128,REJECT,no-resolve
  - IP-CIDR6,fc00::/7,REJECT,no-resolve
  - IP-CIDR6,fe80::/10,REJECT,no-resolve
```

> 代理地址 `proxy.url` 经 AES-256-GCM 加密后持久化在 `settings` 表中，管理员后台仅脱敏回显 `scheme://***:port`；所有普通用户接口仅返回布尔值 `proxy_configured`，日志、数据库排查记录与报错信息中严禁输出代理地址或账号密码。

---

## 8. 密钥环 `Secrets` 生成与轮换指南

配置文件中的 `Secrets` 密钥环用于 AES-256-GCM 静态加密数据库中的告警渠道凭据（`alert_channels.config_cipher`）与 `settings` 表中的系统密字段（`auth.pepper`、`proxy.url`、`turnstile.secret_key`）。每条密文在数据库中按 `v1.<key_id>.<base64>` 格式保存，天然支持零停机平滑轮换。首次启动若库中尚无 `auth.pepper`，会优先采用 `RATIOWATCH_AUTH_PEPPER` 或由基础密钥派生并加密落库（此后不可修改），后续轮换 `Secrets.Current` 只要保留旧密钥即不会影响既有密码与会话。

### 8.1 轮换步骤（以 Docker Compose 为例）

1. **生成新密钥 `k2`**（32 字节 Base64）：
   ```bash
   openssl rand -base64 32
   ```
2. **在 `.env` 中追加新变量**（**保留原 `RATIOWATCH_SECRET_K1` 不删**）：
   ```dotenv
   RATIOWATCH_SECRET_K1=<原有的 k1 密钥>
   RATIOWATCH_SECRET_K2=<新生成的 k2 密钥>
   ```
3. **在 `docker-compose.yml` 的 `ratiowatch.environment` 中透传 `RATIOWATCH_SECRET_K2`**，并在 `deploy/config.docker.yaml` 中切换 `Current` 为 `k2` 同时保留 `k1`：
   ```yaml
   Secrets:
     Current: k2
     Keys:
       k1: "${RATIOWATCH_SECRET_K1}"
       k2: "${RATIOWATCH_SECRET_K2}"
   ```
4. **重启服务**：
   ```bash
   docker compose up -d ratiowatch
   ```
   重启后，所有新写入或重新保存的密文自动采用 `k2` 加密，而历史由 `k1` 加密的数据仍由 `k1` 无缝解密读取。

> Kubernetes（更新 `ratiowatch-secret` 与 `configmap.yaml` 并滚动重启）及裸机/systemd（更新 `/etc/ratiowatch/config.yaml` 并 `systemctl restart ratiowatch`）遵循完全相同的双密钥过渡流程。
>
> **重要警告**：请始终在 `Secrets.Keys` 中保留仍在使用的旧密钥（如 `k1`），直到确认 `alert_channels` 与 `settings` 表中全部历史密文均已重新加密为 `v1.k2.*`；否则既有渠道凭据与系统密字段（含 `auth.pepper`）将无法解密。

---

## 9. Nginx / Caddy HTTPS 反向代理与规范域名配置

生产环境建议在前端挂载 Nginx、Caddy 或 Kubernetes Ingress 终止 HTTPS，并在 `/app/admin` →「**系统设置 → 站点**」（`site.public_url`，或首次启动设置 `RATIOWATCH_PUBLIC_URL`）显式配置规范公网域名：
- 服务端出于安全（走拒绝侧）仅使用连接对端地址（`RemoteAddr`）与直接请求头，不采信客户端可伪造的转发头；
- 显式配置 `site.public_url` / `RATIOWATCH_PUBLIC_URL` 后，SSR 公开页 `canonical`、`/robots.txt`、`/sitemap.xml`、`/llms.txt`、OG 卡片与 Turnstile `hostname` 校验均可稳定输出准确公网域名。

### 9.1 配置规范公网域名

登录管理员后台进入 `/app/admin` →「**系统设置 → 站点**」填写规范公网根地址（末尾不带 `/`）保存即刻热生效；或在首次部署空库前通过 `.env` 初始化：

```dotenv
RATIOWATCH_PUBLIC_URL=https://ratiowatch.example.com
```

首次启动初始化后如需修改，直接在管理员后台热保存即可（无需重启）。若前端挂载反向代理且需要按真实访客 IP 做细粒度限频，建议直接在 Nginx / Caddy / Ingress 或 CDN 边缘层配置限流策略。

### 9.2 Nginx 反向代理示例

以下配置完整透传 Go SSR 公开页（`/`、`/guide`、`/deploy`、`/en*`）、Vue SPA（`/app`、`/login`、`/register`）、机器入口（`/robots.txt`、`/sitemap.xml`、`/llms.txt`、`/og-cover.png`）与后端 `/api/`：

```nginx
server {
    listen 80;
    listen [::]:80;
    server_name ratiowatch.example.com;
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl http2;
    listen [::]:443 ssl http2;
    server_name ratiowatch.example.com;

    ssl_certificate     /etc/letsencrypt/live/ratiowatch.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/ratiowatch.example.com/privkey.pem;
    ssl_protocols       TLSv1.2 TLSv1.3;

    # 与后端 MaxBytes (1 MiB) 保持对齐，留少量余量
    client_max_body_size 2m;

    # 统一反代至倍率监控服务，不拦截 /robots.txt、/sitemap.xml、/llms.txt、/og-cover.png 与 SSR 公开页
    location / {
        proxy_pass http://127.0.0.1:8800;
        proxy_http_version 1.1;

        proxy_set_header Host $host;

        proxy_connect_timeout 10s;
        proxy_read_timeout    60s;
        proxy_send_timeout    60s;
    }
}
```

### 9.3 Caddy 反向代理示例（自动 HTTPS）

```caddyfile
ratiowatch.example.com {
    encode zstd gzip
    reverse_proxy 127.0.0.1:8800 {
        header_up Host {host}
    }
}
```

> **Cloudflare / WAF 提示**：若套用 Cloudflare，且希望搜索引擎与 AI 检索正常索引你的公开官网，请前往 Cloudflare Dashboard → **Security → Bots** 确认未开启 `Block AI Scrapers and Crawlers` 与 `Managed robots.txt`，确保 `/robots.txt`、`/sitemap.xml`、`/llms.txt` 与首页对 `GPTBot`、`ClaudeBot`、`PerplexityBot` 返回 `200 OK`。

---

## 10. 安全架构与边界说明

- **零 API Key 与只读定位**：仅请求公开倍率接口，不存储任何中转站 API Key/Cookie/Token，不转发推理请求。
- **纵深 SSRF 拦截**：
  - 入口校验：强制 `https://`、拒绝裸 IP / `localhost` / `.local` / `.internal`、禁止路径穿越（`..`/`//`）；
  - 拨号校验：所有直连探测与 Webhook 外发均校验解析后的全部目标 IP，拦截私网、回环、链路本地、CGNAT（`100.64.0.0/10`）、未指定及保留网段；
  - 传输边界：禁止跨域名重定向（探测最多 3 次同源、告警外发一律禁重定向），响应体硬上限 `4 MiB`。
- **认证与密码学安全**：用户密码使用 Argon2id + 服务端 `auth.pepper`（首次启动从 `RATIOWATCH_AUTH_PEPPER` 或 `Secrets.Keys` 派生并 AES-256-GCM 加密持久化进 `settings` 表，后台只读不可改）哈希，登录失败防时间侧信道枚举；会话令牌服务端仅存哈希，注销或账号停用立即失效；可在管理员后台按需热开启 Cloudflare Turnstile 人机验证拦截批量注册与撞库攻击。
- **数据完整性守护**：核心业务对象（站点、关注分组、渠道）一律软删；审计日志、探测日志、告警事件与投递记录在数据库层挂载 `BEFORE DELETE` 触发器强制只追加保留。
- **最小权限运行**：Docker / Kubernetes 运行时基于 `alpine:3.21` 非 root 用户并丢弃全部 Linux Capabilities；systemd 模板以专用非 root 系统用户配合 `ProtectSystem=strict` 与 `NoNewPrivileges=true` 运行。

---

## 11. PostgreSQL 备份、恢复与版本升级

### 11.1 定时备份数据库

> **关键提醒**：请务必将密钥环主密钥（`RATIOWATCH_SECRET_K1`，以及若显式设置了 `RATIOWATCH_AUTH_PEPPER`）与数据库备份文件**安全离线保管**。没有原始密钥环，即使恢复数据库也无法解密历史渠道凭据并校验既有账号密码。

```bash
# Docker Compose 导出并压缩备份
set -a && source .env && set +a
docker compose exec -T postgres pg_dump -U "${POSTGRES_USER:-ratiowatch}" "${POSTGRES_DB:-ratiowatch}" \
  | gzip > "ratiowatch_$(date +%F_%H%M%S).sql.gz"
```

### 11.2 从备份恢复

```bash
set -a && source .env && set +a

# 1. 停止应用写入，保持 PostgreSQL 运行
docker compose stop ratiowatch

# 2. 重建干净数据库并导入备份
docker compose exec -T postgres psql -U "${POSTGRES_USER:-ratiowatch}" -d postgres \
  -c "DROP DATABASE IF EXISTS \"${POSTGRES_DB:-ratiowatch}\";" \
  -c "CREATE DATABASE \"${POSTGRES_DB:-ratiowatch}\";"

gunzip -c ratiowatch_2026-12-11_120000.sql.gz \
  | docker compose exec -T postgres psql -U "${POSTGRES_USER:-ratiowatch}" -d "${POSTGRES_DB:-ratiowatch}"

# 3. 启动应用并验收
docker compose start ratiowatch
curl -fsS --noproxy '*' "http://127.0.0.1:${RATIOWATCH_PORT:-8800}/api/health"
```

### 11.3 版本升级

升级前均请先完成 PostgreSQL 数据库备份（见 11.1）：

- **Docker Compose**：
  ```bash
  git pull --ff-only
  docker compose up -d --build
  docker compose logs -f --tail=100 ratiowatch
  ```
- **Kubernetes**：更新 `deploy/k8s/deployment.yaml` 中的镜像 tag（如 `ghcr.io/origincoder-org/ratiowatch:v1.1.0`）后执行 `kubectl apply -k deploy/k8s` 与 `kubectl -n ratiowatch rollout status deployment/ratiowatch`。
- **预编译可执行文件 / systemd**：下载新版本校验解压后替换 `/opt/ratiowatch/ratiowatch`，执行 `sudo systemctl restart ratiowatch` 并检查 `journalctl -u ratiowatch -n 50`。

倍率监控服务默认保持 `Database.AutoMigrate: true`，新版本启动时会自动建表并补齐新增字段；如某次大版本发布附带说明性的手工迁移步骤，请先按 Release Notes 提示执行后再重启。

> **老版本平滑升级说明**：新版本启动时自动建表（`settings`、`settings_logs`）并执行 `EnsureAuthPepper`——若原部署未启用 `settings` 表，会自动沿用相同算法派生并加密落库 `auth.pepper`，确保已有账号密码与在线会话零失效。如老版 `config.yaml` 中仍留有 `Site`/`Auth`/`Probe`/`Notify`/`Proxy`/`Turnstile`/`Public` 静态段，建议按 `config.example.yaml` 精简为纯启动项，并在 `/app/admin`「系统设置」在线热维护全部 7 组运行配置。

---

## 12. 故障排查清单

| 现象 | 常见原因 | 排查与解决方法 |
| --- | --- | --- |
| 启动报错 `Secrets: key "k1": cryptox: master key must be base64 of 32 bytes` | `RATIOWATCH_SECRET_K1` 未替换占位符，或长度不是 32 字节 Base64 | 执行 `openssl rand -base64 32` 重新生成并更新配置/Secret，随后重启服务 |
| 启动报错 PostgreSQL 连接/鉴权失败 | 首次启动后修改了 `POSTGRES_PASSWORD`，但数据卷/PVC 保留了旧密码 | 恢复原密码，或在 PostgreSQL 中执行 `ALTER USER` 同步新密码（全新环境可清空卷后重建，**注意清卷会删除数据**） |
| K8s Pod 卡在 `CreateContainerConfigError` | 未在执行 `kubectl apply -k deploy/k8s` 前创建 `ratiowatch-secret` | 按第 3.1 节执行 `kubectl -n ratiowatch create secret generic ratiowatch-secret ...` 后 Pod 会自动恢复 |
| systemd 启动报错无法读取 `/etc/ratiowatch/config.yaml` | 配置文件或二进制属主/权限未授权给 `ratiowatch` 系统用户 | 执行 `sudo chown -R ratiowatch:ratiowatch /opt/ratiowatch /etc/ratiowatch` 与 `sudo chmod 0640 /etc/ratiowatch/config.yaml` 后重启 |
| 容器内开启出站代理后报错 `connection refused` | 宿主机 Clash / mihomo 未开启 `allow-lan`，或宿主机防火墙拦截了 Docker 网桥流量 | 开启 `allow-lan: true` 并放行 Docker 网桥到代理端口；在容器内验证连通性后重试 |
| Telegram 告警发送超时或报错 | 国内服务器未开启代理，或代理协议写了 `socks5://` 导致本地 DNS 被污染 | 将 `RATIOWATCH_PROXY_URL` 改为 `socks5h://...`，确保 `RATIOWATCH_PROXY_ENABLED=true` 且 `RATIOWATCH_PROXY_FOR_TELEGRAM=true` |
| 挂了 Nginx / Ingress 后多用户频繁触发 `429` 限频 | 服务端仅按直连对端地址（`RemoteAddr`）限频，不采信可伪造转发头，反代场景下多用户共享反代 IP | 在 Nginx / Caddy / Ingress 或 CDN 边缘层按真实访客 IP 限频，并可在 `/app/admin` →「系统设置 → 公开观察池」按需调大限频阈值（即时热生效） |
| 公开页 `canonical` 或 `sitemap.xml` 域名显示为 `http://127.0.0.1:8800` | 未设置 `site.public_url`，服务端仅回退直连请求 Host（不采信转发头） | 前往 `/app/admin` →「系统设置 → 站点」填写公网根地址 `https://你的域名` 保存即热生效（首次启动也可用 `RATIOWATCH_PUBLIC_URL` 初始化） |
| 登录/注册弹框提示「服务端人机验证配置不完整」或提交返回 `400017` | 仅填写了 `site_key` 或 `secret_key` 其中之一，或服务端无法访问 `challenges.cloudflare.com` | 前往 `/app/admin` →「系统设置 → 人机验证」核对并补齐双密钥保存；若服务器位于国内无法直连 Cloudflare，开启全局出站代理并打开「验签走代理」即时热生效 |
| `docker compose up` 后服务健康检查不通过 | 端口冲突或数据库/Redis 尚未就绪 | 执行 `docker compose logs ratiowatch` 查看具体错误行，必要时在 `.env` 修改 `RATIOWATCH_PORT` |
