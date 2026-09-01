package developer

import (
	"context"
	"errors"
	"time"

	"xds-envoy-plane/pkg/gox"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/pkg/utils"
)

// DemoGo 用 gox（errgroup / select / singleflight）复现 DemoPromise。
func DemoGo(c *request.Context) {
	ctx := c.Request.Context()

	// 同一调用方：跑一次，结果复用。不需要 Future / Promise。
	first, err := utils.Delayed("shared", 40*time.Millisecond)(ctx)

	if err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	again := first

	// 多个调用方等同一趟 in-flight：key 必须相同。
	// Flight.Do 看到 key 已在跑，就等那一次的结果，不会再开第二个 Delayed。
	// 若写成 "shared1" / "shared2"，是两次独立任务，Flight 不会合并。
	// 若已有相同 key 在跑，等待那一次的结果，不再开新任务。
	var flight gox.Flight[string]

	share := func(ctx context.Context) (string, error) {
		return flight.Do(ctx, "shared", utils.Delayed("shared", 40*time.Millisecond))
	}

	shared, err := gox.All(ctx, share, share)

	if err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	// All：两组任务都要成功；任一失败会取消其余（errgroup）。
	keeshStatus, err := gox.All(ctx, fetchJSONRPCHeight, fetchBeaconHead)

	if err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	// Map：对切片逐个并发调用，语义同 All。
	specs, err := listKeeshContracts()

	if err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	allContracts, err := gox.Map(ctx, specs, fetchContractDeploy)

	if err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	// Race：谁先返回用谁（成功或失败都算就绪）。
	raced, err := gox.Race(
		ctx,
		utils.Delayed("slow", 80*time.Millisecond),
		utils.Delayed("fast", 10*time.Millisecond),
	)

	if err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	c.OK(
		map[string]any{
			"newAwait":     first,
			"sharedAgain":  again,
			"singleflight": shared, // [shared, shared]，两次 Do 拿到同一趟结果
			"keeshStatus":  keeshStatus,
			"allContracts": allContracts,
			"race":         raced,
			"reject":       errors.New("demo reject").Error(),
		},
	)
}
