# Cloud API 缺口改进方案

文档性质：对照 Cloud API Engineer JD，说明本仓（`xds-envoy-plane`）对不上的能力，以及如何补齐。不改本仓业务语义，不把计费/工单/门户塞进 xDS plane。

---

## 1. 结论

本仓是 **Envoy xDS 数据面控制面**：按租户下发 LDS/RDS/CDS，并通过 ext_authz、RLS、ALS 做鉴权、限流、访问日志。

JD 主责是 **云业务控制面**：租户开通、配额套餐、计量计费、审计账本、工单、OIDC/资源 RBAC、客户门户、全球/区域拆分、自助交付、与计算调度协作。

**单靠本仓接不住 JD 全职责。** 改进原则：

- 本仓只做 **数据面执行层**：稳定内部 API + 可对账用量事件。
- 另起业务控制面（建议新仓 `cloud-api-cp`）承担 JD 主责。
- Jet 管理台继续给内部运维用，不改成客户产品。

---

## 2. 术语

**CP**：Control Plane（控制面）。本文专指建议另起的业务控制面 `cloud-api-cp`，不是本仓这个 xDS plane，也不是 Envoy 本身。门户只调 CP；本仓只接收 CP 下发的租户 / 配额 / API Key 执行意图。

**工单**（ticket）：客户或运营提交的支持单，例如「API 突然 401」「额度不对」「开通一条新链」。状态一般为待处理 → 处理中 → 已解决。这是客服/运维流程，不是代码 bug 单。本仓不建 ticket 表；CP 管状态机，本仓只提供排障只读上下文（节点是否连上、最近 ALS、当前 listener/route 版本）。

**跨区下发**：CP 把同一份业务意图推到多个区域各自的 xDS plane，而不是本仓同时写多个机房的数据库。例如租户开通 `eth-mainnet` 且要在 `ap-east` 和 `us-west` 都能用：CP 记下租户/套餐/API Key，再按区域调用该区 plane 的内部 API（bootstrap、quota），并带 `config_revision`。每区一套本仓 + 本区 MySQL/Redis/ClickHouse，本区 Envoy 只连本区 ADS。冲突以 CP 版本为准。跨的是区域之间的配置同步；下发的是配额、缺省 listener/route、API Key 相关执行配置，不是把一个 Envoy 的流量打到另一个区。用量反向：各区 `usage.v1` 汇总回 CP。

---

## 3. 多租户：租户和用户不是一回事

**不能把租户理解成一个用户。** 租户是账户（公司/项目），用户是登录的人。一个租户下面通常有多个用户。

| | 租户 tenant | 用户 user |
| --- | --- | --- |
| 是什么 | 计费和配置的边界 | 能登录、有角色的人 |
| 本仓现在 | URL / 表里的 `tenantID`，切开 listener/route | API Key 查到的 `user_id` + `user_role` |
| 云产品里 | 开通、套餐、账单、配额都挂在它上面 | 门户登录，属于某个租户 |

```
租户 Acme
  ├── 用户 张三（owner）
  ├── 用户 李四（operator）
  ├── API Key 1、API Key 2
  ├── Envoy node tenant-0::us-west-1a::envoy-3
  ├── Envoy node tenant-0::us-west-1b::envoy-4
  └── 本仓配置：listener / route / cluster
```

客户流量用的是 **API Key**，它属于租户，不一定等于「某一个人」。张三、李四共享同一套配额和同一份 xDS 配置，但权限不同（谁能改配置、谁只能看账单）。

### 3.1 本仓现状：租户只是配置隔离键

`tenantID`（例如 `tenant-0`）贯穿三条路径，没有租户产品生命周期：

1. **HTTP**：`/AddListener/:tenantID`、`/api/listeners/:tenantID`，读写都带这个路径参数。
2. **MySQL**：`t_listeners` / `t_clusters` / `t_routes` 都有 `f_tenant_id`。唯一键是 `(租户, 名字)`，两个租户可以各有一个同名 listener。
3. **xDS**：Envoy 节点 metadata 带 `tenant_id`；`ResolveTenant` 有值用它，没有就退回 `nodeID`。`PushSnapshot(tenantID)` 只重建该租户已连接节点的配置。

效果：A 租户改 route，不会写进 B 租户的表，也不会推给 B 的 Envoy。

没做的：没有「创建租户」流程；管理面 Basic Auth 是全局一把锁，路径里写别人的 `tenantID` 就能改；数据面 API Key 在 `nodehub_db` 上认的是用户/链，和 xDS 的 `tenantID` 没有强制绑定。

### 3.2 目标：CP 管租户，本仓只执行

把租户当成账户实体，不要只当 URL 参数。

