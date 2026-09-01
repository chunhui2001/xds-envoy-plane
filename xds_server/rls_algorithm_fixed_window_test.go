package xds_server

import "testing"

func fwPolicy(limit, windowMs int64) LimitPolicy {
	return LimitPolicy{Algorithm: AlgoFixedWindow, Limit: limit, WindowMs: windowMs}
}

func TestFixedWindowL1CountsAndRolls(t *testing.T) {
	describe(t, "固定窗口 L1：窗内计数打满拒绝，跨窗重置")

	l := newFixedWindowLimiter()
	p := fwPolicy(2, 1000)
	now := int64(5_000)

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 1)
	mustLocal(t, l.ConsumeLocal("k", p, now+10, 1), true, true, 0)
	mustLocal(t, l.ConsumeLocal("k", p, now+20, 1), true, false, 0)

	// 下一窗
	mustLocal(t, l.ConsumeLocal("k", p, now+1000, 1), true, true, 1)
}

func TestFixedWindowL2DoesNotSpendLocal(t *testing.T) {
	describe(t, "固定窗口开了 L2：允许不增加本地 count，避免和 Redis 双扣")

	l := newFixedWindowLimiter()
	p := fwPolicy(100, 1000)
	p.EnableL2 = true
	now := int64(5_000)

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), false, false, 0)

	if _, _, err := l.ApplyRemote("k", p, now, []any{int64(1), int64(99)}); err != nil {
		t.Fatal(err)
	}

	mustLocal(t, l.ConsumeLocal("k", p, now+1, 1), false, false, 0)

	v, ok := l.localCache.Load("k")
	if !ok {
		t.Fatal("missing cache")
	}

	w := v.(*fixedWindow)
	if w.count != 1 {
		t.Fatalf("L2 allow must not increment local count, got %d", w.count)
	}
}

func TestFixedWindowConcurrentMiss(t *testing.T) {
	describe(t, "固定窗口并发 miss：共开一扇窗，计数累加而不是各记各的")

	l := newFixedWindowLimiter()
	p := fwPolicy(100, 1000)
	now := int64(5_000)

	allowed, denied, unhandled := consumeParallel(50, func() LocalResult {
		return l.ConsumeLocal("k", p, now, 1)
	})

	if unhandled != 0 || allowed != 50 || denied != 0 {
		t.Fatalf("allowed=%d denied=%d unhandled=%d", allowed, denied, unhandled)
	}

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 49)
}

func TestFixedWindowRequestedExceedsLimit(t *testing.T) {
	describe(t, "固定窗口：单次 requested 大于 Limit 直接拒绝")

	l := newFixedWindowLimiter()
	p := fwPolicy(2, 1000)

	mustLocal(t, l.ConsumeLocal("k", p, 1, 3), true, false, 0)
}

func TestWindowStart(t *testing.T) {
	describe(t, "固定窗口起点：now 对齐到 WindowMs 边界")

	if got := windowStart(5500, 1000); got != 5000 {
		t.Fatalf("start=%d", got)
	}
}

func TestFixedWindowAlgorithm(t *testing.T) {
	describe(t, "固定窗口 Algorithm() 返回 fixed_window")

	if newFixedWindowLimiter().Algorithm() != AlgoFixedWindow {
		t.Fatal("algorithm")
	}
}
