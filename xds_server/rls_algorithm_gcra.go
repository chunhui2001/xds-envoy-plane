package xds_server

import (
	"context"
	"fmt"
	"math"
	"sync"

	"github.com/redis/go-redis/v9"
)

// GCRA：只存 TAT。increment=1000/rate，delay=burst*increment。
var gcraScript = redis.NewScript(`
-- KEYS[1] = tat key
-- ARGV[1] = rate (per sec)
-- ARGV[2] = burst
-- ARGV[3] = now_ms
-- ARGV[4] = requested
-- ARGV[5] = ttl_ms

local rate = tonumber(ARGV[1])
local burst = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local requested = tonumber(ARGV[4])
local ttl = tonumber(ARGV[5])

if rate < 1 then
	rate = 1
end
if burst < 1 then
	burst = 1
end

local increment = 1000 / rate
local delay = burst * increment
local tat = tonumber(redis.call("GET", KEYS[1]))

if tat == nil then
	tat = now
end

local allowed = now >= (tat - delay)
if allowed then
	if now > tat then
		tat = now
	end
	tat = tat + increment * requested
	redis.call("SET", KEYS[1], tostring(tat))
	redis.call("PEXPIRE", KEYS[1], ttl)
end

local used = 0
if tat > now then
	used = math.ceil((tat - now) / increment - 1e-9)
end
local remaining = burst - used
if remaining < 0 then
	remaining = 0
end

return {allowed and 1 or 0, remaining, tostring(tat)}
`)

type gcraLimiter struct {
	localCache sync.Map
}

type gcraState struct {
	mu       sync.Mutex
	tat      float64
	expireAt int64
}

func newGCRALimiter() *gcraLimiter {
	return &gcraLimiter{}
}

func (l *gcraLimiter) Algorithm() Algorithm {
	return AlgoGCRA
}

func (l *gcraLimiter) Load(ctx context.Context, rdb redis.UniversalClient) {
	if rdb == nil {
		return
	}

	gcraScript.Load(ctx, rdb)
}

func gcraTTL(p LimitPolicy) int64 {
	return tokenBucketTTL(p)
}

func gcraParams(p LimitPolicy) (increment, delay float64) {
	rate := p.RatePerSec
	burst := p.Burst

	if rate < 1 {
		rate = 1
	}
	if burst < 1 {
		burst = 1
	}

	increment = 1000 / float64(rate)
	delay = float64(burst) * increment

	return increment, delay
}

func gcraRemaining(now int64, tat, increment float64, burst int64) int64 {
	used := 0.0

	if tat > float64(now) {
		used = math.Ceil((tat-float64(now))/increment - 1e-9)
	}

	remaining := burst - int64(used)
	if remaining < 0 {
		return 0
	}

	return remaining
}

func (l *gcraLimiter) ConsumeLocal(key string, p LimitPolicy, now, requested int64) LocalResult {
	if v, ok := l.localCache.Load(key); ok {
		s := v.(*gcraState)
		s.mu.Lock()

		if s.expireAt > now {
			increment, delay := gcraParams(p)
			tat := s.tat
			allowed := float64(now) >= tat-delay

			if !allowed {
				s.mu.Unlock()

				return LocalResult{Handled: true, Allowed: false, Remaining: 0}
			}

			if float64(now) > tat {
				tat = float64(now)
			}

			tat += increment * float64(requested)
			s.tat = tat
			s.expireAt = now + gcraTTL(p)
			remaining := gcraRemaining(now, tat, increment, p.Burst)

			s.mu.Unlock()

			return LocalResult{Handled: true, Allowed: true, Remaining: remaining}
		}

		s.mu.Unlock()
		l.localCache.Delete(key)
	}

	if p.EnableL2 {
		return LocalResult{Handled: false}
	}

	if requested > p.Burst && p.Burst >= 1 {
		return LocalResult{Handled: true, Allowed: false, Remaining: 0}
	}

	increment, _ := gcraParams(p)
	tat := float64(now) + increment*float64(requested)
	created := &gcraState{
		tat:      tat,
		expireAt: now + gcraTTL(p),
	}

	if storeLocalFirst(&l.localCache, key, created) {
		return l.ConsumeLocal(key, p, now, requested)
	}

	return LocalResult{
		Handled:   true,
		Allowed:   true,
		Remaining: gcraRemaining(now, tat, increment, p.Burst),
	}
}

func (l *gcraLimiter) EnqueueRemote(
	ctx context.Context,
	pipe redis.Pipeliner,
	key string,
	p LimitPolicy,
	now, requested int64,
) *redis.Cmd {
	return gcraScript.Run(ctx, pipe, []string{key}, p.RatePerSec, p.Burst, now, requested, gcraTTL(p))
}

func (l *gcraLimiter) ApplyRemote(key string, p LimitPolicy, now int64, res any) (bool, int64, error) {
	arr, ok := res.([]any)
	if !ok || len(arr) < 2 {
		return false, 0, fmt.Errorf("gcra: unexpected redis result %T", res)
	}

	allowed := toInt64(arr[0]) == 1
	remaining := toInt64(arr[1])
	tat := float64(now)

	if len(arr) >= 3 {
		tat = toFloat64(arr[2])
	}

	l.localCache.Store(key, &gcraState{
		tat:      tat,
		expireAt: now + gcraTTL(p),
	})

	return allowed, remaining, nil
}

func (l *gcraLimiter) Sweep(now int64) {
	l.localCache.Range(func(key, value any) bool {
		s := value.(*gcraState)

		s.mu.Lock()
		expired := s.expireAt <= now
		s.mu.Unlock()

		if expired {
			l.localCache.Delete(key)
		}

		return true
	})
}
