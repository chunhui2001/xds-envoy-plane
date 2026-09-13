package xds_server

import (
	"context"
	"fmt"
	"sync"

	"github.com/redis/go-redis/v9"
)

// 并发租约：Limit 为最大在途，WindowMs 为每个请求占槽时长。
// RLS 没有请求结束回调，到期自动释放，偏保守。
var concurrencyScript = redis.NewScript(`
-- KEYS[1] = zset key
-- ARGV[1] = limit
-- ARGV[2] = hold_ms
-- ARGV[3] = now_ms
-- ARGV[4] = requested

local limit = tonumber(ARGV[1])
local hold = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local requested = tonumber(ARGV[4])

if hold < 1 then
	hold = 1000
end

redis.call("ZREMRANGEBYSCORE", KEYS[1], "-inf", now)
local n = redis.call("ZCARD", KEYS[1])
local allowed = (n + requested) <= limit

if allowed then
	local exp = now + hold
	for i = 1, requested do
		redis.call("ZADD", KEYS[1], exp, exp .. ":" .. (n + i) .. ":" .. math.random(1, 1000000000))
	end
	redis.call("PEXPIRE", KEYS[1], hold)
	n = n + requested
end

return {allowed and 1 or 0, limit - n}
`)

type concurrencyLimiter struct {
	localCache sync.Map
}

type concurrencyState struct {
	mu        sync.Mutex
	remaining int64
	expireAt  int64
}

func newConcurrencyLimiter() *concurrencyLimiter {
	return &concurrencyLimiter{}
}

func (l *concurrencyLimiter) Algorithm() Algorithm {
	return AlgoConcurrency
}

func (l *concurrencyLimiter) Load(ctx context.Context, rdb redis.UniversalClient) {
	if rdb == nil {
		return
	}

	concurrencyScript.Load(ctx, rdb)
}

func (l *concurrencyLimiter) ConsumeLocal(key string, p LimitPolicy, now, requested int64) LocalResult {
	if v, ok := l.localCache.Load(key); ok {
		s := v.(*concurrencyState)
		s.mu.Lock()

		if s.expireAt > now {
			if s.remaining < requested {
				remaining := s.remaining
				s.mu.Unlock()

				return LocalResult{Handled: true, Allowed: false, Remaining: remaining}
			}

			if !p.EnableL2 {
				s.remaining -= requested
				remaining := s.remaining
				s.mu.Unlock()

				return LocalResult{Handled: true, Allowed: true, Remaining: remaining}
			}

			s.mu.Unlock()

			return LocalResult{Handled: false}
		}

		s.mu.Unlock()
		l.localCache.Delete(key)
	}

	if !p.EnableL2 {
		local := l1OnlyMissWindow(p.Limit, requested)

		if local.Allowed {
			created := &concurrencyState{
				remaining: local.Remaining,
				expireAt:  l1OnlyWindowExpireAt(p, now),
			}

			if storeLocalFirst(&l.localCache, key, created) {
				return l.ConsumeLocal(key, p, now, requested)
			}
		}

		return local
	}

	return LocalResult{Handled: false}
}

func (l *concurrencyLimiter) EnqueueRemote(
	ctx context.Context,
	pipe redis.Pipeliner,
	key string,
	p LimitPolicy,
	now, requested int64,
) *redis.Cmd {
	return concurrencyScript.Run(ctx, pipe, []string{key}, p.Limit, p.WindowMs, now, requested)
}

func (l *concurrencyLimiter) ApplyRemote(key string, p LimitPolicy, now int64, res any) (bool, int64, error) {
	arr, ok := res.([]any)
	if !ok || len(arr) < 2 {
		return false, 0, fmt.Errorf("concurrency: unexpected redis result %T", res)
	}

	allowed := toInt64(arr[0]) == 1
	remaining := toInt64(arr[1])
	ttl := p.WindowMs / 10

	if ttl < 50 {
		ttl = 50
	}
	if ttl > 200 {
		ttl = 200
	}

	l.localCache.Store(key, &concurrencyState{
		remaining: remaining,
		expireAt:  now + ttl,
	})

	return allowed, remaining, nil
}

func (l *concurrencyLimiter) Sweep(now int64) {
	l.localCache.Range(func(key, value any) bool {
		s := value.(*concurrencyState)

		s.mu.Lock()
		expired := s.expireAt <= now
		s.mu.Unlock()

		if expired {
			l.localCache.Delete(key)
		}

		return true
	})
}
