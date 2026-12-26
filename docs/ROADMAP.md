# Roadmap

Public landing page: **https://chunhui2001.github.io/xds-envoy-plane/**

This file is the source of truth for that page. Status language:

| Status | Meaning |
| --- | --- |
| Shipped | Merged and accepted against the iteration plan |
| Now | Work that makes the repo a first-class open-source project |
| Next | Generic programmable gateway — still this repo |
| Later | Thin protocol profiles; optional external binaries |
| Deferred | Valuable, not scheduled |
| Non-goal | Will not be built here |

---

## Why this shape

xds-envoy-plane is an **Envoy data-plane control plane**: it compiles listener / route / cluster / endpoint intent into xDS and runs the sidecar gRPC services Envoy already speaks (ext_authz, RLS, ALS, ext_proc).

It is **not**:

- a Kubernetes Gateway API controller
- a billing / OIDC / ticket portal
- a clone of [Envoy AI Gateway](https://aigateway.envoyproxy.io/)

JSON-RPC, REST, gRPC, and LLM traffic are **listener profiles** on one plane. AI is one profile, not the product name.

A separate business control plane (suggested name `cloud-api-cp`) can own tenant lifecycle, plans, and invoices, and call this repo as an execution API.

The public site draws the same schedule as a [gantt](https://chunhui2001.github.io/xds-envoy-plane/#gantt). Dates after “now” are intent, not a contract. H1 is drawn as December 2026 so a two-day wave stays visible.

```mermaid
gantt
    title xds-envoy-plane
    dateFormat YYYY-MM-DD
    axisFormat %Y-%m
    section Shipped
    H0 Core control plane           :done,    h0, 2026-04-01, 2026-12-26
    H1 Distributed plane I0-I15     :done,    h1, 2026-12-01, 2026-12-26
    section Now
    H2 Open-source packaging        :active,  h2, 2026-12-26, 2027-02-28
    section Next
    H3 Generic intelligent gateway  :h3, 2027-01-15, 2027-05-15
    section Later
    H4 Thin LLM profile             :h4, 2027-04-15, 2027-08-15
    section Deferred
    I16 L4 VIP                      :h16, 2027-07-01, 2027-09-30
    I17 YAML, shard, etcd           :h17, 2027-07-01, 2027-10-31
```

---

## Horizon 0 — Control plane core · Shipped

The process that operators run today.

- Delta Aggregated Discovery (SotW still selectable)
- Per-tenant LDS / CDS / RDS / EDS from YAML + MySQL
- Ops UI (Jet) and REST under `/api/:resource/:tenantID`
- Process roles: `all` | `xds` | `sidecar`
- Sidecars: ext_authz, RLS, ALS, ext_proc
- Seven RLS algorithms (token bucket default, in-process L1, fail-open)
- Per-listener HTTP filter catalog
- Optional ClickHouse ALS

## Horizon 1 — Distributed plane · Shipped (2026-12)

Iterations **I0–I15**. Design: [`控制面分布式部署.md`](./控制面分布式部署.md). Acceptance log: [`控制面分布式部署-迭代计划.md`](./控制面分布式部署-迭代计划.md).

| ID | Item |
| --- | --- |
| I0 | Architecture doc: MySQL SoT, no LinearCache replication |
| I1 | `plane_id` / `XDS_PLANE_ID` |
| I2–I3 | `t_tenant_revision` + bump on successful writes |
| I4 | All writers go through `PushSnapshot` |
| I5–I7 | Redis Stream publish / consume / dual-replica fanout |
| I8 | Periodic reconcile from MySQL revision |
| I9–I10 | Data-plane `STRICT_DNS`; compose `--scale` |
| I11 | Control-plane failover |
| I12 | Optimistic concurrency `409` |
| I13–I14 | Redis node registry; UI aggregates nodes across replicas |
| I15 | Sidecar `planex` retries over service DNS |

**Deferred from this wave**

| ID | Item | Why wait |
| --- | --- | --- |
| I16 | L4 VIP in front of xDS | Optional; `STRICT_DNS` is enough for lab HA |
| I17 | Move mutable YAML into MySQL; tenant sharding; etcd notify | Scale problems, not correctness |

## Horizon 2 — Open-source packaging · Now

Make a stranger able to clone, build, and read the project without a private lab.

- README, Apache-2.0, this roadmap, GitHub Pages
- CI: `go test`, `go vet`, module tidy
- A compose quickstart that does not assume `br0` / host IPs
- Issue / PR templates; no secrets in default bootstrap samples
- Example Envoy bootstrap checked in and documented

## Horizon 3 — Generic intelligent gateway · Next

Mechanisms stay in this repo. Defaults must not be glued to one upstream (Infura) or one RPC dialect (`eth_*`).

1. **Metering is a dimension**, not a hard-coded QPS. Listener / route selects request | bytes | token.
2. **Body parsers are profiles.** JSON-RPC Lua stays as the RPC profile; it is not the default for every listener.
3. **Finish existing TODOs:** API-key and plan (`x-plan`) rate limits; authz resource (or chain) permissions.
4. **Configurable body mutation** (JSON paths), not only headers.
5. **Upstream credentials as cluster attributes** (injected API key, AWS SigV4). Azure / GCP WI when a real upstream needs them.

These items make a generic gateway complete. They do not require an LLM story.

## Horizon 4 — Thin LLM profile · Later

Reuse ext_proc + RLS + ALS. Do not vendor Envoy AI Gateway `internal/`.

- OpenAI-compatible **passthrough**
- Read `model` from the body; map virtual name → cluster
- Extract `usage` (including the last streamed frame) into RLS descriptors and ALS columns
- Same-schema fallback via EDS `priority`
- ALS fields `model` / `provider` / tokens / TTFT only when the profile is on

Need 16-vendor translation or MCP? Run the AIGW ext_proc binary beside Envoy and point `ExtProcFilter` at it. Do not `import` AIGW internals.

## Horizon 5 — Out of this repository

| Work | Where |
| --- | --- |
| Tenant signup, plans, invoices, OIDC portal, tickets | Business CP (`cloud-api-cp`) |
| Gateway API / Envoy Gateway CRDs | Those projects |
| MCP product, InferencePool, prompt cache, full translator matrix | Later profiles or AIGW |
| Cross-region intent fan-out | Business CP calling per-region planes |

---

## 中文摘要

本仓做 **Envoy 数据面执行层**。已交付单机控制面与 I0–I15 多副本（MySQL 事实源、Redis 通知、STRICT_DNS、故障转移）。当前补开源包装与 CI。下一步把限流/计量/改写做成按 listener 可配的通用网关，并去掉对单一 RPC 上游的硬编码。LLM 只做薄画像（透传 + 抽 token）；不在本仓复刻 Envoy AI Gateway，也不做计费门户或 Gateway API 控制器。
