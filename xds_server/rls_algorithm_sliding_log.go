package xds_server

import (
	"context"
	"fmt"
	"sync"

	"github.com/redis/go-redis/v9"
)

// 滑动窗口日志：ZSET 存每个请求时间戳，只统计窗口内条数。
var slidingLogScript = redis.NewScript(`
-- KEYS[1] = zset key
-- ARGV[1] = limit
-- ARGV[2] = window_ms
-- ARGV[3] = now_ms
-- ARGV[4] = requested

local limit = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local requested = tonumber(ARGV[4])

redis.call("ZREMRANGEBYSCORE", KEYS[1], "-inf", now - window)
local n = redis.call("ZCARD", KEYS[1])
local allowed = (n + requested) <= limit

if allowed then
	for i = 1, requested do
		redis.call("ZADD", KEYS[1], now, now .. ":" .. (n + i) .. ":" .. math.random(1, 1000000000))
	end
	redis.call("PEXPIRE", KEYS[1], window)
	n = n + requested
end

return {allowed and 1 or 0, limit - n}
`)

type slidingLogLimiter struct {
	localCache sync.Map
}

type slidingLogState struct {
	mu        sync.Mutex
	remaining int64
	expireAt  int64
}

func newSlidingLogLimiter() *slidingLogLimiter {
	return &slidingLogLimiter{}
}

func (l *slidingLogLimiter) Algorithm() Algorithm {
	return AlgoSlidingWindowLog
}

func (l *slidingLogLimiter) Load(ctx context.Context, rdb redis.UniversalClient) {
	if rdb == nil {
		return
	}

	slidingLogScript.Load(ctx, rdb)
}

func (l *slidingLogLimiter) ConsumeLocal(key string, p LimitPolicy, now, requested int64) LocalResult {
	if v, ok := l.localCache.Load(key); ok {
		w := v.(*slidingLogState)
		w.mu.Lock()

		if w.expireAt > now {
			if w.remaining < requested {
				remaining := w.remaining
				w.mu.Unlock()

				return LocalResult{Handled: true, Allowed: false, Remaining: remaining}
			}

			if !p.EnableL2 {
				w.remaining -= requested
				remaining := w.remaining
				w.mu.Unlock()

				return LocalResult{Handled: true, Allowed: true, Remaining: remaining}
			}

			w.mu.Unlock()

			return LocalResult{Handled: false}
		}

		w.mu.Unlock()
		l.localCache.Delete(key)
	}

	if !p.EnableL2 {
		local := l1OnlyMissWindow(p.Limit, requested)

		if local.Allowed {
			created := &slidingLogState{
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

func (l *slidingLogLimiter) EnqueueRemote(
	ctx context.Context,
	pipe redis.Pipeliner,
	key string,
	p LimitPolicy,
	now, requested int64,
) *redis.Cmd {
	return slidingLogScript.Run(ctx, pipe, []string{key}, p.Limit, p.WindowMs, now, requested)
}

func (l *slidingLogLimiter) ApplyRemote(key string, p LimitPolicy, now int64, res any) (bool, int64, error) {
	arr, ok := res.([]any)
	if !ok || len(arr) < 2 {
		return false, 0, fmt.Errorf("sliding log: unexpected redis result %T", res)
	}

	allowed := toInt64(arr[0]) == 1
	remaining := toInt64(arr[1])

	l.localCache.Store(key, &slidingLogState{
		remaining: remaining,
		expireAt:  now + slidingL1TTL(p),
	})

	return allowed, remaining, nil
}

func (l *slidingLogLimiter) Sweep(now int64) {
	l.localCache.Range(func(key, value any) bool {
		w := value.(*slidingLogState)

		w.mu.Lock()
		expired := w.expireAt <= now
		w.mu.Unlock()

		if expired {
			l.localCache.Delete(key)
		}

		return true
	})
}
