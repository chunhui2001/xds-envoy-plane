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

func resolvePolicy(domain string, d *ratelimitv3.RateLimitDescriptor) LimitPolicy {
	cfg := rlsconfig.Load(domain)
	algo := algorithmOf(cfg)
	scope := classifyDescriptor(d)
	baseKey := rlsBucketKey(domain, d)
	quota := cfg.User
	enabled := cfg.EnableUser

	if scope == "global" {
		quota = cfg.Global
		enabled = cfg.EnableGlobal
	}

	n := rlsShardCount

	if n <= 0 {
		n = 1
	}

	shard := int64(0)
	suffix := "u"

	if scope == "global" {
		shard = hashShard(baseKey, n)
		suffix = fmt.Sprintf("g:%d", shard)
	}

	p := LimitPolicy{
		Algorithm: algo,
		EnableL1:  cfg.EnableL1,
		EnableL2:  cfg.EnableL2,
		Skip:      !enabled,
		Scope:     scope,
		LogKey:    fmt.Sprintf("__rls:{%s:%s:%s}", string(algo), baseKey, suffix),
		RedisKey:  fmt.Sprintf("__rls:{%s:%s:%s}", string(algo), shortHash(baseKey), suffix),
	}

	if scope == "global" {
		applyQuota(&p, quota, n, shard)
	} else {
		applyQuota(&p, quota, 1, 0)
	}

	return p
}
