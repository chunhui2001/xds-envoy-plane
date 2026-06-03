package resource

import (
	"xds-envoy-plane/core"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"

	clusterpb "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	endpointpb "github.com/envoyproxy/go-control-plane/envoy/config/endpoint/v3"
	listenerpb "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	routepb "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	discovery "github.com/envoyproxy/go-control-plane/envoy/service/discovery/v3"
)

type StreamRequest interface {
	OnStreamRequest(node *core.NodeInfo) error
}

func NewResource(name string, version string, src proto.Message) *discovery.Resource {
	any, _ := anypb.New(src)

	return &discovery.Resource{
		Name: name,
		// Version:  "1",
		Resource: any,
	}
}

type Resources struct {
	NodeID    string
	Listeners map[string]*listenerpb.Listener
	Clusters  map[string]*clusterpb.Cluster
	Endpoints map[string]*endpointpb.ClusterLoadAssignment
	Routes    map[string]*routepb.RouteConfiguration
}

func NewResources(nodeID string) *Resources {
	return &Resources{
		NodeID:    nodeID,
		Listeners: make(map[string]*listenerpb.Listener),
		Clusters:  make(map[string]*clusterpb.Cluster),
		Endpoints: make(map[string]*endpointpb.ClusterLoadAssignment),
		Routes:    make(map[string]*routepb.RouteConfiguration),
	}
}

func (r *Resources) Merge(other *Resources) *Resources {
	for k, v := range other.Listeners {
		r.Listeners[k] = v
	}

	for k, v := range other.Clusters {
		r.Clusters[k] = v
	}

	for k, v := range other.Endpoints {
		r.Endpoints[k] = v
	}

	for k, v := range other.Routes {
		r.Routes[k] = v
	}

	return r
}

// 取出 listeners map[TenantID]map[ResourceName]*listenerpb.Listener 引用的所有 routeName
func (r *Resources) CollectReferencedRoutes() map[string]bool {
	routes := make(map[string]bool)

	for _, l := range r.Listeners {
		for _, filterChain := range l.FilterChains {
			for _, filter := range filterChain.Filters {

				if filter.Name != "envoy.filters.network.http_connection_manager" {
					continue
				}

				hcm := &hcmpb.HttpConnectionManager{}

				if err := filter.GetTypedConfig().UnmarshalTo(hcm); err != nil {
					continue
				}

				rds := hcm.GetRds()

				if rds == nil {
					continue
				}

				routeName := rds.RouteConfigName

				if routeName == "" {
					continue
				}

				routes[routeName] = true
			}
		}
	}

	return routes
}

func (r *Resources) CollectReferencedClusterNames() map[string]bool {
	clusterNames := make(map[string]bool)

	for _, cluster := range r.Clusters {
		clusterNames[cluster.Name] = true
	}

	return clusterNames
}

func (r *Resources) CollectReferencedEndpoints() map[string]bool {
	clusterNames := make(map[string]bool)
	edsClusters := make(map[string]bool)

	for _, cluster := range r.Clusters {
		if cluster.GetType() == clusterpb.Cluster_EDS {
			serviceName := cluster.GetEdsClusterConfig().GetServiceName()

			if serviceName == "" {
				serviceName = cluster.Name
			}

			edsClusters[serviceName] = true
		}

		// 只收集 EDS 类型的 endpoint
		for _, edpt := range r.Endpoints {
			if edpt == nil {
				continue
			}

			// 只处理 EDS 类型的集群
			// if edsClusters[edpt.ClusterName] {
			// 	clusterNames[edpt.ClusterName] = true
			// }
		}
	}

	return clusterNames
}
