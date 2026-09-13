package xds_server

import (
	"context"
	"log"
	"time"

	"github.com/redis/go-redis/v9"

	rlsv3 "github.com/envoyproxy/go-control-plane/envoy/service/ratelimit/v3"

	"xds-envoy-plane/core/rlsconfig"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/redix"
)

// RLsServer 实现 Envoy Rate Limit Service gRPC。
// 本文件只做编排：按 descriptor 解析策略、分发给 Limiter、合并结果。
// 具体算法（令牌桶等）在各自文件里，limiters 按 Algorithm 查找。
type RLsServer struct {
	rlsv3.UnimplementedRateLimitServiceServer
	redis    redis.UniversalClient
	limiters map[Algorithm]Limiter
}

func NewRLsServer(port int) *RLsServer {
	if port == 0 {
		return nil
	}

	tb := newTokenBucketLimiter()
	lb := newLeakyBucketLimiter()
	fw := newFixedWindowLimiter()
	sw := newSlidingWindowLimiter()
	sl := newSlidingLogLimiter()
	gc := newGCRALimiter()
	cc := newConcurrencyLimiter()

	s := &RLsServer{
		redis: redix.Client,
		limiters: map[Algorithm]Limiter{
			AlgoTokenBucket:      tb,
			AlgoLeakyBucket:      lb,
			AlgoFixedWindow:      fw,
			AlgoSlidingWindow:    sw,
			AlgoSlidingWindowLog: sl,
			AlgoGCRA:             gc,
			AlgoConcurrency:      cc,
		},
	}

	if redix.Client != nil {
		ctx := context.Background()

		tb.Load(ctx, redix.Client)
		lb.Load(ctx, redix.Client)
		fw.Load(ctx, redix.Client)
		sw.Load(ctx, redix.Client)
		sl.Load(ctx, redix.Client)
		gc.Load(ctx, redix.Client)
		cc.Load(ctx, redix.Client)

		s.redis = redix.Client
		log.Printf("🖥️  sidecar RLS gRPC server listening on %d (redis=%s)", port, redix.ConnInfo)
	} else {
		log.Printf("🖥️  sidecar RLS gRPC server listening on %d (redis=off, L1-only)", port)
	}

	go s.sweepLoop()

	return s
}

// sweepLoop 每分钟让各算法清自己的过期 L1 key。
func (s *RLsServer) sweepLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		now := time.Now().UnixMilli()

		for _, lim := range s.limiters {
			lim.Sweep(now)
		}
	}
}

