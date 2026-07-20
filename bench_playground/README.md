# 数据面 Envoy 压测方案

本文档是 `xds-envoy-plane` **数据面**（经过 Envoy 代理的请求链路）的压力测试方案。

> 文档中所有代码引用均基于撰写时的仓库状态，格式为 `文件:行号`。若代码有变动，请以代码为准并同步更新本文档。

---

## 1. 目标与非目标

### 目标

量化数据面在**真实 filter 链**下的表现，并能明确归因瓶颈来源：

1. QPS 上限与延迟分布（P50/P99/P99.9）随并发的变化曲线，找出性能拐点。
2. 每个 HTTP filter 引入的**增量延迟代价**，尤其是三次同步 gRPC 外呼。
3. 三路 access log 的 IO 开销。
4. 不同协议（HTTP/1.1、h2c、HTTPS、gRPC、WebSocket）的性能差异。
5. 故障场景下的实际行为是否符合配置预期（fail-open / fail-close）。
6. 瓶颈归属判定：Envoy 自身 / filter 外呼服务 / 日志 IO / 上游 / 压测客户端。

### 非目标

- **不覆盖控制面 xDS 推送性能** —— 节点连接规模、快照构建耗时、Delta vs SotW 对比、推送内存占用等，留作后续独立方案。
- 本阶段只产出方案文档，不包含压测脚本代码。

---

## 2. 被测架构与请求路径

### 2.1 单请求实际链路

```
                          ┌──────────────────────────────────────────────┐
                          │  控制面单进程 (main.go:32-43)                  │
                          │  本机 :18000  /  Docker :18100                │
   压测客户端               │                                              │
       │                  │   ext-authz-cluster    (gRPC, fail-CLOSE)    │
       ▼                  │   rls-cluster          (gRPC, fail-open)     │
   ┌────────┐             │   ext-proc-rewrite     (gRPC, fail-open)     │
   │ Envoy  │◄────────────┤   access_log_cluster   (gRPC, 异步)           │
   │        │  4 类外呼    │                                              │
   │        │             └───────────────┬──────────────────────────────┘
   │ filter │                             │ 异步 channel (容量 100000)
   │  chain │                             ▼
   │        │                      ClickHouse / Redis
   │        │
   │        │──► stdout  (每请求 1 行文本)
   │        │──► file    (/tmp/envoy_<listener>_access.log，每请求 1 行 JSON)
   └───┬────┘
       │
       ▼
   上游 upstream
```

### 2.2 filter 链构成

`core/hcm/mod.go:79` 的 `NewRdsHcm()` 是所有动态 HTTP/HTTPS listener 的**唯一** HCM 构造入口（调用点：`core/listener/mod.go:36,45,46`）。

每个请求必经的 filter 顺序（`core/hcm/mod.go:82-109`）：

```
[RBAC blacklist (条件)] → [RBAC allow (条件)] → ext_authz → ratelimit → ext_proc(rewrite) → router
```

| Filter | 定义位置 | 启用条件 | 目标 cluster | 失败模式 | 超时 |
|---|---|---|---|---|---|
| RBAC blacklist | `core/filters/rbac_filter.go` | `HTTPRbacBlockUserIP != ""` | 无（本地） | 同步拒绝 | — |
| RBAC allow | `core/filters/rbac_filter.go` | `HTTPRbacAllow != ""` | 无（本地） | 同步拒绝 | — |
| `ext_authz` | `core/filters/ext_authz_filter.go:11`（fail 模式 :24） | **无条件** | `ext-authz-cluster` | `FailureModeAllow: false` → **fail-CLOSE** | 未显式设置 |
| `ratelimit` | `core/filters/rls_filter.go:14`（fail 模式 :20） | **无条件** | `rls-cluster` | `FailureModeDeny: false` → **fail-open** | **200ms**（:21） |
| `ext_proc` (rewrite) | `core/filters/ext_rewrite_filter.go:11` | **无条件** | `ext-proc-rewrite` | `FailureModeAllow: true` → **fail-open** | 未显式设置 |
| `router` | Envoy 内置 | 必须（最后） | — | — | — |

**中间三个 filter 各是一次同步 gRPC 外呼**，请求延迟中包含这三次往返。

### 2.3 关键结论：外呼目标全部内聚在同一个进程

