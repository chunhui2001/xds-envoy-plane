// Package gox 把常见并发样板收成几个函数，对应 Promise.all / race / in-flight 去重。
//
// Go 惯用写法是 goroutine + channel、errgroup、context.Context，不是 Promise。
// 本包只去掉重复样板，不引入 Future / Then 链。演示见 developer.DemoGo。
//
// # 对应关系
//
//	Node.js / 概念              本包                    底层
//	-------------------------   ---------------------   ----------------------
//	Promise.all                 All / Map               errgroup.WithContext
//	Promise.race                Race                    select 多个 channel
//	in-flight Promise 去重      Flight.Do               x/sync/singleflight
//	Promise.catch               返回 (T, error)         不用封装
//	防抖 debounce               （不是本包）            等停手再跑最后一次
//	节流 throttle               （不是本包）            时间窗内最多一次
//	缓存 cache                  （不是本包）            结果留下，TTL 内复用
//
// # 多数时候不必用本包
//
// 同一调用方、函数可以阻塞时，直接写：
//
//	result, err := doWork(ctx)
//	if err != nil {
//	    return err
//	}
//
// 结果复用即可，不要包成 Future。需要并发或去重时再用 All / Map / Race / Flight。
//
// # All / Map
//
// All 并发跑一组相同类型的函数；Map 对切片逐个并发调用 fn。
// 全部成功才返回；任一失败会取消 ctx，其余任务若尊重 ctx 会停下。
// 这比 JS Promise.all 多一步 abort（JS 失败后其余任务仍会跑完）。
//
//	heights, err := gox.All(ctx, fetchJSONRPC, fetchBeacon)
//	rows, err := gox.Map(ctx, specs, fetchOne)
//
// 空列表返回空切片，不是错误。结果顺序与入参一致。
//
// # All / Map 实现原理
//
// All 是对 errgroup.WithContext 的薄封装，不把任务包成 Future。
//
//	All(ctx, fn0, fn1, …)
//	  → out := make([]T, n)              // 预先按索引占位
//	  → g, ctx := errgroup.WithContext   // 子 ctx，失败可取消
//	  → 每个 fn 一个 g.Go：
//	        v, err := fn(ctx)
//	        out[i] = v                   // 只写自己的下标，不用锁
//	  → g.Wait()                         // 等全部退出
//	  → 有 err 则丢掉 out；否则返回 out
//
// errgroup 失败路径：
//
//  1. 某个 fn 返回 error，该 Go 把 error 交给 Group。
//  2. WithContext 派生的 ctx 被 cancel。
//  3. 其余还在跑的 fn，若听 ctx（HTTP 带 ctx、select ctx.Done），会提前结束。
//  4. Wait 仍等到每一个 Go 返回，才把第一个 error 交给调用方。
//
// 所以 All 比 JS Promise.all 多一步 abort，但「收集结果」仍要等 goroutine 退干净。
// 空 fns 直接返回 []T{}，不开 Group。
//
// 无数据竞争：每个 goroutine 写 out[i]，i 互不重叠；Wait 之后主 goroutine 才读 out。
// Go 1.22+ 循环变量每轮独立，闭包捕获 i / fn 是安全的。
//
// Map 先把 items 收成 []func(ctx) (R, error)，再交给 All：
//
//	Map(ctx, items, fn)
//	  → fns[i] = func(ctx) { return fn(ctx, items[i]) }
//	  → return All(ctx, fns...)
//
// 语义、取消、顺序与 All 完全相同。空 items 同样走 All 的空路径。
//
// # Race
//
// 谁先返回（成功或失败）用谁。其余 goroutine 仍会跑完，不会被取消
// （与 JS Promise.race 相同；若要停其余任务，自己把 ctx 传进 fn 并在取到结果后 cancel）。
//
//	v, err := gox.Race(ctx, slow, fast)
//
// 没有函数时返回 ErrEmptyRace。ctx 取消时立即返回 ctx.Err()。
//
// # Race 实现原理
//
// Race 不走 errgroup，用「扇出 goroutine + 带缓冲 channel + select」。
//
//	Race(ctx, fn0, fn1, …)
//	  → ch := make(chan outcome, n)   // 缓冲 = 任务数，后来者发送不堵
//	  → 每个 fn 一个 go：
//	        ch <- outcome{fn(ctx)}
//	  → select {
//	        case r := <-ch:     谁先写进 ch 用谁（成功或失败都算就绪）
//	        case <-ctx.Done():  立刻返回 ctx.Err()
//	    }
//
// 为什么带缓冲：取走第一个结果后函数就返回了，其余 goroutine 还在跑。
// 缓冲为 n 时，它们发送不会堵在无人接收的 channel 上，不会泄漏 goroutine。
//
// 其余任务不会被取消（对齐 JS Promise.race）。select 取走一个值后不会
// cancel 传给 fn 的 ctx。若要停其余任务，调用方自己包一层 cancel，
// 取到结果后 cancel，并让每个 fn 听这个 ctx。
//
// ctx 取消只让 Race 返回。已经启动的 fn 仍会跑完并把结果丢进缓冲，随后被回收。
// 空 fns 返回 ErrEmptyRace，不开 goroutine。
//
// # Flight：in-flight 去重，不是防抖
//
// Flight.Do 只看「此刻有没有同一 key 在飞」：
//
//	t=0   A Do("block")  → 开始跑
//	t=10  B Do("block")  → 不新开，等 A
//	t=40  A、B 一起拿到结果
//	t=50  C Do("block")  → 上一趟已结束，C 再跑一次
//
// 两个调用方必须用同一个 key，才会合并。key 不同就是两次独立任务，
// 这时用 All 即可，不必上 Flight。
//
//	var flight gox.Flight[string]
//	share := func(ctx context.Context) (string, error) {
//	    return flight.Do(ctx, "block", fetchBlock) // key 相同
//	}
//	got, err := gox.All(ctx, share, share) // Delayed / RPC 只跑一次
//
// 和相近概念的区别：
//
//   - 防抖 debounce：连续触发先压住，停一段时间后只跑最后一次（搜索框）。
//   - 节流 throttle：一段时间窗内最多跑一次（滚动监听）。
//   - 缓存 cache：跑完把结果留下，TTL 内直接返回。
//   - Flight：进行中的请求合并。跑完就忘，不管间隔多久。
//
// ctx 取消时 Do 立即返回；后台 fn 是否停下取决于 fn 是否尊重 ctx。
// Flight 零值可用，不要拷贝已在使用的 Flight。
//
// # Flight 实现原理
//
// Flight 是对 golang.org/x/sync/singleflight.Group 的泛型薄封装。
// 内部一张 map[string]*call，一把 mutex 保护。
//
//	Flight.Do
//	  → group.DoChan(key, fn)     // 登记 / 复用这一趟
//	  → select {                  // 本包加上的：可被 ctx 取消
//	        case r := <-ch: 解包 (T, error)
//	        case <-ctx.Done(): 立刻返回，不打断后台 fn
//	    }
//
// DoChan 在锁里做分流：
//
//  1. map 里没有这个 key：新建 call，wg.Add(1)，放进 map，
//     另开 goroutine 跑 fn。当前调用方拿到一个带缓冲的 result channel。
//  2. map 里已有这个 key：dups++，把新 channel 挂到同一 call 上，
//     不跑 fn。后来者等的是同一趟。
//
// fn 返回后（仍在锁里）：
//
//  1. 把 (val, err) 发给这个 call 上所有 channel。
//  2. 若 map[key] 仍是这一趟，delete(key)。下一轮 Do 会重新执行。
//
// 所以 Flight 不存结果。map 只在「正在跑」时有条目，跑完就删，不是缓存。
//
// 为什么用 DoChan 而不是 Do：
//
//	Do 会 wg.Wait() 卡住调用方，无法 select ctx。
//	DoChan 返回 channel，才能在等待时响应取消。
//
// ctx 取消只让这一次 Do 返回。后台那一趟仍在跑，结果仍会发给还在等的人。
// 要让 fn 停下，必须让 fn 自己听 ctx（HTTP 请求带 ctx、select ctx.Done 等）。
// 后来者挂上的 channel 不会关闭；DoChan 的 channel 容量为 1，发送不会堵死。
//
// 类型：singleflight 的值是 any，Do 里断言成 T。同一 Flight[T] 不要混用别的类型。
// 不要拷贝正在用的 Flight：里面的 mutex / map 拷贝后会损坏。
//
// # 和 pkg/promise 的差异
//
//	promise.All     传入的 Promise 已经在跑，失败不取消其余（对齐 JS）
//	gox.All / Map   本包启动任务，失败取消 ctx（对齐 errgroup）
//	promise         把「已在跑的任务」当值传递
//	gox             调用时才启动，不把 Future 传来传去
package gox

