package xds_server

import "testing"

func lbPolicy(burst, rate int64) LimitPolicy {
	return LimitPolicy{Algorithm: AlgoLeakyBucket, Burst: burst, RatePerSec: rate}
}

func TestLeakyBucketL1FillAndLeak(t *testing.T) {
	describe(t, "漏桶 L1：加满后拒绝，按时间差漏出再放行")

	l := newLeakyBucketLimiter()
	p := lbPolicy(2, 10)
	now := int64(1_000_000)

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 1)
	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 0)
	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, false, 0)

	mustLocal(t, l.ConsumeLocal("k", p, now+100, 1), true, true, 0)
}

func TestLeakyBucketRequestedExceedsBurst(t *testing.T) {
	describe(t, "漏桶：单次 requested 大于 Burst 直接拒绝")

	l := newLeakyBucketLimiter()
	p := lbPolicy(2, 10)

	mustLocal(t, l.ConsumeLocal("k", p, 1, 3), true, false, 0)
}

func TestLeakyBucketEnableL2MissGoesRemote(t *testing.T) {
	describe(t, "漏桶开了 L2：本地 miss 回源；requested 超 Burst 仍本地拒")

	l := newLeakyBucketLimiter()
	p := lbPolicy(10, 10)
	p.EnableL2 = true

	mustLocal(t, l.ConsumeLocal("k", p, 1, 1), false, false, 0)
	mustLocal(t, l.ConsumeLocal("k", p, 1, 11), true, false, 0)
}

func TestLeakyBucketApplyRemoteFillsL1(t *testing.T) {
	describe(t, "漏桶 ApplyRemote 用 Redis 水位覆盖 L1，后续本地继续加水")

	l := newLeakyBucketLimiter()
	p := lbPolicy(10, 10)
	now := int64(1_000)

	allowed, remaining, err := l.ApplyRemote("k", p, now, []any{int64(1), int64(8)})
	if err != nil || !allowed || remaining != 8 {
		t.Fatalf("apply: allowed=%t remaining=%d err=%v", allowed, remaining, err)
	}

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 7)
}

func TestLeakyBucketConcurrentMiss(t *testing.T) {
	describe(t, "漏桶并发 miss：占坑后共加水位，不允许每人各开一只空桶")

	l := newLeakyBucketLimiter()
	p := lbPolicy(100, 0)
	now := int64(1_000_000)

	allowed, denied, unhandled := consumeParallel(50, func() LocalResult {
		return l.ConsumeLocal("k", p, now, 1)
	})

	if unhandled != 0 || allowed != 50 || denied != 0 {
		t.Fatalf("allowed=%d denied=%d unhandled=%d", allowed, denied, unhandled)
	}

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 49)
}

func TestLeakyBucketAlgorithm(t *testing.T) {
	describe(t, "漏桶 Algorithm() 返回 leaky_bucket")

	if newLeakyBucketLimiter().Algorithm() != AlgoLeakyBucket {
		t.Fatal("algorithm")
	}
}
