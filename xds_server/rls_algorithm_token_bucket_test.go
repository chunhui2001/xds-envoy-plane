package xds_server

import (
	"testing"
)

func tbPolicy(burst, rate int64) LimitPolicy {
	return LimitPolicy{Algorithm: AlgoTokenBucket, Burst: burst, RatePerSec: rate}
}

func TestTokenBucketL1AllowDenyRefill(t *testing.T) {
	describe(t, "令牌桶 L1：打空后拒绝，按时间差懒补再放行")

	l := newTokenBucketLimiter()
	p := tbPolicy(2, 10)
	now := int64(1_000_000)

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 1)
	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 0)
	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, false, 0)

	// 100ms * 10/s = 1 token
	mustLocal(t, l.ConsumeLocal("k", p, now+100, 1), true, true, 0)
}

func TestTokenBucketClockRollbackNoRefill(t *testing.T) {
	describe(t, "令牌桶：时钟回拨不补 token，避免配额被冲掉")

	l := newTokenBucketLimiter()
	p := tbPolicy(2, 1000)
	now := int64(1_000_000)

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 1)
	mustLocal(t, l.ConsumeLocal("k", p, now-50, 1), true, true, 0)
	mustLocal(t, l.ConsumeLocal("k", p, now-50, 1), true, false, 0)
}

func TestTokenBucketRequestedExceedsBurst(t *testing.T) {
	describe(t, "令牌桶：单次 requested 大于 Burst 直接拒绝")

	l := newTokenBucketLimiter()
	p := tbPolicy(2, 10)

	mustLocal(t, l.ConsumeLocal("k", p, 1, 3), true, false, 0)
}

func TestTokenBucketEnableL2MissGoesRemote(t *testing.T) {
	describe(t, "令牌桶开了 L2：本地 miss 不造满桶，交给 Redis")

	l := newTokenBucketLimiter()
	p := tbPolicy(10, 10)
	p.EnableL2 = true

	mustLocal(t, l.ConsumeLocal("k", p, 1, 1), false, false, 0)
}

func TestTokenBucketApplyRemoteFillsL1(t *testing.T) {
	describe(t, "令牌桶 ApplyRemote 用 Redis 剩余覆盖 L1，后续本地继续扣")

	l := newTokenBucketLimiter()
	p := tbPolicy(10, 10)
	p.EnableL2 = true
	now := int64(1_000)

	allowed, remaining, err := l.ApplyRemote("k", p, now, []any{int64(1), int64(7)})
	if err != nil || !allowed || remaining != 7 {
		t.Fatalf("apply: allowed=%t remaining=%d err=%v", allowed, remaining, err)
	}

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 6)
}

func TestTokenBucketConcurrentMiss(t *testing.T) {
	describe(t, "令牌桶并发 miss：占坑后共扣，不允许每人各领一满桶")

	l := newTokenBucketLimiter()
	p := tbPolicy(100, 0)
	now := int64(1_000_000)

	allowed, denied, unhandled := consumeParallel(50, func() LocalResult {
		return l.ConsumeLocal("k", p, now, 1)
	})

	if unhandled != 0 || allowed != 50 || denied != 0 {
		t.Fatalf("allowed=%d denied=%d unhandled=%d", allowed, denied, unhandled)
	}

	got := l.ConsumeLocal("k", p, now, 1)
	if !got.Handled || !got.Allowed || got.Remaining != 49 {
		t.Fatalf("after parallel: %+v want remaining=49", got)
	}
}

func TestTokenBucketSweepExpired(t *testing.T) {
	describe(t, "令牌桶 Sweep 清过期 L1 后，开 L2 的 miss 回源")

	l := newTokenBucketLimiter()
	p := tbPolicy(2, 10)
	now := int64(1_000)

	l.ConsumeLocal("k", p, now, 1)
	l.Sweep(now + tokenBucketTTL(p) + 1)

	p.EnableL2 = true
	mustLocal(t, l.ConsumeLocal("k", p, now+tokenBucketTTL(p)+1, 1), false, false, 0)
}

func TestTokenBucketAlgorithm(t *testing.T) {
	describe(t, "令牌桶 Algorithm() 返回 token_bucket")

	if newTokenBucketLimiter().Algorithm() != AlgoTokenBucket {
		t.Fatal("algorithm")
	}
}