import (
	"context"
	"errors"

	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"
)

// ErrEmptyRace 表示 Race 没有传入任何函数。
var ErrEmptyRace = errors.New("gox: Race with no functions")

// All 用 errgroup.WithContext 并发执行 fns。
// 每个任务写 out[自己的下标]，Wait 之后按入参顺序返回。
// 任一失败则取消派生 ctx，其余 fn 若尊重 ctx 会停下；Wait 仍等到全部退出。
// 空 fns 返回空切片。
func All[T any](ctx context.Context, fns ...func(context.Context) (T, error)) ([]T, error) {
	if len(fns) == 0 {
		return []T{}, nil
	}

	g, ctx := errgroup.WithContext(ctx)
	out := make([]T, len(fns))

	for i, fn := range fns {
		g.Go(
			func() error {
				v, err := fn(ctx)

				if err != nil {
					return err
				}

				out[i] = v

				return nil
			},
		)
	}

	if err := g.Wait(); err != nil {
		return nil, err
	}

	return out, nil
}

// Map 把 items 收成一组闭包后交给 All，语义、取消、顺序与 All 相同。
// 空 items 返回空切片。
func Map[T, R any](ctx context.Context, items []T, fn func(context.Context, T) (R, error)) ([]R, error) {
	fns := make([]func(context.Context) (R, error), len(items))

	for i, item := range items {
		fns[i] = func(ctx context.Context) (R, error) {
			return fn(ctx, item)
		}
	}

	return All(ctx, fns...)
}

