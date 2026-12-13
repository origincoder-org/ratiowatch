# RatioWatch Kubernetes 原生 Kustomize 部署指南

本目录提供开箱即用的原生 Kubernetes 清单（基于 `kubectl apply -k`，无需 Helm），默认在同一命名空间 `ratiowatch` 内拉起 `ratiowatch`、PostgreSQL 17（`StatefulSet` + 5Gi PVC）与 Redis 8（`StatefulSet` + 1Gi PVC）。

> 完整参数说明、国内代理纵深规则、密钥轮换与故障排查请一并参阅仓库根目录的 [部署手册 (`DEPLOYMENT.md`)](../../DEPLOYMENT.md)。

---

## 1. 快速启动

### 步骤 1：创建命名空间与密钥（切勿将真实密钥提交到 Git）

```bash
kubectl create namespace ratiowatch --dry-run=client -o yaml | kubectl apply -f -

kubectl -n ratiowatch create secret generic ratiowatch-secret \
  --from-literal=POSTGRES_PASSWORD="$(openssl rand -hex 24)" \
  --from-literal=RATIOWATCH_SECRET_K1="$(openssl rand -base64 32)"
```

> 请将生成的 `RATIOWATCH_SECRET_K1` 离线安全备份。该主密钥用于 AES-256-GCM 静态加密数据库中的告警渠道凭据与系统密字段（如出站代理地址、Turnstile 私钥与首次启动落库的 `auth.pepper`）；丢失后将无法解密历史密文。

### 步骤 2：使用 Kustomize 一键应用清单

```bash
kubectl apply -k deploy/k8s
```

### 步骤 3：检查状态与验收健康接口

```bash
kubectl -n ratiowatch get pods,svc,pvc
kubectl -n ratiowatch rollout status deployment/ratiowatch

# 本地端口转发验收
kubectl -n ratiowatch port-forward svc/ratiowatch 8800:8800
```

在另一终端执行：

```bash
curl -fsS --noproxy '*' http://127.0.0.1:8800/api/health
```

随后打开 `http://127.0.0.1:8800/` 点击注册创建账号（空库默认首位注册用户自动成为管理员）。

> **可选：启动预置默认管理员**（推荐用于自动化编排或提前关闭公开注册的场景）：在 `ratiowatch-secret` 追加 `--from-literal=RATIOWATCH_ADMIN_PASSWORD="<8..72字节强密码>"`，并在 `deploy/k8s/deployment.yaml` 设置 `RATIOWATCH_ADMIN_EMAIL`（及可选 `RATIOWATCH_ADMIN_NAME`）后重新 `kubectl apply -k deploy/k8s`。若该邮箱在库中已有未软删账号，启动时仅提权并激活，保留原密码不覆盖。

---

## 2. 对接外部托管 PostgreSQL (RDS) 与 Redis

生产环境推荐直接使用云厂商托管的 PostgreSQL 16/17 与 Redis 7/8：

1. 在 `kustomization.yaml` 中移除（或在独立 Kustomize overlay 中排除）`postgres.yaml` 与 `redis.yaml`。
2. 在 `deployment.yaml` 中将数据库连接环境变量指向托管实例：
   - `POSTGRES_HOST`、`POSTGRES_PORT`、`POSTGRES_USER`、`POSTGRES_DB`
   - `POSTGRES_SSLMODE` 改为 `require`（或云厂商要求的值）
   - `REDIS_ADDR` 指向托管 Redis 地址
3. 若托管 Redis 开启了认证或 TLS：
   - 在 `ratiowatch-secret` 中新增 `REDIS_PASSWORD`（或完整连接串 `REDIS_URL`，如 `rediss://:password@host:6379/0`），并在 `deployment.yaml` 通过 `secretKeyRef` 注入；
   - 在 `configmap.yaml` 的 `Redis` 段补充 `Password: "${REDIS_PASSWORD}"` 与 `TLS: true`，或直接改用 `URL: "${REDIS_URL}"`（`URL` 与 `Addrs` 二选一，不可同时配置）。

---

