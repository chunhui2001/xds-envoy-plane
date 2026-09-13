package xds_server

import (
	"fmt"
	"hash/fnv"
	"strings"

	ratelimitv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/common/ratelimit/v3"

	"xds-envoy-plane/core/rlsconfig"
	"xds-envoy-plane/core/types"
)

var rlsShardCount int64 = 1 // 必须为 1：global descriptor 的 baseKey 不变，N>1 只会打中一片且配额被除 N

// LimitPolicy 一条 descriptor 解析后的配额与算法选择。
type LimitPolicy struct {
	Algorithm  Algorithm
	EnableL1   bool
	EnableL2   bool
	Skip       bool  // 该 scope（global/user）未启用
	RatePerSec int64 // 令牌/漏桶：每秒速率
	Burst      int64 // 令牌/漏桶：容量
	Limit      int64 // 窗口：窗口内次数
	WindowMs   int64 // 窗口：毫秒
	Scope      string
	LogKey     string
	RedisKey   string
}

func rlsBucketKey(domain string, d *ratelimitv3.RateLimitDescriptor) string {
	var b strings.Builder

	b.WriteString(domain)

	for _, e := range d.Entries {
		b.WriteString("'")
		b.WriteString(e.Key)
		b.WriteString(":")
		b.WriteString(e.Value)
	}

	return b.String()
}

// requestUserID 取 descriptor 中 user-id 条目（来自 ext_authz 写入的 x-user-id 头），
// 匿名请求没有该条目时返回 remote_address。
func requestUserID(ds []*ratelimitv3.RateLimitDescriptor) (userID, remoteIP string) {
	for _, d := range ds {
		for _, e := range d.Entries {
			switch e.Key {
			case "user-id":
				userID = e.Value
			case "remote_address":
				remoteIP = e.Value
			}
		}
	}

	return userID, remoteIP
}

// requestRouteInfo 从全局规则（generic_key=global）的 descriptor 中取当前路由的 tenant_id 和 cluster。
// 由 core/route ApplyRateLimits 写入；路由下发前的旧配置没有 tenant_id，返回空串。
func requestRouteInfo(ds []*ratelimitv3.RateLimitDescriptor) (tenantID, clusterName string) {
	for _, d := range ds {
		if classifyDescriptor(d) != "global" {
			continue
		}

		for _, e := range d.Entries {
			switch e.Key {
			case "tenant_id":
				tenantID = e.Value
			case "cluster":
				clusterName = e.Value
			}
		}
	}

	return tenantID, clusterName
}

func hashShard(key string, n int64) int64 {
	if n <= 0 {
		n = 1
	}

	h := fnv.New64a()
	h.Write([]byte(key))

	return int64(h.Sum64() % uint64(n))
}

func shortHash(s string) string {
	h := fnv.New64a()
	h.Write([]byte(s))

	return fmt.Sprintf("%x", h.Sum64())
}

func classifyDescriptor(d *ratelimitv3.RateLimitDescriptor) string {
	for _, e := range d.Entries {
		if e.Key == "generic_key" && e.Value == "global" {
			return "global"
		}
	}

	return "user"
}

func algorithmOf(cfg types.RlsAlgorithm) Algorithm {
	switch cfg.Algorithm {
	case types.RlsAlgoLeakyBucket:
		return AlgoLeakyBucket
	case types.RlsAlgoFixedWindow:
		return AlgoFixedWindow
	case types.RlsAlgoSlidingWindow:
		return AlgoSlidingWindow
	case types.RlsAlgoSlidingWindowLog:
		return AlgoSlidingWindowLog
	case types.RlsAlgoGCRA:
		return AlgoGCRA
	case types.RlsAlgoConcurrency:
		return AlgoConcurrency
	default:
		return AlgoTokenBucket
	}
}

func applyQuota(p *LimitPolicy, q types.RlsQuota, n, shard int64) {
	p.RatePerSec = q.RatePerSec
	p.Burst = q.Burst
	p.Limit = q.Limit
	p.WindowMs = q.WindowSec * 1000

	if p.WindowMs <= 0 {
		p.WindowMs = 1000
	}

	if n <= 1 {
		return
	}

	p.RatePerSec = q.RatePerSec / n
	p.Burst = q.Burst / n
	p.Limit = q.Limit / n

	if shard == 0 {
		p.RatePerSec += q.RatePerSec % n
		p.Burst += q.Burst % n
		p.Limit += q.Limit % n
	}
}

// resolvePolicy 把 Envoy 发来的一条 descriptor 解析成限流策略：算法、启用的层（L1 / L2）、配额和桶 key。
// domain 即 listener 名，用于读取该 listener 的限流配置（Redis __rls_cfg:<listener>，进程内缓存 5s）。
// userQuota / hasUserQuota 为当前用户的专属配额；仅作用于 user scope，未设置的字段回退到 listener 的 User 配额。
// 没有专属配额（含匿名请求）时使用 listener 的 User 配额。
func resolvePolicy(domain string, d *ratelimitv3.RateLimitDescriptor, userQuota types.RlsQuota, hasUserQuota bool) LimitPolicy {
	cfg := rlsconfig.Load(domain)
	algo := algorithmOf(cfg)
	// generic_key=global 为全局限流（路由规则 1），其余（匿名 / 登录用户 / 套餐 / rpc method）都按 user 处理
	scope := classifyDescriptor(d)
	// 桶 key 包含 descriptor 全部条目，因此不同 IP / user-id / method 各自一个桶
	baseKey := rlsBucketKey(domain, d)
	quota := cfg.User
	enabled := cfg.EnableUser

	if hasUserQuota {
		quota = userQuota.WithDefaults(cfg.User)
	}

	// global 覆盖上面的 user 配额，专属配额对全局限流不生效
	if scope == "global" {
		quota = cfg.Global
		enabled = cfg.EnableGlobal
	}

	n := rlsShardCount

	if n <= 0 {
		n = 1
	}

	// 仅 global 参与分片（当前 n=1，等价于不分片）；user 桶固定后缀 "u"
	shard := int64(0)
	suffix := "u"

	if scope == "global" {
		shard = hashShard(baseKey, n)
		suffix = fmt.Sprintf("g:%d", shard)
	}

	// LogKey 保留原始 baseKey 便于排查；RedisKey 用哈希缩短长度。
	// 花括号为 Redis Cluster hash tag，保证 Lua 脚本涉及的 key 落在同一 slot。
	p := LimitPolicy{
		Algorithm: algo,
		EnableL1:  cfg.EnableL1,
		EnableL2:  cfg.EnableL2,
		Skip:      !enabled,
		Scope:     scope,
		LogKey:    fmt.Sprintf("__rls:{%s:%s:%s}", string(algo), baseKey, suffix),
		RedisKey:  fmt.Sprintf("__rls:{%s:%s:%s}", string(algo), shortHash(baseKey), suffix),
	}

	// global 按分片数均分配额；user 每个桶拿完整配额
	if scope == "global" {
		applyQuota(&p, quota, n, shard)
	} else {
		applyQuota(&p, quota, 1, 0)
	}

	return p
}
