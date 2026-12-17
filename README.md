# Qingyu CertDNS

[![CI](https://github.com/qingyu-org/CertDNS/actions/workflows/ci.yml/badge.svg)](https://github.com/qingyu-org/CertDNS/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/qingyu-org/CertDNS?sort=semver)](https://github.com/qingyu-org/CertDNS/releases)
[![License](https://img.shields.io/github/license/qingyu-org/CertDNS)](LICENSE)

English | [简体中文](README_zh.md)

Qingyu CertDNS is a self-hosted platform for SSL certificate automation and domain DNS management. It is built on
[Certimate](https://github.com/certimate-go/certimate) (MIT) and keeps its workflow engine, ACME certificate issuance,
deployment and renewal capabilities, while adding first-class DNS zone and record management.

## Features

- **Certificate automation**: ACME certificate issuance (single, multi-domain, wildcard, IP), DNS-01 and HTTP-01
  challenges, multiple CAs, visual workflows, scheduled renewal and certificate monitoring.
- **160+ deployment targets**: Kubernetes, CDN, WAF, load balancers, panels, SSH, local files, S3, and more.
- **DNS management (new)**:
  - Manage DNS zones per provider authorization, with partial management (choose one or several domains).
  - Zone overview with record count, provisioning time, expiry date, expiry status and last sync time.
  - Record browser with filters (keyword, type, line, status), create / edit / delete, enable / disable, batch
    operations, and full change logs.
- **Notifications**: email, Discord, Slack, Telegram, DingTalk, Feishu, WeCom, Webhook and more.
- **Single binary**: PocketBase (SQLite) embedded, zero external dependencies, low resource usage.
- **Responsive UI**: Ant Design based interface aligned with Certimate, with light/dark themes and mobile support.

## Quick Start

### Binary

Download the archive for your platform from [GitHub Releases](https://github.com/qingyu-org/CertDNS/releases), then:

```bash
./qingyu-certdns serve --http 127.0.0.1:8090
```

Open `http://127.0.0.1:8090` and create the superuser account on first launch.

### Docker

```bash
docker run -d \
  --name qingyu-certdns \
  -p 8090:8090 \
  -v qingyu-certdns-data:/app/pb_data \
  ghcr.io/qingyu-org/certdns:latest
```

Or with `docker/docker-compose.yml`:

```bash
cd docker
docker compose up -d
```

## DNS Management

1. Add a provider authorization on the **Authorizations** page and enable **Manage DNS resolution**. If the provider
   supports DNS management, its remote domain list is fetched immediately so you can select one or more domains to manage.
2. Managed domains appear in the **DNS** menu and sidebar. The DNS page lists zone status, record count, expiry date and
   last sync time with filtering and batch actions.
3. Open a zone to manage records: search, filter by type/line/status, add, edit, delete, enable/disable, batch sync, and
   inspect the change log.

Supported DNS management providers: **Cloudflare**, **Aliyun DNS**, **Huawei Cloud DNS** and **Tencent Cloud DNSPod**.
Other providers remain available for certificate issuance.

Notes and current limitations:

- Expiry dates are refreshed automatically through RDAP when the TLD supports it; you can also maintain dates manually
  and lock them against automatic updates. RDAP coverage varies by registry and TLD.
- Per-record enable/disable is shown only where the provider exposes a native toggle (for example, Cloudflare does not).
  Batch operations, record types, TTL ranges, lines, proxying and remarks also follow each provider's capabilities.
- Expiry reminders reuse Certimate notification credentials and are sent from the scheduled maintenance job (or manually
  from reminder settings); configure at least one notification credential to receive them.
- Domain records are synchronized as a local snapshot reconciled with each provider, so record changes should be made
  in Qingyu CertDNS while a zone is managed. If a remote mutation succeeds but refreshing the snapshot fails, the UI
  reports a warning with the sync error and the zone sync job retries on its schedule.
- Provider record lists are paged; if a zone exceeds the adapter's pagination safety cap, synchronization aborts with
  an error instead of writing an incomplete snapshot.
- Huawei Cloud DNS uses `enterpriseProjectId` (when configured on the authorization) to filter discovered domains and
  accepts an optional `region` config value or the `QINGYU_HUAWEICLOUD_REGION` environment variable (default
  `cn-north-4`). Tencent Cloud `projectId` is not used by the DNSPod DNS management API.

## Development

Requirements: Go 1.26.12 (pinned in CI, Docker and `go.mod`), Node.js 24+ and npm 11+.

```bash
# 1. Build the web UI
cd ui && npm ci && npm run build && cd ..

# 2. Run locally on loopback
go run . serve --http 127.0.0.1:8090
```

Useful checks:

```bash
gofmt -l ./cmd ./internal ./migrations ./pkg/core ./pkg/logging ./pkg/sdk3rd ./pkg/sdk3rd-patched ./pkg/sdk3rd-trimmed ./pkg/utils main.go
go vet ./...
go test ./...
cd ui && npm run lint && npm run lint:strict && npm run build
```

### Upstream synchronization

This repository keeps [Certimate](https://github.com/certimate-go/certimate) as the `upstream` remote:

```bash
git fetch upstream
git rebase upstream/main
# Rewrite any newly added upstream imports to the local module path, then resolve conflicts.
./scripts/rewrite-upstream-imports.sh
go build ./...
```

## License

[MIT](LICENSE). Based on [Certimate](https://github.com/certimate-go/certimate), Copyright (c) 2024 Yoan.Liu and
Copyright (c) 2025 certimate-go.
