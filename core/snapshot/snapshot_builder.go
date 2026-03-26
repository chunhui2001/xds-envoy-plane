package snapshot

import (
	clusterpb "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	endpointpb "github.com/envoyproxy/go-control-plane/envoy/config/endpoint/v3"
	listenerpb "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	routepb "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	typepb "github.com/envoyproxy/go-control-plane/pkg/cache/types"
	resource "github.com/envoyproxy/go-control-plane/pkg/resource/v3"

	"xds-envoy/core/cluster"
	"xds-envoy/core/listener"
	"xds-envoy/core/route"
	"xds-envoy/core/types"
	"xds-envoy/pkg/logx"
)

type SnapshotBuilder struct {
	cache *CompositeCache
	store *ResourceStore
}

func NewSnapshotBuilder(
	cache *CompositeCache,
) *SnapshotBuilder {

	return &SnapshotBuilder{
		cache: cache,
		store: NewResourceStore(),
	}
}

// AddListener
func (b *SnapshotBuilder) AddDirectListener(spec types.ListenerSpec, mapping map[string]string) {
	b.store.AddResource(resource.ListenerType, listener.NewDirectListener(spec, mapping))
}

// AddListener
func (b *SnapshotBuilder) AddADsListener(spec types.ListenerSpec) {
	b.store.AddResource(resource.ListenerType, listener.NewADsListener(spec))
}

// AddCluster
func (b *SnapshotBuilder) AddCluster(spec types.ClusterSpec) {
	b.store.AddResource(resource.ClusterType, cluster.NewCluster(spec))
}

// AddRoute
func (b *SnapshotBuilder) AddRoute(spec types.RouteSpec) {
	b.store.AddResource(resource.RouteType, route.NewRoute(spec))
}

// AddEndpoint
func (b *SnapshotBuilder) AddEndpoint(e *endpointpb.ClusterLoadAssignment) {
	b.store.AddResource(resource.EndpointType, e)
}

func (b *SnapshotBuilder) PushSnapshot(nodeID string) error {
	resources := b.store.SnapshotResources()

	node := b.cache.Node(nodeID)

	if listeners, ok := resources[resource.ListenerType]; ok {
		listenerMap := make(map[string]typepb.Resource)

		for _, r := range listeners {
			if lds, ok := r.(*listenerpb.Listener); ok {
				listenerMap[lds.Name] = r
			}
		}

		node.Listener.SetResources(listenerMap)
	}

	if clusters, ok := resources[resource.ClusterType]; ok {
		clusterMap := make(map[string]typepb.Resource)

		for _, r := range clusters {
			if cds, ok := r.(*clusterpb.Cluster); ok {
				clusterMap[cds.Name] = r
			}
		}

		node.Cluster.SetResources(clusterMap)
	}

	if routes, ok := resources[resource.RouteType]; ok {
		routeMap := make(map[string]typepb.Resource)
		for _, r := range routes {
			if rds, ok := r.(*routepb.RouteConfiguration); ok {
				routeMap[rds.Name] = r
			}
		}

		node.Route.SetResources(routeMap)
	}

	if endpoints, ok := resources[resource.EndpointType]; ok {
		endpointMap := make(map[string]typepb.Resource)
		for _, r := range endpoints {
			if eds, ok := r.(*endpointpb.ClusterLoadAssignment); ok {
				endpointMap[eds.ClusterName] = r
			}
		}

		node.Endpoint.SetResources(endpointMap)
	}

	logx.Infof("📦 PushSnapshot-OK: NodeID=%s (per-type versions auto-updated)", nodeID)

	return nil
}