## 3. 国内集群配置出站代理（`socks5h://`）

若集群位于国内、无法直连海外中转站或 `api.telegram.org`，优先使用 `socks5h://`（由代理端远端解析 DNS，避免本地 DNS 污染）：

1. **推荐（在线热配置）**：部署就绪并注册首个管理员账号后，直接进入 `/app/admin` →「**系统设置**」→「**出站代理**」，填写集群内代理地址（如 `socks5h://proxy-service.proxy-ns.svc.cluster.local:7890`）并开启保存，**无需重启 Pod** 即刻热生效并同步全部副本，地址以 AES-256-GCM 加密存库。
2. **首次启动初始化（Seed-if-unset）**：若希望首次建库时自动写入，可在 `ratiowatch-secret` 写入 `RATIOWATCH_PROXY_URL` 并在 `deployment.yaml` 将 `RATIOWATCH_PROXY_ENABLED` 设为 `"true"` 后执行 `kubectl apply -k deploy/k8s`：
   ```bash
   kubectl -n ratiowatch create secret generic ratiowatch-secret \
     --from-literal=POSTGRES_PASSWORD="<已有密码>" \
     --from-literal=RATIOWATCH_SECRET_K1="<已有主密钥>" \
     --from-literal=RATIOWATCH_PROXY_URL="socks5h://proxy-service.proxy-ns.svc.cluster.local:7890" \
     --dry-run=client -o yaml | kubectl apply -f -
   ```
3. `RATIOWATCH_*` 仅在首次启动且 `settings` 表缺少对应键时初始化一次，绝不覆盖管理员后台已保存的设置；完整配置说明请参考 [部署手册 (`DEPLOYMENT.md`)](../../DEPLOYMENT.md#6-配置分层与全量环境变量说明)。

---

## 4. 启用 Ingress 与 HTTPS

1. 复制示例文件并替换为你的域名与 TLS 证书 Secret：
   ```bash
   cp deploy/k8s/ingress.example.yaml deploy/k8s/ingress.yaml
   ```
2. 在 `/app/admin` →「系统设置 → 站点」填写规范公网根地址 `https://你的域名`（末尾不带 `/`）热生效，或首次启动前在 `deploy/k8s/deployment.yaml` 设置 `RATIOWATCH_PUBLIC_URL=https://你的域名`，以确保 SSR 公开页 `canonical`、`/sitemap.xml`、`/robots.txt`、`/llms.txt`、OG 卡片与 Turnstile 域名校验始终使用规范公网域名（服务端出于安全不采信转发头，无需配置代理网段）。
3. 应用变更：
   ```bash
   kubectl apply -k deploy/k8s
   kubectl apply -f deploy/k8s/ingress.yaml
   ```

---

## 5. 升级与多副本扩容说明

- **版本升级**：生产环境建议将 `deployment.yaml` 中的镜像 tag 固定为具体发布版本（例如 `ghcr.io/origincoder-org/ratiowatch:v1.0.0`）。升级前请先备份 PostgreSQL，修改镜像 tag 后执行 `kubectl apply -k deploy/k8s` 触发滚动更新。`Database.AutoMigrate` 默认常开，启动时自动补齐新表/新列。
- **多副本水平扩容**：应用层本身无本地文件状态，`ConfigMap` 只放启动项，全部 7 组运行配置（含首次启动持久化进库的 `auth.pepper`）存放在 PostgreSQL `settings` 表中并通过 Redis 版本号在多副本间自动热同步；用户会话共享 PostgreSQL / Redis，后台 5 分钟定时探测按站点加 **Redis 分布式锁**（`redislock`），多副本不会重复探测或制造告警洪峰。建议：
  1. 首次全新空库初始化建议保持 `replicas: 1` 待表结构建表完成后再按需扩容（`kubectl -n ratiowatch scale deployment/ratiowatch --replicas=2`）；
  2. 所有副本必须共享同一份 `ratiowatch-secret`（尤其是 `RATIOWATCH_SECRET_K1`）与同一个 PostgreSQL / Redis 实例。
