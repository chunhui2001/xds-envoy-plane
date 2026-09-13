package route

import "encoding/base64"

// Envoy 默认 DirectResponse body 上限 4096；/benchmark 含中文后 UTF-8 会超限，整份 RDS 被拒。
const maxDirectResponseBodySizeBytes = 128 * 1024 // 128kb

// HealthProbeCluster 是 bootstrap 里 health_check_cluster，指到本机 Health Server。
const HealthProbeCluster = "health_check_cluster"

var faviconIcoBytes1 = mustDecodeBase64(faviconIco1)
var faviconIcoBytes2 = mustDecodeBase64(faviconIco2)

func mustDecodeBase64(s string) []byte {
	b, err := base64.StdEncoding.DecodeString(s)

	if err != nil {
		panic("faviconIco: " + err.Error())
	}

	return b
}

const faviconIco1 = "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"

const faviconIco2 = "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"

const commandOperatorsHTML = `<!DOCTYPE html><html lang=zh><head><meta charset=UTF-8><title>Envoy Operators</title><style>body{font:13px monospace;background:#1e1e1e;color:#d4d4d4;padding:16px}h1{color:#569cd6}h2{color:#9cdcfe;margin-top:20px;border-left:3px solid #569cd6;padding-left:6px}table{border-collapse:collapse;width:100%;margin-bottom:12px}th{background:#2d2d2d;color:#9cdcfe;padding:6px 10px;text-align:left;border:1px solid #3c3c3c}td{padding:5px 10px;border:1px solid #3c3c3c}tr:nth-child(even)td{background:#252526}code{color:#4ec9b0}</style></head><body>
<h1>Envoy Command Operators</h1>
<h2>请求</h2><table><tr><th>变量</th><th>说明</th></tr>
<tr><td><code>%REQ(:METHOD)%</code></td><td>GET/POST</td></tr>
<tr><td><code>%REQ(:PATH)%</code></td><td>路径含query</td></tr>
<tr><td><code>%REQ(:AUTHORITY)%</code></td><td>Host header</td></tr>
<tr><td><code>%REQ(:SCHEME)%</code></td><td>http/https</td></tr>
<tr><td><code>%REQ(X-FORWARDED-FOR)%</code></td><td>客户端真实IP</td></tr>
<tr><td><code>%REQ(X-REQUEST-ID)%</code></td><td>追踪ID</td></tr>
<tr><td><code>%REQ(USER-AGENT)%</code></td><td>UA</td></tr>
<tr><td><code>%PROTOCOL%</code></td><td>HTTP/1.1 HTTP/2</td></tr>
<tr><td><code>%BYTES_RECEIVED%</code></td><td>请求体字节数</td></tr>
<tr><td><code>%REQUEST_DURATION%</code></td><td>收完请求体耗时ms</td></tr></table>
<h2>响应</h2><table><tr><th>变量</th><th>说明</th></tr>
<tr><td><code>%RESPONSE_CODE%</code></td><td>状态码200/502</td></tr>
<tr><td><code>%RESPONSE_CODE_DETAILS%</code></td><td>详情 via_upstream</td></tr>
<tr><td><code>%RESPONSE_FLAGS%</code></td><td>标志位 DO/NR/UH/UT</td></tr>
<tr><td><code>%BYTES_SENT%</code></td><td>响应体字节数</td></tr>
<tr><td><code>%RESP(X-ENVOY-UPSTREAM-SERVICE-TIME)%</code></td><td>上游耗时ms</td></tr>
<tr><td><code>%RESPONSE_DURATION%</code></td><td>首字节耗时ms</td></tr>
<tr><td><code>%RESPONSE_TX_DURATION%</code></td><td>发完响应耗时ms</td></tr></table>
<h2>上游</h2><table><tr><th>变量</th><th>说明</th></tr>
<tr><td><code>%UPSTREAM_HOST%</code></td><td>上游ip:port</td></tr>
<tr><td><code>%UPSTREAM_CLUSTER%</code></td><td>cluster名</td></tr>
<tr><td><code>%UPSTREAM_LOCAL_ADDRESS%</code></td><td>Envoy连上游本地地址</td></tr>
<tr><td><code>%UPSTREAM_TRANSPORT_FAILURE_REASON%</code></td><td>传输层失败原因</td></tr></table>
<h2>下游连接</h2><table><tr><th>变量</th><th>说明</th></tr>
<tr><td><code>%DOWNSTREAM_REMOTE_ADDRESS%</code></td><td>客户端ip:port</td></tr>
<tr><td><code>%DOWNSTREAM_REMOTE_ADDRESS_WITHOUT_PORT%</code></td><td>客户端纯IP</td></tr>
<tr><td><code>%DOWNSTREAM_LOCAL_ADDRESS%</code></td><td>Envoy监听地址</td></tr>
<tr><td><code>%DOWNSTREAM_TLS_SNI%</code></td><td>SNI域名</td></tr>
<tr><td><code>%CONNECTION_ID%</code></td><td>TCP连接ID</td></tr></table>
<h2>时间</h2><table><tr><th>变量</th><th>说明</th></tr>
<tr><td><code>%START_TIME(%Y-%m-%dT%H:%M:%S.%6fZ)%</code></td><td>自定义时间戳</td></tr>
<tr><td><code>%DURATION%</code></td><td>总耗时ms</td></tr></table>
<h2>路由/元数据</h2><table><tr><th>变量</th><th>说明</th></tr>
<tr><td><code>%ROUTE_NAME%</code></td><td>route名</td></tr>
<tr><td><code>%DYNAMIC_METADATA(ns:key)%</code></td><td>动态元数据</td></tr>
<tr><td><code>%GRPC_STATUS%</code></td><td>gRPC状态OK/UNAVAILABLE</td></tr></table>
<h2>Response Flags</h2><table><tr><th>Flag</th><th>说明</th></tr>
<tr><td><code>DO</code></td><td>RBAC拒绝</td></tr>
<tr><td><code>NR</code></td><td>无匹配路由</td></tr>
<tr><td><code>UH</code></td><td>上游无健康节点</td></tr>
<tr><td><code>UF</code></td><td>上游连接失败</td></tr>
<tr><td><code>UC</code></td><td>上游连接重置</td></tr>
<tr><td><code>UT</code></td><td>上游超时</td></tr>
<tr><td><code>UO</code></td><td>上游队列溢出</td></tr>
<tr><td><code>RL</code></td><td>限流（request_rate_limited）</td></tr>
<tr><td><code>RLSE</code></td><td>限流服务错误（rate_limiter_error：连不上/超时/gRPC失败）</td></tr>
<tr><td><code>UAEX</code></td><td>ext_authz拒绝</td></tr>
<tr><td><code>DC</code></td><td>客户端断开</td></tr>
<tr><td><code>NC</code></td><td>无cluster</td></tr></table>
</body></html>`

