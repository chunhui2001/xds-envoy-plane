package xds_server

import (
	"context"
	"fmt"
	"sync"

	"github.com/redis/go-redis/v9"
)

// 滑动窗口:
var slidingWindowScript = redis.NewScript(`
-- KEYS[1] = base key
-- ARGV[1] = limit
-- ARGV[2] = window_ms
-- ARGV[3] = now_ms
-- ARGV[4] = requested

local limit = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local requested = tonumber(ARGV[4])

local curr_id = math.floor(now / window)
local prev_id = curr_id - 1
local curr_key = KEYS[1] .. ":" .. curr_id
local prev_key = KEYS[1] .. ":" .. prev_id

local curr = tonumber(redis.call("GET", curr_key)) or 0
local prev = tonumber(redis.call("GET", prev_key)) or 0
local elapsed = now % window
local weight = (window - elapsed) / window
local estimate = curr + prev * weight

local allowed = (estimate + requested) <= limit
if allowed then
	curr = redis.call("INCRBY", curr_key, requested)
	redis.call("PEXPIRE", curr_key, window * 2)
	estimate = curr + prev * weight
end

return {allowed and 1 or 0, math.floor(limit - estimate)}
`)

type slidingWindowLimiter struct {
	localCache sync.Map
}

type slidingWindow struct {
	mu        sync.Mutex
	remaining int64
	expireAt  int64
}

func newSlidingWindowLimiter() *slidingWindowLimiter {
	return &slidingWindowLimiter{}
}

func (l *slidingWindowLimiter) Algorithm() Algorithm {
	return AlgoSlidingWindow
}

func (l *slidingWindowLimiter) Load(ctx context.Context, rdb redis.UniversalClient) {
	if rdb == nil {
		return
	}

	slidingWindowScript.Load(ctx, rdb)
}

// slidingL1TTL 仅用于 L2 回填后的本地拒绝缓存，不是 L1-only 的窗口长度。
func slidingL1TTL(p LimitPolicy) int64 {
	ttl := p.WindowMs / 10

	if ttl < 50 {
		ttl = 50
	}
	if ttl > 200 {
		ttl = 200
	}

	return ttl
}

func (l *slidingWindowLimiter) ConsumeLocal(key string, p LimitPolicy, now, requested int64) LocalResult {
	if v, ok := l.localCache.Load(key); ok {
		w := v.(*slidingWindow)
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
			created := &slidingWindow{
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

func (l *slidingWindowLimiter) EnqueueRemote(
	ctx context.Context,
	pipe redis.Pipeliner,
	key string,
	p LimitPolicy,
	now, requested int64,
) *redis.Cmd {
	return slidingWindowScript.Run(ctx, pipe, []string{key}, p.Limit, p.WindowMs, now, requested)
}

func (l *slidingWindowLimiter) ApplyRemote(key string, p LimitPolicy, now int64, res any) (bool, int64, error) {
	arr, ok := res.([]any)
	if !ok || len(arr) < 2 {
		return false, 0, fmt.Errorf("sliding window: unexpected redis result %T", res)
	}

	allowed := toInt64(arr[0]) == 1
	remaining := toInt64(arr[1])

	l.localCache.Store(
		key,
		&slidingWindow{
			remaining: remaining,
			expireAt:  now + slidingL1TTL(p),
		},
	)

	return allowed, remaining, nil
}

func (l *slidingWindowLimiter) Sweep(now int64) {
	l.localCache.Range(func(key, value any) bool {
		w := value.(*slidingWindow)

		w.mu.Lock()
		expired := w.expireAt <= now
		w.mu.Unlock()

		if expired {
			l.localCache.Delete(key)
		}

		return true
	})
}
