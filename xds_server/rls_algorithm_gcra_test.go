package xds_server

import "testing"

func gcPolicy(burst, rate int64) LimitPolicy {
	return LimitPolicy{Algorithm: AlgoGCRA, Burst: burst, RatePerSec: rate}
}

func TestGCRARemainingAfterOne(t *testing.T) {
	describe(t, "GCRA remaining：扣 1 后应是 Burst-1，不能多扣成 Burst-2")

	// Global 10000/s · Burst 20000：扣 1 后应是 19999，不能再变成 19998。
	increment := 1000.0 / 10000
	now := int64(1_000_000)
	tat := float64(now) + increment
	got := gcraRemaining(now, tat, increment, 20000)

	if got != 19999 {
		t.Fatalf("global remaining after 1: got %d want 19999", got)
	}

	increment = 1000.0 / 100
	tat = float64(now) + increment
	got = gcraRemaining(now, tat, increment, 200)

	if got != 199 {
		t.Fatalf("user remaining after 1: got %d want 199", got)
	}
}

func TestGCRAL1BurstAndDeny(t *testing.T) {
	describe(t, "GCRA L1：同一毫秒允许到 burst+1，再来拒绝；过 increment 后再放行")

	l := newGCRALimiter()
	p := gcPolicy(2, 1000)
	now := int64(1_000_000)

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 1)
	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 0)

	// now >= TAT - delay：同一毫秒还能再过 1 次（burst+1），再来就拒
	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 0)
	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, false, 0)

	got := l.ConsumeLocal("k", p, now+1, 1)
	if !got.Handled || !got.Allowed {
		t.Fatalf("after 1ms: %+v", got)
	}
}

func TestGCRARequestedExceedsBurst(t *testing.T) {
	describe(t, "GCRA：单次 requested 大于 Burst 直接拒绝")

	l := newGCRALimiter()
	p := gcPolicy(2, 10)

	mustLocal(t, l.ConsumeLocal("k", p, 1, 3), true, false, 0)
}

func TestGCRAEnableL2MissGoesRemote(t *testing.T) {
	describe(t, "GCRA 开了 L2：本地 miss 不新建 TAT，交给 Redis")

	l := newGCRALimiter()
	p := gcPolicy(10, 10)
	p.EnableL2 = true

	mustLocal(t, l.ConsumeLocal("k", p, 1, 1), false, false, 0)
}

func TestGCRAApplyRemoteFillsL1(t *testing.T) {
	describe(t, "GCRA ApplyRemote 回填 TAT 后，后续本地继续推进")

	l := newGCRALimiter()
	p := gcPolicy(10, 10)
	now := int64(1_000)
	increment := 1000.0 / 10
	tat := float64(now) + increment

	allowed, remaining, err := l.ApplyRemote("k", p, now, []any{int64(1), int64(9), tat})
	if err != nil || !allowed || remaining != 9 {
		t.Fatalf("apply: allowed=%t remaining=%d err=%v", allowed, remaining, err)
	}

	mustLocal(t, l.ConsumeLocal("k", p, now, 1), true, true, 8)
}

func TestGCRAConcurrentMiss(t *testing.T) {
	describe(t, "GCRA 并发 miss：占坑后共推 TAT，不允许每人各开一只新 TAT")

	l := newGCRALimiter()
	p := gcPolicy(100, 100)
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

func TestGCRAAlgorithm(t *testing.T) {
	describe(t, "GCRA Algorithm() 返回 gcra")

	if newGCRALimiter().Algorithm() != AlgoGCRA {
		t.Fatal("algorithm")
	}
}