// 固定约 8KiB，便于 wrk/hey 计算吞吐；内容为 DirectResponse，不经过上游。
// const benchmarkHTMLTargetBytes = 8 * 1024

// var benchmarkHTML = padBenchmarkHTML(benchmarkHTMLSeed, benchmarkHTMLTargetBytes)

// func padBenchmarkHTML(seed string, n int) string {
// 	const open, close = "<!--", "-->"
// 	if len(seed) >= n {
// 		return seed
// 	}

// 	pad := n - len(seed) - len(open) - len(close)
// 	if pad < 0 {
// 		return seed
// 	}

// 	return seed + open + strings.Repeat("B", pad) + close
// }

const benchmarkHTMLSeed = `<!DOCTYPE html><html lang=zh><head><meta charset=UTF-8><title>Envoy Benchmark</title><style>body{font:13px/1.5 monospace;background:#1e1e1e;color:#d4d4d4;padding:16px;max-width:960px}h1{color:#569cd6}h2{color:#9cdcfe;margin-top:20px;border-left:3px solid #ce9178;padding-left:6px}p,li{color:#cccccc}table{border-collapse:collapse;width:100%;margin-bottom:12px}th{background:#2d2d2d;color:#9cdcfe;padding:6px 10px;text-align:left;border:1px solid #3c3c3c}td{padding:5px 10px;border:1px solid #3c3c3c}tr:nth-child(even)td{background:#252526}code{color:#4ec9b0}pre{background:#252526;border:1px solid #3c3c3c;padding:10px;overflow:auto;color:#dcdcaa}.note{color:#ce9178}</style></head><body>
<h1>Envoy DirectResponse Benchmark</h1>
<p>本页由 Envoy <code>DirectResponse</code> 返回，不转发上游。新建 listener 的占位路由会挂上 <code>/benchmark</code>，用来测控制面下发后的数据面吞吐与延迟。</p>
<p class=note><code>Cache-Control: no-store</code>，避免中间层缓存干扰压测数字。端口按实际 listener 替换，下面以 <code>19933</code> 为例。</p>
<h2>常用压测命令</h2>

<p>先确认 listener 已生效（<code>-sS</code> 静默但报错，<code>-v</code> 详细，<code>--http2-prior-knowledge</code> 明文 h2c，<code>--http1.0</code> HTTP/1.0，<code>--no-keepalive</code> 短连接）：</p>
<pre>curl -sS http://localhost:19933/info
curl --http2-prior-knowledge http://localhost:8080/ping -v # 验证 h2c
curl --http1.0 --no-keepalive http://127.0.0.1:19933/benchmark # 无 keep-alive，每次新建 TCP</pre>
nghttp -v http://127.0.0.1:19934</pre>

<p>hey 定时 + 限速（推荐起步；<code>-z</code> 持续时长，<code>-q</code> 每 worker 每秒 QPS 上限，<code>-c</code> 并发）：</p>
<pre>hey -z 30s -q 50 -c 50 http://localhost:19933/benchmark</pre>

<p>hey 只定并发、不限 QPS（<code>-z</code> 时长，<code>-n</code> 总请求数，<code>-c</code> 并发）：</p>
<pre>hey -z 30s -c 50 http://localhost:19933/benchmark
hey -n 100000 -c 128 http://localhost:19933/benchmark</pre>

<p>从低并发爬升，每次看 p99 与 CPU（<code>-z</code> 时长，<code>-c</code> 并发 32→256）：</p>
<pre>hey -z 30s -c 32  http://localhost:19933/benchmark
hey -z 30s -c 64  http://localhost:19933/benchmark
hey -z 30s -c 128 http://localhost:19933/benchmark
hey -z 30s -c 256 http://localhost:19933/benchmark</pre>

<p>wrk（<code>-t</code> 线程，<code>-c</code> 连接，<code>-d</code> 时长，<code>--latency</code> 打延迟分布）：</p>
<pre>wrk -t4 -c128 -d30s http://localhost:19933/benchmark
wrk -t4 -c128 -d30s --latency http://localhost:19933/benchmark</pre>

<p>autocannon（Node，<code>-c</code> 连接数，<code>-d</code> 秒，<code>-l</code> 打延迟分布，<code>-H Host=</code> 请求头）：</p>
<pre>$ npm i -g autocannon
autocannon -c 50 -d 30 http://localhost:19933/benchmark
autocannon -c 50 -d 30 -l http://localhost:19933/benchmark
autocannon -c 32 -d 30 http://localhost:19933/benchmark
autocannon -c 64 -d 30 http://localhost:19933/benchmark
autocannon -c 128 -d 30 http://localhost:19933/benchmark
autocannon -c 50 -d 30 -H Host=api.example.com http://127.0.0.1:34567/benchmark</pre>

<p>h2load（<code>-n</code> 总请求数，<code>-c</code> 客户端数，<code>--h1</code> 强制 HTTP/1.1，<code>--alpn-list</code> HTTPS ALPN；不写则 HTTPS 默认 h2）：</p>
<pre>h2load -n100000 -c64 --h1 https://localhost:19933/benchmark
h2load -n100000 -c64 --alpn-list=h2 https://localhost:19933/benchmark
h2load -n100000 -c64 https://localhost:19933/benchmark</pre>
<p>vegeta 恒定速率（<code>-rate</code> 每秒请求数，<code>-duration</code> 时长，<code>report</code> 汇总延迟/成功率）：</p>
<pre>echo 'GET http://localhost:19933/benchmark' | vegeta attack -rate=50 -duration=30s | vegeta report</pre>
<p>同机压测绑核（Linux <code>taskset -c</code> 指定 CPU 核，减少和 Envoy 抢核；后面 hey 参数同上）：</p>
<pre>taskset -c 4-7 hey -z 30s -q 50 -c 50 http://localhost:19933/benchmark</pre>
<h2>按域名 / HTTPS / HTTP 版本</h2>
<p>明文 HTTP，<code>-H Host:</code> 选 virtual host（端口按 listener 替换）：</p>
<pre>curl -sS -H "Host: api.example.com"  http://127.0.0.1:34567/info
curl -sS -H "Host: www.example.com"  http://127.0.0.1:34567/info
curl -sS -H "Host: blog.example.com" http://127.0.0.1:34567/info
curl -sS -H "Host: api.example.com"  http://127.0.0.1:34567/benchmark</pre>
<p>HTTPS（<code>-k</code> 跳过自签证书校验，<code>--resolve 域名:端口:IP</code> 不改 hosts 就走 SNI）：</p>
<pre>curl -k --resolve api.example.com:34567:127.0.0.1  https://api.example.com:34567/info
curl -k --resolve www.example.com:34567:127.0.0.1  https://www.example.com:34567/info
curl -k --resolve blog.example.com:34567:127.0.0.1 https://blog.example.com:34567/benchmark</pre>
<p>HTTP/1.0 短连接（<code>--http1.0</code> 协议，<code>--no-keepalive</code> 每次新建 TCP）：</p>
<pre>curl --http1.0 --no-keepalive http://127.0.0.1:19933/
curl --http1.0 --no-keepalive http://127.0.0.1:19933/benchmark</pre>
<p>强制 HTTP 版本（<code>--http1.1</code> / <code>--http2</code> / <code>--http2-prior-knowledge</code> 明文 h2c；<code>-v</code> 看 ALPN）：</p>
<pre>curl -k --http1.1 --resolve api.example.com:34567:127.0.0.1 https://api.example.com:34567/benchmark
curl -k --http2   --resolve api.example.com:34567:127.0.0.1 https://api.example.com:34567/benchmark
curl -sS --http1.1 -H "Host: api.example.com" http://127.0.0.1:34567/benchmark
curl -sS --http2-prior-knowledge -H "Host: api.example.com" http://127.0.0.1:34567/benchmark</pre>
<p>压测带域名（hey <code>-host</code> Host 头，wrk <code>-H</code> 自定义头，h2load <code>--h1</code> HTTP/1.1，不写则 HTTPS 默认 h2）：</p>
<pre>hey -z 30s -q 50 -c 50 -host api.example.com http://127.0.0.1:34567/benchmark
hey -z 30s -q 50 -c 50 -host api.example.com https://127.0.0.1:34567/benchmark
wrk -t4 -c128 -d30s -H "Host: api.example.com" http://127.0.0.1:34567/benchmark
h2load -n100000 -c64 --h1 https://api.example.com:34567/benchmark
h2load -n100000 -c64 https://api.example.com:34567/benchmark</pre>
<h2>看哪些指标</h2>
<table><tr><th>指标</th><th>含义</th><th>注意</th></tr>
<tr><td>QPS / RPS</td><td>每秒完成请求数</td><td>DirectResponse 反映 Envoy worker + 本机网卡，不是业务 QPS</td></tr>
<tr><td>延迟 p50 / p99</td><td>半数 / 长尾耗时</td><td>p99 飙升通常是连接排队或 CPU 打满</td></tr>
<tr><td>吞吐量</td><td>字节/秒</td><td>看 hey/wrk 的 Bytes/sec；本页为固定 HTML</td></tr>
<tr><td>错误率</td><td>非 2xx / 连接失败</td><td>应接近 0；飙升先查 fd / somaxconn</td></tr>
<tr><td>CPU / 协程</td><td>Envoy 与压测机占用</td><td>压测机本身不要先打满</td></tr></table>
<h2>建议步骤</h2>
<ol>
<li>先 <code>/info</code> 确认 listener 已生效，再打 <code>/benchmark</code>。</li>
<li>从低并发爬升（例如 32 → 64 → 128 → 256），每次看 p99 与 CPU。</li>
<li>对比 HTTP/1.1 与 HTTP/2：<code>curl --http1.1 / --http2</code>，以及 <code>h2load --h1</code> vs 默认 h2。</li>
<li>多域名用 <code>Host</code> 或 <code>--resolve</code> 打 SNI；HTTPS 自签加 <code>-k</code>。</li>
<li>同一机器压同一端口时，把 wrk/hey 绑到另一组 CPU，减少和 Envoy 抢核。</li>
<li>若要测真实上游，另建 cluster + route；本路径只测 Envoy 自身 DirectResponse。</li>
</ol>
<h2>常见坑</h2>
<table><tr><th>现象</th><th>可能原因</th></tr>
<tr><td>RPS 上不去，CPU 很低</td><td>文件描述符、端口耗尽，或压测线程太少</td></tr>
<tr><td>p99 很高、p50 正常</td><td>短连接握手、GC、或 accept 队列溢出</td></tr>
<tr><td>吞吐和 RPS 对不上</td><td>只算了响应体，没算 HTTP 头；或中间有压缩/代理</td></tr>
<tr><td>第二次明显更快</td><td>连接复用 / 页缓存；本页已禁用存储缓存</td></tr></table>
<h2>和另外两个占位路径</h2>
<table><tr><th>路径</th><th>用途</th></tr>
<tr><td><code>/CommandOperators</code></td><td>Envoy 访问日志变量速查</td></tr>
<tr><td><code>/get</code></td><td>回显当前请求的全部 header（Lua，非 DirectResponse body）</td></tr>
<tr><td><code>/info</code></td><td>存活探测，短文本</td></tr>
<tr><td><code>/benchmark</code></td><td>固定大小 HTML，压测 Envoy DirectResponse</td></tr>
<tr><td><code>/probe_hw</code></td><td>本机硬件探测文本（与 probe_hw.sh 相同，转到 health_check_cluster）</td></tr></table>
<p>目标：在控制面下发默认路由后，立刻有一个可重复、体量稳定的本地压测端点。</p>
</body></html>`

