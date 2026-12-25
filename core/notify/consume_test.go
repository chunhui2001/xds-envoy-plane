package notify

import (
	"testing"

	serverv3 "github.com/envoyproxy/go-control-plane/pkg/server/v3"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/conf"
)

type recordingADS struct {
	pushed []string
}

func (recordingADS) GetServer() serverv3.Server { return nil }
func (r *recordingADS) PushSnapshot(tenantID string) error {
	r.pushed = append(r.pushed, tenantID)
	return nil
}
func (recordingADS) ListNodes() []core.NodeInfo { return nil }
func (recordingADS) AddRDsListener(string, *conf.ListenerConf, *types.ListenerSpec, map[string][]types.RouteSpec) {
}
func (recordingADS) DelRDsListener(string, string) {}
func (recordingADS) AddCluster(string, string, *types.ClusterSpec, map[string][]types.RouteSpec, ...types.EndpointSpec) {
}
func (recordingADS) DelCluster(string, string) {}
func (recordingADS) AddEndpoint(string, string, string, string, ...types.EndpointSpec) {
}
func (recordingADS) AddRoute(string, string, ...types.RouteSpec) {}
func (recordingADS) DelRoute(string, string)                     {}

func TestApply_SkipsDuplicateRevision(t *testing.T) {
	ads := &recordingADS{}
	live := uint64(12)
	c := &Consumer{
		ads:     ads,
		applied: map[string]uint64{"tenant-0": 12},
		deps: Deps{
			GetRevision: func(string) uint64 { return live },
		},
	}

	c.Apply(Event{TenantID: "tenant-0", Revision: 12, Origin: "test", Op: "noop"})
	if len(ads.pushed) != 0 {
		t.Fatalf("duplicate revision pushed: %v", ads.pushed)
	}

	live = 13
	c.Apply(Event{TenantID: "tenant-0", Revision: 13, Origin: "test", Op: "route.upsert"})
	if len(ads.pushed) != 1 {
		t.Fatalf("expected one apply, got %v", ads.pushed)
	}

	c.Apply(Event{TenantID: "tenant-0", Revision: 13, Origin: "test", Op: "noop"})
	if len(ads.pushed) != 1 {
		t.Fatalf("replay should skip, got %v", ads.pushed)
	}
}

func TestApply_AheadRevisionRebuildsWithoutStickingApplied(t *testing.T) {
	ads := &recordingADS{}
	live := uint64(8)
	c := &Consumer{
		ads:     ads,
		applied: map[string]uint64{"tenant-0": 8},
		deps: Deps{
			GetRevision: func(string) uint64 { return live },
		},
	}

	c.Apply(Event{TenantID: "tenant-0", Revision: 108, Origin: "test", Op: "noop"})
	if len(ads.pushed) != 1 {
		t.Fatalf("ahead event should rebuild, got %v", ads.pushed)
	}
	if got := c.Applied("tenant-0"); got != 8 {
		t.Fatalf("applied = %d, want mysql revision 8", got)
	}

	live = 9
	c.Apply(Event{TenantID: "tenant-0", Revision: 9, Origin: "plane-a", Op: "route.upsert"})
	if len(ads.pushed) != 2 {
		t.Fatalf("next real revision should apply, got %v", ads.pushed)
	}
}

func TestApply_CatchUpWhenMySQLMovedDuringRebuild(t *testing.T) {
	ads := &recordingADS{}
	live := uint64(21)
	c := &Consumer{
		ads:     ads,
		applied: map[string]uint64{"tenant-0": 19},
		deps: Deps{
			GetRevision: func(string) uint64 { return live },
		},
	}

	c.Apply(Event{TenantID: "tenant-0", Revision: 20, Origin: "plane-b", Op: "route.upsert"})
	if len(ads.pushed) != 2 {
		t.Fatalf("mysql ahead of event should rebuild twice, got %v", ads.pushed)
	}
	if got := c.Applied("tenant-0"); got != 21 {
		t.Fatalf("applied = %d, want mysql 21", got)
	}

	c.Apply(Event{TenantID: "tenant-0", Revision: 21, Origin: "plane-b", Op: "listener.upsert"})
	if len(ads.pushed) != 2 {
		t.Fatalf("caught-up revision should skip, got %v", ads.pushed)
	}
}

func TestReconcile_NoopWhenCurrent(t *testing.T) {
	ads := &recordingADS{}
	c := &Consumer{
		ads:     ads,
		applied: map[string]uint64{"tenant-0": 12},
		deps: Deps{
			ListTenants: func() []TenantRev {
				return []TenantRev{{TenantID: "tenant-0", Revision: 12}}
			},
		},
	}

	c.Reconcile()
	if len(ads.pushed) != 0 {
		t.Fatalf("current revision should no-op, got %v", ads.pushed)
	}
	if got := c.Applied("tenant-0"); got != 12 {
		t.Fatalf("applied = %d, want 12", got)
	}
}

func TestReconcile_PushesWhenBehind(t *testing.T) {
	ads := &recordingADS{}
	c := &Consumer{
		ads:     ads,
		applied: map[string]uint64{"tenant-0": 10},
		deps: Deps{
			ListTenants: func() []TenantRev {
				return []TenantRev{
					{TenantID: "tenant-0", Revision: 12},
					{TenantID: "", Revision: 99},
				}
			},
		},
	}

	c.Reconcile()
	if len(ads.pushed) != 1 || ads.pushed[0] != "tenant-0" {
		t.Fatalf("behind tenant should push once, got %v", ads.pushed)
	}
	if got := c.Applied("tenant-0"); got != 12 {
		t.Fatalf("applied = %d, want mysql 12", got)
	}

	c.Reconcile()
	if len(ads.pushed) != 1 {
		t.Fatalf("second reconcile should no-op, got %v", ads.pushed)
	}
}

func TestConsumeEnabled(t *testing.T) {
	t.Setenv(ConsumeEnv, "")
	if !consumeEnabled() {
		t.Fatal("empty env should consume")
	}

	t.Setenv(ConsumeEnv, "0")
	if consumeEnabled() {
		t.Fatal("0 should skip consume")
	}
}

func TestEventFromValues(t *testing.T) {
	ev := EventFromValues(map[string]any{
		"revision":  "12",
		"tenant_id": "tenant-0",
		"op":        "route.upsert",
		"name":      "demo-route",
		"origin":    "plane-a",
		"ts":        "1766670000",
	})
	if ev.Revision != 12 || ev.TenantID != "tenant-0" || ev.Origin != "plane-a" || ev.TS != 1766670000 {
		t.Fatalf("parsed %+v", ev)
	}
}
