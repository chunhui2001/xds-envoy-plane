package xds_server

import "testing"

func ccPolicy(limit, holdMs int64) LimitPolicy {
	return LimitPolicy{Algorithm: AlgoConcurrency, Limit: limit, WindowMs: holdMs}
}

func TestConcurrencyL1OnlyHoldAndRelease(t *testing.T) {
	describe(t, "并发限流只开 L1：占满后拒绝，租约到期整批释放")

	l := newConcurrencyLimiter()
	p := ccPolicy(2, 1000)
	now := int64(10_000)

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 1)
	mustLocal(t, l.ConsumeLocal("k", p, now+10, 1), true, true, 0)
	mustLocal(t, l.ConsumeLocal("k", p, now+20, 1), true, false, 0)

	mustLocal(t, l.ConsumeLocal("k", p, now+1001, 1), true, true, 1)
}

func TestConcurrencyL2DoesNotSpendRemaining(t *testing.T) {
	describe(t, "并发限流开了 L2：允许不花本地 remaining，每笔回源")

	l := newConcurrencyLimiter()
	p := ccPolicy(10, 1000)
	p.EnableL2 = true
	now := int64(10_000)

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), false, false, 0)

	if _, _, err := l.ApplyRemote("k", p, now, []any{int64(1), int64(9)}); err != nil {
		t.Fatal(err)
	}

	mustLocal(t, l.ConsumeLocal("k", p, now+1, 1), false, false, 0)

	v, _ := l.localCache.Load("k")
	if v.(*concurrencyState).remaining != 9 {
		t.Fatalf("L2 allow must not spend remaining, got %d", v.(*concurrencyState).remaining)
	}
}

func TestConcurrencyL2DenyCache(t *testing.T) {
	describe(t, "并发限流 L2 回填 remaining=0 后，L1 只做本地拒绝缓存")

	l := newConcurrencyLimiter()
	p := ccPolicy(10, 1000)
	p.EnableL2 = true
	now := int64(10_000)

	if _, _, err := l.ApplyRemote("k", p, now, []any{int64(0), int64(0)}); err != nil {
		t.Fatal(err)
	}

	mustLocal(t, l.ConsumeLocal("k", p, now+1, 1), true, false, 0)
}

func TestConcurrencyConcurrentMiss(t *testing.T) {
	describe(t, "并发限流并发 miss：共占槽位，不允许每人各领满额")

	l := newConcurrencyLimiter()
	p := ccPolicy(100, 1000)
	now := int64(10_000)

	allowed, denied, unhandled := consumeParallel(50, func() LocalResult {
		return l.ConsumeLocal("k", p, now, 1)
	})

	if unhandled != 0 || allowed != 50 || denied != 0 {
		t.Fatalf("allowed=%d denied=%d unhandled=%d", allowed, denied, unhandled)
	}

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 49)
}

func TestConcurrencyAlgorithm(t *testing.T) {
	describe(t, "并发限流 Algorithm() 返回 concurrency")

	if newConcurrencyLimiter().Algorithm() != AlgoConcurrency {
		t.Fatal("algorithm")
	}
}
