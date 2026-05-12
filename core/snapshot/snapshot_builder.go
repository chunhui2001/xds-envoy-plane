package snapshot

import (
	"strings"

	endpointpb "github.com/envoyproxy/go-control-plane/envoy/config/endpoint/v3"
	resource "github.com/envoyproxy/go-control-plane/pkg/resource/v3"

	typepb "github.com/envoyproxy/go-control-plane/pkg/cache/types"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"xds-envoy-plane/core/cluster"
	"xds-envoy-plane/core/endpoint"
	"xds-envoy-plane/core/listener"
	"xds-envoy-plane/core/route"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/logx"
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

func (b *SnapshotBuilder) AddDirectListener(spec types.ListenerSpec, mapping map[string]string) {
	b.store.AddResource(resource.ListenerType, spec.Name, listener.NewDirectListener(spec, mapping))
}

func (b *SnapshotBuilder) AddRDsListener(spec types.ListenerSpec) {
	b.store.AddResource(resource.ListenerType, spec.Name, listener.NewRDsListener(spec))
}

func (b *SnapshotBuilder) RemoveListener(listenerName string) {
	b.store.RemoveResource(resource.ListenerType, listenerName)
}

func (b *SnapshotBuilder) AddCluster(spec types.ClusterSpec, endpoints ...types.EndpointSpec) {
	b.store.AddResource(resource.ClusterType, spec.ClusterName, cluster.NewCluster(spec, endpoints...))

	if strings.ToLower(spec.DiscoverType) == "eds" {
		if len(endpoints) > 0 {
			b.AddEndpoint(spec.TenantID, spec.ClusterName, spec.DiscoverType, string(spec.Protocol), endpoints...)
		}
	}
}

func (b *SnapshotBuilder) RemoveCluster(clusterName string) {
	b.store.RemoveResource(resource.ClusterType, clusterName)
}

func (b *SnapshotBuilder) AddRoute(routeName string, tenantID string, spec ...types.RouteSpec) {
	b.store.AddResource(resource.RouteType, routeName, route.NewRoute(routeName, spec...))
}

func (b *SnapshotBuilder) RemoveRoute(routeName string) {
	b.store.RemoveResource(resource.RouteType, routeName)
}

func (b *SnapshotBuilder) AddEndpoint(tenantID, clusterName string, discoverType string, protocol string, spec ...types.EndpointSpec) {
	b.store.AddResource(resource.EndpointType, clusterName, endpoint.NewEndpoint(clusterName, discoverType, protocol, spec...))
}

func (b *SnapshotBuilder) RemoveEndpoint(clusterName string) {

	b.store.RemoveResource(resource.EndpointType, clusterName)
}

func (b *SnapshotBuilder) ensureExists(typeURL string, clusterName string) (typepb.Resource, bool) {
	edsMap, ok := b.store.SnapshotResources()[TypeURL(typeURL)]

	if !ok {
		return nil, false
	}

	res, ok := edsMap[clusterName]

	return res, ok
}

func (b *SnapshotBuilder) RemoveUpstream(clusterName string, spec types.EndpointSpec) bool {
	res, exists := b.ensureExists(resource.EndpointType, clusterName)

	if !exists {
		return false
	}

	cla := res.(*endpointpb.ClusterLoadAssignment)

	changed := false
	claCopied := proto.Clone(cla).(*endpointpb.ClusterLoadAssignment) // 关键：clone 一个新的 CLA

	for _, locality := range claCopied.Endpoints {
		filtered := locality.LbEndpoints[:0]

		for _, ep := range locality.LbEndpoints {
			e := ep.GetEndpoint()

			if e == nil {
				continue
			}

			a := e.GetAddress()

			if a == nil {
				continue
			}

			socketAddr := a.GetSocketAddress()

			if socketAddr == nil {
				continue
			}

			if socketAddr.GetAddress() == spec.Address &&
				socketAddr.GetPortValue() == spec.PortValue {

				changed = true
				continue
			}

			filtered = append(filtered, ep)
		}

		locality.LbEndpoints = filtered
	}

	if changed {
		b.store.AddResource(
			resource.EndpointType,
			clusterName,
			claCopied,
		)
	}

	return changed
}

func (b *SnapshotBuilder) UpdateUpstreamWeight(clusterName string, spec types.EndpointSpec) bool {
	res, exists := b.ensureExists(resource.EndpointType, clusterName)

	if !exists {
		return false
	}

	updated := false
	cla := res.(*endpointpb.ClusterLoadAssignment)
	claCopied := proto.Clone(cla).(*endpointpb.ClusterLoadAssignment) // 关键：clone 一个新的 CLA

	for _, locality := range claCopied.Endpoints {
		for _, ep := range locality.LbEndpoints {
			e := ep.GetEndpoint()

			if e == nil {
				continue
			}

			a := e.GetAddress()

			if a == nil {
				continue
			}

			socketAddr := a.GetSocketAddress()

			if socketAddr == nil {
				continue
			}

			if socketAddr.Address == spec.Address && socketAddr.GetPortValue() == spec.PortValue {
				ep.LoadBalancingWeight = wrapperspb.UInt32(spec.Weight)

				updated = true
			}
		}
	}

	if updated {
		b.store.AddResource(resource.EndpointType, clusterName, claCopied)
	}

	return updated
}

func (b *SnapshotBuilder) PushSnapshot(nodeID string) error {
	resources := b.store.SnapshotResources()
	nodeCache := b.cache.GetNode(nodeID)

	if clusters, ok := resources[resource.ClusterType]; ok {
		nodeCache.Cluster.SetResources(clusters)
	}

	if endpoints, ok := resources[resource.EndpointType]; ok {
		nodeCache.Endpoint.SetResources(endpoints)
	}

	if routes, ok := resources[resource.RouteType]; ok {
		nodeCache.Route.SetResources(routes)
	}

	if listeners, ok := resources[resource.ListenerType]; ok {
		nodeCache.Listener.SetResources(listeners)
	}

	logx.Infof("📦 PushSnapshot-OK: NodeID=%s (per-type versions auto-updated)", nodeID)

	return nil
}
