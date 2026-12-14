English | [简体中文](./README.zh-CN.md)

# RatioWatch

[![License: MIT](https://img.shields.io/badge/License-MIT-0088cc.svg)](./LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27+-00add8.svg)](https://go.dev/)
[![Vue 3](https://img.shields.io/badge/Vue-3-42b883.svg)](https://vuejs.org/)
[![Docker Compose](https://img.shields.io/badge/Docker%20Compose-Ready-2496ed.svg)](./DEPLOYMENT.md#2-docker-compose-一键部署)
[![Kubernetes](https://img.shields.io/badge/Kubernetes-Kustomize-326ce5.svg)](./deploy/k8s/README.md)
[![Releases](https://img.shields.io/badge/Binary-Linux%20%7C%20macOS-111827.svg)](https://github.com/origincoder-org/ratiowatch/releases)

> **RatioWatch** (`origincoder-org/ratiowatch`) is an MIT open-source, **keyless** AI API relay group multiplier monitor and public price-transparency archive for **Sub2API** and **New API**. Paste any relay URL to inspect public group multipliers with **zero API keys, cookies, or login**, generate shareable permanent price snapshots (`/en/r/{id}`), browse verifiable 30-day public site archives (`/en/sites`), or track 5-minute daily diffs and threshold alerts via WeCom, DingTalk, Telegram, Feishu (Lark), or generic HMAC-SHA256 JSON Webhook.
>
> **Complementary with Veridrop**: Verify model authenticity and quality with Veridrop (using an API key), and monitor multiplier transparency, silent hikes, and group renames **keyless** with RatioWatch — see [Veridrop vs RatioWatch](https://ratiowatch.org/en/compare/veridrop-vs-ratiowatch).

**Live Service**: [https://ratiowatch.org/en](https://ratiowatch.org/en) · [Public Directory (`/en/sites`)](https://ratiowatch.org/en/sites) · [Veridrop vs RatioWatch](https://ratiowatch.org/en/compare/veridrop-vs-ratiowatch) · [Monthly Reports (`/en/reports`)](https://ratiowatch.org/en/reports)

**Quick Navigation**: [What Problem It Solves](#what-problem-it-solves) · [Screenshots](#screenshots) · [Public Archives & Core Features](#public-archives--core-features) · [Quick Start (4 Deployment Modes)](#quick-start) · [Documentation](#documentation) · [Security & Neutrality Boundaries](#security--neutrality-boundaries) · [Community](#community)

---

## What Problem It Solves

AI API relays built on **Sub2API** or **New API** can adjust group multipliers, rename groups, or remove tiers at any time. RatioWatch solves six recurring operational and transparency pain points:

| Pain Point | How RatioWatch Solves It |
| --- | --- |
| **Silent multiplier hikes go unnoticed**<br>A relay quietly raises a group from `1.00×` to `1.50×`, and you only notice after burning your balance | Polls public multiplier endpoints every 5 minutes against yesterday's `Asia/Shanghai` baseline; highlights changes and fires alerts the moment a group moves or exceeds your per-group upper cap (e.g. `1.20×`) |
| **Fear of leaking API keys to third-party tools**<br>You only want pricing transparency, not to hand over API keys, cookies, or session tokens | Strictly read-only against public relay endpoints (**zero API keys, tokens, or cookies collected or stored**); paste any relay URL on the homepage for an instant keyless check |
| **No shareable proof or long-term public price history**<br>One-off screenshots are easy to dispute and give no visibility into whether a relay hikes prices repeatedly | Opt-in permanent keyless snapshots (`/en/r/{id}`) with pure-Go `1200×630` OG cards and 2x PNG export, plus verifiable public directory (`/en/sites`), 30-day site transparency archives (`/en/site/{host}`), and anonymized monthly reports (`/en/reports`) |
| **Unclear division between model authenticity and pricing transparency**<br>Checking whether models are genuine vs. tracking whether group multipliers quietly change require different trust models | Clear two-step workflow documented at [`/en/compare/veridrop-vs-ratiowatch`](https://ratiowatch.org/en/compare/veridrop-vs-ratiowatch): test model authenticity with Veridrop, then monitor multiplier stability keyless with RatioWatch |
| **Alert fatigue or missed alerts**<br>Separate alerts for daily diff and cap breach, noisy micro-adjustments, or repeated notifications every 5 minutes | Merges same-round diff and cap breaches, aggregates multi-group events per site into 1 structured bilingual (`zh`/`en`) push, and offers per-site mute, increase-only, and integer minimum-delta filters (never suppressing cap breaches) |
| **Group renames or removals break monitoring history**<br>Renaming a group silently breaks alerts and drops 30-day price curves | Sub2API tracks groups by stable `group_id` (seamless rename alerts showing old/new names); New API alerts on missing groups with candidate suggestions and **one-click rebind** preserving 30-day curves and caps |

---

## Screenshots

> All screenshots below come from the real RatioWatch UI with sanitized demo data, illustrating keyless homepage checks and the multi-user monitoring console.

### 1. Keyless Homepage Checker & Shareable Snapshots

Paste any relay URL (clean host is extracted automatically) with zero signup and zero API keys. RatioWatch auto-detects Sub2API or New API, lists live group multipliers, and optionally generates a permanent shareable snapshot (`/en/r/{id}`) with an exportable 2x PNG card.

![RatioWatch Keyless Homepage Checker](assets/preview-home.png)

### 2. Daily Diff Board & Threshold Highlighting

Cuts over at `Asia/Shanghai 00:00`, overwrites today's latest multipliers in place every 5 minutes against yesterday's baseline, highlights threshold breaches in red, and surfaces candidate groups for one-click rebinding when groups disappear.

![RatioWatch Daily Diff Board and Threshold Highlights](assets/preview-today.png)

### 3. 30-Day Step Trend Curve + Upper Threshold Line

Retains authentic daily snapshots (never fabricating pre-onboarding `0×` data points) and renders 7–90 day (default 30-day) step curves alongside a dashed upper-threshold reference line.

![RatioWatch 30-Day Step Chart with Threshold Reference Line](assets/preview-trend.png)

### 4. Structured Multi-Channel Alerts (WeCom / DingTalk / Telegram / Feishu / Webhook)

Native WeCom Webhook, DingTalk (optional `HMAC-SHA256` signing), Telegram Bot (with `socks5h://` proxy support), **Feishu (Lark)** interactive cards (optional signing), and **generic JSON Webhook** (`HMAC-SHA256` signature + strict SSRF protection). Supports same-round per-site alert aggregation, bilingual (`zh`/`en`) templates, delivery health tracking, and AES-256-GCM encryption at rest.

![RatioWatch Structured Multi-Channel Alerts](assets/preview-alert.png)

---

## Public Archives & Core Features

### Public Price-Transparency Archives & GEO Engine

- **Permanent Keyless Snapshots (`/r/{id}` & `/en/r/{id}`)**: Opt-in shareable price records generated directly from homepage checks, protected by 10-minute content-hash deduplication (`reused: true`), pure-Go `1200×630` dynamic OG PNG cards (`/og/r/{id}.png`, zero CGO / zero headless browser), and one-click browser Canvas 2x PNG export.
- **Public Relay Directory (`/sites` & `/en/sites`)**: Filterable, verifiable directory of publicly observed Sub2API and New API relays by protocol, 30-day zero-hike status, recent changes, median ratio (low to high), and neutral verification badges—strictly factual with zero subjective star ratings. If a featured partner/sponsor site is configured via `public.featured_site_url`, it is separately labeled and does not affect the ordering of remaining sites or objective historical records.
- **Site Transparency Archives (`/site/{host}` & `/en/site/{host}`)**: Objective KPIs (group count, min/median/max multipliers, observed days, 30-day change count), 30-day step charts, rename/removal timelines, live recheck (cooldown-protected), dynamic OG PNG (`/og/site/{host}.png`), and a transparent dispute/takedown appeal flow (soft-blocked sites return HTTP `410 Gone`).
- **Veridrop vs RatioWatch Comparison (`/compare/veridrop-vs-ratiowatch`)**: Bilingual, objective breakdown of the two-step workflow—verify model authenticity with Veridrop, then monitor multiplier hikes keyless with RatioWatch.
- **Monthly Observation Reports (`/reports` & `/reports/{yyyy-mm}`)**: Anonymized monthly statistics aggregating observed relays, zero-hike rates, multiplier hike/drop distributions, and rename/removal events.
- **Lightweight Admin Console (`/app/admin`)**: Role-gated (`role == admin`) console with 3 focused tabs—Public Directory Management (batch seed import with SSRF validation, neutral badges, soft-block/restore), Appeals & Monthly Reports (appeal handling with transactional soft-block, one-click monthly draft generation & publishing), and **System Settings** (hot-configuring all 7 runtime groups—Site, Auth, Turnstile, Probe, Notify, Proxy, Public Pool—with zero restart and Redis multi-replica sync, while `config.yaml` stays minimal with startup items only and `RATIOWATCH_*` seeds missing keys on first boot).

### Private Monitoring Console & Engineering Highlights

- **Dual-Protocol Auto-Detection**: Native parsers for Sub2API (default `/api/v1/model-plaza`) and New API (default `/api/pricing`), with optional custom relative paths.
- **Exact `int64` Precision**: All multipliers (`1.00× = 1,000,000` micro-ratios) and deltas (`+1.00% = +100` bps) use integer arithmetic—zero floating-point drift.
- **Strict Public/Private Isolation**: Private user sites in `/app` (`monitored_sites`) are **never** leaked or synced into the public observation pool; the public pool runs on its own isolated 6-hour low-frequency scheduler.
- **5-Channel Encrypted Delivery & Bilingual Push**: Native WeCom, DingTalk (`HMAC-SHA256` signing), Telegram Bot, **Feishu (Lark)** interactive cards (optional signing), and **generic JSON Webhook** (`HMAC-SHA256` `X-RatioWatch-Signature` with strict SSRF dialer & no redirects). All credentials are encrypted at rest with AES-256-GCM, masked in APIs/UI, tracked with test & latest real delivery health status, and rendered in Chinese or English per user preference.
- **Site Remarks, Noise Reduction & Same-Round Aggregation**: Optional per-site remarks (searchable and shown in alerts), mute toggle (events stay logged in history while deliveries record `skipped`), increase-only mode, integer minimum-delta threshold (`min_delta_bps`—never suppressing cap breaches, renames, removals, or site errors), and per-site same-round aggregation into 1 structured summary message.
- **Alert History, Probe Logs & Workbench Productivity**: Read-only paginated alert history with per-channel delivery breakdowns and per-site probe logs; interactive KPI cards (including cap-exceeded, missing, and error sites), server-side multi-column sorting, global-view inline quick actions, and dialog group search, bulk select, and batch cap editing.
- **Self-Service Account & Session Control**: Update nickname and preferred notification language (`zh`/`en`), change password (rate-limited, revoking all other active sessions immediately while keeping the current session signed in), and inspect or revoke active device sessions.
- **Outbound Proxy & Per-Site Override**: Admin-configured `http://` / `https://` / `socks5://` / `socks5h://` outbound proxy (defaults: probe + Telegram via proxy; WeCom/DingTalk/Feishu/Webhook direct), with per-site `auto` / `proxy` / `direct` selection.
- **SMTP-Free Multi-User Isolation & Optional Turnstile**: Email + password registration with Argon2id hashing, DB-backed sessions, and optional fail-closed Cloudflare Turnstile human verification on login/register (zero external scripts loaded when unset); supports optional startup default admin bootstrap via `Admin` / `RATIOWATCH_ADMIN_*` (or falls back to the first registered user automatically becoming admin when unset), and all user sites, thresholds, and alert channels are strictly tenant-isolated.

---

## Quick Start

RatioWatch ships as a single Go binary with embedded Vue 3 SPA and Go `html/template` SSR public pages, supporting **Docker Compose**, **Kubernetes (Kustomize)**, **Pre-built Binaries (with systemd)**, and **Source Builds**.

### Option 1: Docker Compose (Recommended)

Bring up the full stack (Go single binary + embedded SPA/SSR + PostgreSQL 17 + Redis 8) in 3 steps:

```bash
cp .env.example .env
# Edit .env and set a strong POSTGRES_PASSWORD and RATIOWATCH_SECRET_K1 (run: openssl rand -base64 32)
docker compose up -d
```

### Option 2: Kubernetes (Native Kustomize, No Helm Required)

Create the namespace and secret, then apply the native manifests in [`deploy/k8s/`](./deploy/k8s/README.md):

```bash
kubectl create namespace ratiowatch --dry-run=client -o yaml | kubectl apply -f -
kubectl -n ratiowatch create secret generic ratiowatch-secret \
  --from-literal=POSTGRES_PASSWORD="$(openssl rand -hex 24)" \
  --from-literal=RATIOWATCH_SECRET_K1="$(openssl rand -base64 32)"
kubectl apply -k deploy/k8s
```

### Option 3: Pre-built Single Binary (Linux / macOS + systemd)

Download a static binary from [GitHub Releases](https://github.com/origincoder-org/ratiowatch/releases) (no Docker, Go, or Node required; production unit template at [`deploy/systemd/ratiowatch.service`](./deploy/systemd/ratiowatch.service)):

```bash
tar -xzf ratiowatch_linux_amd64.tar.gz
cp config.example.yaml config.yaml   # Configure PostgreSQL, Redis, and 32-byte Base64 Secrets
./ratiowatch -f config.yaml
```

### Option 4: Build from Source

Requires Go 1.27+, Node.js 24+ (`corepack` pnpm 10.33.0), PostgreSQL, and Redis:

```bash
(cd cmd/ratiowatch/web && pnpm install --frozen-lockfile && pnpm build)
go build -o bin/ratiowatch ./cmd/ratiowatch
cp cmd/ratiowatch/etc/config.example.yaml cmd/ratiowatch/etc/config.yaml
./bin/ratiowatch -f cmd/ratiowatch/etc/config.yaml
```

### Verify & Open

```bash
curl -fsS --noproxy '*' http://127.0.0.1:8800/api/health
```

- Public Homepage & Keyless Checker: `http://127.0.0.1:8800/en` (Chinese: `http://127.0.0.1:8800/`)
- Public Relay Ratio Directory: `http://127.0.0.1:8800/en/sites`
- Register First Admin Account (when `RATIOWATCH_ADMIN_*` is unset): `http://127.0.0.1:8800/register`
- Multi-User Monitoring Console: `http://127.0.0.1:8800/app`
- Admin Console (bootstrapped or first-registered admin): `http://127.0.0.1:8800/app/admin`

> For managed RDS/Redis integration, `socks5h://` outbound proxies, HTTPS reverse proxies, keyring rotation, and backups, see [`DEPLOYMENT.md`](./DEPLOYMENT.md).

---

## Documentation

| Document | Audience | Summary |
| --- | --- | --- |
| [简体中文说明 (`README.zh-CN.md`)](./README.zh-CN.md) | Chinese Readers | Full Chinese overview, screenshots, public archives, and quick start |
| [Usage Guide (`USAGE.md`)](./USAGE.md) | End Users & Admins | Keyless check & `/r/{id}` snapshots, `/sites` & `/site/{host}` archives, appeals, 5 alert channels (WeCom/DingTalk/Telegram/Feishu/Webhook), alert history & probe logs, noise-reduction policies, account/session management, `/app/admin` console, and FAQ (Chinese) |
| [Deployment Guide (`DEPLOYMENT.md`)](./DEPLOYMENT.md) | Operators & Self-Hosters | Docker Compose, Kubernetes, pre-built binaries (`systemd`), source builds, env vars, `socks5h://` proxy, HTTPS, and backup/restore (Chinese) |
| [Kubernetes Manifests (`deploy/k8s/README.md`)](./deploy/k8s/README.md) | Cluster Operators | Native Kustomize manifests, external RDS/Redis, Ingress, and multi-replica scaling |
| [License (`LICENSE`)](./LICENSE) | Everyone | MIT License |

---

## Security & Neutrality Boundaries

1. **Read-Only Monitor, Never an API Gateway**: Polls public relay multiplier endpoints only. **Never forwards inference traffic, never collects or stores user API keys, cookies, or tokens**, and never assigns subjective star ratings; if a featured partner/sponsor site exists (`public.featured_site_url`), it is separately labeled and never alters remaining site ordering or objective historical records.
2. **Strict Public/Private Isolation**: Private sites added inside `/app` are never exposed to `/sites`, `/site/{host}`, or `/sitemap.xml`. Public entries come strictly from opt-in keyless snapshots or admin/official submissions, with full dispute/takedown support (`410 Gone`).
3. **Defense-in-Depth SSRF Protection**: Enforces `https://` on public hostnames; rejects raw IPs, `localhost`, `.local`, `.internal`, and private/loopback/CGNAT targets at dial time; forbids cross-host redirects; caps responses at `4 MiB`; restricts outbound proxy configuration exclusively to admins via `/app/admin` (or first-boot `RATIOWATCH_*` env seeding).
4. **Encrypted Secrets, Optional Turnstile & Zero Private Dependencies**: Alert channel credentials and secret system settings (`proxy.url`, `turnstile.secret_key`, `auth.pepper`) are encrypted at rest with AES-256-GCM bound to context AAD, masked/redacted in logs and APIs, and never echoed in plaintext (blank submits preserve existing ciphertexts). Built on Go (go-zero), Vue 3, PostgreSQL, and Redis with zero private Go module dependencies—fully auditable from source.

---

## Tech Stack

- **Backend**: Go 1.27+, go-zero, GORM (PostgreSQL 17), go-redis (Redis 8), Go `html/template` SSR, pure-Go PNG OG renderer (`/og/r/{id}.png`, `/og/site/{host}.png`), dynamic sharded `/sitemap.xml`, `/robots.txt` (17 AI crawlers allowed), `/llms.txt`
- **Frontend**: Vue 3, TypeScript, Vite, Tailwind CSS (embedded in the single binary for `/app`, `/app/admin`, `/login`, `/register`)
- **Delivery**: Multi-arch non-root Alpine Docker image, native Kubernetes Kustomize manifests, Linux/macOS static binaries (`amd64`/`arm64`), `systemd` service unit

---

## Community

Scan to join the community groups for deployment help, feedback, and release updates:

<table>
  <tr>
    <td align="center">
      <img src="assets/qq-group.png" alt="QQ Group QR Code" width="200" /><br />
      <strong>QQ Group</strong>
    </td>
    <td align="center">
      <img src="assets/wechat-group.png" alt="WeChat Group QR Code" width="200" /><br />
      <strong>WeChat Group</strong>
    </td>
  </tr>
</table>

---

## License & Feedback

Released under the [MIT License](./LICENSE). Bug reports, feature ideas, and pull requests are welcome at [GitHub Issues](https://github.com/origincoder-org/ratiowatch/issues).
