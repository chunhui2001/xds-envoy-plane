# xds-envoy-plane

[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Envoy](https://img.shields.io/badge/xDS-Delta%20ADS-AC6199)](https://www.envoyproxy.io/docs/envoy/latest/api-docs/xds_protocol)
[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)
[![Roadmap](https://img.shields.io/badge/Roadmap-live-d4a056)](https://chunhui2001.github.io/xds-envoy-plane/)

**多租户 Envoy 控制面**：用 Delta ADS 下发 LDS / CDS / RDS / EDS，并把鉴权、限流、访问日志、请求改写拆成可独立扩缩的 sidecar。

[English](README.md) · [简体中文](README.zh-CN.md) · **[开发路线图](https://chunhui2001.github.io/xds-envoy-plane/)** · [路线图源稿](docs/ROADMAP.md)

---

本仓是 **数据面执行层**，不是 Kubernetes Gateway API 控制器，也不是客户门户。运维或上层业务控制面写入 listener / route / cluster；本进程把它编译成 Envoy 资源，并让已连接的代理保持一致。

定位是 **通用可编程网关**：链上 JSON-RPC、REST、gRPC，以及后续的 OpenAI 兼容流量，都是同一控制面上的 listener 画像，而不是三套产品。

## 目录

- [功能](#功能)
- [架构](#架构)
- [技术栈](#技术栈)
- [快速开始](#快速开始)
- [配置](#配置)
- [仓库结构](#仓库结构)
- [路线图](#路线图)
- [文档](#文档)
- [参与贡献](#参与贡献)
- [许可证](#许可证)

## 功能

| 能力 | 现状 |
| --- | --- |
| **xDS** | Aggregated Discovery，默认 **Delta gRPC**（仍可切 SotW）。按租户从 YAML + MySQL 重建快照，只 `Apply` 到本进程已连接的 node。 |
| **多副本** | MySQL 唯一事实源。Redis Stream `xds:notify` 把写入扇出到所有 plane。ADS 粘滞单流；`STRICT_DNS` + 定时对账覆盖故障转移。 |
| **并发控制** | MySQL 租户 `revision`。写入成功才 bump；HTTP 带回版本；陈旧更新走 `If-Match` / `409`。 |
| **进程角色** | `all` · `xds` · `sidecar`。sidecar 可与 ADS 分开扩缩。 |
| **ext_authz** | gRPC 鉴权 sidecar；API Key 与身份头（`x-user-id` 等）供后续 filter 使用。 |
| **限流 RLS** | Envoy Rate Limit Service，**七种算法**：令牌桶、漏桶、固定窗口、滑动窗口、滑动日志、GCRA、并发。默认进程内 L1 令牌桶，fail-open。 |
| **ALS** | Access Log Service，可选写入 ClickHouse / 文件 / 标准输出。 |
| **ext_proc** | Header / JSON-RPC 改写与缓存钩子；也可把 filter 指到外部处理器。 |
| **Filter 目录** | 按 listener 组装 HCM：Authz、RLS、rewrite、ext_proc、压缩、请求体上限、Lua RPC / 头 / cluster 注入、ALS、流量镜像。 |
| **运维台** | Jet + Bootstrap / Tailwind：listener、cluster、route、upstream、访问日志。 |
| **REST API** | `/api/listeners|clusters|routes|endpoints/:tenantID`，以及 revision、健康 endpoint 查询。 |

**不在本仓：** 租户计费、OIDC 客户门户、Kubernetes CRD、完整复刻 Envoy AI Gateway。这些归业务控制面或旁路 sidecar，见 [路线图](https://chunhui2001.github.io/xds-envoy-plane/)。

## 架构

```
                         STRICT_DNS / xDS VIP :18100
  Envoy ── Delta ADS ──►  plane-a · plane-b · plane-c
  (粘滞单流)                  │         │         │
                              └────┬────┴────┬────┘
                                   │         │
                    HTTP API / UI ─┘         │
                                             ▼
                    ┌────────────────────────────────────┐
                    │  MySQL   配置 + t_tenant_revision   │
                    │  Redis   xds:notify · 节点登记      │
                    │          RLS / ALS 账本             │
                    │  ClickHouse   访问日志（可选）       │
                    └────────────────────────────────────┘

  默认 HCM 链
    Authz  →  RLS  →  ExtRewrite  →  router
         ╲         ╲         ╲
      ext_authz   RLS gRPC   ext_proc     （sidecar 角色）
```

多副本三条原则：

1. **事实源只有 MySQL。** 谁接到管理请求谁写库，无主从 plane。
2. **热缓存不共享。** 每台 plane 只给自己身上的 Envoy 推 xDS。
3. **变更用通知扇出。** 提交后发 Redis Stream；各副本 `ReBuild(tenant)` 再 `Apply` 本地流。定时对账补丢通知。

```mermaid
flowchart LR
  subgraph clients
    UI[运维台 / REST]
    E[Envoy]
  end

  subgraph plane[xds-envoy-plane]
    HTTP[Gin HTTP]
    ADS[Delta ADS]
    B[xds_builder]
    S[sidecars]
  end

  subgraph store
    DB[(MySQL)]
    R[(Redis)]
    CH[(ClickHouse)]
  end

  UI --> HTTP
  HTTP --> DB
  HTTP -->|notify| R
  R --> ADS
  E -->|ADS| ADS
  E --> S
  ADS --> B
  B --> DB
  S --> R
  S --> CH
```

## 技术栈

| 层 | 选型 |
| --- | --- |
| 语言 | Go 1.26 |
| xDS | [`envoyproxy/go-control-plane`](https://github.com/envoyproxy/go-control-plane) |
| RPC | gRPC + Protobuf |
| HTTP / UI | [Gin](https://github.com/gin-gonic/gin)、[Jet](https://github.com/CloudyKit/jet)、Bootstrap 5、Tailwind |
| CLI | [Kong](https://github.com/alecthomas/kong)（`-c`、`-r`） |
| 配置 | YAML（`goccy/go-yaml`） |
| 持久化 | MySQL（`go-sql-driver`），可选只读副本 |
| 通知 / 缓存 | Redis 7（`go-redis`）、Ristretto |
| 日志 / ALS | zerolog、lumberjack；ClickHouse 可选 |
| 数据面 | Envoy Proxy（`config/` 内 Delta ADS bootstrap） |
| 打包 | Docker Compose、Make |

## 快速开始

**依赖：** Go 1.26+、MySQL、Redis；若要连数据面再准备 Envoy。

```bash
git clone https://github.com/chunhui2001/xds-envoy-plane.git
cd xds-envoy-plane

# 先改 config/bootstrap-plane.yaml：MySQL、Redis、端口、admin。
make run-plane

# 可选：RLS 单独进程
make run-rls

envoy -c ./config/bootstrap-delta-ads.yaml --log-level info
```

控制台与 JSON API 在 `xds_plane_port`（本机默认 **8120**）。Compose：

```bash
make up-plane         # 固定 plane-a / plane-b
make up-plane-scale   # --scale xds-envoy-plane=2
make up-rls           # 独立 RLS 容器
```

```bash
go test ./...
make vet
```

## 配置

主文件：[config/bootstrap-plane.yaml](config/bootstrap-plane.yaml)。

| 字段 | 含义 |
| --- | --- |
| `server.role` | `all`（默认）、`xds`、`sidecar` |
| `server.server_mode` | `delta`（默认）或 `sotw` |
| `server.plane_id` | 实例身份；`XDS_PLANE_ID` 优先；空则 hostname |
| `server.xds_server_port` | Aggregated xDS gRPC |
| `server.xds_plane_port` | HTTP API + UI |
| `server.sidecar_server_port_*` | ext_authz / RLS / ALS / ext_proc |
| `server.reconcile_interval` | 对账周期（默认 20s；负数关闭） |
| `data_sources` | MySQL；写始终走主库 |
| `redis` | 通知流、节点登记、RLS/ALS |
| `listeners` / `clusters` | 启动资源，与库在 `ReBuild` 时合并 |

## 仓库结构

```
api/            JSON 接口
controllers/    HTML 控制台
core/           xDS 资源、Delta 缓存、Redis 通知
service/        持久化、revision、下发
xds_builder/    YAML + DB → LDS/CDS/RDS/EDS
xds_server/     ADS、RLS 算法、authz、ALS、ext_proc
servers/        HTTP / health / shadow
config/         plane、Envoy、compose bootstrap
views/          Jet 模板
docs/           设计文档 + GitHub Pages 路线图
```

## 路线图

产品方向与交付状态见 **[路线图落地页](https://chunhui2001.github.io/xds-envoy-plane/)**（GitHub Pages）。

同一份内容在 [docs/ROADMAP.md](docs/ROADMAP.md)。控制面多副本迭代 I0–I17 见 [docs/控制面分布式部署-迭代计划.md](docs/控制面分布式部署-迭代计划.md)（I0–I15 已完成，I16–I17 暂缓）。

| 阶段 | 重点 |
| --- | --- |
| 已交付 | Delta ADS、sidecar、七种限流算法、多副本通知与故障转移 |
| 当前 | 开源包装、CI、不依赖私有实验环境的 quickstart |
| 下一步 | 通用网关：计量可配、API Key / 套餐限流、body 改写、cluster 凭证 |
| 之后 | 薄 LLM 画像（OpenAI 兼容透传 + 抽 token）；可选旁路 AIGW ext_proc |
| 不做 | Gateway API CRD、MCP 产品层、计费门户、复刻 Envoy AI Gateway |

首次启用 GitHub Pages：仓库 **Settings → Pages → Source = GitHub Actions**（工作流 [`.github/workflows/pages.yml`](.github/workflows/pages.yml)）。也可选 **Deploy from a branch → `/docs`**。

## 文档

| 文档 | 内容 |
| --- | --- |
| [落地页](https://chunhui2001.github.io/xds-envoy-plane/) | 功能、技术栈、竞品对比、架构取舍、甘特图 |
| [控制面分布式部署.md](docs/控制面分布式部署.md) | 多副本方案 |
| [控制面分布式部署-技术选型.md](docs/控制面分布式部署-技术选型.md) | STRICT_DNS / Redis vs etcd |
| [限流方案.md](docs/限流方案.md) | RLS 算法与 descriptor |
| [envoy-ai-gateway-gap.md](docs/envoy-ai-gateway-gap.md) | 通用网关 vs Envoy AI Gateway |
| [cloud-api-gap-improvements.md](docs/cloud-api-gap-improvements.md) | 哪些能力应放到业务 CP |

## 参与贡献

欢迎 Issue 与 Pull Request。

1. 提交前 `make fmt`。
2. 一个 PR 只做一件事。
3. 控制面行为优先补 `service/` 或 `xds_server/` 测试。
4. 不要提交密钥、Infura key、或带真实口令的 `bootstrap-*.yaml`。

## 许可证

Apache License 2.0，见 [LICENSE](LICENSE)。

Envoy / Envoy Proxy 为 Envoy 项目商标。本仓与 Envoy、CNCF 无隶属关系。
