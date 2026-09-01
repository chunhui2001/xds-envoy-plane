# 压测方案

1. 作为一个高性能的代理服务器，我希望将 envoy 的性能发挥到极致
2. 性能分为 2 方面：控制面的性能，envoy server 的性能
3. 本阶段我将压测性能聚焦于 envoy server
4. 压测工具由 Agent 根据不同场景选择不同的压测工具
5. 在执行压测时 Agent 首先应该知道目标服务器的硬件配置
6. 由 Agent 写一个脚本用于检测目标服务器的硬件配置, 我可以将该脚本部署到目标服务器，然后通过 SSH 执行
7. 由 Agent 根据目标服务器配置指定不同的压测计划, 压测结果由 Agent 收集并分析
8. Agent 通过阅读项目代码，可以给出要求需要我提供哪些额外数据

## 启动

```bash
cd bench_playground
bash bench.sh
```

脚本会：拉硬件探测（默认 `http://127.0.0.1:11111/hw`）→ 检查本机 hey/wrk → 交互确认下面必填项 → 用 `curl /info` 确认 listener → 把答案回填到文末「已回填」段 → 按 `suggested_tier` 生成（可选执行）压测命令。

探测失败时可以选 `docker-compose -f` 下面这份 compose 拉起目标容器。

## 从代码里已经确定的

本阶段只打 **Envoy 数据面自身**，不打 xDS 控制面、不打上游业务。

| 项 | 值 |
| --- | --- |
| 压测路径 | `GET /benchmark`（`core/route/mod.go` `NewRoute0`） |
| 实现 | Envoy `DirectResponse`，**不转发上游** |
| 存活探测 | `GET /info` |
| 默认 Host | `*`（也可用 `Host` / SNI 打多域名） |
| 文档示例端口 | `19933`、`34567`；仓库 bootstrap 还有 `10110`、`10010`–`10015`、`19930` |
| Envoy admin | 常见 `9911`（bootstrap） |
| 连接上限 | bootstrap `max_active_downstream_connections: 50000`，heap 监视 1GiB |
| 本阶段不做 | 控制面推送延迟、带 RLS/Authz/Lua 的真实上游链路 |

`/benchmark` 适合当 **Envoy worker + 本机协议栈** 的基线。测真实代理要另建 cluster + route。

## 需要你补充的数据

没有这些，计划只能按档位草稿，不能开打。

**必填**

2. **压测客户端在哪**：和 Envoy **同机** 还是 **另一台**。同机必须绑核，数字会偏悲观。
3. **要打的 listener**：`协议(http/https)` + `IP:端口` + 可选 `Host` / SNI。例如 `http://127.0.0.1:19933` 或 `https://api.example.com:34567`。
4. **Envoy 怎么起的**：本机进程、Docker、还是 systemd；启动参数里有没有 `--concurrency`。

**强烈建议**

5. 压测机和目标机是否 **万兆 / 同机房**。
6. 这一阶段是否允许打 **生产 listener**（`listener_http` 上挂了 Lua / Authz / RLS，数字会差一截）。更干净的是单独一个只挂占位路由的 listener。
7. 目标 OS（Linux 服务器 / macOS 本机）。探测脚本两边都能跑，计划按 Linux 服务器来写。

**本阶段先不要**

- 上游 URL、鉴权、限流规则（那是下一阶段「真实代理」）。

用 `bash bench.sh` 交互确认后回填到文末；再跑会覆盖「已回填」段。没有探测结果时计划只能按档位草稿，不能开打。

## 硬件探测

接口：http://127.0.0.1:11111/hw 
该接口和 evnoy server 在一个服务器上，通过 /Users/keesh/workspace/docker-image/debian13/debian13.envoy-1.39.1/docker-compose.yml 启动容器

