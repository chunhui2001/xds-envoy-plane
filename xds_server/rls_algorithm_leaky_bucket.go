package xds_server

import (
	"context"
	"fmt"
	"sync"

	"github.com/redis/go-redis/v9"
)

// 漏桶
// leakyBucketScript：水位按时间差漏出，请求加水；超过 burst 拒绝。
var leakyBucketScript = redis.NewScript(`
-- KEYS[1] = bucket key
-- ARGV[1] = leak rate (units per second)
-- ARGV[2] = burst (capacity)
-- ARGV[3] = now (ms)
-- ARGV[4] = requested
-- ARGV[5] = ttl (ms)

local rate = tonumber(ARGV[1])
local burst = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local requested = tonumber(ARGV[4])
local ttl = tonumber(ARGV[5])

local bucket = redis.call("HMGET", KEYS[1], "level", "timestamp")
local level = tonumber(bucket[1])
local timestamp = tonumber(bucket[2])

if level == nil then
	level = 0
	timestamp = now
end

local delta = math.max(0, now - timestamp)
local leaked = math.floor((delta * rate) / 1000)
level = math.max(0, level - leaked)

local allowed = (level + requested) <= burst
if allowed then
	level = level + requested
end

redis.call("HMSET", KEYS[1], "level", level, "timestamp", now)

if redis.call("PTTL", KEYS[1]) < 0 then
	redis.call("PEXPIRE", KEYS[1], ttl)
end

return {allowed and 1 or 0, burst - level}
`)

type leakyBucketLimiter struct {
	localCache sync.Map
}

type leakyBucket struct {
	mu       sync.Mutex
	level    int64
	lastLeak int64
	expireAt int64
}

func newLeakyBucketLimiter() *leakyBucketLimiter {
	return &leakyBucketLimiter{}
}

func (l *leakyBucketLimiter) Algorithm() Algorithm {
	return AlgoLeakyBucket
}

func (l *leakyBucketLimiter) Load(ctx context.Context, rdb redis.UniversalClient) {
	if rdb == nil {
		return
	}

	leakyBucketScript.Load(ctx, rdb)
}

func leakyBucketTTL(p LimitPolicy) int64 {
	if p.RatePerSec <= 0 {
		return 60000
	}

	seconds := float64(p.Burst) / float64(p.RatePerSec)

	return min(max(int64(seconds*2*1000), 1000), 10*60*1000)
}

func (l *leakyBucketLimiter) ConsumeLocal(key string, p LimitPolicy, now, requested int64) LocalResult {
	if v, ok := l.localCache.Load(key); ok {
		b := v.(*leakyBucket)
		b.mu.Lock()

		if b.expireAt > now {
			delta := now - b.lastLeak

			if delta > 0 {
				leaked := int64(float64(delta) * float64(p.RatePerSec) / 1000)
				b.level = max(int64(0), b.level-leaked)
				b.lastLeak = now
			}

			b.expireAt = now + leakyBucketTTL(p)

			if b.level+requested > p.Burst {
				remaining := p.Burst - b.level
				b.mu.Unlock()

				return LocalResult{Handled: true, Allowed: false, Remaining: remaining}
			}

			b.level += requested
			remaining := p.Burst - b.level
			b.mu.Unlock()

			return LocalResult{Handled: true, Allowed: true, Remaining: remaining}
		}

		b.mu.Unlock()
		l.localCache.Delete(key)
	}

	if requested > p.Burst {
		return LocalResult{Handled: true, Allowed: false, Remaining: 0}
	}

	if p.EnableL2 {
		return LocalResult{Handled: false}
	}

	b := &leakyBucket{
		level:    requested,
		lastLeak: now,
		expireAt: now + leakyBucketTTL(p),
	}

	if storeLocalFirst(&l.localCache, key, b) {
		return l.ConsumeLocal(key, p, now, requested)
	}

	return LocalResult{Handled: true, Allowed: true, Remaining: p.Burst - b.level}
}

func (l *leakyBucketLimiter) EnqueueRemote(
	ctx context.Context,
	pipe redis.Pipeliner,
	key string,
	p LimitPolicy,
	now, requested int64,
) *redis.Cmd {
	return leakyBucketScript.Run(ctx, pipe, []string{key}, p.RatePerSec, p.Burst, now, requested, leakyBucketTTL(p))
}

func (l *leakyBucketLimiter) ApplyRemote(key string, p LimitPolicy, now int64, res any) (bool, int64, error) {
	arr, ok := res.([]any)
	if !ok || len(arr) < 2 {
		return false, 0, fmt.Errorf("leaky bucket: unexpected redis result %T", res)
	}

	allowed := toInt64(arr[0]) == 1
	remaining := toInt64(arr[1])
	level := p.Burst - remaining

	if level < 0 {
		level = 0
	}

	l.localCache.Store(key, &leakyBucket{
		level:    level,
		lastLeak: now,
		expireAt: now + leakyBucketTTL(p),
	})

	return allowed, remaining, nil
}

func (l *leakyBucketLimiter) Sweep(now int64) {
	l.localCache.Range(func(key, value any) bool {
		b := value.(*leakyBucket)

		b.mu.Lock()
		expired := b.expireAt <= now
		b.mu.Unlock()

		if expired {
			l.localCache.Delete(key)
		}

		return true
	})
}
