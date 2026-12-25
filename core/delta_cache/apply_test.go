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

func TestApply_SkipsUnchangedResources(t *testing.T) {
	m := NewDeltaCache()
	nodeID := "node-1"
	keep := &clusterpb.Cluster{Name: "keep-cluster"}
	other := &clusterpb.Cluster{Name: "other-cluster"}
	keepRoute := &routepb.RouteConfiguration{Name: "keep-route"}

	first := resource.NewResources(nodeID)
	first.Clusters["keep-cluster"] = keep
	first.Clusters["other-cluster"] = other
	first.Routes["keep-route"] = keepRoute
	stats, err := m.apply(nodeID, first)
	if err != nil {
		t.Fatalf("first apply: %v", err)
	}
	if stats.updated != 3 || stats.skipped != 0 {
		t.Fatalf("first apply stats = %+v, want updated=3 skipped=0", stats)
	}

	second := resource.NewResources(nodeID)
	second.Clusters["keep-cluster"] = &clusterpb.Cluster{Name: "keep-cluster"}
	second.Clusters["other-cluster"] = &clusterpb.Cluster{Name: "other-cluster"}
	second.Routes["keep-route"] = &routepb.RouteConfiguration{
		Name:                "keep-route",
		InternalOnlyHeaders: []string{"x-changed"},
	}
	stats, err = m.apply(nodeID, second)
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if stats.updated != 1 || stats.skipped != 2 || stats.pruned != 0 {
		t.Fatalf("second apply stats = %+v, want updated=1 skipped=2 pruned=0", stats)
	}

	got := m.GetNodes().Resources(nodeID)[resourcev3.RouteType]["keep-route"].(*routepb.RouteConfiguration)
	if len(got.InternalOnlyHeaders) != 1 || got.InternalOnlyHeaders[0] != "x-changed" {
		t.Fatalf("changed route not stored: %+v", got)
	}
}

func TestApply_UpdatesReorderedRoutes(t *testing.T) {
	m := NewDeltaCache()
	nodeID := "node-1"
	first := resource.NewResources(nodeID)
	first.Routes["grpc_route"] = &routepb.RouteConfiguration{
		Name: "grpc_route",
		VirtualHosts: []*routepb.VirtualHost{{
			Name: "default_vhost",
			Routes: []*routepb.Route{
				{Name: "drogon41m_grpc_cluster"},
				{Name: "zero4rs_grpc_cluster"},
				{Name: "zero4go_grpc_cluster"},
			},
		}},
	}
	if _, err := m.apply(nodeID, first); err != nil {
		t.Fatalf("first apply: %v", err)
	}

	second := resource.NewResources(nodeID)
	second.Routes["grpc_route"] = &routepb.RouteConfiguration{
		Name: "grpc_route",
		VirtualHosts: []*routepb.VirtualHost{{
			Name: "default_vhost",
			Routes: []*routepb.Route{
				{Name: "zero4go_grpc_cluster"},
				{Name: "zero4rs_grpc_cluster"},
				{Name: "drogon41m_grpc_cluster"},
			},
		}},
	}
	stats, err := m.apply(nodeID, second)
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if stats.updated != 1 || stats.skipped != 0 {
		t.Fatalf("reorder stats = %+v, want updated=1 skipped=0", stats)
	}
}
