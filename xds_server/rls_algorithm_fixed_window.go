package xds_server

import (
	"context"
	"fmt"
	"sync"

	"github.com/redis/go-redis/v9"
)

// 固定窗口
var fixedWindowScript = redis.NewScript(`
-- KEYS[1] = window key
-- ARGV[1] = limit
-- ARGV[2] = window_ms
-- ARGV[3] = requested

local limit = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local requested = tonumber(ARGV[3])

local n = redis.call("INCRBY", KEYS[1], requested)
if n == requested then
	redis.call("PEXPIRE", KEYS[1], window)
end

local allowed = n <= limit
return {allowed and 1 or 0, limit - n}
`)

type fixedWindowLimiter struct {
	localCache sync.Map
}

type fixedWindow struct {
	mu          sync.Mutex
	count       int64
	windowStart int64
	expireAt    int64
}

func newFixedWindowLimiter() *fixedWindowLimiter {
	return &fixedWindowLimiter{}
}

func (l *fixedWindowLimiter) Algorithm() Algorithm {
	return AlgoFixedWindow
}

func (l *fixedWindowLimiter) Load(ctx context.Context, rdb redis.UniversalClient) {
	if rdb == nil {
		return
	}

	fixedWindowScript.Load(ctx, rdb)
}

func windowStart(now, windowMs int64) int64 {
	if windowMs <= 0 {
		windowMs = 1000
	}

	return now - (now % windowMs)
}

func (l *fixedWindowLimiter) ConsumeLocal(key string, p LimitPolicy, now, requested int64) LocalResult {
	start := windowStart(now, p.WindowMs)

	if v, ok := l.localCache.Load(key); ok {
		w := v.(*fixedWindow)
		w.mu.Lock()

		if w.expireAt > now && w.windowStart == start {
			if w.count+requested > p.Limit {
				remaining := p.Limit - w.count
				w.mu.Unlock()

				return LocalResult{Handled: true, Allowed: false, Remaining: remaining}
			}

			if !p.EnableL2 {
				w.count += requested
				remaining := p.Limit - w.count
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
			created := &fixedWindow{
				count:       requested,
				windowStart: start,
				expireAt:    start + p.WindowMs,
			}

			if storeLocalFirst(&l.localCache, key, created) {
				return l.ConsumeLocal(key, p, now, requested)
			}
		}

		return local
	}

	return LocalResult{Handled: false}
}

func (l *fixedWindowLimiter) EnqueueRemote(
	ctx context.Context,
	pipe redis.Pipeliner,
	key string,
	p LimitPolicy,
	now, requested int64,
) *redis.Cmd {
	start := windowStart(now, p.WindowMs)
	redisKey := fmt.Sprintf("%s:%d", key, start)

	return fixedWindowScript.Run(ctx, pipe, []string{redisKey}, p.Limit, p.WindowMs, requested)
}

func (l *fixedWindowLimiter) ApplyRemote(key string, p LimitPolicy, now int64, res any) (bool, int64, error) {
	arr, ok := res.([]any)
	if !ok || len(arr) < 2 {
		return false, 0, fmt.Errorf("fixed window: unexpected redis result %T", res)
	}

	allowed := toInt64(arr[0]) == 1
	remaining := toInt64(arr[1])
	start := windowStart(now, p.WindowMs)
	count := p.Limit - remaining

	if count < 0 {
		count = 0
	}

	l.localCache.Store(key, &fixedWindow{
		count:       count,
		windowStart: start,
		expireAt:    start + p.WindowMs,
	})

	return allowed, remaining, nil
}

func (l *fixedWindowLimiter) Sweep(now int64) {
	l.localCache.Range(func(key, value any) bool {
		w := value.(*fixedWindow)

		w.mu.Lock()
		expired := w.expireAt <= now
		w.mu.Unlock()

		if expired {
			l.localCache.Delete(key)
		}

		return true
	})
}
