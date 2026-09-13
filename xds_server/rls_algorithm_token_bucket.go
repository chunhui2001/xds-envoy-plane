package xds_server

import (
	"context"
	"fmt"
	"sync"

	"github.com/redis/go-redis/v9"
)

// 令牌桶
// tokenBucketScript：按时间差懒补 token，原子扣减。
// tokens = min(burst, tokens + floor(delta_ms * rate / 1000))
var tokenBucketScript = redis.NewScript(`
-- KEYS[1] = bucket key 				-- (例如: user:123:limit)
-- ARGV[1] = rate (tokens per second) 	-- 每秒产生多少 token
-- ARGV[2] = burst 						-- 桶最大容量
-- ARGV[3] = now (ms) 					-- 当前时间，毫秒
-- ARGV[4] = request tokens (usually 1) -- 本次请求需要多少 token，通常为 1
-- ARGV[5] = ttl (ms) 					-- key 过期时间，毫秒

local rate = tonumber(ARGV[1]) 			-- 每秒产生多少个 token
local burst = tonumber(ARGV[2]) 		-- 桶的最大容量
local now = tonumber(ARGV[3]) 			-- 当前时间（毫秒）
local requested = tonumber(ARGV[4]) 	-- 本次请求需要 token 数
local ttl = tonumber(ARGV[5]) 			-- key 过期时间

-- 从 Redis 读取当前桶状态
-- bucket[1] = tokens
-- bucket[2] = timestamp
local bucket = redis.call("HMGET", KEYS[1], "tokens", "timestamp")

local tokens = tonumber(bucket[1]) 		-- 当前桶里剩余多少 token
local timestamp = tonumber(bucket[2]) 	-- 上次更新时间

-- 如果桶不存在（第一次请求）
if tokens == nil then
	tokens = burst 						-- 初始时桶是满的
	timestamp = now 					-- 当前时间作为初始时间
end

-- 计算距离上次请求过去了多少时间（毫秒）
local delta = math.max(0, now - timestamp)

-- 每次请求时，不是定时补 token，而是“按时间差懒计算补 token”。
-- 根据时间差计算应该补充多少 token
-- delta(ms) * rate(token/s) / 1000 = 新增 token 数
-- floor 是避免小数 token
local refill = math.floor((delta * rate) / 1000)

-- 更新当前 token 数
-- 不能超过桶容量 burst
tokens = math.min(burst, tokens + refill)

-- 判断是否够 token
local allowed = tokens >= requested

-- 如果允许，就扣减 token
if allowed then
	tokens = tokens - requested
end

-- 更新 Redis 中的桶状态
redis.call("HMSET", KEYS[1],
	"tokens", tokens,
	"timestamp", now
)

-- 如果还没设置 TTL（PTTL < 0 表示没过期时间）
-- 设置一次过期时间，避免空桶永远占内存
if redis.call("PTTL", KEYS[1]) < 0 then
	redis.call("PEXPIRE", KEYS[1], ttl)
end

-- 返回结果：
-- 1/0 表示是否允许
-- tokens 表示当前剩余 token
return {allowed and 1 or 0, tokens}
`)

// tokenBucketLimiter 令牌桶实现。L1 自管 sync.Map，与其它算法缓存隔离。
type tokenBucketLimiter struct {
	localCache sync.Map // key -> *rlsBucket
}

type rlsBucket struct {
	mu         sync.Mutex // 同 key 并发扣 token
	tokens     int64
	lastRefill int64
	expireAt   int64 // UnixMilli
}

func newTokenBucketLimiter() *tokenBucketLimiter {
	return &tokenBucketLimiter{}
}

func (l *tokenBucketLimiter) Algorithm() Algorithm {
	return AlgoTokenBucket
}

func (l *tokenBucketLimiter) Load(ctx context.Context, rdb redis.UniversalClient) {
	if rdb == nil {
		return
	}

	tokenBucketScript.Load(ctx, rdb)
}

