package xds_server

import (
	"context"
	"sync"

	"github.com/redis/go-redis/v9"
)

// Algorithm 选择具体限流实现。ShouldRateLimit 按 LimitPolicy.Algorithm 查 limiters。
// 后续加固定窗口：实现 Limiter，在 NewRLsServer 注册，resolvePolicy 里给对应 descriptor 赋值。
type Algorithm string

const (
	AlgoTokenBucket      Algorithm = "token_bucket"
	AlgoLeakyBucket      Algorithm = "leaky_bucket"
	AlgoFixedWindow      Algorithm = "fixed_window"
	AlgoSlidingWindow    Algorithm = "sliding_window"
	AlgoSlidingWindowLog Algorithm = "sliding_window_log"
	AlgoGCRA             Algorithm = "gcra"
	AlgoConcurrency      Algorithm = "concurrency"
)

// LocalResult 是 L1 判定结果。编排层只看 Handled / Allowed，不关心算法内部状态。
//
//	Handled=true  → L1 已判定，用 Allowed（true 放行，false 整单 OVER_LIMIT）
//	Handled=false → L1 不足或必须回源，走 Redis L2
//
// 令牌桶：未开 L2 时 cache miss 满桶放行；token 不够则本地 429。开了 L2 时 miss 回源。
// 窗口 / 并发：开了 L2 时 L1 只做拒绝缓存（remaining 不够才本地 429），允许一律回源，禁止本地花 remaining。
type LocalResult struct {
	Handled   bool
	Allowed   bool
	Remaining int64
}

func l1OnlyMissWindow(limit, requested int64) LocalResult {
	if requested > limit {
		return LocalResult{Handled: true, Allowed: false, Remaining: 0}
	}

	return LocalResult{Handled: true, Allowed: true, Remaining: limit - requested}
}

// l1OnlyWindowExpireAt 只开 L1 时按整窗过期，避免滑动窗口用 50–200ms 缓存 TTL 把限额重置掉。
func l1OnlyWindowExpireAt(p LimitPolicy, now int64) int64 {
	w := p.WindowMs
	if w < 1 {
		w = 1000
	}

	return now + w
}

// storeLocalFirst 在 miss 占坑。已有人写入则返回 true，调用方应再走一次 ConsumeLocal。
func storeLocalFirst(cache *sync.Map, key string, val any) (loaded bool) {
	_, loaded = cache.LoadOrStore(key, val)

	return loaded
}

// Limiter 一种限流算法（令牌桶、固定窗口…）。各自持有 L1 缓存与 Redis Lua。
type Limiter interface {
	Algorithm() Algorithm
	// Load 预热 Redis Lua，避免首次 EVAL 的加载开销。rdb 为 nil 时跳过。
	Load(ctx context.Context, rdb redis.UniversalClient)
	// ConsumeLocal 尝试 L1。见 LocalResult 语义。
	ConsumeLocal(key string, p LimitPolicy, now, requested int64) LocalResult
	// EnqueueRemote 把一次 Redis 判定挂进 pipeline，不在此处 Exec。
	EnqueueRemote(ctx context.Context, pipe redis.Pipeliner, key string, p LimitPolicy, now, requested int64) *redis.Cmd
	// ApplyRemote 解析 Lua 返回值并回填该算法自己的 L1。
	ApplyRemote(key string, p LimitPolicy, now int64, res any) (allowed bool, remaining int64, err error)
	// Sweep 清过期本地状态；由 RLsServer 统一按分钟调用。
	Sweep(now int64)
}
