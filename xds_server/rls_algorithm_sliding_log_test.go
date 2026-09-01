package xds_server

import "testing"

func slPolicy(limit, windowMs int64) LimitPolicy {
	return LimitPolicy{Algorithm: AlgoSlidingWindowLog, Limit: limit, WindowMs: windowMs}
}

func TestSlidingLogL1OnlyUsesFullWindowTTL(t *testing.T) {
	describe(t, "滑动日志只开 L1：按整窗 WindowMs 过期，窗内连续扣 remaining")

	l := newSlidingLogLimiter()
	p := slPolicy(100, 1000)
	now := int64(10_000)

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 99)
	mustLocal(t, l.ConsumeLocal("k", p, now+500, 1), true, true, 98)
	mustLocal(t, l.ConsumeLocal("k", p, now+1001, 1), true, true, 99)
}

func TestSlidingLogL2DoesNotSpendRemaining(t *testing.T) {
	describe(t, "滑动日志开了 L2：允许不花本地 remaining，必须回源 Redis")

	l := newSlidingLogLimiter()
	p := slPolicy(100, 1000)
	p.EnableL2 = true
	now := int64(10_000)

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), false, false, 0)

	if _, _, err := l.ApplyRemote("k", p, now, []any{int64(1), int64(99)}); err != nil {
		t.Fatal(err)
	}

	mustLocal(t, l.ConsumeLocal("k", p, now+1, 1), false, false, 0)

	v, _ := l.localCache.Load("k")
	if v.(*slidingLogState).remaining != 99 {
		t.Fatalf("L2 allow must not spend remaining, got %d", v.(*slidingLogState).remaining)
	}
}

func TestSlidingLogConcurrentMiss(t *testing.T) {
	describe(t, "滑动日志并发 miss：共扣一只 remaining，不允许各开满窗")

	l := newSlidingLogLimiter()
	p := slPolicy(100, 1000)
	now := int64(10_000)

	allowed, denied, unhandled := consumeParallel(50, func() LocalResult {
		return l.ConsumeLocal("k", p, now, 1)
	})

	if unhandled != 0 || allowed != 50 || denied != 0 {
		t.Fatalf("allowed=%d denied=%d unhandled=%d", allowed, denied, unhandled)
	}

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 49)
}

func TestSlidingLogRequestedExceedsLimit(t *testing.T) {
	describe(t, "滑动日志：单次 requested 大于 Limit 直接拒绝")

	l := newSlidingLogLimiter()
	p := slPolicy(2, 1000)

	mustLocal(t, l.ConsumeLocal("k", p, 1, 3), true, false, 0)
}

func TestSlidingLogAlgorithm(t *testing.T) {
	describe(t, "滑动日志 Algorithm() 返回 sliding_window_log")

	if newSlidingLogLimiter().Algorithm() != AlgoSlidingWindowLog {
		t.Fatal("algorithm")
	}
}