// ShouldRateLimit 对请求里每条 descriptor 独立判定；任一 OVER_LIMIT 即拒绝整单。
// 未知算法 / 未启用 Redis / pipeline 失败：fail-open（放行）。
func (s *RLsServer) ShouldRateLimit(
	ctx context.Context,
	req *rlsv3.RateLimitRequest,
) (*rlsv3.RateLimitResponse, error) {
	// logx.Infof("[RLS] ShouldRateLimit domain=%s descriptors=%d", req.GetDomain(), len(req.Descriptors))

	if len(req.Descriptors) == 0 {
		return &rlsv3.RateLimitResponse{
			OverallCode: rlsv3.RateLimitResponse_OK,
		}, nil
	}

	userID, _ := requestUserID(req.Descriptors)
	tenantID, clusterName := requestRouteInfo(req.Descriptors)
	userQuota, hasUserQuota := rlsconfig.LoadUserQuotaV2(tenantID, clusterName, userID)
	// logx.Infof("[RLS] domain=%s, tenantId=%s, cluster=%s, userId=%s, remoteIP=%s, descriptors=%d, userQuota=%t %+v", req.GetDomain(), tenantID, clusterName, userID, remoteIP, len(req.Descriptors), hasUserQuota, userQuota)

	now := time.Now().UnixMilli()
	var pipe redis.Pipeliner

	if redix.Client != nil {
		pipe = s.redis.Pipeline()
	}

	type pending struct {
		limiter Limiter
		cmd     *redis.Cmd
		policy  LimitPolicy
	}

	var remotes []pending

	for _, d := range req.Descriptors {
		policy := resolvePolicy(req.Domain, d, userQuota, hasUserQuota)

		if policy.Skip {
			// logx.Infof("[RLS] skip scope=%s key=`%s`", policy.Scope, policy.LogKey)

			continue
		}

		limiter, ok := s.limiters[policy.Algorithm]

		if !ok {
			logx.Errorf("rls: unknown algorithm %s", policy.Algorithm)

			continue // fail-open
		}

		// 无 Redis 时不能回源：关掉 L2，让令牌桶 miss 在本地满桶判定，否则会静默放行且不打 L1 日志。
		if redix.Client == nil {
			policy.EnableL2 = false
		}

		if policy.EnableL1 {
			local := limiter.ConsumeLocal(policy.RedisKey, policy, now, 1)

			if local.Handled {
				logRlsResult("L1", policy, local.Allowed, local.Remaining)

				if !local.Allowed {
					return overLimitResponse(), nil // L1 已判定超限
				}

				continue
			}
		}

		// L1 未开、或 L1 未判定（须回源）。无 Redis / 未开 L2：fail-open。
		if !policy.EnableL2 || redix.Client == nil {
			logx.Infof("[RLS] fail-open scope=%s L1=%t L2=%t redis=%t key=`%s`", policy.Scope, policy.EnableL1, policy.EnableL2, redix.Client != nil, policy.LogKey)

			continue
		}

		cmd := limiter.EnqueueRemote(ctx, pipe, policy.RedisKey, policy, now, 1)

		remotes = append(
			remotes,
			pending{
				limiter: limiter,
				cmd:     cmd,
				policy:  policy,
			},
		)
	}

	if len(remotes) > 0 {
		_, err := pipe.Exec(ctx)

		if err != nil {
			// ctx 已结束说明是 Envoy 先放弃（超时 / 下游断开），不是 Redis 故障
			if ctx.Err() != nil {
				// logx.Warnf("redis pipeline aborted by caller: %v", err)
			} else {
				logx.Errorf("redis pipeline error: %v", err)
			}

			// pipeline 失败：整单 fail-open
			return &rlsv3.RateLimitResponse{
				OverallCode: rlsv3.RateLimitResponse_OK,
			}, nil
		}

		for _, r := range remotes {
			res, err := r.cmd.Result()

			if err != nil {
				if ctx.Err() != nil {
					logx.Warnf("redis cmd aborted by caller: %v", err)
				} else {
					logx.Errorf("redis cmd error: %v", err)
				}

				continue // 单条失败：该 descriptor 放行
			}

			allowed, remaining, err := r.limiter.ApplyRemote(r.policy.RedisKey, r.policy, now, res)

			if err != nil {
				logx.Errorf("redis cmd error: %v", err)

				continue
			}

			logRlsResult("L2", r.policy, allowed, remaining)

			if !allowed {
				return overLimitResponse(), nil
			}
		}
	}

	return &rlsv3.RateLimitResponse{
		OverallCode: rlsv3.RateLimitResponse_OK,
	}, nil
}

func logRlsResult(layer string, p LimitPolicy, allowed bool, remaining int64) {
	if types.IsWindowAlgo(string(p.Algorithm)) {
		logx.Infof(
			"[RLS] %s Algorithm=%s, key=`%s`, policy=%s, allowed=%t, tokens=%d, Limit=%d/%dms",
			layer,
			p.Algorithm,
			p.LogKey,
			p.Scope,
			allowed,
			remaining,
			p.Limit,
			p.WindowMs,
		)

		return
	}

	logx.Infof(
		"[RLS] %s Algorithm=%s, key=`%s`, policy=%s, allowed=%t, tokens=%d, Burst=%d",
		layer,
		p.Algorithm,
		p.LogKey,
		p.Scope,
		allowed,
		remaining,
		p.Burst,
	)
}

func overLimitResponse() *rlsv3.RateLimitResponse {
	return &rlsv3.RateLimitResponse{
		OverallCode: rlsv3.RateLimitResponse_OVER_LIMIT,
		Statuses: []*rlsv3.RateLimitResponse_DescriptorStatus{
			{
				Code: rlsv3.RateLimitResponse_OVER_LIMIT,
			},
		},
	}
}