// Race 为每个 fn 开 goroutine，结果写入容量为 n 的 channel，select 取第一个。
// 其余任务不会被取消；缓冲保证后来者发送不堵、goroutine 能退出。
// 没有 fns 时返回 ErrEmptyRace。ctx 取消时返回 ctx.Err()。
func Race[T any](ctx context.Context, fns ...func(context.Context) (T, error)) (T, error) {
	var zero T

	if len(fns) == 0 {
		return zero, ErrEmptyRace
	}

	type outcome struct {
		val T
		err error
	}

	ch := make(chan outcome, len(fns))

	for _, fn := range fns {
		go func() {
			v, err := fn(ctx)
			ch <- outcome{v, err}
		}()
	}

	select {
	case r := <-ch:
		return r.val, r.err
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}

// Flight 合并同一 key 的 in-flight 调用（singleflight）。
// 内部是 map[key]*call：首个 Do 开跑并登记，后来者挂到同一 call 上等结果；
// fn 返回后删掉 key，不保留结果。
// 不是防抖、节流或缓存。零值可用；不要拷贝正在使用的 Flight。
type Flight[T any] struct {
	group singleflight.Group
}

// Do 通过 singleflight.DoChan 登记 key，再用 select 等结果或 ctx 取消。
// 若已有相同 key 在跑，等待那一次的结果，不再开新任务。
// key 不同则各自执行，不会合并。
// ctx 取消时立即返回 ctx.Err()；后台 fn 是否停下取决于 fn 是否尊重 ctx。
func (f *Flight[T]) Do(ctx context.Context, key string, fn func(context.Context) (T, error)) (T, error) {
	ch := f.group.DoChan(key, func() (any, error) {
		return fn(ctx)
	})

	select {
	case r := <-ch:
		if r.Err != nil {
			var zero T

			return zero, r.Err
		}

		return r.Val.(T), nil
	case <-ctx.Done():
		var zero T

		return zero, ctx.Err()
	}
}