- **CP**：开通租户、套餐、OIDC 用户、API Key、跨区要同步哪些区。门户只跟 CP 说话。
- **本仓**：继续用 `f_tenant_id` 隔离 listener/route/cluster，并加上：写接口校验 JWT 里的 tenant 必须等于路径上的 `tenantID`；配额、限流、用量事件都带 `tenant_id`；`POST /internal/tenants` + `bootstrap` 由 CP 调用。

跨区时：每个区域各自一份本仓数据，同一 `tenantID` 在各区各有一份执行配置；全局谁开通、买了什么套餐，只存在 CP。

### 3.3 `node.id` 可以当租户么

**可以当兜底，不该当租户本身。** `node.id` 是一台 Envoy 的实例名，租户是账户。一个租户下面通常有多台 Envoy。

本仓已经按这个拆开了：

- 配置里 `node.id` 可以是 `tenant-0`，也可以是 `tenant-0::node-1`（见 `config/bootstrap-envoy-xds.yaml`、`config/envoy-delta-https.yaml`）
- 真正的租户在 metadata：`tenant_id: tenant-0`
- `ResolveTenant`：有 `tenant_id` 用它，没有才退回 `node.id`
- `GetNodeIDs(tenantID)`：先按租户找已连接节点，找不到才把 `tenantID` 当成单个 `node.id`

实验室里一台 Envoy 服务一个租户时，把 `node.id` 写成 `tenant-0` 能跑通。云产品不行：同一租户要多实例、多可用区，推配置必须是「推给这个租户下所有 node」，不能「一个 `node.id` = 一个租户」。账单、配额、OIDC 用户也都挂在租户上，不挂在某台代理上。

做法：`node.id` 保持全局唯一（例如 `tenant-0::us-west-1a::envoy-3`），租户只用 `metadata.tenant_id`（以及 JWT / 表里的 `f_tenant_id`）。

---

## 4. 对不上清单（现状 → 目标）

- **OIDC / 用户身份**：管理面是单用户 Basic Auth（`pkg/middlewares/admin_auth.go`）；数据面 ext_authz 只查 API Key（`xds_server/authz_server.go`），链权限仍是 TODO。目标：OIDC 在 CP；本仓只验 JWT，并落地链权限。
- **资源 RBAC**：Envoy RBAC 是 IP 黑白名单，不是用户对 listener/cluster/route 的授权。目标：CP 管角色；本仓 mutate API 校验 token 的 tenant，禁止跨租户写。
- **配额 / 套餐**：RLS 已是 Redis token bucket（`xds_server/rls_server.go`）；route 上 API Key / RPC method 限流仍是 TODO。没有套餐、日/月硬上限、超额策略。目标：CP 定义套餐并下发；本仓执行限流并打 429。
- **计量 / 计费 / 账本**：ALS 已写入 ClickHouse `access_log_daily`（`user_id / api_key / rx / tx / rq`）。没有账单、发票、对账账本。目标：本仓导出不可变 `usage.v1`；CP 做 ledger 和账单。
- **工单**：本仓无 ticket。目标：全部在 CP；本仓只提供排障只读上下文。
- **客户门户**：Jet + Basic Auth，面向运维。目标：独立 React/Vue 门户调 CP，不改本仓 UI。
- **自助开通**：tenant 是路径参数，无开通流水线。目标：CP 编排开通；本仓执行 bootstrap。
- **全球 / 区域一致性**：`NodeInfo` 有 Region/Zone，配置是单进程 + MySQL。目标：每区一套 plane；CP 做全局权威与版本下发。
- **计算调度 / placement**：本仓只登记 endpoint。目标：只声明 `placement_hint`，由调度系统填 IP。

---

## 5. 目标架构

```mermaid
flowchart LR
  portal[CustomerPortal]
  bizCP[cloud-api-cp]
  thisRepo[xds-envoy-plane]
  envoy[Envoy]
  ch[ClickHouse]
  redis[Redis]

  portal --> bizCP
  bizCP -->|"tenant/quota/APIKey"| thisRepo
  thisRepo -->|"xDS + ext_authz + RLS"| envoy
  envoy -->|"ALS"| thisRepo
  thisRepo --> ch
  thisRepo --> redis
  ch -->|"usage.v1"| bizCP
```

职责切分：

- **门户**：开通、API Key、用量、账单、工单。只调 CP。
- **cloud-api-cp**：OIDC、资源 RBAC、套餐、账本、工单、开通编排、跨区下发。
- **xds-envoy-plane**：xDS 推送、ext_authz、RLS 执行、ALS 采集、内部 mutate/quota/usage API。
- **Envoy**：按 snapshot 转发；超配额 429；日志回 ALS。

---

## 6. 分项方案

### 6.1 身份：OIDC + 资源 RBAC

