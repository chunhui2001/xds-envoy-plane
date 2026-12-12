# mTLS 与 Envoy 出站代理方案讨论整理

> 来源：[DeepSeek 分享对话](https://chat.deepseek.com/share/u32pf9tw075sr4xovy)  
> 主题：服务间 mTLS、Envoy 证书部署、A→B→C 链式调用、出站代理选型与收敛方案  
> 说明：由 AI 对话整理，仅供参考

---

## 1. 结论速览

| 问题 | 结论 |
|------|------|
| mTLS 是否要求双方 HTTPS | 是。mTLS 建立在 TLS 握手上，HTTP over TLS 即 HTTPS |
| Envoy 如何部署证书（非 K8s） | 服务端用 `DownstreamTlsContext`，客户端用 `UpstreamTlsContext` |
| A→B→C 时 B 的角色 | B 同时是入站服务端 + 出站客户端，需两套 TLS 上下文 |
| B 的入站/出站证书能否共用 | 技术上可以，但不建议；应拆 `serverAuth` / `clientAuth` |
| 多 Envoy 能否共用控制面 | 可以；Istio 等即此模式 |
| 全链路 mTLS 是否每跳都要代理 | 是；逐跳终止，每跳需能出示/校验证书的代理 |
| 出站代理是否必须 Envoy | 否；另有 ztunnel、Linkerd、Cilium、MOSN、自研等 |

**最终收敛方向（对话末尾用户方案）：**

- 只需要出站代理；应用与出站代理之间走普通 HTTP
- 将 A、B、C 挂到同一 Envoy
- 为 A/B/C 配置证书：A 调 B 时，A 校验的是 Envoy 侧证书，B 校验的是 A 经出站代理出示的客户端证书

---

## 2. mTLS 与 HTTPS 的关系

**问：A 调用 B 使用 mTLS，双方是否都要启用 HTTPS？**

**答：是。**

mTLS 是 TLS 之上的双向认证；HTTPS = HTTP over TLS。没有 TLS，就没有 mTLS。

### 双方职责

| 角色 | 需要做什么 |
|------|------------|
| B（服务端） | HTTPS 服务；加载服务端证书/私钥；配置信任 CA，校验 A 的客户端证书 |
| A（客户端） | HTTPS 请求；加载客户端证书/私钥；信任 B 的服务端证书（或其签发 CA） |

---

## 3. Envoy 作为网关时的证书部署

### 3.1 Kubernetes / Envoy Gateway（对话中先讲，后确认不用）

- **B 侧**：TLS Secret（服务端证书）→ Gateway HTTPS Listener → `ClientTrafficPolicy.tls.clientValidation` 引用信任 CA
- **A 侧**：客户端证书 Secret → `backendTLS.clientCertificateRef`；可选配置上游 CA 校验 B

### 3.2 非 Kubernetes：静态 YAML（实际关注点）

#### B 侧（服务端）— `DownstreamTlsContext`

在 listener 的 `transport_socket` 中：

1. `tls_certificates`：`certificate_chain` + `private_key`
2. `require_client_certificate: true`
3. `validation_context.trusted_ca`：签发 A 客户端证书的 CA

#### A 侧（客户端）— `UpstreamTlsContext`

在 cluster 的 `transport_socket` 中：

1. `common_tls_context.tls_certificates`：客户端证书链 + 私钥
2. `validation_context.trusted_ca`：校验 B 服务端证书的 CA
3. 建议配置 SAN 校验（如 `match_typed_subject_alt_names` / `auto_sni_san_validation`）

### 注意

- Envoy 进程需有证书文件读权限
- A 客户端证书须由 B 的 `trusted_ca` 签发；B 服务端证书须被 A 信任
- 生产更推荐 SDS 动态下发/轮换，避免静态文件难轮换

---

## 4. A → B → C 链式调用

B 的 Envoy 是双重角色：

```
A ──mTLS──► B(Envoy) ──mTLS──► C
         入站服务端      出站客户端
```

### B 侧配置

| 方向 | 上下文 | 行为 |
|------|--------|------|
| 面对 A（入站） | `DownstreamTlsContext` | 出示 B 服务端证书；`require_client_certificate` + 信任 A 的 CA |
| 面对 C（出站） | `UpstreamTlsContext` | 出示 B 客户端证书（由 C 信任的 CA 签发）；校验 C 服务端证书 |

### A / C

- **A**：`UpstreamTlsContext` 向 B 出示客户端证书，校验 B
- **C**：`DownstreamTlsContext` 出示服务端证书，强制校验 B 的客户端证书

### 关键点

1. **B 建议两张证书**：入站 `serverAuth`、出站 `clientAuth`（职责分离）
2. **信任链独立**：
   - A ↔ B：A 信任 B 的服务端 CA；B 信任 A 的客户端 CA
   - B ↔ C：C 信任 B 的客户端 CA；B 信任 C 的服务端 CA
   - 两条链不要混用

---

## 5. B 的两张证书能否相同？

**技术上可以，不建议，且公共 CA 趋势下会更难。**

| 维度 | 说明 |
|------|------|
| 为何可行 | Downstream / Upstream 可指向同一文件；证书需同时含 `serverAuth` + `clientAuth` |
| 为何不建议 | A、C 往往信任不同 CA；共用会扩大信任面，违背最小信任 |
| 现实约束 | 公共 CA（Let's Encrypt、DigiCert 等）正淘汰双用途证书；续期后可能只剩 `serverAuth`，出站失败 |
| 建议 | 入站、出站分开；私有 CA 虽可强行复用，仍建议拆开 |

---

## 6. 多 Envoy 与共用控制面

**问：A、B、C 各用不同 Envoy，能否共用一个控制面？**

**答：可以。** 这是服务网格（如 Istio）的标准模式。

| 模式 | 说明 |
|------|------|
| 单一控制面 | 中心控制面，A/B/C 的 Envoy 直连拉配置；要求网络可达 |
| 多控制面 | 各集群自有控制面，共享根证书/配置复制，逻辑统一 |

共用控制面利于统一身份（如 SPIFFE）、自动签发与轮换，减少手工静态证书。纯静态、无 Istio/Consul 类控制面时，「共用控制面」不适用。

---

## 7. 是否链路上每个服务都要部署 Envoy？

**逐跳 mTLS 时：每跳参与认证的端点都要有代理（不必是每服务一个 sidecar）。**

mTLS 是 **hop-by-hop**，不是端到端：

- A→B 在 B 的 Envoy 终止
- B→C 是另一条独立 TLS 连接

| 侧 | 需要 |
|----|------|
| A | 出站代理，向 B 出示客户端证书 |
| B | 入站校验 A + 出站向 C 出示客户端证书（可同一 Envoy 实例） |
| C | 入站代理，校验 B |

### 部署形态

- **Sidecar**：每实例旁挂 Envoy（Istio 默认）
- **节点/网关级**：主机或边界共用代理；身份粒度变粗（主机/网关身份，非服务身份）
- **混合**：关键链路 sidecar，边缘网关

若某跳应用裸调且未自实现 TLS 客户端证书，该跳无法做 mTLS。

---

## 8. 出站代理是否必须用 Envoy？还有哪些选择？

**不必。** Envoy 通用性/生态最稳，但非唯一。

### 服务网格数据面

| 方案 | 要点 |
|------|------|
| Istio Ambient **ztunnel** | 节点级 L4 代理（Rust）；适合只要 L4 mTLS；L7 另需 waypoint（Envoy） |
| **Linkerd** 微代理 | 自研 Rust 代理；轻量 mTLS；需换其控制面，不能与 Istio 混用 |
| **Cilium**（eBPF） | 节点 L3/L4；WireGuard/身份策略；L7 时才可能用本地 Envoy |

### 其他

| 方案 | 要点 |
|------|------|
| Stripe **mesh-proxy** | Go 自研替换 Envoy；大规模下更省 CPU/延迟 |
| **MOSN** | 蚂蚁开源，兼容 xDS，可作 Envoy 替代数据面 |
| API 网关（APISIX 等） | 更偏南北向/出站调外部 API，网格逐跳场景不如 sidecar/节点代理贴合 |

**选型直觉：** 只做 L4 mTLS 可看 ztunnel；要轻量且能换控制面看 Linkerd；极大规模且有团队能力才考虑自研；否则默认 Envoy。

---

## 9. 对话收敛：只要出站代理时的方案

### 约束澄清

1. **只需要出站代理**（不强制每服务完整入站+出站 sidecar 网格）
2. **应用 ↔ 出站代理：普通 HTTP**（TLS/mTLS 从代理开始到对端）
3. 将 **A、B、C 挂到同一个 Envoy**，并为各方配置证书

### 用户明确的验证关系

> A 调 B 时：  
> - A 验证的是 **Envoy 配置的证书**  
> - B 验证的是 **A 经出站代理（对话中亦称 squid）出示的客户端证书**

示意：

```
┌─────┐  HTTP   ┌─────────────┐  mTLS/HTTPS  ┌─────┐
│  A  │ ──────► │ 出站代理     │ ───────────► │  B  │
└─────┘         │ (Envoy 等)   │              └─────┘
                │ 出示 A 客户端证书            │ 校验客户端证书
                │ 校验对端服务端证书 ◄─────────┘ （对端可为 Envoy 证书）
                └─────────────┘
```

同一 Envoy 挂多服务时，证书与路由按服务身份区分；身份校验发生在代理与对端之间，应用侧可保持明文 HTTP。

---

## 10. 待落地时建议核对的点

对话末尾方案已方向明确，落地前建议再确认：

1. 「同一 Envoy」是共享网关/共享出站实例，还是逻辑上同一控制面下的多实例
2. A/B/C 证书由谁签发、EKU（`clientAuth` / `serverAuth`）是否拆分
3. B 侧是应用直接终结 TLS，还是 B 前还有入站代理/网关
4. 对话中「squid 证书」是否特指某现有出站代理（Squid），还是泛指出站代理客户端证书
5. 静态文件证书 vs SDS / 控制面统一签发

---

## 附录：对话问题顺序

1. A 调 B 用 mTLS，双方是否都要 HTTPS？  
2. A/B 用 Envoy 网关如何部署证书？  
3. 不使用 K8s 怎么配？  
4. A→B→C 怎么配？  
5. B 的两个证书能否一样？  
6. A/B/C 不同 Envoy 能否共用控制面？  
7. 是否要求链路上每个服务都部署 Envoy？  
8. 出站代理是否必须 Envoy，还有哪些？  
9. 我只需要出站代理  
10. A 和出站代理是普通 HTTP  
11. 方案收敛：A/B/C 挂同一 Envoy + 证书校验关系如上  