`main.go:32-43` 单进程启动全部服务。`ext-authz-cluster`、`rls-cluster`、`ext-proc-rewrite`、`access_log_cluster` **全部指向同一个控制面 gRPC 端口**（本机 18000 / Docker 18100）。

这是本方案最重要的结构性事实，有两个直接后果：

1. 控制面进程极易**先于 Envoy** 成为瓶颈。
2. 四类外呼互相争抢同一进程的 CPU，彼此有耦合影响。

**因此：Envoy 与控制面进程的资源指标必须分开采集，否则无法归因。**

---

## 3. 指标定义

### 3.1 吞吐

- **总 QPS** 与 **成功 QPS**（`2xx/3xx`）必须分别记录。高错误率下总 QPS 可能虚高。

### 3.2 延迟

- P50 / P90 / P99 / P99.9，以及最大值。
- **核心派生指标 —— Envoy + filter 自身开销**：

  ```
  Envoy 侧开销 ≈ %DURATION% − %RESP(X-ENVOY-UPSTREAM-SERVICE-TIME)%
  ```

  两个字段在 access log 中均已输出（`core/hcm/mod.go:165` 的 stdout 格式含 `%DURATION%` 与 upstream service time）。这个差值剔除了上游耗时，是判断「延迟是否属于 Envoy 与 filter 链」的第一手依据。

  > 注意：`core/filters/mod.go:174` 的 `buildLuaHeaderFilter()` 会移除 `x-envoy-upstream-service-time` 响应头，但它是**死代码**（见 §9.1），当前不生效，故该头对客户端可见。

### 3.3 错误分类

按 Envoy `RESPONSE_FLAGS` 分类统计，**不要只看 HTTP 状态码**。`core/hcm/mod.go:261-291` 有完整的 flag 释义表，压测重点关注：

| Flag | 含义 | 压测中的意义 |
|---|---|---|
| `UAEX` | ext_authz 失败/拒绝 | authz 服务瓶颈或拒绝（fail-close 的后果） |
| `RL` | 被限流 | RLS 生效 |
| `RLSE` | 限流服务错误 | RLS 异常（fail-open，请求仍放行） |
| `DO` | 被 RBAC 等 filter 拒绝 | → 映射为 403 |
| `UF` / `UH` | 上游连接失败 / 无健康上游 | → 521 / 523 |
| `UT` | 上游超时 | → 504 |
| `UC` | 上游连接被关闭 | → 502 |
| `UO` / `UPE` | 队列溢出 / pending 超限 | → 503，连接池打满 |
| `DPE` | 下游协议错误 | h2/gRPC 协议问题 |
| `DC` / `DT` | 客户端断开 | 常见于压测客户端超时 |

状态码映射见 `core/hcm/mod.go:292-304`（`applyLocalReplyConfig`），注意 `UF→521`、`UH→523` 是**自定义映射**，非 Envoy 默认。

### 3.4 资源

Envoy 进程与控制面进程**分别**采集：CPU%、RSS、FD 数、TCP 连接数。

---

## 4. 场景矩阵

组织原则：**逐层加压、每轮只改一个变量**。

| ID | 场景 | 变量 | 目的与预期观察 |
|---|---|---|---|
| **S0** | 纯转发基线 | `NewDirectHcm`（`core/hcm/mod.go:20`）direct response listener，无 filter、无上游 | Envoy 自身天花板。这是所有后续场景的上限参考 |
| **S1** | 最小链路 | 本地 mock 上游 + 仅 `router` filter（需注释 `core/hcm/mod.go:94-98`） | 隔离出路由与上游转发开销 |
| **S2a** | + ext_authz | 在 S1 基础上恢复 `core/hcm/mod.go:94` | 量化 authz 外呼的增量延迟 |
| **S2b** | + ratelimit | 再恢复 `core/hcm/mod.go:96` | 量化 RLS 外呼增量 |
| **S2c** | + ext_proc | 再恢复 `core/hcm/mod.go:98` | 量化 rewrite 外呼增量 |
| **S3** | 完整链路 | 默认配置全开（生产实际形态） | 生产基准值 |
| **S4** | access log 变量 | ① 三路全开 ② 仅 ALS ③ 全关（改 `core/hcm/mod.go:149-206`） | 隔离日志 IO 开销 |
| **S5** | 协议维度 | HTTP/1.1、h2c、HTTPS、gRPC、WebSocket | 协议开销差异 |
| **S6** | 负载形态 | 短连接 vs keep-alive；小 body vs 大 body | 连接建立与 body 缓冲成本 |
| **S7** | 故障注入 | 见下表 | 验证失败模式符合配置预期 |
| **S8** | 流量镜像（可选） | `mirror_cluster` + `mirror_percent` | 镜像对主链路延迟的影响 |

