package xds_server

import (
	"context"
	"fmt"
	"hash/fnv"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	ratelimitv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/common/ratelimit/v3"
	rls "github.com/envoyproxy/go-control-plane/envoy/service/ratelimit/v3"

	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/redix"
	"xds-envoy-plane/pkg/utils"
)

func NewRLsServer(port int) *RLsServer {
	if redix.Client != nil {
		tokenBucketScript.Load(context.Background(), redix.Client)
	}

	log.Printf("🖥️  RateLimit server listening on %d", port)

	s := &RLsServer{
		redis: redix.Client,
	}

	// 定期清理过期 L1 key：
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()

		for range ticker.C {
			now := time.Now().UnixMilli()

			s.localCache.Range(func(key, value any) bool {
				b := value.(*RLsBucket)

				if b.expireAt <= now {
					s.localCache.Delete(key)
				}

				return true
			})
		}
	}()

	return s
}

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

var (
	globalPolicy = LimitPolicy{RatePerSec: 10000000, Burst: 2000000} // 🌍 全局限流, 长期平均 R(Rate) QPS, 瞬时最多 B(Burst) 个请求
	userPolicy   = LimitPolicy{RatePerSec: 10000000, Burst: 100000}  // 👤 用户限流
)

type RLsServer struct {
	rls.UnimplementedRateLimitServiceServer
	redis *redis.Client

	// L1 本地缓存: key -> RLsBucket
	localCache sync.Map
}

type LimitPolicy struct {
	RatePerSec int64
	Burst      int64
	Type_      string
	Key_       string
}

type RLsBucket struct {
	tokens     int64
	lastRefill int64

	expireAt int64 // UnixMilli
}

