package xds_server

import (
	"context"

	cachev3 "github.com/envoyproxy/go-control-plane/pkg/cache/v3"
	serverv3 "github.com/envoyproxy/go-control-plane/pkg/server/v3"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/callbacks"
	"xds-envoy-plane/core/snapshot"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/xds_builder"
)

var _ core.ADSServer = (*SotwServer)(nil)

type SotwServer struct {
	Type     string
	Server   serverv3.Server
	Callback *callbacks.XdsCallbacks
	Snapshot *snapshot.SotwSnapshotManager
}

func NewSotwServer() *SotwServer {
	cache := cachev3.NewSnapshotCache(true, cachev3.IDHash{}, nil)
	snap := snapshot.NewSotwSnapshotManager(cache)
	cb := callbacks.NewXdsCallbacks(snap)

	srv := serverv3.NewServer(context.Background(), cache, cb)

	x := &SotwServer{
		Type:     "SotW",
		Server:   srv,
		Callback: cb,
		Snapshot: snap,
	}

	return x
}

func (x *SotwServer) ListNodes() []core.NodeInfo {
	return x.Callback.ListNodes()
}

func (x *SotwServer) GetServer() serverv3.Server {
	return x.Server
}

func (x *SotwServer) pushTenant(tenantID string) error {
	tenantID = core.ResolveTenant(tenantID, "")
	if tenantID == "" {
		return nil
	}

	res := xds_builder.ReBuild(tenantID)
	nodeIDs := x.Callback.GetNodeIDs(tenantID)
	if len(nodeIDs) == 0 {
		nodeIDs = []string{tenantID}
	}

	for _, nodeID := range nodeIDs {
		snap := *res
		snap.NodeID = nodeID
		x.Snapshot.PushSnapshot(&snap)
	}

	return nil
}

func (x *SotwServer) PushSnapshot(tenantID string) error {
	return x.pushTenant(tenantID)
}

func (x *SotwServer) AddRDsListener(tenantID string, _listener *conf.ListenerConf, spec *types.ListenerSpec, updateRoutes map[string][]types.RouteSpec) {
	x.pushTenant(tenantID)
}

func (x *SotwServer) DelRDsListener(tenantID string, listenerName string) {
	x.pushTenant(tenantID)
}

func (x *SotwServer) AddCluster(tenantID string, clusterName string, spec *types.ClusterSpec, updateRoutes map[string][]types.RouteSpec, endpoints ...types.EndpointSpec) {
	x.pushTenant(tenantID)
}

func (x *SotwServer) DelCluster(tenantID string, clusterName string) {
	x.pushTenant(tenantID)
}

func (x *SotwServer) DelRoute(tenantID string, routeName string) {
	x.pushTenant(tenantID)
}

func (x *SotwServer) AddEndpoint(tenantID string, discoverType string, clusterName string, protocol string, spec ...types.EndpointSpec) {
	x.pushTenant(tenantID)
}

func (x *SotwServer) AddRoute(tenantID string, routeName string, spec ...types.RouteSpec) {
	x.pushTenant(tenantID)
}