### S2 系列的重要提醒

由于三个外呼目标同进程（§2.3），S2 各轮**必须同时记录控制面进程 CPU**，用以区分两种截然不同的原因：

- filter 逻辑本身耗时 → 控制面 CPU 不高但延迟增加。
- 外呼服务被 CPU 饿死 → 控制面 CPU 接近饱和。

### S5 协议维度细节

| 协议 | 端口 | 注意事项 |
|---|---|---|
| HTTP/1.1 | 10010 / 10014 | 基准 |
| HTTPS | 10010 | 需分别测 TLS session 复用**开启/关闭**，握手成本差异显著。证书由 `tlsutil.GenerateSelfSignedCert()` 运行时生成（`core/listener/mod.go:57`），**无静态证书文件**，客户端需用 `-k`/`--insecure` 跳过校验，或导出该证书自行信任 |
| h2c | 10010 | `CodecType: AUTO`（`core/hcm/mod.go:112`）自适应 h1/h2 |
| gRPC | 10012 | `MaxConcurrentStreams: 1000`（`core/hcm/mod.go:137`）是单连接并发流上限，超过会排队。按 `目标并发 / 1000` 设计客户端连接数 |
| WebSocket | 10011 / 10013 | `UpgradeConfigs` 已声明 `websocket` 与 `CONNECT`（`core/hcm/mod.go:141-148`）。长连接场景重点看连接数上限与内存 |

### S6 body 大小注意事项

- `core/filters/mod.go:25` 的 buffer filter 上限 3GiB，但它是**死代码**且在 `core/hcm/mod.go:91` 被注释掉，当前**未启用** —— 即当前是流式转发，不缓冲请求体。
- 同理 `buildLuaRpcFilter()` 中的 `request_handle:body()` 会强制缓冲整个 body，但该 Lua filter 当前也**未启用**（`core/hcm/mod.go:92-93` 已注释）。
- 因此当前默认链路下大 body 不会触发全量缓冲。若测试中启用了这些 filter，需重新评估内存。

### S7 故障注入预期结果

| 注入 | 预期结果 | 判定依据 |
|---|---|---|
| authz 服务停机 | 请求被**拒绝**（`UAEX`，403） | fail-close（`ext_authz_filter.go:24`） |
| RLS 服务停机/超时 | 请求**放行**，延迟增加至多约 200ms | fail-open + 200ms 超时（`rls_filter.go:20-21`） |
| ext_proc rewrite 停机 | 请求**放行** | fail-open（`ext_rewrite_filter.go:16`） |
| **ClickHouse 停机** | **QPS 与延迟不变**，仅日志丢失 | ALS 异步（见 §9.3）。若实测有影响，说明存在预期外的同步依赖，属重要发现 |
| **Redis 停机** | **QPS 与延迟不变**，统计功能退化 | `als_server.go` 中 `redix.Client == nil` 直接 return |
| 上游延迟注入 | 连接堆积、FD 增长，300s 后回收 | 见 §9.2，`StreamIdleTimeout` 已设 300s；如需观察超时行为，临时设 `RequestTimeout` |

---

## 5. 压测工具选型对比

**本方案不锁定工具**，按场景选择。关键取舍是**开环 vs 闭环加压**：

