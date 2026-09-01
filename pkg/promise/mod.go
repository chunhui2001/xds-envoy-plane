// Package promise 提供类似 Node.js Promise 的 Future 封装。
//
// Go 没有语言级 Promise / async-await。同一类「将来才会有结果」的需求，
// 惯用写法是 goroutine + channel、errgroup、context.Context。
//
// # 对应关系
//
//	Node.js              Go（惯用）
//	------------------   --------------------------------
//	Promise              goroutine + channel / (T, error)
//	async/await          同步风格代码，阻塞在 channel 上
//	Promise.then()       从 channel 取值，或再开 goroutine
//	Promise.all()        errgroup / WaitGroup + 结果切片
//	Promise.race()       select 多个 channel
//	Promise.catch()      返回 (T, error)
//
// # 为什么社区几乎不用 Promise
//
//  1. 错误模型不同。Go 是 (T, error)，不是 rejection。把 error 藏进 Promise
//     再 Then，往往比直接 if err != nil 更绕。
//  2. 没有语言级 await。没有 async/await，Then 链会变成回调地狱的 Go 版。
//  3. goroutine 已经很轻。不需要用 Promise 把异步「包装」成对象。
//  4. 取消和超时是一等公民。context.Context + select 比 Promise abort 更自然。
//  5. 调试和生命周期更清晰。channel 关闭、ctx 取消、谁在等谁，都比隐藏的
//     Future 状态机好查。
//
// 标准库和主流库走的是：
//
//   - errgroup.Group：一组任务，任一失败就取消其余（接近 Promise.all + abort）
//   - sync.WaitGroup：只等完成，不管结果
//   - chan T：单次结果或事件流
//   - x/sync/singleflight：同类请求合并（类似 in-flight Promise 去重）
//   - pkg/gox：把 errgroup / select / singleflight 收成 All、Map、Race、Flight
//
// # Go 里通常怎么用
//
// 多数时候函数可以阻塞，直接写同步风格即可：
//
//	result, err := doWork(ctx)
//	if err != nil {
//	    return err
//	}
//
// 需要并发、又要能取消时，用 goroutine + channel + select（对应 Promise.race）：
//
//	ch := make(chan result, 1)
//	go func() {
//	    v, err := fetch(ctx)
//	    ch <- result{v, err}
//	}()
//	select {
//	case r := <-ch:
//	    return r.v, r.err
//	case <-ctx.Done():
//	    return zero, ctx.Err()
//	}
//
// 一组任务全部完成、任一失败就取消其余（对应 Promise.all）：
//
//	g, ctx := errgroup.WithContext(ctx)
//	g.Go(func() error { var err error; a, err = fetchA(ctx); return err })
//	g.Go(func() error { var err error; b, err = fetchB(ctx); return err })
//	if err := g.Wait(); err != nil {
//	    return err
//	}
//
// 样板不想每次手写时，用 pkg/gox（演示见 developer.DemoGo）：
//
//	heights, err := gox.All(ctx, fetchA, fetchB)
//	rows, err := gox.Map(ctx, items, fetchOne)
//	v, err := gox.Race(ctx, slow, fast)
//
//	var flight gox.Flight[string]
//	v, err := flight.Do(ctx, "block", fetchBlock) // 同一 key 正在跑则合并
//
// Flight 是 in-flight 去重，不是防抖：只合并「此刻正在跑」的同一 key，
// 跑完就忘。防抖是等停手再跑最后一次；节流是时间窗内最多一次；
// 缓存是把结果留下按 TTL 复用。详见 gox 包文档。
//
// # 本包适用场景
//
// 只覆盖少数确实需要把「已经在跑的任务」当值传递的场景：
//
//   - 多个调用方等待同一个 in-flight 请求
//   - 和外部异步回调对接
//
// 对外只暴露 Await，不要做 Then / Catch / Finally 链。
// Go 没有微任务队列，链式 Promise 既不惯用，也容易泄漏 goroutine。
// 取消和超时用 context.Context + select，不要依赖 Promise abort。
package promise

import (
	"context"
	"errors"
	"fmt"

	"golang.org/x/sync/errgroup"
)

var ErrEmptyRace = errors.New("promise: Race with no promises")

// Promise 表示一个将来才会就绪的 (T, error)。
// 结果只写入一次；Done 关闭之后 val / err 只读。
type Promise[T any] struct {
	done chan struct{}
	val  T
	err  error
}

// New 在新 goroutine 中执行 fn，返回尚未就绪的 Promise。
// fn 内部应尊重 ctx（取消、超时），否则 Await 返回后后台任务仍会继续跑。
func New[T any](ctx context.Context, fn func(context.Context) (T, error)) *Promise[T] {
	p := &Promise[T]{done: make(chan struct{})}

	go func() {
		defer close(p.done)
		defer func() {
			if r := recover(); r != nil {
				p.err = fmt.Errorf("promise: panic: %v", r)
			}
		}()

		p.val, p.err = fn(ctx)
	}()

	return p
}

// Resolve 返回一个已经成功的 Promise。
func Resolve[T any](v T) *Promise[T] {
	p := &Promise[T]{done: make(chan struct{}), val: v}
	close(p.done)

	return p
}

// Reject 返回一个已经失败的 Promise。
func Reject[T any](err error) *Promise[T] {
	p := &Promise[T]{done: make(chan struct{}), err: err}
	close(p.done)

	return p
}

// Done 在结果就绪时关闭，可直接用于 select。
func (p *Promise[T]) Done() <-chan struct{} {
	return p.done
}

// Await 等待结果。ctx 取消时立即返回 ctx.Err()，后台 fn 是否停下取决于 fn 是否尊重 ctx。
func (p *Promise[T]) Await(ctx context.Context) (T, error) {
	select {
	case <-p.done:
		return p.val, p.err
	case <-ctx.Done():
		var zero T

		return zero, ctx.Err()
	}
}

// All 对应 Promise.all：全部成功才成功，任一失败则失败。
// 传入的 Promise 已经在跑，失败不会取消其余任务（与 JS 相同）。
func All[T any](ps ...*Promise[T]) *Promise[[]T] {
	if len(ps) == 0 {
		return Resolve([]T{})
	}

	return New(context.Background(), func(ctx context.Context) ([]T, error) {
		out := make([]T, len(ps))
		g, ctx := errgroup.WithContext(ctx)

		for i, p := range ps {
			g.Go(func() error {
				v, err := p.Await(ctx)
				if err != nil {
					return err
				}

				out[i] = v

				return nil
			})
		}

		if err := g.Wait(); err != nil {
			return nil, err
		}

		return out, nil
	})
}

// Race 对应 Promise.race：谁先就绪（成功或失败）用谁。
func Race[T any](ps ...*Promise[T]) *Promise[T] {
	if len(ps) == 0 {
		return Reject[T](ErrEmptyRace)
	}

	return New(context.Background(), func(ctx context.Context) (T, error) {
		type outcome struct {
			val T
			err error
		}

		ch := make(chan outcome, len(ps))

		for _, p := range ps {
			go func(p *Promise[T]) {
				v, err := p.Await(ctx)
				ch <- outcome{v, err}
			}(p)
		}

		select {
		case r := <-ch:
			return r.val, r.err
		case <-ctx.Done():
			var zero T

			return zero, ctx.Err()
		}
	})
}
