package delta_cache

import (
	"testing"

	clusterpb "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	routepb "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	resourcev3 "github.com/envoyproxy/go-control-plane/pkg/resource/v3"

	"xds-envoy-plane/core/resource"
)

func TestApply_PrunesStaleResources(t *testing.T) {
	m := NewDeltaCache()
	nodeID := "node-1"
	keep := &clusterpb.Cluster{Name: "keep-cluster"}
	stale := &clusterpb.Cluster{Name: "stale-cluster"}
	keepRoute := &routepb.RouteConfiguration{Name: "keep-route"}
	staleRoute := &routepb.RouteConfiguration{Name: "stale-route"}

	first := resource.NewResources(nodeID)
	first.Clusters["keep-cluster"] = keep
	first.Clusters["stale-cluster"] = stale
	first.Routes["keep-route"] = keepRoute
	first.Routes["stale-route"] = staleRoute
	if err := m.Apply(nodeID, first); err != nil {
		t.Fatalf("first Apply: %v", err)
	}

	got := m.GetNodes().Resources(nodeID)
	if _, ok := got[resourcev3.ClusterType]["stale-cluster"]; !ok {
		t.Fatal("stale cluster missing after first Apply")
	}
	if _, ok := got[resourcev3.RouteType]["stale-route"]; !ok {
		t.Fatal("stale route missing after first Apply")
	}

	second := resource.NewResources(nodeID)
	second.Clusters["keep-cluster"] = keep
	second.Routes["keep-route"] = keepRoute
	if err := m.Apply(nodeID, second); err != nil {
		t.Fatalf("second Apply: %v", err)
	}

	got = m.GetNodes().Resources(nodeID)
	if _, ok := got[resourcev3.ClusterType]["stale-cluster"]; ok {
		t.Fatal("stale cluster should be pruned")
	}
	if _, ok := got[resourcev3.RouteType]["stale-route"]; ok {
		t.Fatal("stale route should be pruned")
	}
	if _, ok := got[resourcev3.ClusterType]["keep-cluster"]; !ok {
		t.Fatal("keep cluster missing after prune")
	}
	if _, ok := got[resourcev3.RouteType]["keep-route"]; !ok {
		t.Fatal("keep route missing after prune")
	}
}