| 工具 | 协议支持 | 加压模型 | 延迟统计 | 适用场景 | 注意 |
|---|---|---|---|---|---|
| **wrk** | HTTP/1.1 | 闭环（固定连接数） | 简单百分位 | 快速摸 QPS 上限 | ⚠️ 闭环加压会**低估延迟**（协调遗漏 coordinated omission），不适合测 P99 |
| **wrk2** | HTTP/1.1 | **开环**（恒定速率） | 精确 HDR 直方图 | **测 P99/P99.9 首选** | 需指定目标速率 `-R` |
| **vegeta** | HTTP/1.1、h2 | **开环**（恒定速率） | 精确直方图 | 恒定速率长跑、生成报告 | Go 实现，易集成 |
| **k6** | HTTP/1.1、h2、WebSocket、gRPC | 可配置（含 arrival-rate 开环） | 完整百分位 | **场景最全，S5/S6 首选** | JS 脚本，功能强但单机吞吐低于 wrk |
| **ghz** | gRPC | 开环/闭环可选 | 完整百分位 | **S5 的 gRPC 场景（10012）** | 需 proto 文件或反射 |
| **h2load** | HTTP/1.1、h2、h2c | 闭环 | 基础统计 | h2/h2c 多路复用专测 | nghttp2 自带 |

**推荐组合**：
- 摸拐点：`wrk`（快）
- 正式测延迟：`wrk2` 或 `vegeta`（开环恒定速率）
- gRPC：`ghz`
- WebSocket / 复杂场景：`k6`

---

## 6. 环境准备

### 6.1 强制前提：使用专用 listener + 本地 mock 上游

> ⚠️ **绝对不要压测指向外网上游的 listener。**

`config/bootstrap.yaml` 中的静态 listener 上游包含 `httpbin.org:443`、`www.envoyproxy.io:443`、Infura 等**外网真实服务**。压测这些会导致：结果被公网抖动污染，且相当于对第三方服务施压。

同时这些 listener **全部是 `enable: false`**，默认根本不生效。

**做法**：新建专用压测 listener + cluster，上游用 EDS 静态 endpoint 指向本机 mock 端口。

### 6.2 可复用的本地 mock

| 来源 | 端口 | 行为 | 用途 |
|---|---|---|---|
| **Shadow server**（`xds_server/shadow_server.go:12`） | 16370（Docker 16374） | 任意路径返回空 200 `shadow-received` | **天然的零延迟上游**，适合 S1 隔离上游开销 |
| Infura 代理（`servers/infura_server.go:308`） | 19870 / 19880 / 19890 | 轮询转发到上游列表 | 上游列表硬编码在 `main.go` 指向**外网 Infura**，压测前必须改为本地地址，否则不要使用 |

也可以自建最简 mock（如返回固定 body 的 HTTP server），以便控制上游延迟与 body 大小。

### 6.3 启动与校验

```bash
# 1) 启动控制面（三种任选）
make run          # TZ=<zone> go run -trimpath . -c ./config/bootstrap.yaml
make serve        # 运行已编译的 darwin 二进制
make up           # docker-compose 启动

# 2) 启动 Envoy
make envoy_run_delta
#   实际执行: envoy --concurrency 1 -c ./config/envoy-delta-https.yaml --log-level info

# 3) 压测前必做：确认配置已下发生效
./dump-xds.sh localhost:18100 xds-dump
```

> ⚠️ **`make envoy_run_delta` 默认 `--concurrency 1`（单 worker 线程）。**
> 这会严重限制吞吐上限。压测时必须显式设定并**在结果中记录该值** —— 否则测到的是单线程天花板，而非机器能力。
>
> ⚠️ **`dump-xds.sh` 校验不可跳过。** 因静态 listener 默认 `enable: false`，极易出现「压了一个不存在的端口、拿到一堆连接错误」的情况。

### 6.4 端口清单

数据面 listener（`config/bootstrap.yaml`，**全部 `enable: false`**）：

| Listener | 端口 | 协议 |
|---|---|---|
| `listener_http` | 10010 | HTTP + HTTPS |
| `listener_zero4go` | 10011 | HTTP / WebSocket |
| `listener_zero4go_grpc` | 10012 | gRPC |
| `listener_zero4rs` | 10013 | HTTP / WebSocket |
| `listener_blog` | 10014 | HTTP |
| `listener_solana_mainnet` | 10015 | HTTP / WebSocket |

`config/envoy-delta-https.yaml` 另有静态 listener `10110`（raw_buffer / TLS），其余由 LDS 动态下发。

控制面与辅助端口（本机 / Docker，来自 `config/bootstrap.yaml:17-23`）：

