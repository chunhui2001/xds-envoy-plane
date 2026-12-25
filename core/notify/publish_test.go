package notify

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/redix"
)

func TestPublish_SkipWhenDisabled(t *testing.T) {
	origFn := PublishFn
	origClient := redix.Client
	origConf := conf.Conf
	t.Cleanup(func() {
		PublishFn = origFn
		redix.Client = origClient
		conf.Conf = origConf
	})
	PublishFn = nil
	redix.Client = nil
	conf.Conf = nil

	if Publish(Event{TenantID: "tenant-0", Revision: 1, Op: "noop"}) {
		t.Fatal("expected publish skip when redis client is nil")
	}
}

func TestPublish_XAddWhenRedisUp(t *testing.T) {
	setupNotifyRedis(t)

	before, err := redix.Client.XLen(context.Background(), StreamName).Result()
	if err != nil {
		t.Fatalf("XLEN: %v", err)
	}

	rev := uint64(time.Now().UnixNano())
	ok := Publish(Event{
		Revision: rev,
		TenantID: "tenant-0",
		Op:       "route.upsert",
		Name:     "i5_probe_route",
		Origin:   "plane-a",
		TS:       time.Now().Unix(),
	})
	if !ok {
		t.Fatal("expected XADD success")
	}

	after, err := redix.Client.XLen(context.Background(), StreamName).Result()
	if err != nil {
		t.Fatalf("XLEN: %v", err)
	}
	if after != before+1 {
		t.Fatalf("XLEN = %d, want %d", after, before+1)
	}

	msgs, err := redix.Client.XRevRangeN(context.Background(), StreamName, "+", "-", 1).Result()
	if err != nil || len(msgs) != 1 {
		t.Fatalf("XREVRANGE: %v n=%d", err, len(msgs))
	}

	ev := EventFromValues(msgs[0].Values)
	if ev.Revision != rev || ev.TenantID != "tenant-0" || ev.Origin != "plane-a" {
		t.Fatalf("latest event %+v, want revision=%d origin=plane-a", ev, rev)
	}
	if strconv.FormatUint(rev, 10) != parseString(msgs[0].Values["revision"]) {
		t.Fatalf("revision field %v", msgs[0].Values["revision"])
	}
}

func setupNotifyRedis(t *testing.T) {
	t.Helper()

	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}

	t.Setenv("WORK_ROOT", dir)
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	if conf.Conf == nil {
		conf.Init(filepath.Join(dir, "config", "bootstrap-plane.yaml"))
	}

	origFn := PublishFn
	PublishFn = nil
	t.Cleanup(func() { PublishFn = origFn })

	redix.Ensure()
	if redix.Client == nil {
		t.Skip("skip: redis not enabled")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := redix.Client.Ping(ctx).Err(); err != nil {
		t.Skipf("skip: redis ping: %v", err)
	}
}
