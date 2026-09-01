package xds_server

import (
	"sync"
	"testing"
)

func describe(t *testing.T, msg string) {
	t.Helper()
	t.Log(msg)
}

func mustLocal(t *testing.T, got LocalResult, handled, allowed bool, remaining int64) {
	t.Helper()

	if got.Handled != handled || got.Allowed != allowed || got.Remaining != remaining {
		t.Fatalf("got %+v want handled=%t allowed=%t remaining=%d", got, handled, allowed, remaining)
	}
}

func consumeParallel(n int, fn func() LocalResult) (allowed, denied, unhandled int) {
	var mu sync.Mutex
	var wg sync.WaitGroup

	wg.Add(n)

	for range n {
		go func() {
			defer wg.Done()

			r := fn()

			mu.Lock()
			defer mu.Unlock()

			switch {
			case !r.Handled:
				unhandled++
			case r.Allowed:
				allowed++
			default:
				denied++
			}
		}()
	}

	wg.Wait()

	return allowed, denied, unhandled
}

func TestL1OnlyMissWindow(t *testing.T) {
	describe(t, "窗口类 L1 miss：未超限扣 1 并返回剩余，requested 大于 Limit 则拒绝")

	mustLocal(t, l1OnlyMissWindow(10, 1), true, true, 9)
	mustLocal(t, l1OnlyMissWindow(10, 10), true, true, 0)
	mustLocal(t, l1OnlyMissWindow(10, 11), true, false, 0)
}

func TestL1OnlyWindowExpireAt(t *testing.T) {
	describe(t, "只开 L1 时过期时间按整窗 WindowMs；未配置则回退 1 秒")

	if got := l1OnlyWindowExpireAt(LimitPolicy{WindowMs: 5000}, 1000); got != 6000 {
		t.Fatalf("expireAt=%d", got)
	}

	if got := l1OnlyWindowExpireAt(LimitPolicy{WindowMs: 0}, 1000); got != 2000 {
		t.Fatalf("fallback expireAt=%d", got)
	}
}