| 服务 | 本机 | Docker |
|---|---|---|
| xDS gRPC（同时是全部 filter 外呼目标） | 18000 | 18100 |
| HTTP 管理面 | 8120 | 8000（映射 18230）|
| Shadow server | 16370 | 16374 |
| Health | 13689 | — |
| Infura 代理 | 19870 / 19880 / 19890 | 19873 |

### 6.5 指标采集

- **Envoy admin**：`/stats`、`/clusters`、`/server_info`。`service/xds_admin_service.go` 已有查询封装可参考复用。
- **进程资源**：Envoy 与控制面**分开**采集（§2.3）。
- 关注的 Envoy stats：
  - `http.ingress_<listener>.downstream_rq_total` / `downstream_rq_time`
  - `http.ingress_<listener>.downstream_cx_active`
  - `cluster.<name>.upstream_rq_pending_overflow`、`upstream_cx_active`
  - `cluster.ext-authz-cluster.*`、`cluster.rls-cluster.*`（外呼健康度）
  - `server.memory_allocated`、`server.total_connections`
  - `listener.<addr>.downstream_cx_overflow`

### 6.6 客户端与拓扑

- 内核调优：FD 上限（`ulimit -n`）、本地端口范围、`TIME_WAIT` 回收。压测客户端**自身很容易先成为瓶颈** —— 若客户端 CPU 打满或报端口耗尽，结果无效。
- **压测机应与被测进程分离**。本项目同机压测尤其危险：压测客户端、Envoy、控制面（含 4 类外呼服务）会**三方争抢同一 CPU**，结果无法归因。若必须同机，务必记录此偏差。

---

## 7. 执行步骤

每个场景遵循同一流程：

1. **准备**：确认配置生效（`dump-xds.sh`）、清空 `/tmp/envoy_*_access.log`、记录 git commit 与配置差异。
2. **预热**：低速率跑 30-60s，让连接池、DNS、TLS session 缓存就绪。**预热数据不计入结果。**
3. **阶梯加压找拐点**：并发或速率逐级递增（如 10 → 50 → 100 → 200 → 500…），每级 1-2 分钟，观察 QPS 何时不再增长而延迟/错误率开始恶化。
4. **拐点附近恒定速率长跑**：用开环工具（wrk2 / vegeta）在拐点前后各取一个速率，跑 5-10 分钟，采集稳定态的 P99/P99.9。
5. **采集**：客户端统计 + Envoy stats + 两个进程的资源 + access log 的 flag 分布。
6. **复位**：停止负载，确认连接数回落（注意超时已禁用，可能不会自动回落），清理日志文件。

**纪律要求**：
- 每轮**只改一个变量**。
- 每个场景**重复 3 次取中位数**，并记录离散程度。
- 记录 **git commit + 所有配置改动**（尤其 S1/S2/S4 需改 Go 代码，必须记下改了哪几行）。

---

## 8. 结果记录模板

### 8.1 环境元信息（每批压测记录一次）

```
日期:
git commit:
代码改动:            (如 "注释 core/hcm/mod.go:96,98")
被测机 CPU/内存:
压测机 CPU/内存:      (同机/分离)
Envoy 版本:
Envoy --concurrency:  ← 必填
上游 mock:            (类型/延迟/body 大小)
控制面 server_mode:   (sotw / delta)
ClickHouse/Redis:     (启用 / 停用)
压测工具与版本:
```

### 8.2 结果表

| 场景 | 并发/速率 | 目标QPS | 实际QPS | 成功QPS | P50 | P90 | P99 | P99.9 | 错误率 | 主要错误flag | Envoy侧开销* | Envoy CPU% | Envoy RSS | 控制面 CPU% | 控制面 RSS | 备注 |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| S0 | | | | | | | | | | | | | | | | |
| S1 | | | | | | | | | | | | | | | | |
| S2a | | | | | | | | | | | | | | | | |
| … | | | | | | | | | | | | | | | | |

\* Envoy侧开销 = `%DURATION%` − upstream service time（见 §3.2）

### 8.3 filter 增量代价汇总（由 S1→S3 推导）

| 增量项 | P50 增量 | P99 增量 | QPS 下降 | 控制面 CPU 增量 |
|---|---|---|---|---|
| + ext_authz | | | | |
| + ratelimit | | | | |
| + ext_proc rewrite | | | | |
| + access log（三路） | | | | |