本仓（钩子，改动小）：

- `/` 与 `/api` 改验 `Authorization: Bearer` JWT，audience 固定为本 plane；Basic Auth 仅 break-glass。
- ext_authz 用 `user_role` + `network` 拒绝无权链，去掉 `xds_server/authz_server.go` 的链权限 TODO。
- listener/cluster/route 写接口：`tenantID` 必须等于 token 里的 tenant。

业务 CP（主责）：

- 客户与员工 OIDC 登录，签发短寿命 plane JWT。
- 资源：`tenant / project / api_key / listener / cluster / route`。
- 角色：`owner / operator / viewer / billing`。
- 本仓不建用户表，不做 OAuth client。

### 6.2 配额

本仓：

- RLS descriptor 增加 `tenant / api_key / network / rpc_method`；限流参数从 Redis/DB 读。
- 内部 API：`PUT /internal/tenants/:id/quotas`（rate、burst、日/月请求与字节上限），只接受 CP 的 mTLS/JWT。
- 超配额返回 429，ALS 打 `quota_exceeded`。
- 默认令牌桶改为 Redis 全局账本、L1 只缓存 `remaining`（见 `限流方案.md` §8）。禁止 L1 miss 当满桶放行、禁止空桶回源再领一整桶。

业务 CP：套餐、订购、升降级、超额计费开关；把套餐翻译成 quota 文档再下发。

### 6.3 计量 / 计费 / 审计账本

本仓只出事件：

- 固化 ALS：`tenant_id, user_id, api_key, network, rpc_method, status, rq, bytes_in, bytes_out, request_id`。
- 按小时导出不可变用量事件（对象存储或 Kafka `usage.v1`），带 `event_id` 做幂等。
- 只读 `GET /internal/usage?tenant=&from=&to=`，不出账单。

业务 CP：订阅用量 → ledger → 账单/发票。配额变更、API Key 签发、租户开通的审计写在 CP。

### 6.4 工单

含义见第 2 节。本仓不建 ticket 表。

- CP：状态机 `open / pending / resolved`。
- 本仓只读：tenant 的 node 连接、最近 ALS、当前 listener/route 版本。工单页拼上下文，运营不直接改 xDS。

### 6.5 客户门户

- 独立前端仓，调 CP REST。
- 本仓 Jet UI 保持内部运维。
- 本仓 `/api` 仅内部；对外经 CP 代理，套 OIDC + 资源 RBAC。

### 6.6 自助开通

CP 流水线：

1. 创建 tenant / 项目 / 默认套餐
2. 签发首个 API Key（写现有 `nodehub_db`）
3. 调本仓：缺省 listener + route + quota
4. 返回 endpoint 与文档

本仓内部 API：`POST /internal/tenants`（幂等）、`POST /internal/tenants/:id/bootstrap`（复用现有 `service.AddListener` / `AddRoute`）。支付、合同、KYC 不在本仓。

### 6.7 全球 / 区域一致性

含义见第 2 节「跨区下发」。

- 每区一套本仓（本区 MySQL + Redis + ClickHouse）；本区 Envoy 只连本区 ADS。
- CP 是全局权威：租户、套餐、API Key 元数据。
- 下发：CP → 目标区域 plane（同步 REST + `config_revision`）；冲突以 CP 为准。
- 用量：各区 `usage.v1` → 全局账本。
- 本仓不做跨区多主写。

### 6.8 计算调度 / placement

本仓不选机器、不排 pod。

- Cluster/endpoint 增加可选 `placement_hint`（region、zone、capacity class）。
- CP 或调度系统按 hint 填 endpoint IP；本仓只 `AddEndpoint`。
- 健康与容量从 ALS / admin 只读回传 CP。

---

## 7. 落地顺序

1. 身份钩子：JWT 管理面 + ext_authz 链权限 + 跨租户写拒绝
2. 配额下发 API + RLS descriptor（套餐可先写死一份 JSON）
3. 用量事件导出（ClickHouse → `usage.v1`）
4. 新仓 `cloud-api-cp`：tenant/bootstrap、OIDC、套餐、账本
5. 门户与工单
6. 多区域复制与 placement hint

第 1–3 步：本仓从「数据面控制面」变成「云 API 数据面执行层」。第 4 步之后才对得上 JD 主责。

---

## 8. 面试怎么讲

- 可以说：做过多租户 Go 控制面、xDS 配置下发、API Key 鉴权、Redis 限流、访问日志计量采集。
- 不要说：已经做过云计费、全球控制面、客户自助开通产品。
- 改进叙事：业务状态放 CP，plane 只执行配额并吐不可变用量事件；区域 plane 单区权威，全局一致性由 CP 的 revision 保证。
