package xds_server

import (
	"context"

	server "github.com/envoyproxy/go-control-plane/pkg/server/v3"

	"xds-envoy-plane/entities"
	_ "xds-envoy-plane/pkg/cli"

	"xds-envoy-plane/core/callbacks"
	"xds-envoy-plane/core/snapshot"
	"xds-envoy-plane/core/types"
)

const tenant0Name = "tenant-0"

var _ ServerInterface = (*XdsServer)(nil)

type XdsServer struct {
	Type     string
	Server   server.Server
	Callback *callbacks.XdsCallbacks
	Builder  *snapshot.SnapshotBuilder
}

// NewXdsServer 创建 Delta xDS Server
func NewXdsServer() *XdsServer {
	cache := snapshot.NewCompositeCache()
	cb := callbacks.NewXdsCallbacks(nil)
	srv := server.NewServer(context.Background(), cache, cb)

	x := &XdsServer{
		Type:     "Delta",
		Server:   srv,
		Callback: cb,
		Builder:  snapshot.NewSnapshotBuilder(cache),
	}

	Bootstrap(tenant0Name, x)

	WatchChange(tenant0Name)

	return x
}

func (x *XdsServer) ListEnvoys() []entities.EnvoyInfo {
	return x.Callback.ListEnvoys()
}

func (x *XdsServer) PushSnapshot(nodeID string) error {
	return x.Builder.PushSnapshot(nodeID)
}

func (x *XdsServer) AddRDsListener(spec types.ListenerSpec) {
	x.Builder.AddRDsListener(spec)
}

func (x *XdsServer) RemoveListener(listenerName string) {
	x.Builder.RemoveListener(listenerName)
}

func (x *XdsServer) AddCluster(spec types.ClusterSpec, endpoints ...types.EndpointSpec) {
	x.Builder.AddCluster(spec, endpoints...)
}

func (x *XdsServer) AddEndpoint(tenantID string, clusterName string, discoverType string, protocol string, spec ...types.EndpointSpec) {
	x.Builder.AddEndpoint(tenantID, clusterName, discoverType, protocol, spec...)
}

func (x *XdsServer) RemoveCluster(clusterName string) {
	x.Builder.RemoveCluster(clusterName)
}

func (x *XdsServer) RemoveEndpoint(clusterName string) {
	x.Builder.RemoveEndpoint(clusterName)
}

func (x *XdsServer) RemoveUpstream(clusterName string, spec types.EndpointSpec) bool {
	return x.Builder.RemoveUpstream(clusterName, spec)
}

func (x *XdsServer) AddRoute(routeName string, tenantID string, spec ...types.RouteSpec) {
	x.Builder.AddRoute(routeName, tenantID, spec...)
}

func (x *XdsServer) RemoveRoute(routeName string) {
	x.Builder.RemoveRoute(routeName)
}

func (x *XdsServer) UpdateUpstreamWeight(clusterName string, spec types.EndpointSpec) bool {
	return x.Builder.UpdateUpstreamWeight(clusterName, spec)
}