---

## 9. 瓶颈分析思路

### 9.0 排查决策树

```
延迟高 / QPS 上不去
│
├─ 先看：Envoy侧开销 = %DURATION% − upstream_service_time
│   │
│   ├─ 差值小（延迟主要在上游）
│   │   └─► 瓶颈在上游 mock 或网络。检查 mock 自身能力，
│   │       以及 cluster.*.upstream_rq_pending_overflow（连接池打满）
│   │
│   └─ 差值大（延迟在 Envoy + filter 链）
│       │
│       ├─ 控制面进程 CPU 接近饱和？
│       │   └─► ✅ 瓶颈在 filter 外呼服务（不是 Envoy！）
│       │       对比 S2 各轮定位是哪个外呼。这是本项目最可能的瓶颈（§2.3）
│       │
│       ├─ Envoy 进程 CPU 饱和？
│       │   └─► 检查 --concurrency 是否为 1（默认值！见 §6.3）
│       │       再对比 S4 判断是否为日志 IO
│       │
│       └─ 两者 CPU 都不高但延迟高？
│           └─► 排查排队：MaxConcurrentStreams=500（h2）、
│               连接池上限、RLS 的 200ms 超时是否被触发
│
└─ 错误率先于延迟恶化？
    └─► 查 RESPONSE_FLAGS 分布
        ├─ UAEX 多 ─► authz 服务过载 + fail-CLOSE，请求被拒绝而非排队。
        │             这是本项目最隐蔽的失效模式：看起来「QPS 还行」，
        │             实际大量请求被拒。必须与成功 QPS 一起看
        ├─ RL / RLSE ─► 限流生效或 RLS 异常（fail-open，请求仍通过）
        ├─ UO/UPE ────► 连接池/队列溢出
        └─ DC/DT ─────► 压测客户端超时或主动断开，可能是客户端瓶颈
```

### 9.1 注意：`core/filters/mod.go` 中有一批死代码

`core/filters/mod.go` 内的以下小写（未导出）函数**零调用点，全部是死代码**：
`maxRequestBytesFilter`(:25)、`rlsFilter`(:36)、`extAuthzFilter`(:59)、`buildLuaRpcFilter`(:107)、`rbacHTTPFilter`(:201)、`extProcFilter`(:250)。

实际生效的是各自独立文件中的导出版本：

| 生效实现 | 死代码同名版本 | 差异 |
|---|---|---|
| `core/filters/rls_filter.go:14` `RlsFilter()`，cluster = **`rls-cluster`** | `mod.go:36` `rlsFilter()`，cluster = `rls_server` | **cluster 名不同** |
| `core/filters/ext_authz_filter.go:11` `ExtAuthzFilter()` | `mod.go:59` `extAuthzFilter(bool)` | 签名与 metadata namespace 不同 |

**排查时务必看对文件** —— 改了 `mod.go` 里的死代码不会有任何效果。

### 9.2 超时与流控参数 —— 对压测表现的影响

> **这 4 个参数现已可在「新增 listener」表单的「高级设置」区按 listener 维度配置**（`views/add_listener.html`），无需改代码。0 值均回退到代码默认值。静态 listener 可在 `config/bootstrap.yaml` 的 listener 段用 yaml 字段设置（`pkg/conf/mod.go` 的 `ListenerConf`）。

`core/hcm/mod.go` 当前默认取值（`HcmOptions`，0 值时的回退）：

```go
StreamIdleTimeout: durationpb.New(300 * time.Second), // 空闲连接 5min 回收
RequestTimeout:    durationpb.New(0),                // 单请求总超时：禁用
Http2ProtocolOptions.MaxConcurrentStreams: 1000      // 单 h2/gRPC 连接并发流上限
CommonHttpProtocolOptions.IdleTimeout: durationpb.New(300 * time.Second) // 连接级空闲 5min 回收
```

