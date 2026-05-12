package xds_server

import (
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/entities"
)

type ServerInterface interface {
	PushSnapshot(nodeID string) error
	ListEnvoys() []entities.EnvoyInfo

	AddRDsListener(spec types.ListenerSpec)
	RemoveListener(listenerName string)
	AddCluster(spec types.ClusterSpec, endpoints ...types.EndpointSpec)
	AddEndpoint(tenantID string, discoverType string, clusterName string, protocol string, spec ...types.EndpointSpec)
	RemoveCluster(clusterName string)
	RemoveEndpoint(clusterName string)
	RemoveUpstream(clusterName string, spec types.EndpointSpec) bool
	AddRoute(routeName string, tenantID string, spec ...types.RouteSpec)
	RemoveRoute(routeName string)
	UpdateUpstreamWeight(clusterName string, spec types.EndpointSpec) bool
}
