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
	"xds-envoy-plane/pkg/conf"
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

func (x *DeltaServer) AddRDsListener(tenantID string, _listener *conf.ListenerConf, spec *types.ListenerSpec, updateRoutes map[string][]types.RouteSpec) {
	if spec != nil {
		for _, nodeID := range x.Callback.GetNodeIDs(tenantID) {
			if _listener != nil && _listener.ListenerName != spec.Name {
				x.Session.GetNodes().DeleteListener(nodeID, _listener.ListenerName)
			}

			if err := x.Session.GetNodes().UpdateListener(nodeID, spec.Name, listener.NewRDsListener(*spec)); err != nil {
				logx.Errorf("Error=%+v", err)
			} else {
				if updateRoutes == nil {
					if err := x.Session.GetNodes().UpdateRoute(nodeID, spec.RouteName, route.NewRoute0(spec.RouteName)); err != nil {
						logx.Errorf("Error=%+v", err)
					}
				} else {
					for routeName, r := range updateRoutes {
						if err := x.Session.GetNodes().UpdateRoute(nodeID, spec.RouteName, route.NewRoute1(routeName, r...)); err != nil {
							logx.Errorf("Error=%+v", err)
						}
					}
				}

				logx.Infof("AddRDsListener: TenantID=%s, ListenerName=%s, RouteName=%s", tenantID, spec.Name, spec.RouteName)
			}

		}
	}
}

func (x *DeltaServer) DelRDsListener(tenantID string, listenerName string) {
	for _, nodeID := range x.Callback.GetNodeIDs(tenantID) {
		x.Session.GetNodes().DeleteListener(nodeID, listenerName)
	}
}

func (x *DeltaServer) AddCluster(tenantID string, clusterName string, spec *types.ClusterSpec, updateRoutes map[string][]types.RouteSpec, endpoints ...types.EndpointSpec) {
	for _, nodeID := range x.Callback.GetNodeIDs(tenantID) {

		if clusterName != "" && clusterName != spec.ClusterName {
			x.Session.GetNodes().DeleteCluster(nodeID, clusterName)
			x.Session.GetNodes().DeleteEndpoint(nodeID, clusterName)
		}

		if err := x.Session.GetNodes().UpdateCluster(nodeID, spec.ClusterName, cluster.NewCluster(*spec, endpoints...)); err != nil {
			logx.Errorf("Error=%+v", err)
		} else {
			for routeName, r := range updateRoutes {
				if err := x.Session.GetNodes().UpdateRoute(
					nodeID,
					routeName,
					route.NewRoute1(routeName, r...),
				); err != nil {
					logx.Errorf("Error=%+v", err)
				}
			}

			if strings.ToLower(spec.DiscoverType) == "eds" {
				if err := x.Session.GetNodes().UpdateEndpoint(
					nodeID,
					spec.ClusterName,
					endpoint.NewEndpoint(spec.ClusterName, spec.DiscoverType, string(spec.Protocol), endpoints...),
				); err != nil {
					logx.Errorf("Error=%+v", err)
				}
			}
		}
	}
}

func (x *DeltaServer) DelCluster(tenantID string, clusterName string) {
	for _, nodeID := range x.Callback.GetNodeIDs(tenantID) {
		x.Session.GetNodes().DeleteCluster(nodeID, clusterName)
	}
}

func (x *DeltaServer) DelRoute(tenantID string, routeName string) {
	for _, nodeID := range x.Callback.GetNodeIDs(tenantID) {
		x.Session.GetNodes().DeleteRoute(nodeID, routeName)
	}
}

func (x *DeltaServer) AddEndpoint(tenantID string, discoverType string, clusterName string, protocol string, spec ...types.EndpointSpec) {
	for _, nodeID := range x.Callback.GetNodeIDs(tenantID) {
		if err := x.Session.GetNodes().UpdateEndpoint(
			nodeID,
			clusterName,
			endpoint.NewEndpoint(clusterName, discoverType, protocol, spec...),
		); err != nil {
			logx.Errorf("Error=%+v", err)
		}
	}
}

func (x *DeltaServer) AddRoute(tenantID string, routeName string, spec ...types.RouteSpec) {
	for _, nodeID := range x.Callback.GetNodeIDs(tenantID) {
		if err := x.Session.GetNodes().UpdateRoute(
			nodeID,
			routeName,
			route.NewRoute1(routeName, spec...),
		); err != nil {
			logx.Errorf("Error=%+v", err)
		}
	}
}