| 参数 | 当前值 | 对压测的影响 | 压测时的注意事项 |
|---|---|---|---|
| `StreamIdleTimeout` | 300s | **直接影响长跑稳定性。** 原为 0（禁用）会导致空闲连接不回收，FD 与连接数单调增长，长跑几小时后会撞 `ulimit -n` 上限，表现为「跑着跑着突然大量 `UF`/`DC`」。现设 300s，挂起的 stream 会被清理 | 长跑场景仍需监控 `server.total_connections` 与 FD，确认在 300s 后回落 |
| `RequestTimeout` | 0（禁用） | **基线压测应保留 0。** 若设值会把慢请求截断成 `UT` 504，污染 P99——你会测到「超时」而非「真实尾部延迟」。但做 **S7 上游延迟注入**时需临时设值（如 2s），观察超时行为与错误 flag 分布 | 故障注入场景在结果记录中写明临时值 |
| `IdleTimeout`（连接级） | 300s | 与 `StreamIdleTimeout` 类似，作用在 TCP 连接级而非单个 stream。原为 0 同样导致连接堆积 | 同上 |
| `MaxConcurrentStreams` | 1000 | **gRPC 压测（10012）的关键天花板。** 原为 500，若客户端用少量长连接打高并发，超过 500 的请求会**排队而非报错**——QPS 不增但延迟暴涨，极易误判为「Envoy 慢」。现设 1000，足以覆盖常见压测并发 | gRPC 压测时**仍需据此设计连接数**：`目标并发 / 1000 = 所需连接数`，否则仍会撞上限。在结果中记录此值 |

**总结**：这四个参数里，`StreamIdleTimeout`/`IdleTimeout` 的原值 0 是长跑隐患（已改为 300s），`MaxConcurrentStreams` 的原值 500 是 gRPC 吞吐瓶颈（已改为 1000），`RequestTimeout` 的 0 在基线压测下是合理的（保留）。压测时仍需：
- 监控 Envoy 连接数与 FD，确认 300s 后回落。
- gRPC 场景按 `目标并发 / 1000` 设计客户端连接数。
- **客户端侧仍须自带超时**（参数只管 Envoy 侧，客户端挂住要靠客户端自己）。

#### 9.2.1 对大文件长耗时上传的影响

大文件上传（如 GB 级、耗时几分钟到几十分钟）的瓶颈不在上述四个 HCM 参数，但其中两个有间接影响，需单独评估：

| 参数 | 对大文件上传的影响 | 评估 |
|---|---|---|
| `RequestTimeout: 0` | ✅ **这是大文件上传能成立的前提。** 此参数限制整个请求总时长，若设值（如 60s）会把超长上传截断成 `UT` 504。保留 0 是正确的，大文件上传不会被它中断 | 必须保持 0 |
| `StreamIdleTimeout: 300s` | ⚠️ **唯一的新风险点。** 此参数是「两个数据帧之间的最大空闲间隔」，不是请求总时长。大文件上传若链路极慢，两次数据帧间隔超过 300s 会被断开——对 100MB 文件意味着持续速率低于 ~333KB/s 才触发，属极慢链路。正常宽带上传不触发。但若需支持极慢/断点续传场景，需调大此值 | 视场景：常规上传 300s 足够；慢速/移动网络大文件建议调到 1800s 或更长 |
| `IdleTimeout: 300s`（连接级） | ✅ 无影响。仅作用在连接完全无活跃 stream 时，上传期间 stream 活跃不触发 | 无需调整 |
| `MaxConcurrentStreams: 1000` | ✅ 无影响。只限单连接并发流数，不限单流大小或时长。提到 1000 反而对并行分片上传更友好 | 无需调整 |

**大文件上传的真正相关参数在别处**（非本次改动）：

- `PerConnectionBufferLimitBytes: 4MB`（`core/listener/mod.go:259`）—— 单连接内部缓冲上限，影响「下游快、上游慢」时的背压行为，但**不直接限制上传大小**（注释明确写了）。若大文件上传出现意外卡顿/断流，可考虑调大此值。
- `ext_authz` 未设置 `WithRequestBody`（`core/filters/ext_authz_filter.go:39` 注释说明）—— 意味着 authz **不缓冲请求体**，大文件不会被 authz 全量缓存到内存。这是好事，但代码注释里提到这会导致 gRPC framing 问题（见 `ext_authz_filter.go:29-44` 大段注释），大文件 gRPC 上传需留意。
- 无 buffer filter（`core/hcm/mod.go:93` 已注释掉）—— 当前是流式转发，不缓冲整个请求体。对大文件友好，但意味着 retry 策略对 POST 无效（见 `core/hcm/mod.go:92` 注释）。

