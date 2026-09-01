package xds_server

import "testing"

func swPolicy(limit, windowMs int64) LimitPolicy {
	return LimitPolicy{Algorithm: AlgoSlidingWindow, Limit: limit, WindowMs: windowMs}
}

func TestSlidingWindowL1OnlyUsesFullWindowTTL(t *testing.T) {
	describe(t, "滑动窗口只开 L1：按整窗 WindowMs 过期，不能 200ms 就重置限额")

	l := newSlidingWindowLimiter()
	p := swPolicy(100, 1000)
	now := int64(10_000)

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 99)
	mustLocal(t, l.ConsumeLocal("k", p, now+150, 1), true, true, 98)

	// 旧实现 50–200ms 就重置；整窗内必须继续扣 remaining
	mustLocal(t, l.ConsumeLocal("k", p, now+500, 1), true, true, 97)
	mustLocal(t, l.ConsumeLocal("k", p, now+1001, 1), true, true, 99)
}

func TestSlidingWindowL2DoesNotSpendRemaining(t *testing.T) {
	describe(t, "滑动窗口开了 L2：允许不花本地 remaining，必须回源 Redis")

	l := newSlidingWindowLimiter()
	p := swPolicy(100, 1000)
	p.EnableL2 = true
	now := int64(10_000)

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), false, false, 0)

	if _, _, err := l.ApplyRemote("k", p, now, []any{int64(1), int64(99)}); err != nil {
		t.Fatal(err)
	}

	mustLocal(t, l.ConsumeLocal("k", p, now+1, 1), false, false, 0)

	v, _ := l.localCache.Load("k")
	if v.(*slidingWindow).remaining != 99 {
		t.Fatalf("L2 allow must not spend remaining, got %d", v.(*slidingWindow).remaining)
	}
}

func TestSlidingWindowL2DenyCache(t *testing.T) {
	describe(t, "滑动窗口 L2 回填 remaining=0 后，L1 只做本地拒绝缓存")

	l := newSlidingWindowLimiter()
	p := swPolicy(100, 1000)
	p.EnableL2 = true
	now := int64(10_000)

	if _, _, err := l.ApplyRemote("k", p, now, []any{int64(0), int64(0)}); err != nil {
		t.Fatal(err)
	}

	mustLocal(t, l.ConsumeLocal("k", p, now+1, 1), true, false, 0)
}

func TestSlidingWindowConcurrentMiss(t *testing.T) {
	describe(t, "滑动窗口并发 miss：共扣一只 remaining，不允许各重置一满窗")

	l := newSlidingWindowLimiter()
	p := swPolicy(100, 1000)
	now := int64(10_000)

	allowed, denied, unhandled := consumeParallel(50, func() LocalResult {
		return l.ConsumeLocal("k", p, now, 1)
	})

	if unhandled != 0 || allowed != 50 || denied != 0 {
		t.Fatalf("allowed=%d denied=%d unhandled=%d", allowed, denied, unhandled)
	}

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 49)
}

func TestSlidingWindowAlgorithm(t *testing.T) {
	describe(t, "滑动窗口 Algorithm() 返回 sliding_window")

	if newSlidingWindowLimiter().Algorithm() != AlgoSlidingWindow {
		t.Fatal("algorithm")
	}
}
