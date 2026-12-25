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
	"xds-envoy-plane/core/filters"
	"xds-envoy-plane/core/listener"
	"xds-envoy-plane/core/nodereg"
	"xds-envoy-plane/core/route"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/xds_builder"
)

var _ core.ADSServer = (*DeltaServer)(nil)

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

	return nodereg.Merge(list)
}

func (x *DeltaServer) GetServer() serverv3.Server {
	return x.Server
}

func (x *DeltaServer) PushSnapshot(tenantID string) error {
	tenantID = core.ResolveTenant(tenantID, "")

	if tenantID == "" {
		return nil
	}

	nodeIDs := x.Callback.GetNodeIDs(tenantID)
	if len(nodeIDs) == 0 {
		logx.Infof("PushSnapshot: TenantID=%s, no connected nodes", tenantID)

		return nil
	}

	res := xds_builder.ReBuild(tenantID)

	for _, nodeID := range nodeIDs {
		logx.Infof("PushSnapshot: TenantID=%s, NodeID=%s", tenantID, nodeID)

		if err := x.Session.Apply(nodeID, res); err != nil {
			logx.Errorf("PushSnapshot: TenantID=%s, NodeID=%s, Error=%+v", tenantID, nodeID, err)
		}
	}

	return nil
}

func (x *DeltaServer) AddRDsListener(tenantID string, _listener *conf.ListenerConf, spec *types.ListenerSpec, updateRoutes map[string][]types.RouteSpec) {
	if spec != nil {
		nodeIDs := x.Callback.GetNodeIDs(tenantID)

		if len(nodeIDs) == 0 {
			logx.Errorf("AddRDsListener: no connected nodes for TenantID=%s, ListenerName=%s, RouteName=%s", tenantID, spec.Name, spec.RouteName)

			return
		}

		for _, nodeID := range nodeIDs {
			if _listener != nil && _listener.ListenerName != spec.Name {
				x.Session.GetNodes().DeleteListener(nodeID, _listener.ListenerName)
			}

			if err := x.Session.GetNodes().UpdateListener(nodeID, spec.Name, listener.NewRDsListener(*spec)); err != nil {
				logx.Errorf("Error=%+v", err)
			} else {
				x.pushShadowCluster(nodeID)
				x.pushListenerRoutes(nodeID, spec.RouteName, spec.Filters, spec.FaviconMimeType, spec.Favicon, updateRoutes)
				logx.Infof("AddRDsListener: TenantID=%s, ListenerName=%s, RouteName=%s", tenantID, spec.Name, spec.RouteName)
			}
		}
	}
}

func listenerRouteUpdates(specRouteName string, updateRoutes map[string][]types.RouteSpec) map[string][]types.RouteSpec {
	if len(updateRoutes) == 0 {
		return map[string][]types.RouteSpec{specRouteName: nil}
	}

	out := make(map[string][]types.RouteSpec, len(updateRoutes)+1)
	for name, specs := range updateRoutes {
		out[name] = specs
	}

	if specRouteName != "" {
		if specs, ok := out[specRouteName]; !ok || len(specs) == 0 {
			out[specRouteName] = nil
		}
	}

	return out
}

func applyShadowOnSpecs(filterNames []string, specs []types.RouteSpec) []types.RouteSpec {
	for i := range specs {
		if filters.HasShadow(filterNames) {
			specs[i].MirrorCluster = filters.ShadowCluster
		} else {
			specs[i].MirrorCluster = ""
		}
	}

	return specs
}

func (x *DeltaServer) pushShadowCluster(nodeID string) {
	cl := xds_builder.ClusterFromYAML(filters.ShadowCluster)
	if cl == nil {
		logx.Errorf("pushShadowCluster: yaml cluster %s not found", filters.ShadowCluster)

		return
	}

	if err := x.Session.GetNodes().UpdateCluster(nodeID, cl.Name, cl); err != nil {
		logx.Errorf("pushShadowCluster: Error=%+v", err)
	}
}

func (x *DeltaServer) pushListenerRoutes(nodeID, specRouteName string, filterNames []string, faviconMimeType string, favicon []byte, updateRoutes map[string][]types.RouteSpec) {
	for routeName, specs := range listenerRouteUpdates(specRouteName, updateRoutes) {
		routeFaviconMimeType := ""
		var routeFavicon []byte
		if routeName == specRouteName {
			routeFaviconMimeType = faviconMimeType
			routeFavicon = favicon
		}
		rc := route.NewRoute0WithFavicon(routeName, routeFaviconMimeType, routeFavicon)

		if len(specs) > 0 {
			if routeName == specRouteName {
				for i := range specs {
					specs[i].FaviconMimeType = faviconMimeType
					specs[i].Favicon = favicon
				}
			}
			rc = route.NewRoute1(routeName, applyShadowOnSpecs(filterNames, specs)...)
		}

		if err := x.Session.GetNodes().UpdateRoute(nodeID, routeName, rc); err != nil {
			logx.Errorf("Error=%+v", err)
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
		x.Session.GetNodes().DeleteEndpoint(nodeID, clusterName)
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
