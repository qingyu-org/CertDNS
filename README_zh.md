# 清羽 CertDNS（Qingyu CertDNS）

[![CI](https://github.com/qingyu-org/CertDNS/actions/workflows/ci.yml/badge.svg)](https://github.com/qingyu-org/CertDNS/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/qingyu-org/CertDNS?sort=semver)](https://github.com/qingyu-org/CertDNS/releases)
[![License](https://img.shields.io/github/license/qingyu-org/CertDNS)](LICENSE)

[English](README.md) | 简体中文

清羽 CertDNS 是一个自托管的 SSL 证书自动化与域名 DNS 管理平台。项目基于 [Certimate](https://github.com/certimate-go/certimate)（MIT）
二次开发，保留其工作流引擎、ACME 证书申请、部署与自动续签能力，并新增完整的域名解析管理功能。

## 功能特性

- **证书自动化**：支持 ACME 证书申请（单域名、多域名、泛域名、IP 证书）、DNS-01 与 HTTP-01 验证、多 CA、可视化工作流、
  定时续签与证书监控。
- **160+ 部署目标**：Kubernetes、CDN、WAF、负载均衡、面板、SSH、本地文件、S3 等。
- **域名解析管理（新增）**：
  - 按授权纳管 DNS 域名，支持选择一个或多个域名进行部分纳管。
  - 域名列表展示解析记录数、纳管时间、到期时间、到期状态与最近同步时间，并支持到期提醒。
  - 解析记录支持关键词、类型、线路、状态筛选，新增、编辑、删除、启用/停用、批量操作与变更日志。
- **消息通知**：邮件、Discord、Slack、Telegram、钉钉、飞书、企业微信、Webhook 等。
- **单二进制部署**：内嵌 PocketBase（SQLite），无外部依赖，资源占用低。
- **响应式界面**：基于 Ant Design，与 Certimate 设计语言一致，支持浅色/暗色主题与移动端。

## 快速开始

### 二进制

从 [GitHub Releases](https://github.com/qingyu-org/CertDNS/releases) 下载对应平台的压缩包，解压后运行：

```bash
./qingyu-certdns serve --http 127.0.0.1:8090
```

访问 `http://127.0.0.1:8090`，首次启动时创建超级管理员账号。

### Docker

```bash
docker run -d \
  --name qingyu-certdns \
  -p 8090:8090 \
  -v qingyu-certdns-data:/app/pb_data \
  ghcr.io/qingyu-org/certdns:latest
```

或使用 `docker/docker-compose.yml`：

```bash
cd docker
docker compose up -d
```

## 域名解析管理

1. 在「授权凭据」页面添加服务商授权，并开启「纳管 DNS 解析」。支持域名管理的服务商会立即拉取域名列表，可勾选一个或多个域名进行纳管。
2. 纳管后的域名会出现在左侧「域名解析」菜单与侧边栏域名列表中。域名列表展示到期时间、记录数、状态与同步时间，支持筛选与批量操作。
3. 进入域名后管理解析记录：搜索、按类型/线路/状态筛选、新增、编辑、删除、启用/停用、批量同步，并查看变更日志。

支持域名管理的服务商：**Cloudflare**、**阿里云 DNS**、**华为云 DNS**、**腾讯云 DNSPod**。其他服务商仍可正常用于证书申请。

说明与当前限制：

- 到期时间会在 TLD 支持时通过 RDAP 自动刷新；也可以手动维护并锁定，避免被自动刷新覆盖。RDAP 覆盖率因注册局与 TLD 而异。
- 单条记录启用/停用仅在服务商提供原生能力时显示（例如 Cloudflare 暂不支持）；记录类型、TTL 范围、解析线路、代理与备注等也以服务商能力为准。
- 到期提醒复用 Certimate 的通知授权，由定时维护任务发送（也可在提醒设置中手动执行），需先配置至少一个通知渠道。
- 解析记录以本地快照与各服务商对账同步，域名纳管期间建议在清羽 CertDNS 中修改解析记录。若远端变更已成功但快照刷新失败，界面会提示同步异常原因，并由定时同步任务稍后重试。
- 服务商记录列表按页拉取；若记录数超出适配器的分页安全上限，同步会直接报错中止，不会写入不完整快照。
- 华为云云 DNS 在授权配置了 `enterpriseProjectId` 时会按企业项目筛选待纳管域名，并支持在授权配置中提供 `region` 或通过环境变量 `QINGYU_HUAWEICLOUD_REGION` 指定区域（默认 `cn-north-4`）。腾讯云 `projectId` 不会被 DNSPod 域名解析 API 使用。

## 开发

环境要求：Go 1.26.12（CI、Docker 与 `go.mod` 已固定此补丁版本）、Node.js 24+、npm 11+。

```bash
# 1. 构建前端
cd ui && npm ci && npm run build && cd ..

# 2. 本地调试（仅监听回环地址）
go run . serve --http 127.0.0.1:8090
```

常用检查：

```bash
gofmt -l ./cmd ./internal ./migrations ./pkg/core ./pkg/logging ./pkg/sdk3rd ./pkg/sdk3rd-patched ./pkg/sdk3rd-trimmed ./pkg/utils main.go
go vet ./...
go test ./...
cd ui && npm run lint && npm run lint:strict && npm run build
```

### 同步上游

仓库保留了 [Certimate](https://github.com/certimate-go/certimate) 作为 `upstream` 远端：

```bash
git fetch upstream
git rebase upstream/main
# 将上游新增文件中的模块引用改写为本地模块路径，然后解决冲突
./scripts/rewrite-upstream-imports.sh
go build ./...
```

## 开源协议

[MIT](LICENSE)。基于 [Certimate](https://github.com/certimate-go/certimate)，Copyright (c) 2024 Yoan.Liu，
Copyright (c) 2025 certimate-go。