**结论**：本次参数调整对大文件上传**基本无负面影响**，唯一需关注的是 `StreamIdleTimeout: 300s` 对极慢链路的潜在影响——常规场景无碍，若需支持慢速/续传场景则调大此值。`RequestTimeout: 0` 的保留是大文件上传能正常工作的关键，不应改动。

### 9.3 ALS → ClickHouse 是异步的，存储故障不阻塞数据面

`xds_server/als_server.go` 的写入路径：

```
Envoy ALS gRPC 流
  → 非阻塞写入 logChan（als_server.go:142-143，select + default）
      容量 100000（als_server.go:172）
  → loopLogs() 独立 goroutine 消费，按 batchSize=5000 批量落 ClickHouse
      （als_server.go:281-303 → service/access_log_service.go:41 InsertBuikAccessLog，表 access_log_daily）
  → loopFlush() 每秒批量写 Redis 统计（64 shard）
```

失败路径：
- channel 满 → **直接丢弃日志**（`default` 分支），不阻塞。
- `redix.Client == nil` 或 ClickHouse 连接为 nil → 直接 return。

**结论：ClickHouse / Redis 不可用不会阻塞数据面请求，只会丢日志。**

这修正了「存储是请求路径同步依赖」的直觉假设。所以在 S7 中，ClickHouse 停机的**预期结果是 QPS/延迟不变** —— 若实测偏离，才说明存在预期外的同步依赖，属于重要发现。

同时：**压测中出现日志丢弃是预期行为**，不应据此判断数据面故障。真正需要担心的是 ALS gRPC 服务端本身（与其他 filter 同进程）被 CPU 打满时的连带影响。

### 9.4 三路 access log 的 IO 开销

`core/hcm/mod.go:149-206` 同时配置三个 logger：

| Logger | 目标 | 开销特征 |
|---|---|---|
| `envoy.access_loggers.grpc`（ALS） | `access_log_cluster` | `core/filters/als_filter.go`，**未设置 `BufferSizeBytes` / `BufferFlushInterval`**，走默认缓冲 |
| `envoy.access_loggers.stdout` | 标准输出 | 每请求 1 行文本，高 QPS 下终端/管道可能成为瓶颈 |
| `envoy.access_loggers.file` | `/tmp/envoy_<listener>_access.log` | 每请求 1 行 JSON，**无轮转** |

`/tmp` 日志文件无轮转，长跑会占满磁盘 —— **每轮压测后必须清理**。

---

## 10. 已知约束与风险 Checklist

执行压测前逐项确认：

- [ ] **YAML 的 `filters:` 字段不生效。** `ListenerConf.Filters`（`pkg/conf/mod.go:99`）在 Go 代码中**无任何消费点**。真实 filter 链硬编码在 `core/hcm/mod.go:94-98`。做 filter 对比**必须改 Go 代码并重新编译**，改 YAML 无效。唯一受配置驱动的是两个 RBAC filter（`HTTPRbacBlockUserIP` / `HTTPRbacAllow`，`core/hcm/mod.go:82-88`）。
- [ ] **静态 listener 全部 `enable: false` 且上游指向外网。** 必须新建专用 listener + 本地 mock 上游，并用 `dump-xds.sh` 确认生效。
- [ ] **`--concurrency` 默认为 1。** 必须显式设定并记录，否则测到的是单 worker 天花板。
- [ ] **空闲超时已设 300s**（`StreamIdleTimeout`/`IdleTimeout`），但客户端侧仍须自带超时；长跑需监控连接数与 FD 确认回落。详见 §9.2。
- [ ] **三个 filter 失败模式不一致**（authz fail-close，另两个 fail-open）。错误率必须与延迟一起解读，且必须区分总 QPS 与成功 QPS。
- [ ] **四类外呼 + ALS 全部同进程**，控制面易先成瓶颈，必须分进程采集指标。
- [ ] **`core/filters/mod.go` 含一批死代码**，改错文件不会生效（§9.1）。
- [ ] **`/tmp/envoy_*_access.log` 无轮转**，每轮后清理。
- [ ] **ALS 日志丢弃是预期行为**，不代表数据面故障。
- [ ] `bench_playground/` 当前无任何脚本。如需脚本化，另开任务。
