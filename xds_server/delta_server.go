package xds_server

import (
	"context"
	"strings"

	serverv3 "github.com/envoyproxy/go-control-plane/pkg/server/v3"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/callbacks"
	"xds-envoy-plane/core/cluster"
	"xds-envoy-plane/core/delta_cache"
	"xds-envoy-plane/core/endpoint"
	"xds-envoy-plane/core/listener"
	"xds-envoy-plane/core/route"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/logx"
)

type DeltaServer struct {
	Type     string
	Server   serverv3.Server
	Callback *callbacks.DeltaCallback
	Session  *delta_cache.DeltaCache
}

func NewDeltaServer() *DeltaServer {
	deltaCache := delta_cache.NewDeltaCache()
	callback := callbacks.NewDeltaCallback(deltaCache)
	xdsSrv := serverv3.NewServer(context.Background(), deltaCache, callback.Callback)

	return &DeltaServer{
		Type:     "Delta",
		Server:   xdsSrv,
		Callback: callback,
		Session:  deltaCache,
	}
}

func (x *DeltaServer) ListNodes() []core.NodeInfo {
	list := make([]core.NodeInfo, 0)

	for _, v := range x.Callback.Streams() {
		list = append(list, *v)
	}

	return list
}

func (x *DeltaServer) GetServer() serverv3.Server {
	return x.Server
}

func (x *DeltaServer) PushSnapshot(nodeID string) error {

	return nil
}

func (x *DeltaServer) AddRDsListener(tenantID string, spec *types.ListenerSpec) {
	if spec != nil {
		for _, nodeID := range x.Callback.GetNodeIDs(tenantID) {
			if err := x.Session.GetNodes().UpdateListener(nodeID, spec.Name, listener.NewRDsListener(*spec)); err != nil {
				logx.Errorf("Error=%+v", err)
			} else {
				logx.Infof("AddRDsListener: TenantID=%s, ListenerName=%s, RouteName=%s", spec.TenantID, spec.Name, spec.RouteName)
			}
		}
	}
}

func (x *DeltaServer) AddCluster(tenantID string, spec *types.ClusterSpec, endpoints ...types.EndpointSpec) {
	for _, nodeID := range x.Callback.GetNodeIDs(tenantID) {
		if err := x.Session.GetNodes().UpdateCluster(nodeID, spec.ClusterName, cluster.NewCluster(*spec, endpoints...)); err != nil {
			logx.Errorf("Error=%+v", err)
		}

		if strings.ToLower(spec.DiscoverType) == "eds" {
			for _, edpt := range endpoints {
				if err := x.Session.GetNodes().UpdateEndpoint(
					nodeID,
					spec.ClusterName,
					endpoint.NewEndpoint(spec.ClusterName, spec.DiscoverType, string(spec.Protocol), edpt),
				); err != nil {
					logx.Errorf("Error=%+v", err)
				}
			}
		}
	}
}

func (x *DeltaServer) AddEndpoint(tenantID string, discoverType string, clusterName string, protocol string, spec ...types.EndpointSpec) {
	for _, nodeID := range x.Callback.GetNodeIDs(tenantID) {
		for _, edpt := range spec {
			if err := x.Session.GetNodes().UpdateEndpoint(
				nodeID,
				clusterName,
				endpoint.NewEndpoint(clusterName, discoverType, protocol, edpt),
			); err != nil {
				logx.Errorf("Error=%+v", err)
			}
		}
	}
}

func (x *DeltaServer) AddRoute(tenantID string, routeName string, spec ...types.RouteSpec) {
	for _, nodeID := range x.Callback.GetNodeIDs(tenantID) {
		for _, r := range spec {
			if err := x.Session.GetNodes().UpdateRoute(
				nodeID,
				routeName,
				route.NewRoute(routeName, r),
			); err != nil {
				logx.Errorf("Error=%+v", err)
			}
		}
	}
}
