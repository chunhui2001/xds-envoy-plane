# Envoy 网关安全性评估与配置建议

> 来源：[ChatGPT 对话](https://chatgpt.com/share/6b1acc38-9f5c-83ea-acdc-767602e70ed6)  
> 主题：评估 Envoy 网关安全性  
> 整理说明：基于对话内容结构化整理，去除冗余表述，保留架构结论、风险点与可落地配置建议。

---

## 1. 结论摘要

用 Envoy 做统一服务网关，公网 80/443 仅允许 Cloudflare 直连、其他内网端口仅允许内网 IP，**架构可行且常见**，但只是网络层访问控制，**还不能构成完整的微服务安全体系**。

核心原则：

1. **公网入口**、**内网服务入口**、**服务间身份认证** 分成三个安全层次。
2. **Network Policy**（谁可以连 Envoy）与 **Service Authorization Policy**（谁可以调哪个服务的哪个接口）必须分开管理。
3. 内网 IP 白名单 **不能** 代替服务身份与授权。

---

## 2. 推荐整体架构

```text
 Internet
    |
 Cloudflare
    |
 Cloudflare IP ACL
    |
 TCP :80 / :443
    |
 +------------------+
 |  Envoy Gateway   |
 | Public Listener  |
 | Private Listener |
 +------------------+
    |            |
 公网业务路由   内网业务路由
    |            |
    |      Private Services
    |            |
    |      Auth / User / Payment / ...
    |
 Public APIs
```

### 2.1 入口分工

| 入口 | 允许访问者 | 用途 |
|---|---|---|
| Public Listener `:80/:443` | Cloudflare IP | 外部 HTTP/HTTPS |
| Private Listener `:18000` | 指定内网 IP / 网段 | 内部服务调用 |
| Admin `:9911` | localhost 或独立管理网络 | Envoy Admin |
| xDS `:18100` | 仅控制面 IP | 配置下发 |

注意：Admin / xDS 不能因为“在内网”就默认对所有内网机器开放。端口号仅为示例。

---

## 3. 主要安全风险

### 3.1 内网 IP 白名单 ≠ 服务身份认证

若允许整段 `10.0.0.0/24` 访问内部 Listener，则同网段任意服务（甚至被攻陷的普通容器）都可能互相访问，形成横向移动面。

建议：

- IP ACL：网络第一道防线
- 服务间再叠加：**mTLS / RBAC / ext_authz / JWT**

示例授权关系：

| 调用方 | 被调用方 | 是否允许 |
|---|---|---|
| Auth | User | 允许 |
| User | Payment | 不允许 |
| Order | Payment | 允许 |
| 普通容器 | Payment | 拒绝 |
| 公网客户端 | Payment | 拒绝 |

### 3.2 公网 Listener 不得挂载内部路由

错误做法：仅靠 Host / Path / Header 区分公网与内网，却让 Public Listener 也能匹配到 `/internal/*`。

攻击示例：

```http
POST /internal/payment/transfer
Host: internal.example.com
```

正确做法：

1. Public Listener 只绑定 `public_routes`
2. Private Listener 只绑定 `private_routes`
3. 内部路由不挂公网 Listener
4. 禁止通过改 Host/Header 切换到内部路由

**公网与内网是两套独立路由权限边界，不只是两个端口。**

### 3.3 Admin / xDS 暴露面

| 端口 | 服务 | 建议 |
|---|---|---|
| 80 / 443 | Public HTTP/HTTPS | Cloudflare IP |
| 18000 | Internal Gateway | 指定内网服务 |
| 18100 | xDS gRPC | 仅控制面 |
| 9911 | Envoy Admin | 仅 localhost / 管理网络 |

特别注意：

- 不要把 `9911` 开放给整个内网
- 不要把 `18100` 开放给普通业务服务
- 禁止公网访问 `/config_dump`、`/clusters`、`/server_info` 等 Admin API
- Admin 建议绑定 `127.0.0.1`

### 3.4 后端绕过 Envoy

若业务服务监听 `0.0.0.0:800x` 且可被同网段直连，则调用方可绕过 Envoy 的 ACL / RBAC / mTLS。

缓解：

- 后端只暴露在专用私有网络
- 非必要不把容器端口发布到宿主机
- 入站规则仅允许 Envoy 或明确调用方
- 关键服务使用 mTLS，不单靠源 IP
- Docker 可对无外网需求网络使用 `internal: true`

---

## 4. 四层安全体系

| 层级 | 必要性 | 内容 |
|---|---|---|
| Network Security | 必须 | 防火墙 / 安全组 / Docker 网络隔离；公网仅 Cloudflare；内部 Listener 限网段；xDS/Admin 独立隔离；后端禁公网直连 |
| Transport Security | 强烈建议 | TLS / mTLS；每服务独立证书身份；校验有效性与调用方身份 |
| Service Authorization | 必须 | Envoy RBAC + ext_authz；按身份 / 目标服务 / API / Method 授权；默认拒绝 |
| Observability | 建议 | 记录调用方身份、目标、授权结果；监控异常与横向访问 |

### 4.1 机制清单

| 安全机制 | 是否需要 | 主要目的 |
|---|---|---|
| Cloudflare IP ACL | 必须 | 限制公网入口 |
| Linux Firewall | 必须 | 限制端口与网络访问 |
| Public / Private Listener 隔离 | 必须 | 隔离公网与内网路由 |
| Envoy RBAC | 必须 | 服务访问权限 |
| mTLS | 强烈建议 | 验证服务身份 |
| ext_authz | 建议 | 统一授权 |
| xDS mTLS | 必须 | 保护控制面配置下发 |
| Admin API 隔离 | 必须 | 防止管理接口泄露 |

Cloudflare 侧建议：`Full (strict)` + 源站证书，或 Authenticated Origin Pulls。**IP 白名单 ≠ Cloudflare 到源站的身份验证。**

---

## 5. 内网是否都要开 mTLS？

**不一定。** 不建议一开始无条件全开；应对经 Envoy 统一管理的调用逐步落地，并按服务类型与信任边界分级。

| 服务类型 | mTLS 建议 | 原因 |
|---|---|---|
| Auth Service | 必须 | 身份认证核心 |
| Payment Service | 必须 | 资金 / 敏感操作 |
| User Service | 建议 | 用户信息 |
| Order Service | 建议 | 业务数据 |
| 普通内部微服务 | 按需 | 按安全等级 |
| Redis / MySQL | 建议 | 防未授权连接与窃听 |
| xDS Control Plane | 必须 | 防窃听 / 伪造配置 |
| Envoy Admin | 不适用 | 本机或管理网络隔离 |

关键不是“是否在内网”，而是“是否跨过需要保护的信任边界”。

### 5.1 两种部署方式

**方案 A：Envoy Gateway 统一代理**

- 业务继续走 HTTP，由 Envoy 做 TLS / 证书校验 / 身份 / RBAC / 转发
- 优点：业务无感
- 注意：共享 Gateway 时不能仅凭 Header 声称调用方身份

**方案 B：每服务 Envoy Sidecar**

- 每服务独立证书与身份，服务间自动 mTLS + 基于身份的 RBAC
- 缺点：部署运维更复杂

### 5.2 推荐分阶段落地

1. **统一入口**：Public / Private Listener + IP ACL + RBAC  
2. **关键服务 mTLS**：Auth / Payment / User + xDS mTLS + 独立证书  
3. **全面身份**：Sidecar + SPIFFE ID + 动态证书与授权策略  

### 5.3 SPIFFE / SPIRE（长期）

用可信、可轮换的服务身份替代 IP 识别，例如：

```text
spiffe://example.com/ns/default/sa/auth
spiffe://example.com/ns/default/sa/user
spiffe://example.com/ns/default/sa/payment
```

Envoy 可按证书中的 SPIFFE ID 做 RBAC。

参考：

- [SPIFFE](https://spiffe.io/docs/latest/)
- [SPIFFE Deploying](https://spiffe.io/docs/latest/deploying/)
- [Envoy Securing](https://www.envoyproxy.io/docs/envoy/latest/start/quick-start/securing)
- [Envoy RBAC Filter](https://www.envoyproxy.io/docs/envoy/latest/configuration/listeners/network_filters/rbac_filter)

**一句话：** IP ACL 管网络入口，mTLS 认服务身份，RBAC 管服务权限。三者配合，比“全部无脑开 mTLS”更有价值。

---

## 6. Public / Private Listener 配置要点

共用同一 Envoy 进程、Cluster、Endpoint、xDS，但各自独立：

- 监听地址 / 端口
- 网络白名单
- Route Configuration
- RBAC
- TLS / mTLS
- 授权规则

### 6.1 网络绑定示例

```text
服务器：
  公网 IP：203.0.113.10
  内网 IP：10.0.0.10

Envoy：
  Public Listener : 0.0.0.0:80
  Private Listener: 10.0.0.10:18000
  xDS             : 10.0.0.10:18100
  Admin           : 127.0.0.1:9911
```

- Public 可绑 `0.0.0.0`
- Private 建议绑内网 IP，避免直接暴露在公网网卡

### 6.2 Public Listener（示意）

要点：

- 只挂 `public_routes`（如 `/api/auth/`、`/api/user/`）
- Cloudflare CIDR 用官方完整列表，并定期同步
- ACL 匹配真实 TCP 来源，**不要信任客户端 `X-Forwarded-For`**
- 建议 Linux Firewall + Envoy RBAC 双层限制

```yaml
static_resources:
  listeners:
  - name: public_listener
    address:
      socket_address:
        address: 0.0.0.0
        port_value: 80
        protocol: TCP
    filter_chains:
    - filters:
      - name: envoy.filters.network.http_connection_manager
        typed_config:
          "@type": type.googleapis.com/envoy.extensions.filters.network.http_connection_manager.v3.HttpConnectionManager
          stat_prefix: public_http
          codec_type: AUTO
          route_config:
            name: public_routes
            virtual_hosts:
            - name: public_api
              domains: ["*"]
              routes:
              - match: { prefix: "/api/auth/" }
                route: { cluster: auth_cluster }
              - match: { prefix: "/api/user/" }
                route: { cluster: user_cluster }
          http_filters:
          - name: envoy.filters.http.rbac
            typed_config:
              "@type": type.googleapis.com/envoy.extensions.filters.http.rbac.v3.RBAC
              rules:
                action: ALLOW
                policies:
                  allow_cloudflare:
                    permissions:
                    - any: true
                    principals:
                    - remote_ip:
                        address_prefix: 173.245.48.0
                        prefix_len: 20
          - name: envoy.filters.http.router
            typed_config:
              "@type": type.googleapis.com/envoy.extensions.filters.http.router.v3.Router
```

> 上面 Cloudflare CIDR 仅为结构示意，生产必须配置完整官方列表。

### 6.3 Private Listener（示意）

要点：

1. `require_client_certificate: true`
2. `trusted_ca` 限制客户端证书签发方
3. `authenticated.principal_name` 校验服务身份
4. RDS 只绑 `private_routes`
5. RBAC 按调用关系写多条 policy，不要“进了内网就全放行”

```yaml
- name: private_listener
  address:
    socket_address:
      address: 10.0.0.10
      port_value: 18000
      protocol: TCP
  filter_chains:
  - transport_socket:
      name: envoy.transport_sockets.tls
      typed_config:
        "@type": type.googleapis.com/envoy.extensions.transport_sockets.tls.v3.DownstreamTlsContext
        common_tls_context:
          tls_certificates:
          - certificate_chain: { filename: /etc/envoy/certs/server.crt }
            private_key: { filename: /etc/envoy/certs/server.key }
          validation_context:
            trusted_ca: { filename: /etc/envoy/certs/ca.crt }
        require_client_certificate: true
    filters:
    - name: envoy.filters.network.http_connection_manager
      typed_config:
        "@type": type.googleapis.com/envoy.extensions.filters.network.http_connection_manager.v3.HttpConnectionManager
        stat_prefix: private_http
        codec_type: AUTO
        rds:
          config_source:
            ads: {}
            resource_api_version: V3
          route_config_name: private_routes
        http_filters:
        - name: envoy.filters.http.rbac
          typed_config:
            "@type": type.googleapis.com/envoy.extensions.filters.http.rbac.v3.RBAC
            rules:
              action: ALLOW
              policies:
                internal_services:
                  permissions:
                  - any: true
                  principals:
                  - authenticated:
                      principal_name:
                        exact: "spiffe://example.com/ns/default/sa/order"
        - name: envoy.filters.http.router
          typed_config:
            "@type": type.googleapis.com/envoy.extensions.filters.http.router.v3.Router
```

### 6.4 独立 RDS（关键）

```text
xDS Control Plane
        |
   +----+----+
   v         v
 public_listener   private_listener
   |               |
   v               v
 public_routes     private_routes
```

- 可共享 Cluster（例如 Auth 同时被公网/内网引用）
- **不要共享同一 RouteConfiguration**
- 内网路由仍需配套服务身份授权

示例：

**public_routes**

```yaml
name: public_routes
virtual_hosts:
- name: public_api
  domains: [api.example.com]
  routes:
  - match: { prefix: /api/auth/ }
    route: { cluster: auth_cluster }
  - match: { prefix: /api/user/ }
    route: { cluster: user_cluster }
```

**private_routes**

```yaml
name: private_routes
virtual_hosts:
- name: internal_services
  domains: ["*"]
  routes:
  - match: { prefix: /internal/auth/ }
    route: { cluster: auth_cluster }
  - match: { prefix: /internal/user/ }
    route: { cluster: user_cluster }
  - match: { prefix: /internal/payment/ }
    route: { cluster: payment_cluster }
```

### 6.5 防火墙配合

| 端口 | 来源 | 策略 |
|---|---|---|
| 80 / 443 | Cloudflare CIDR | ACCEPT |
| 18000 | 10.0.0.0/24（或更细） | ACCEPT |
| 18100 | 控制面 IP | ACCEPT |
| 9911 | localhost | ACCEPT |
| 其他 | ALL | DROP |

Docker 场景还要核对容器发布端口对应的防火墙规则，不能只靠 UFW 假设已保护。

---

## 7. 对当前 xDS 控制面的落地建议

### 7.1 引入 Listener Security Policy

控制面不仅管理 Listener / Route / Cluster / Endpoint，还应管理每个 Listener 的安全边界：

```go
type ListenerSecurityPolicy struct {
    ListenerName         string
    AllowedCIDRs         []string
    RequireTLS           bool
    RequireMTLS          bool
    AllowedPrincipals    []string
    AuthorizationPolicy  string
    DefaultDeny          bool
}
```

示意配置：

```yaml
listeners:
- name: public_listener
  address: 0.0.0.0
  port: 80
  security:
    allowed_cidrs: [cloudflare_cidr]
    require_tls: false
    default_deny: true
  route_scope: public

- name: private_listener
  address: 10.0.0.10
  port: 18000
  security:
    allowed_cidrs: [10.0.0.0/24]
    require_tls: true
    require_mtls: true
    default_deny: true
  route_scope: private

- name: xds_listener
  address: 10.0.0.10
  port: 18100
  security:
    allowed_cidrs: [10.0.0.2/32]
    require_mtls: true
    default_deny: true
  route_scope: control_plane
```

`cloudflare_cidr` 应展开为官方 CIDR 列表并自动同步；同时用 OS / Docker 防火墙再限制一层，不要只依赖 xDS RBAC。

### 7.2 引入 ListenerClass

```go
type ListenerClass string

const (
    ListenerClassPublic  ListenerClass = "public"
    ListenerClassPrivate ListenerClass = "private"
    ListenerClassAdmin   ListenerClass = "admin"
)
```

不同 Class 自动决定：

- 监听地址 / 端口
- 允许 CIDR
- TLS / mTLS 要求
- RDS 绑定
- RBAC 默认策略
- 是否启用 ext_authz

后续可落到：`PublicListenerBuilder`、`PrivateListenerBuilder`、`ListenerSecurityPolicy`，以及对应 RBAC / SDS 动态配置。

### 7.3 xDS 资源对照

| xDS 资源 | Public | Private |
|---|---|---|
| LDS | public_listener | private_listener |
| RDS | public_routes | private_routes |
| CDS | 公网业务 Cluster | 内网业务 Cluster（可共享） |
| EDS | 对应 Endpoint | 对应 Endpoint |
| SDS | 公网 TLS | 内网 mTLS |
| RBAC | Cloudflare ACL | Service Identity ACL |

SDS 负责证书 / CA 动态分发，轮换无需重启 Envoy。  
参考：[Envoy Secret Discovery](https://www.envoyproxy.io/docs/envoy/latest/configuration/security/secret)、[Dynamic Configuration](https://www.envoyproxy.io/docs/envoy/latest/intro/arch_overview/operations/dynamic_configuration)

### 7.4 目标形态

```text
 Cloudflare
     |
     v
 Public Gateway  ---- Public API
     |
     +---- Internal API (Private Gateway)
              |
         Envoy RBAC
              |
          ext_authz
              |
       Service Identity
              |
     Auth / User / Payment / ...
```

Envoy 定位为统一 Service Gateway：公网与内网共用基础设施（ResourceStore / SnapshotBuilder / Cluster·Endpoint / 日志指标），但路由命名空间与安全策略完全独立。

---

## 8. 对话原始问答索引

| # | 问题 | 回答要点 |
|---|---|---|
| 1 | 公网仅 Cloudflare + 其他端口仅内网 IP，是否安全？ | 可行，但不完整；需三层安全 + 四层体系；防横向移动、路由串线、Admin/xDS 暴露、绕过 Envoy |
| 2 | 内网是否全部要 mTLS？ | 不必全开；按服务分级分阶段；IP ACL + mTLS + RBAC 配合 |
| 3 | Public / Private Listener 怎么配？ | 双 Listener、双 RDS、不同 ACL/TLS/RBAC；控制面用 ListenerClass / SecurityPolicy 抽象 |

---

## 9. 可继续落地的工程任务

1. 在控制面增加 `ListenerClass` 与 `ListenerSecurityPolicy`
2. 拆分 `public_routes` / `private_routes`，禁止公网挂载内部路由
3. 收紧 Admin / xDS 网络与 mTLS
4. 关键服务（Auth / Payment / User）优先启用 mTLS
5. 同步 Cloudflare CIDR，并叠加防火墙与 Authenticated Origin Pulls
6. 审计后端是否可被同网段直连绕过 Envoy