// tokenBucketTTL = clamp(2 * burst/rate, 1s, 10min)，毫秒。灌满一桶时间的两倍，避免空闲 key 常驻。
func tokenBucketTTL(p LimitPolicy) int64 {
	if p.RatePerSec <= 0 {
		return 60000 // fallback
	}

	// T = burst / rate
	seconds := float64(p.Burst) / float64(p.RatePerSec)

	// TTL = T * 2
	return min(
		max(int64(seconds*2*1000), 1000),
		10*60*1000,
	)
}

func (l *tokenBucketLimiter) ConsumeLocal(key string, p LimitPolicy, now, requested int64) LocalResult {
	if v, ok := l.localCache.Load(key); ok {
		b := v.(*rlsBucket)
		b.mu.Lock()

		if b.expireAt > now {
			delta := now - b.lastRefill

			if delta > 0 {
				// 懒补 token，与 Lua 同一公式（Go 用 float64 截断）
				refill := int64(float64(delta) * float64(p.RatePerSec) / 1000)
				b.tokens = min(p.Burst, b.tokens+refill)
				b.lastRefill = now
			}

			// 使用中续期，避免 TTL 到期被当成 miss 再满桶放行
			b.expireAt = now + tokenBucketTTL(p)

			if b.tokens < requested {
				remaining := b.tokens
				b.mu.Unlock()

				// 本地已空：直接拒绝。开了 L2 也不回源，避免 Redis miss 再领满桶。
				return LocalResult{Handled: true, Allowed: false, Remaining: remaining}
			}

			b.tokens -= requested
			remaining := b.tokens
			b.mu.Unlock()

			return LocalResult{Handled: true, Allowed: true, Remaining: remaining}
		}

		b.mu.Unlock()
		l.localCache.Delete(key)
	}

	// miss / 过期：未开 L2 时满桶减 requested 放行。开了 L2 则回源，不在本地当新满桶。
	if p.EnableL2 {
		return LocalResult{Handled: false}
	}

	if requested > p.Burst {
		return LocalResult{Handled: true, Allowed: false, Remaining: 0}
	}

	b := &rlsBucket{
		tokens:     p.Burst - requested,
		lastRefill: now,
		expireAt:   now + tokenBucketTTL(p),
	}

	if storeLocalFirst(&l.localCache, key, b) {
		return l.ConsumeLocal(key, p, now, requested)
	}

	return LocalResult{Handled: true, Allowed: true, Remaining: b.tokens}
}

func (l *tokenBucketLimiter) EnqueueRemote(
	ctx context.Context,
	pipe redis.Pipeliner,
	key string,
	p LimitPolicy,
	now, requested int64,
) *redis.Cmd {
	return tokenBucketScript.Run(
		ctx,
		pipe,
		[]string{key},
		p.RatePerSec,
		p.Burst,
		now,
		requested,
		tokenBucketTTL(p),
	)
}

func (l *tokenBucketLimiter) ApplyRemote(key string, p LimitPolicy, now int64, res any) (bool, int64, error) {
	arr, ok := res.([]any)
	if !ok || len(arr) < 2 {
		return false, 0, fmt.Errorf("token bucket: unexpected redis result %T", res)
	}

	allowed := toInt64(arr[0]) == 1
	remaining := toInt64(arr[1])

	// 用 Redis 剩余 token 覆盖 L1，避免本地桶与 L2 长期偏离
	l.localCache.Store(key, &rlsBucket{
		tokens:     remaining,
		lastRefill: now,
		expireAt:   now + tokenBucketTTL(p),
	})

	return allowed, remaining, nil
}

// Sweep 删除 expireAt 已过的 L1 桶。
func (l *tokenBucketLimiter) Sweep(now int64) {
	l.localCache.Range(func(key, value any) bool {
		b := value.(*rlsBucket)

		b.mu.Lock()
		expired := b.expireAt <= now
		b.mu.Unlock()

		if expired {
			l.localCache.Delete(key)
		}

		return true
	})
}
