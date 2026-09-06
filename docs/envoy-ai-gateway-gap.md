# 通用智能网关：定位、对照 AIGW 与落地

文档性质：先定本仓产品方向，再对照 [Envoy AI Gateway 1.0](https://aigateway.envoyproxy.io/blog/v1.0-release-announcement/)（以下简称 AIGW）列出可借鉴的能力。对照基准是 AIGW 稳定 `v1beta1` 与 [Capabilities](https://aigateway.envoyproxy.io/docs/capabilities/)；本仓以当前代码为准（动态 xDS、按 listener 配 filter / RLS / ALS）。

结论先行：**本仓目标是通用智能网关，不是 AIGW 的替代实现。** 区块链 JSON-RPC 和 LLM 都只是 listener 画像，不是产品身份。不要把本仓改成 Kubernetes Gateway API 控制器，也不要把计费、门户、MCP 产品层一次性塞进 xDS plane。

---

## 1. 结论

### 1.1 做不做 AIGW

| 目标 | 是否基于本仓 | 原因 |
| --- | --- | --- |
| 复刻 / 替代 Envoy AI Gateway | **不适合** | AIGW 的价值是 16 厂商翻译、model 虚拟化、token 配额、MCP。本仓没有这些，重写等于用一个人的仓追一个专项社区项目 |
| 现有舰队顺带接 1～2 家 OpenAI 兼容上游 | **适合（薄层）** | 复用 ext_proc + RLS + ALS，不引入 CRD |
| **通用智能网关**（多协议、按 listener 动态策略，AI 只是其中一种流量） | **适合，且比 AIGW 更对口** | AIGW 窄而深（默认 LLM）；本仓宽而可配（filter / 算法 / 计量按 listener 推） |

用本仓去「实现一套 Envoy AI Gateway」不明智。用本仓做可编程网关、把 AI 当成一种画像，是明智的。两条路不要混成「基于当前项目实现 AIGW」。

AIGW **没有**可 `go get` 的翻译 / MCP / 配额 SDK。那四项能力在它自己的 ext_proc 进程里（`internal/` 外模块不能 import）。要复用就 **旁路跑 AIGW ext_proc 二进制**，本仓 listener 勾选 `ExtProcFilter` 指过去；不要 vendor `internal/translator`，也不要把 AIGW 整仓嵌进 plane。详见第 6 节。

### 1.2 两边不是同一类产品

| | 本仓 | Envoy AI Gateway |
| --- | --- | --- |
| 定位 | 通用 HTTP/gRPC xDS 控制面，按 listener 动态策略 | 挂在 Envoy Gateway / Gateway API 上的 **GenAI 专用层** |
| 配置模型 | REST + MySQL：listener / cluster / route / endpoint | K8s CRD：`AIGatewayRoute`、`AIServiceBackend`、`BackendSecurityPolicy`、`MCPRoute`、`QuotaPolicy` |
| 流量语义 | path / header / gRPC match，透明转发；解析器可按 listener 插 | 按 **model 名**、hostname、provider 路由，并做 **跨厂商 schema 翻译** |
| 计量单位 | 现默认请求数、字节；算法可按 listener 选 | input / output / cached / reasoning **token** |
| 已有动态能力 | 每 listener 可选 filter 链、RLS 算法、ALS / shadow | 策略绑在 AI CRD 上，不是通用 filter 目录 |

本仓已有的 xDS、多租户、API Key、请求级 RLS、ALS，是通用网关的地基，**不能当成已经具备 AI Gateway**。相对 AIGW，缺的是「看懂 LLM 协议」的画像，不是再造一套 listener/cluster。

### 1.3 怎么选底座

| 真实目标 | 选择 |
| --- | --- |
| 只做 GenAI、要多厂商 / MCP、已在 Gateway API 上 | 直接用 AIGW（或同类），不要在本仓重写 |
| 多协议、多租户、按 listener 动态策略，AI 只是其中一种流量 | **本仓** |
| 链 RPC 仍是主业，LLM 只是附加上游 | 本仓加薄 ext_proc，明确不做 AIGW |
| 两条都要做成独立产品 | 两套数据面 + 业务 CP 管身份/账单，不要合成「超级 AIGW」 |

---

## 2. 术语

**通用智能网关**：同一套控制面服务多种协议。每个 listener 可动态选择 filter、限流算法、计量维度。产品不叫「链网关」或「AI 网关」。

**画像（profile）**：某类流量在机制层上的解析与计量插件。例如 JSON-RPC、OpenAI 兼容、普通 REST、gRPC。画像填第三层，不另起控制面。

**AIGW**：Envoy AI Gateway 1.0。对照对象，不是本仓产品原型，也不是 Envoy / Envoy Gateway 的全部功能。

**本仓 / plane**：`xds-envoy-plane`。按租户下发 LDS/RDS/CDS；sidecar 提供 ext_authz、RLS、ext_proc、ALS。

**模型虚拟化**：客户端使用稳定的应用侧模型名，网关映射到真实厂商模型。对应 AIGW 的 `modelNameOverride`。

**跨厂商翻译**：OpenAI 兼容请求/响应在网关内转成 Bedrock / Anthropic / Vertex 等原生 schema。

**Token 配额**：按累计 token 封顶，不是按 QPS。AIGW 用 `QuotaPolicy`；本仓现有 RLS 是请求速率。

**MCP**：Model Context Protocol。Agent 连外部工具的协议。AIGW 有完整 MCP 网关；本仓没有。通用网关里 MCP 是可选画像，不是主线。

**AIGW ext_proc**：AIGW 数据面里处理 LLM 协议的独立进程（与 Envoy 同 Pod、走 UDS）。负责抽 model、跨厂商翻译、上游鉴权、从响应抽 token 写入 metadata。同一二进制可选再开 MCP HTTP 代理（`-mcpAddr`）。**不负责** 转发、选 cluster、判 429——那些是 Envoy + RLS。

---

## 3. 本仓作为通用网关的底座

动态推送已经能做到「同一控制面、不同 listener、不同策略」，这是通用网关该有的形状，也是相对 AIGW 的优势。

| Listener 画像 | filter / 算法（现有或目标） | 计量单位 |
| --- | --- | --- |
| 链 JSON-RPC | LuaRpc + Authz + RLS | 请求 / method |
| OpenAI 兼容 | ext_proc 读 `model` + token RLS | input / output token |
| 普通 HTTP API | Authz + QPS / 并发 | 请求 / 字节 |
| gRPC | 超时 / 重试 + 并发限流 | 请求 |

相关代码入口：

- filter 目录：`core/filters/http_filters.go`（`AvailableHTTPFilterNames` / `DefaultHTTPFilterNames`）
- 按 listener 组装 HCM：`core/hcm/mod.go` 的 `NewRdsHcm`
- RLS 算法按 listener：`core/types/rls.go`、`限流方案.md`
- 默认链：Authz → RLS → ExtRewrite

### 3.1 三层，不要做成厨房水槽

通用网关的风险不是能力不够，而是语义绑死在 Infura 上（path 拆 API Key、Lua 抽 `eth_*`、ALS 按链统计），再把 AI 写成第二条默认路径。收成三层：

1. **资源**：listener / route / cluster / endpoint（已有）
2. **机制**：鉴权、限流、日志、改写、镜像；按 listener 开关（已有）
3. **画像**：RPC / LLM / REST 各自的 body 解析器和计量维度（RPC 目前写死在代码里，LLM 还没有）

AI 不该长成第二套网关，只该增加：一个读 `model` / `usage` 的 ext_proc；RLS/ALS 的计量从「只有请求」变成「请求 | 字节 | token」可配；上游凭证作为 cluster 属性。MCP、16 厂商翻译、InferencePool 仍是专项画像，需要再加。

```mermaid
flowchart TB
  subgraph resources [资源层]
    lis[listener]
    rte[route]
    cl[cluster]
  end
  subgraph mech [机制层]
    authz[ext_authz]
    rls[RLS 算法可配]
    als[ALS]
    rewrite[header / body 改写]
  end
  subgraph profiles [画像层]
    rpc[JSON-RPC]
    llm[OpenAI 兼容]
    rest[HTTP / gRPC]
  end
  lis --> mech
  rte --> mech
  profiles --> mech
  mech --> cl
```

---

## 4. 已有重叠（语义不同）

机制层两边都有，本仓走通用 HTTP/gRPC，AIGW 走 LLM 语义。对齐时复用机制，不要重写。

| 能力 | 本仓现状 | AIGW | 差距本质 |
| --- | --- | --- | --- |
| 路由 / 上游 | path / header / gRPC match，cluster + EDS | 按 model、hostname、provider 路由 | 本仓不读请求 body 里的 `model` |
| 鉴权 | API Key（ext_authz）+ IP RBAC | 下游 JWT/OAuth + 上游 `BackendSecurityPolicy` | 没有云厂商身份（SigV4 / Azure / GCP WI） |
| 限流 | 请求 QPS（多种算法），按 cluster / user / rpc_method | token 用量 + `QuotaPolicy` | 单位是请求，不是可插拔维度 |
| 日志 | ALS → ClickHouse（`user_id` / `api_key` / rx / tx / rq） | GenAI token、TTFT、OpenInference | 没有模型名、token、首 token 延迟 |
| 故障转移 | EDS `priority`、健康检查、retry | 跨厂商翻译后的 provider fallback | 同协议 cluster 内切 host |
| 改写 | header 注入、Lua、ext_proc rewrite | header **和 JSON body** | 没有按画像的结构化 mutation |
| 流式 | timeout=-1 可挂 SSE / WebSocket | 流式 chat 且按 token 记账 | 能转发流，不会解析 token |

RLS 的 API Key / 套餐限流、authz 的链权限仍是 TODO（`core/route/mod.go`、`xds_server/authz_server.go`）。通用化时这些应变成「按画像的 descriptor」，而不是继续写死链语义。

---

## 5. 相对 AIGW 的能力缺口（借鉴清单，不是必做清单）

下面按「通用网关要不要做成机制 / 画像」来读。标了「后置」的，不是通用网关主线。

### 5.1 统一 LLM API 与跨厂商翻译（LLM 画像）

AIGW 对外 OpenAI 兼容，对内翻译约 16 家厂商。端点包括 chat / completions / embeddings / images / audio / responses / Anthropic messages / rerank / tokenize / `GET /v1/models`。

本仓只做透明转发。LLM 画像第一期：OpenAI 兼容透传 + 从 body 读 `model`。完整翻译矩阵后置，不要当通用网关的定义。

### 5.2 AI 控制面对象模型（不要抄 CRD）

AIGW：`AIGatewayRoute`、`AIServiceBackend`、`BackendSecurityPolicy`、`GatewayConfig`、`MCPRoute`、`QuotaPolicy`。

本仓保持 listener / cluster / route。LLM 语义做进 filter / cluster 属性 / 计量维度，或由上层 CP 翻译后再调本仓。

### 5.3 模型虚拟化（LLM 画像）

AIGW `modelNameOverride`。本仓不能按 body 的 `model` 选上游。做成 ext_proc：虚拟名 → cluster，不要新 CRD。

### 5.4 Provider fallback（机制 + 画像）

AIGW：`backendRefs` + schema 翻译后切厂商。本仓 EDS `priority` 只能同协议切 host。同 schema 厂商可先用 priority；跨 schema 依赖翻译画像。

### 5.5 Token 配额（机制：计量可配）

AIGW 按 token 预算；本仓 RLS 是 QPS/burst。通用网关要的是 **计量单位可配**（请求 | 字节 | token），不是只上 token。`x-plan` / API Key 限流仍 TODO。

### 5.6 MCP Gateway（后置画像）

AIGW 1.0：多 server 复用、工具过滤、OAuth/CEL、SSE 会话。本仓没有。有 Agent 需求再做，不和 LLM 反代绑第一期。

### 5.7 上游云厂商身份（机制：cluster 凭证）

AIGW `BackendSecurityPolicy`。本仓只有 HTTP Basic。至少 API Key 注入 + AWS SigV4，作为 cluster 属性，不是 AI 专用对象。

### 5.8 Prompt 缓存与 body 改写（机制可配，LLM 用得深）

本仓有 header/Lua/ext_proc，没有按 JSON 路径的 mutation。先做成可配 body mutation，prompt cache 后置。

### 5.9 InferencePool（后置）

自建 GPU 池之前不做。本仓 DNS/EDS + round robin 够用。

### 5.10 GenAI 可观测性（ALS 字段可配）

AIGW：OTel GenAI 语义、TTFT、OpenInference。本仓 ALS 无 token/模型。跟计量一起加字段；OpenInference 后置。

### 5.11 运行时形态（不迁）

AIGW = Envoy Gateway + Gateway API。本仓 = go-control-plane + Jet。对齐能力时在现有 xDS / sidecar 上长，不为了对齐去迁控制器。

---

## 6. AIGW ext_proc：没有 SDK、实际做什么

对照来源：[Data Plane](https://aigateway.envoyproxy.io/docs/concepts/architecture/data-plane)、`cmd/extproc`、`internal/extproc`、`internal/translator`、`internal/mcpproxy`（AIGW 1.x / 当前 main）。

### 6.1 没有可嵌入的 SDK

翻译、model 改写、抽 token 都在 `internal/translator`、`internal/extproc`。Go 的 `internal/` **外模块不能 import**。token 配额是 metadata + Envoy RLS，不是库。MCP 是同进程 HTTP 代理，也不是库。

AIGW 对外交付的是控制器 + CRD、**ext_proc 二进制**、本地 `aigw run`。`github.com/envoyproxy/ai-gateway` 不是 `translator.Translate(...)` 这种稳定 API。它依赖的 `openai-go`、`anthropic-sdk-go`、AWS、`google.golang.org/genai`、`modelcontextprotocol/go-sdk` 只是 **厂商/协议客户端**，不会做「OpenAI body → Bedrock Converse」或 MCP 多 server 复用。

| 做法 | 行不行 |
| --- | --- |
| `import .../ai-gateway/internal/...` | 不行，编译器拒绝 |
| 把 AIGW 当 Go module，调公开包做翻译 | 基本不行，没有稳定翻译/MCP/配额 API |
| vendor / 复制 `internal/translator` | Apache-2.0 允许，和 CRD、filter yaml、ext_proc 头约定绑死，跟版本成本高 |
| 本仓再实现 16 厂商翻译 | 能，但不划算 |
| **旁路跑 AIGW ext_proc，本仓 `ExtProcFilter` 指过去** | **唯一干净的复用**：进程组合，不是 SDK |

本仓已有 `ExtProcFilter` / `ExtProcServer`，只做 JSON-RPC 缓存和 header rewrite，没有下面 6.3 的 LLM 语义。

### 6.2 调用顺序（两阶段）

分 router 级和 upstream 级，是为了 **跨厂商 fallback**：Envoy retry 不再走 router filter，翻译和上游鉴权必须在 upstream 级重跑。

```
Client → Envoy
         → ext_proc（router）：从 body 抽 model，写 x-ai-eg-model，ClearRouteCache
         → RLS：按预算预检（ext_proc 不判 429）
         → 选上游（可 fallback）
         → ext_proc（upstream）：按该厂商翻译 body/path + 注入凭证
         → Provider
         → ext_proc：响应译回客户端格式，抽出 token 写入 metadata
         → RLS：按 metadata 扣预算
         → Client
```

### 6.3 ext_proc 包含的功能

**按 path 注册的协议处理器**（`endpointPrefixes` 可改，默认 openai `/`、anthropic `/anthropic`、cohere `/cohere`）：

| 路径 | 作用 |
| --- | --- |
| `/v1/chat/completions` | Chat，含流式 |
| `/v1/completions` | 旧 completions |
| `/v1/embeddings` | Embeddings |
| `/v1/images/generations` | 文生图 |
| `/v1/audio/speech`、`transcriptions`、`translations` | TTS / 转写 / 翻译 |
| `/v1/responses`、`/v1/responses/input_tokens` | Responses API |
| `/v1/models` | 按配置列出虚拟模型（可本地应答） |
| `/tokenize` | 数 token（对齐 vLLM） |
| `/anthropic/v1/messages`、`count_tokens`、`/v1/models` | Anthropic 原生 |
| `/cohere/v2/rerank` | Rerank |

**路由辅助（不是 xDS）**：从 body 读 `model`；`modelNameOverride`；校验是否在配置里；写 `x-ai-eg-model` 给 Envoy 选路。不下发 CDS/RDS。

**跨厂商翻译**（`internal/translator`）：请求译成 Bedrock / Vertex / Azure / Anthropic 等，响应译回；改 path/host；流式 SSE 逐块处理。OpenAI 兼容上游则透传。这就是「16 厂商」的落地处。

**上游鉴权**：在已选中的 backend 上注入 API Key、AWS SigV4、Azure、GCP ADC/WI。fallback 换厂商时 upstream 级再跑一遍翻译 + 鉴权。

**Token 计量（只抽不限）**：从非流式 `usage` 或流式末帧抽出 input / output / total / cached / cache creation / reasoning，写入 `io.envoy.ai_gateway` metadata（`llm_input_token` 等），可 CEL 算 cost。Envoy RLS 用这些 key **事后扣预算**。ext_proc **不是** Rate Limit Service。

**Header / Body mutation**：按 backend 或 route 的 `headerMutation` / `bodyMutation` set/remove 头和 JSON 字段。prompt cache 的 `cache_control` 在翻译层处理（Bedrock / GCP Claude 等）。

**可观测性**：Prometheus / OTel GenAI（token、时延、TTFT、time-per-token）；OpenInference tracing；把头映射成 tenant/session 属性；admin `:1064` 的 `/metrics`、`/health`。

**同一进程可选 MCP HTTP 代理**：`-mcpAddr` 非空时另开 `internal/mcpproxy`（多 server 复用、工具过滤、会话加密、SSE 合并）。Envoy 把 `/mcp` 转到该端口。**不是** ext_proc 的 `Process()` 流。

### 6.4 ext_proc 不包含的

| 能力 | 谁做 |
| --- | --- |
| TCP/HTTP 转发、LB、retry/fallback 触发 | Envoy |
| 按 token 判 429、记账本 | Envoy RLS（读 ext_proc 的 metadata） |
| CRD → xDS、sidecar 注入 | AIGW controller |
| 下游 JWT/OAuth（MCP 的 CEL 在 mcpproxy） | Envoy Gateway SecurityPolicy 等 |
| InferencePool 选点 | Gateway API Inference Extension |

### 6.5 和本仓怎么接

四项能力按画像接到机制，不要引进 SDK：

1. **16 厂商翻译**：需要多厂商时旁路 AIGW ext_proc；上游已是 OpenAI 兼容则本仓透传。
2. **model 虚拟化**：AIGW ext_proc 改 body/`x-ai-eg-model`，或本仓 Lua/ext_proc 做 `model` → cluster。
3. **token 配额**：继续用本仓 RLS；LLM 画像把 `usage` 写成 descriptor。不搬 `QuotaPolicy` CRD。
4. **MCP**：有需求再旁路 `-mcpAddr`，或自研；不把 AIGW 整仓嵌进 plane。

---

## 7. 目标切分

本仓继续做 **数据面执行层**。业务状态（租户开通、套餐、账单、门户）仍见 `docs/cloud-api-gap-improvements.md`。

```mermaid
flowchart LR
  client[Client]
  plane[xds-envoy-plane]
  envoy[Envoy]
  profile[画像 ext_proc / Lua]
  upstream[Upstreams]

  client --> envoy
  plane -->|"xDS + authz + RLS"| envoy
  envoy --> profile
  profile -->|"解析 / 选上游 / 写计量头"| upstream
  profile -->|"descriptor"| plane
```

- **本仓**：下发资源；机制按 listener 开关；计量维度可配；ext_authz 管调用方身份。
- **画像插件**：JSON-RPC 已有 Lua；LLM 用本仓薄 ext_proc（读 `model`、解析 `usage`），或多厂商时旁路 AIGW ext_proc 二进制。
- **业务 CP（可选）**：套餐、账单、门户。plane 只执行配额并吐用量事件。

不在本仓做：K8s CRD 控制器、客户门户、把 Jet 改成 AI 控制台、第一期 MCP 产品层、`import` / vendor AIGW `internal/`。

---

## 8. 落地顺序

按通用网关主线排，LLM 是其中一步，不是全部。

1. **机制可配做干净**  
   计量单位（请求 | 字节 | token）和 body 解析器按 listener/route 选择；去掉默认路径对 Infura/`eth_*` 的硬编码（保留为 RPC 画像）。

2. **补齐已有 TODO**  
   API Key / 套餐限流、authz 链（或通用资源）权限。这是通用网关完整性，不依赖 AI。

3. **LLM 画像（薄层）**  
   本仓 ext_proc：OpenAI 兼容入口、从 body 读 `model`、选 cluster；从 `usage`（含流式末帧）抽 token，接到 RLS/ALS。先透传。需要多厂商翻译时旁路 AIGW ext_proc，不要在 plane 里复刻 translator。

4. **上游凭证作为 cluster 属性**  
   API Key 注入 + SigV4。Azure / GCP WI 按实际上游再加。

5. **虚拟名映射 + 同 schema fallback**  
   复用 EDS `priority`。跨厂商翻译未就绪前，不宣传「OpenAI 挂了改打 Bedrock」。

6. **ALS 字段随计量走**  
   `model / provider / input_tokens / output_tokens / ttft_ms` 仅在 LLM 画像开启时写。需要时再导出 OTel，不必先上 OpenInference。

7. **后置**  
   MCP（可旁路 AIGW `-mcpAddr`）、InferencePool、Gateway API、prompt cache、自研 16 厂商翻译矩阵。

与 `docs/cloud-api-gap-improvements.md`：那份补云产品控制面（租户/套餐/账单）；本文定 **通用网关数据面** 和相对 AIGW 的借鉴范围。身份 JWT、跨租户写拒绝仍按那份做。

---

## 9. 非目标

- 基于本仓实现 / 替代 Envoy AI Gateway。
- 把 AIGW 当 Go SDK：`import internal/`、vendor translator、把整仓嵌进 plane。
- 把产品命名或默认语义改成 AI Gateway 或链网关。
- 为了对齐 AIGW 引入 Gateway API CRD。
- 第一期做全厂商翻译矩阵或 MCP。
- 用请求 QPS 冒充 token 配额。
- 把所有 AIGW 能力当成通用网关必选项。

---

## 10. 参考

- [Envoy AI Gateway 1.0 公告](https://aigateway.envoyproxy.io/blog/v1.0-release-announcement/)
- [Capabilities](https://aigateway.envoyproxy.io/docs/capabilities/)
- [Supported Providers](https://aigateway.envoyproxy.io/docs/capabilities/llm-integrations/supported-providers)
- [Supported Endpoints](https://aigateway.envoyproxy.io/docs/capabilities/llm-integrations/supported-endpoints)
- [MCP Gateway](https://aigateway.envoyproxy.io/docs/capabilities/mcp/)
- [Quota Policy](https://aigateway.envoyproxy.io/docs/capabilities/traffic/quota-policy/)
- [Provider Fallback](https://aigateway.envoyproxy.io/docs/capabilities/traffic/provider-fallback)
- [Data Plane / ExtProc](https://aigateway.envoyproxy.io/docs/concepts/architecture/data-plane)
- AIGW 源码：`cmd/extproc`、`internal/extproc`、`internal/translator`、`internal/mcpproxy`
- 本仓：`docs/cloud-api-gap-improvements.md`、`限流方案.md`