会返回目标服务的：CPU 型号/核数/线程、内存、CPU governor、NUMA、`ulimit -n`、`somaxconn`、`file-max`、本机端口范围、网卡速率、是否已有 Envoy 进程及 `--concurrency`、常见监听端口、本机是否装着 hey/wrk/h2load。

并给出 `suggested_tier`：`small`（<8 线程）/ `medium`（8–31）/ `large`（≥32）。

## 按档位的压测计划（草稿，等探测结果再改数字）

客户端工具：

| 场景 | 工具 | 原因 |
| --- | --- | --- |
| HTTP/1.1 爬升并发、看 p99 | `hey` | 输出延迟分位清楚 |
| HTTP/1.1 打满 RPS | `wrk` | 事件循环，开销小 |
| HTTP/2 | `h2load` | 专门打 h2 / `--h1` 对照 |
| 恒定 QPS（SLO） | `vegeta` | 控速，不是打满 |

共同约束：先 `curl` `/info` 确认 listener；每次 30s；从低并发爬到 p99 拐点或 CPU 打满；错误率应接近 0。

**small（笔记本 / 2–7 线程）**

- Envoy 与客户端尽量绑不同核（Linux `taskset`）。
- `hey -z 30s -c 16/32/64`
- `wrk -t2 -c64 -d30s --latency`
- 不要上 256+ 连接，先把 fd / 本机 CPU 打满的假象排除掉。

**medium（8–31 线程，常见单机）**

- 客户端独立机器更准；同机则 Envoy 占一半核，hey/wrk 占另一半。
- `hey -z 30s -c 32/64/128/256`
- `wrk -t4 -c128/256 -d30s --latency`
- HTTPS 再加一组 `h2load -n100000 -c64`（`--h1` vs 默认 h2）。

**large（≥32 线程 / 多网卡）**

- **必须** 独立压测机，万兆或更好。
- `hey -z 30s -c 256/512/1024`
- `wrk -t8 -c512/1024 -d30s --latency`
- `h2load -n500000 -c256`
- 盯 `somaxconn`、`ulimit -n`、Envoy `DownstreamConnections` 50k 上限。

每次跑完收集：工具摘要（RPS、p50/p99、错误率）、目标机 `mpstat`/`pidstat`（Envoy CPU）、`ss -s` 连接数。分析结果对比「CPU 打满但 RPS 不涨」还是「CPU 很低 RPS 上不去」（后者多半是 fd / 端口 / 压测线程不够）。

<!-- BENCH_FILL:START -->
## 已回填的压测参数

> 由 `bench.sh` 于 2026-09-05T14:11:02Z 写入。再跑脚本会覆盖本段。

| 项 | 值 |
| --- | --- |
| 压测客户端 | 同机 |
| 目标 listener | `http://localhost:19934` |
| Host / SNI | （无） |
| Envoy 怎么起的 | Docker |
| --concurrency | 4 |
| 万兆 / 同机房 | 同机 |
| 是否打生产 listener | 否 |
| 目标 OS | linux |
| suggested_tier | medium（cpu_threads=16） |
| 硬件探测 | `http://127.0.0.1:11111/hw` |
| /info | yes |
| 探测 host | envoy-1.39.1 |

### 本档位具体命令

- 档位：`medium`（cpu_threads=16）
- 先 `curl` `/info`，再打 `/benchmark`；每次 30s；错误率应接近 0。
- 同机：数字偏悲观。Linux 用 `taskset` 把 hey/wrk 和 Envoy 绑到不同核。

```
hey -z 30s -c 32  http://localhost:19934/benchmark
```
```
hey -z 30s -c 64  http://localhost:19934/benchmark
```
```
hey -z 30s -c 128  http://localhost:19934/benchmark
```
```
hey -z 30s -c 256  http://localhost:19934/benchmark
```
```
wrk -t4 -c128 -d30s --latency  http://localhost:19934/benchmark
```
```
wrk -t4 -c256 -d30s --latency  http://localhost:19934/benchmark
```
<!-- BENCH_FILL:END -->
