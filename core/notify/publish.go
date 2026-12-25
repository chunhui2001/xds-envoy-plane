package notify

import (
	"context"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/redix"
)

// PublishFn if set, is used instead of Redis (tests).
var PublishFn func(Event) bool

const streamMaxLen = 10000

func Publish(ev Event) bool {
	if PublishFn != nil {
		return PublishFn(ev)
	}

	return publishStream(ev)
}

func publishStream(ev Event) bool {
	redix.Ensure()
	if redix.Client == nil {
		logx.Infof("notify skip: redis disabled tenant=%s revision=%d op=%s", ev.TenantID, ev.Revision, ev.Op)

		return false
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	err := redix.Client.XAdd(ctx, &redis.XAddArgs{
		Stream: StreamName,
		MaxLen: streamMaxLen,
		Approx: true,
		Values: map[string]any{
			"revision":  strconv.FormatUint(ev.Revision, 10),
			"tenant_id": ev.TenantID,
			"op":        ev.Op,
			"name":      ev.Name,
			"origin":    ev.Origin,
			"ts":        strconv.FormatInt(ev.TS, 10),
		},
	}).Err()
	if err != nil {
		logx.Errorf("notify publish: tenant=%s revision=%d op=%s: %v", ev.TenantID, ev.Revision, ev.Op, err)

		return false
	}

	return true
}