func (s *RLsServer) bucketKey(domain string, d *ratelimitv3.RateLimitDescriptor) string {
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

func (p *LimitPolicy) calcTTL() int64 {
	if p.RatePerSec <= 0 {
		return 60000 // fallback
	}

	// T = burst / rate
	seconds := float64(p.Burst) / float64(p.RatePerSec)

	// TTL = T * 2
	ttlMs := min(
		// 最小 1 秒
		max(int64(seconds*2*1000), 1000),
		// 最大 10 分钟（防止 key 长期占用）
		10*60*1000,
	)

	return ttlMs
}

func hashShard(key string, n int64) int64 {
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

// 获取 L1 缓存
func (s *RLsServer) getLocalBucket(key string, policy LimitPolicy, now int64) (*RLsBucket, bool) {
	v, ok := s.localCache.Load(key)

	if !ok {
		return nil, false
	}

	b := v.(*RLsBucket)

	if b.expireAt <= now {
		s.localCache.Delete(key)

		return nil, false
	}

	// 计算 refill
	delta := now - b.lastRefill

	if delta > 0 {
		refill := int64(float64(delta) * float64(policy.RatePerSec) / 1000)
		b.tokens = min(policy.Burst, b.tokens+refill)
		b.lastRefill = now
		s.localCache.Store(key, b)
	}

	if b.tokens <= 0 {
		return b, true // hit but no token
	}

	return b, true
}

// 消耗 L1 token
func (s *RLsServer) consumeLocalBucket(key string, policy LimitPolicy, now int64, requested int64) (bool, int64) {
	b, ok := s.getLocalBucket(key, policy, now)

	if !ok {
		b = &RLsBucket{
			tokens:     policy.Burst - requested,
			lastRefill: now,
			expireAt:   now + policy.calcTTL(),
		}
	} else {
		if b.tokens < requested {
			return false, 0
		}

		b.tokens -= requested
	}

	s.localCache.Store(key, b)

	return true, b.tokens
}

func (s *RLsServer) ShouldRateLimit(
	ctx context.Context,
	req *rls.RateLimitRequest,
) (*rls.RateLimitResponse, error) {
	if len(req.Descriptors) == 0 {
		return &rls.RateLimitResponse{
			OverallCode: rls.RateLimitResponse_OK,
		}, nil
	}

	shardCount := int64(1)
	now := time.Now().UnixMilli()
	var pipe redis.Pipeliner

	if redix.Client != nil {
		pipe = s.redis.Pipeline()
	}

	type result struct {
		key    string
		cmd    *redis.Cmd
		policy LimitPolicy
	}

	var results []result

	// 1️⃣ 构建 pipeline
	for _, d := range req.Descriptors {
		_key := ""
		_descriptor := classifyDescriptor(d)
		baseKey := s.bucketKey(req.Domain, d)

		var policy LimitPolicy

		switch _descriptor {
		case "global":
			shard := hashShard(baseKey, shardCount)
			basePolicy := globalPolicy

			perRate := basePolicy.RatePerSec / shardCount
			perBurst := basePolicy.Burst / shardCount

			if shard == 0 {
				perRate += basePolicy.RatePerSec % shardCount
				perBurst += basePolicy.Burst % shardCount
			}

			policy = LimitPolicy{
				RatePerSec: perRate,
				Burst:      perBurst,
				Type_:      _descriptor,
			}

			hash := shortHash(baseKey)
			policy.Key_ = fmt.Sprintf("__rls:{%s:g:%d}", baseKey, shard)
			_key = fmt.Sprintf("__rls:{%s:g:%d}", hash, shard)
		default:
			policy = userPolicy
			policy.Type_ = _descriptor

			hash := shortHash(baseKey)
			policy.Key_ = fmt.Sprintf("__rls:{%s:g:u}", baseKey)
			_key = fmt.Sprintf("__rls:{%s:g:u}", hash)
		}

		// ✅ 优先 L1
		if allowed, tokens := s.consumeLocalBucket(_key, policy, now, 1); allowed {
			// 1%
			// if utils.SampleLog(100) {
			logx.Infof(
				"[RLS] L1 key=`%s`, policy=%s, allowed=%t, tokens=%d, Burst=%d",
				policy.Key_,
				policy.Type_,
				allowed,
				tokens,
				policy.Burst,
			)
			// }

			continue // L1 命中，直接允许
		}

		if redix.Client == nil {
			// 未启用redis
			continue
		}

		cmd := tokenBucketScript.Run(
			ctx,
			pipe,
			[]string{_key},
			policy.RatePerSec,
			policy.Burst,
			now,
			1,
			policy.calcTTL(),
		)

		results = append(
			results, result{
				key:    _key,
				cmd:    cmd,
				policy: policy,
			},
		)
	}

	// 执行 Redis pipeline
	if len(results) > 0 {
		_, err := pipe.Exec(ctx)

		if err != nil {
			logx.Errorf("redis pipeline error: %v", err)

			// 🔥 Fail Open
			return &rls.RateLimitResponse{
				OverallCode: rls.RateLimitResponse_OK,
			}, nil
		}

		// 3️⃣ 检查结果
		for _, r := range results {
			res, err := r.cmd.Result()

			if err != nil {
				logx.Errorf("redis cmd error: %v", err)

				continue
			}

			// res 是 []interface{}，第一个是 allowed，第二个是剩余 tokens
			arr := res.([]any)
			allowed := toInt64(arr[0]) == 1
			remainingTokens := toInt64(arr[1])

			s.localCache.Store(r.key, &RLsBucket{
				tokens:     remainingTokens,
				lastRefill: now,
				expireAt:   now + r.policy.calcTTL(),
			})

			// 1%
			if utils.SampleLog(100) {
				logx.Infof(
					"[RLS] L2 key=`%s`, policy=%s, allowed=%t, tokens=%d, Burst=%d",
					r.policy.Key_,
					r.policy.Type_,
					allowed,
					remainingTokens,
					r.policy.Burst,
				)
			}

			if !allowed {
				return &rls.RateLimitResponse{
					OverallCode: rls.RateLimitResponse_OVER_LIMIT,
					Statuses: []*rls.RateLimitResponse_DescriptorStatus{
						{
							Code: rls.RateLimitResponse_OVER_LIMIT,
						},
					},
				}, nil
			}
		}
	}

	return &rls.RateLimitResponse{
		OverallCode: rls.RateLimitResponse_OK,
	}, nil
}

func toInt64(v any) int64 {
	switch val := v.(type) {
	case int:
		return int64(val)
	case int32:
		return int64(val)
	case int64:
		return val
	case uint:
		return int64(val)
	case uint32:
		return int64(val)
	case uint64:
		return int64(val)
	case float32:
		return int64(val)
	case float64:
		return int64(val)
	case string:
		// Redis 可能返回字符串形式的数字
		if n, err := strconv.ParseInt(val, 10, 64); err == nil {
			return n
		}

		return 0
	default:
		return 0
	}
}
