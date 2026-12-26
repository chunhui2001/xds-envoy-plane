# xds-envoy-plane

[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Envoy](https://img.shields.io/badge/xDS-Delta%20ADS-AC6199)](https://www.envoyproxy.io/docs/envoy/latest/api-docs/xds_protocol)
[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)
[![Roadmap](https://img.shields.io/badge/Roadmap-live-d4a056)](https://chunhui2001.github.io/xds-envoy-plane/)

**A multi-tenant Envoy control plane** that pushes LDS / CDS / RDS / EDS over Delta ADS, with split-out sidecars for authorization, rate limiting, access logs, and request mutation.

[English](README.md) · [简体中文](README.zh-CN.md) · **[Roadmap](https://chunhui2001.github.io/xds-envoy-plane/)** · [Roadmap (source)](docs/ROADMAP.md)

---

xds-envoy-plane is a **data-plane execution layer**, not a Kubernetes Gateway API controller and not a customer portal. Operators and an optional business control plane write listeners, routes, and clusters; this process turns that intent into Envoy resources and keeps connected proxies in sync.

It is a **generic programmable gateway**: JSON-RPC, REST, gRPC, and (later) OpenAI-compatible traffic are listener profiles on the same control plane — not separate products.

## Table of contents

- [Features](#features)
- [Architecture](#architecture)
- [Tech stack](#tech-stack)
- [Quick start](#quick-start)
- [Configuration](#configuration)
- [Repository layout](#repository-layout)
- [Roadmap](#roadmap)
- [Documentation](#documentation)
- [Contributing](#contributing)
- [License](#license)

## Features

| Area | What ships today |
| --- | --- |
| **xDS** | Aggregated Discovery Service over **Delta gRPC** (SotW still available). Per-tenant snapshots rebuilt from YAML + MySQL, applied only to connected nodes. |
| **Multi-replica** | Shared MySQL as source of truth. Redis Stream `xds:notify` fans a write out to every plane. Sticky ADS stays on one replica; `STRICT_DNS` + reconcile cover failover. |
| **Concurrency** | Tenant `revision` in MySQL. Writes bump the revision; HTTP responses return it; `If-Match` / `409` on stale updates. |
| **Roles** | `all` · `xds` · `sidecar`. Sidecars scale independently of the ADS process. |
| **ext_authz** | gRPC authorization sidecar; API keys and identity headers (`x-user-id`, …) for downstream filters. |
| **Rate limit (RLS)** | Envoy Rate Limit Service with **seven algorithms**: token bucket, leaky bucket, fixed window, sliding window, sliding log, GCRA, concurrency. Default path is an in-process L1 token bucket (fail-open). |
| **ALS** | Access Log Service → ClickHouse (optional) or files / stdout. |
| **ext_proc** | Header / JSON-RPC rewrite and cache hooks; filter can also point at an external processor. |
| **Filter catalog** | Per-listener HCM chain: Authz, RLS, rewrite, ext_proc, compressor, max request bytes, Lua RPC / header / cluster inject, ALS, traffic shadow. |
| **Ops UI** | Jet + Bootstrap / Tailwind console for listeners, clusters, routes, upstreams, and access logs. |
| **REST API** | `/api/listeners|clusters|routes|endpoints/:tenantID` plus revision and healthy-endpoint queries. |

**Not this repo:** tenant billing, OIDC customer portals, Kubernetes CRDs, or a full Envoy AI Gateway clone. Those belong in a business control plane or a sidecar binary — see the [roadmap](https://chunhui2001.github.io/xds-envoy-plane/).

## Architecture

```
                         STRICT_DNS / xDS VIP :18100
  Envoy ── Delta ADS ──►  plane-a · plane-b · plane-c
  (one sticky stream)         │         │         │
                              └────┬────┴────┬────┘
                                   │         │
                    HTTP API / UI ─┘         │
                                             ▼
                    ┌────────────────────────────────────┐
                    │  MySQL   config + t_tenant_revision │
                    │  Redis   xds:notify · node registry │
                    │          RLS / ALS ledgers          │
                    │  ClickHouse   access logs (opt.)    │
                    └────────────────────────────────────┘

  Envoy filter chain (default)
    Authz  →  RLS  →  ExtRewrite  →  router
         ╲         ╲         ╲
      ext_authz   RLS gRPC   ext_proc     (sidecar role)
```

Three rules the distributed plane is built on:

1. **MySQL is the only source of truth.** Any replica may accept a write.
2. **Hot caches are not shared.** Each plane pushes xDS only to Envoy streams it owns.
3. **Change is a notification.** After commit, Redis Stream wakes every replica to `ReBuild(tenant)` + `Apply` local streams. A periodic reconcile heals missed events.

```mermaid
flowchart LR
  subgraph clients
    UI[Ops UI / REST]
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

## Tech stack

| Layer | Choice |
| --- | --- |
| Language | Go 1.26 |
| xDS runtime | [`envoyproxy/go-control-plane`](https://github.com/envoyproxy/go-control-plane) |
| RPC | gRPC + Protobuf |
| HTTP / UI | [Gin](https://github.com/gin-gonic/gin), [Jet](https://github.com/CloudyKit/jet) templates, Bootstrap 5, Tailwind |
| CLI | [Kong](https://github.com/alecthomas/kong) (`-c`, `-r`) |
| Config | YAML (`goccy/go-yaml`) |
| Persistence | MySQL (`go-sql-driver`) with optional read replicas |
| Notify / cache | Redis 7 (`go-redis`), Ristretto |
| Logs / ALS | zerolog, lumberjack; ClickHouse optional |
| Data plane | Envoy Proxy (Delta ADS bootstrap in `config/`) |
| Packing | Docker Compose, Make |

## Quick start

**Prerequisites:** Go 1.26+, MySQL, Redis, and an Envoy binary if you want a live data plane.

```bash
git clone https://github.com/chunhui2001/xds-envoy-plane.git
cd xds-envoy-plane

# Control plane (fmt + run). Edit config/bootstrap-plane.yaml first:
#   MySQL data_sources, redis_host, ports, admin_user.
make run-plane

# Optional: split RLS onto its own process
make run-rls

# Point Envoy at the ADS port (default 18000 / 18100 in docker)
envoy -c ./config/bootstrap-delta-ads.yaml --log-level info
```

HTTP console and JSON API listen on `xds_plane_port` (local default **8120**). Docker topologies:

```bash
make up-plane         # fixed plane-a / plane-b
make up-plane-scale   # --scale xds-envoy-plane=2
make up-rls           # dedicated RLS containers
```

```bash
go test ./...
make vet
```

## Configuration

Primary file: [`config/bootstrap-plane.yaml`](config/bootstrap-plane.yaml).

| Key | Meaning |
| --- | --- |
| `server.role` | `all` (default), `xds`, or `sidecar` |
| `server.server_mode` | `delta` (default) or `sotw` |
| `server.plane_id` | Stable instance id; `XDS_PLANE_ID` overrides; hostname if empty |
| `server.xds_server_port` | Aggregated xDS gRPC |
| `server.xds_plane_port` | HTTP API + UI |
| `server.sidecar_server_port_*` | ext_authz / RLS / ALS / ext_proc |
| `server.reconcile_interval` | Revision catch-up (default 20s; negative disables) |
| `data_sources` | MySQL; writes always hit the primary |
| `redis` | Notify stream, node registry, RLS/ALS |
| `listeners` / `clusters` | Bootstrap resources merged with the database on `ReBuild` |

## Repository layout

```
api/            JSON handlers
controllers/    HTML console
core/           xDS resource builders, Delta cache, Redis notify
service/        persistence, revision, push
xds_builder/    YAML + DB → LDS/CDS/RDS/EDS
xds_server/     ADS, RLS algorithms, authz, ALS, ext_proc
servers/        HTTP / health / shadow
config/         plane, Envoy, and compose bootstrap
views/          Jet templates
docs/           design notes + GitHub Pages roadmap
```

## Roadmap

Product direction and delivery status live on the **[roadmap site](https://chunhui2001.github.io/xds-envoy-plane/)** (GitHub Pages).

Enable Pages once: **Settings → Pages → Source = GitHub Actions** (workflow [`.github/workflows/pages.yml`](.github/workflows/pages.yml)). Branch source `/docs` also works because [`docs/index.html`](docs/index.html) is the homepage.

The same content is in [`docs/ROADMAP.md`](docs/ROADMAP.md). Distributed-plane iterations I0–I17 are tracked in [`docs/控制面分布式部署-迭代计划.md`](docs/控制面分布式部署-迭代计划.md) (I0–I15 done; I16–I17 deferred).

| Horizon | Focus |
| --- | --- |
| Shipped | Delta ADS, sidecars, seven RLS algorithms, multi-replica notify + failover |
| Now | Open-source packaging, CI, a public quickstart that does not assume a private lab |
| Next | Generic gateway: pluggable metering, API-key / plan limits, body mutation, cluster credentials |
| Later | Thin OpenAI-compatible profile (passthrough + token extract); optional external AIGW ext_proc |
| Not here | Gateway API CRDs, MCP product, billing portal, cloning Envoy AI Gateway |

## Documentation

| Doc | Topic |
| --- | --- |
| [Landing page](https://chunhui2001.github.io/xds-envoy-plane/) | Features, stack, compare, trade-offs, gantt |
| [控制面分布式部署.md](docs/控制面分布式部署.md) | Multi-replica design |
| [控制面分布式部署-技术选型.md](docs/控制面分布式部署-技术选型.md) | STRICT_DNS vs LOGICAL_DNS, Redis vs etcd |
| [限流方案.md](docs/限流方案.md) | RLS algorithms and descriptors |
| [envoy-ai-gateway-gap.md](docs/envoy-ai-gateway-gap.md) | Generic gateway vs Envoy AI Gateway |
| [cloud-api-gap-improvements.md](docs/cloud-api-gap-improvements.md) | What belongs in a business CP |

## Contributing

Issues and pull requests are welcome.

1. `gofmt` / `make fmt` before you push.
2. Keep a change reviewable: one concern per PR.
3. For control-plane behavior, prefer a test under `service/` or `xds_server/` over a screenshot.
4. Do not commit secrets, Infura keys, or live `bootstrap-*.yaml` passwords.

## License

Apache License 2.0 — see [LICENSE](LICENSE).

Envoy and Envoy Proxy are trademarks of the Envoy project authors. This project is not affiliated with the Envoy or CNCF organizations.