// luaGetHeadersScript 只作为 NewRoute0 /get 的 LuaPerRoute 源码。
// DirectResponse body 不能按请求展开 header；本脚本用 pairs(headers)+respond() 回显，
// 并带上 remote_address / peer_address / local_address。
// 需勾选 LuaInjectHeaderFilter；未匹配到本路由时 HCM 默认脚本是空的，不会 dump。
const luaGetHeadersScript = `
local function json_escape(s)
  s = tostring(s or "")
  s = string.gsub(s, "\\", "\\\\")
  s = string.gsub(s, "\"", "\\\"")
  s = string.gsub(s, "\b", "\\b")
  s = string.gsub(s, "\f", "\\f")
  s = string.gsub(s, "\n", "\\n")
  s = string.gsub(s, "\r", "\\r")
  s = string.gsub(s, "\t", "\\t")
  s = string.gsub(s, "%c", function(c)
    return string.format("\\u%04x", string.byte(c))
  end)
  return s
end

function envoy_on_request(request_handle)
  local map = {}
  local keys = {}

  for key, value in pairs(request_handle:headers()) do
    if map[key] ~= nil then
      map[key] = map[key] .. ", " .. value
    else
      map[key] = value
      keys[#keys + 1] = key
    end
  end

  table.sort(keys)

  local info = request_handle:streamInfo()
  -- remote: 逻辑客户端（受 xff_num_trusted_hops / use_remote_address 影响）
  -- peer: 物理 TCP 对端
  local remote = info:downstreamRemoteAddress() or ""
  local peer = info:downstreamDirectRemoteAddress() or ""
  local local_addr = info:downstreamLocalAddress() or ""

  local parts = {
    "{\n",
    string.format("  \"remote_address\": \"%s\",\n", json_escape(remote)),
    string.format("  \"peer_address\": \"%s\",\n", json_escape(peer)),
    string.format("  \"local_address\": \"%s\",\n", json_escape(local_addr)),
    "  \"headers\": {",
  }

  for i, key in ipairs(keys) do
    local comma = ","
    if i == #keys then
      comma = ""
    end
    if i == 1 then
      parts[#parts + 1] = "\n"
    end
    parts[#parts + 1] = string.format("    \"%s\": \"%s\"%s\n", json_escape(key), json_escape(map[key]), comma)
  end

  if #keys == 0 then
    parts[#parts + 1] = "}\n}\n"
  else
    parts[#parts + 1] = "  }\n}\n"
  end

  request_handle:respond(
    {
      [":status"] = "200",
      ["content-type"] = "application/json; charset=utf-8",
      ["cache-control"] = "no-store",
    },
    table.concat(parts)
  )
end

function envoy_on_response(response_handle)
end
`
