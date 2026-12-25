package xds_server

import (
	"testing"

	"xds-envoy-plane/core/types"
)

func TestListenerRouteUpdates_emptyUsesDefault(t *testing.T) {
	got := listenerRouteUpdates("keesh_testnet_route", nil)
	if specs, ok := got["keesh_testnet_route"]; !ok || specs != nil {
		t.Fatalf("nil map should seed default route: %#v", got)
	}

	got = listenerRouteUpdates("keesh_testnet_route", map[string][]types.RouteSpec{})
	if _, ok := got["keesh_testnet_route"]; !ok {
		t.Fatalf("empty map should seed default route: %#v", got)
	}
}

func TestListenerRouteUpdates_keepsExistingSpecs(t *testing.T) {
	specs := []types.RouteSpec{{ClusterName: "c1"}}
	got := listenerRouteUpdates("keesh_testnet_route", map[string][]types.RouteSpec{
		"keesh_testnet_route": specs,
	})

	if len(got["keesh_testnet_route"]) != 1 {
		t.Fatalf("existing specs must not be replaced by NewRoute0: %#v", got)
	}
}

func TestListenerRouteUpdates_fillsMissingSpecName(t *testing.T) {
	got := listenerRouteUpdates("keesh_testnet_route", map[string][]types.RouteSpec{
		"other_route": {{ClusterName: "c1"}},
	})

	if _, ok := got["keesh_testnet_route"]; !ok {
		t.Fatalf("missing spec route name should get a default: %#v", got)
	}

	if len(got["other_route"]) != 1 {
		t.Fatalf("other routes should stay: %#v", got)
	}
}

func TestPushSnapshot_NoConnectedNodes(t *testing.T) {
	x := NewDeltaServer()

	if err := x.PushSnapshot(""); err != nil {
		t.Fatalf("empty tenant: %v", err)
	}

	if err := x.PushSnapshot("tenant-0"); err != nil {
		t.Fatalf("no connected nodes: %v", err)
	}
}
