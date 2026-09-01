package snapshot

import (
	"context"
	"fmt"
	"strings"
	"time"

	endpointpb "github.com/envoyproxy/go-control-plane/envoy/config/endpoint/v3"
	typev3 "github.com/envoyproxy/go-control-plane/pkg/cache/types"
	cachev3 "github.com/envoyproxy/go-control-plane/pkg/cache/v3"
	resourcev3 "github.com/envoyproxy/go-control-plane/pkg/resource/v3"
	"google.golang.org/protobuf/proto"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/resource"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/utils"
	"xds-envoy-plane/xds_builder"
)

type TenantID string
type ResourceName string

type SotwSnapshotManager struct {
	cache cachev3.SnapshotCache
}

func NewSotwSnapshotManager(cache cachev3.SnapshotCache) *SotwSnapshotManager {
	return &SotwSnapshotManager{
		cache: cache,
	}
}

func getVersion(resource string) (string, string, error) {
	return "", fmt.Sprintf("%s-%d", resource, time.Now().UTC().UnixNano()), nil
}

func (m *SotwSnapshotManager) OnStreamRequest(node *core.NodeInfo) error {
	logx.Infof("📥 OnStreamRequest: TenantID=%s, nodeID=%s, StreamID=%d", node.TenantID, node.NodeID, node.StreamID)

	tenantID := core.ResolveTenant(node.TenantID, node.NodeID)
	res := xds_builder.ReBuild(tenantID)
	res.NodeID = node.NodeID
	m.PushSnapshot(res)

	return nil
}

func (m *SotwSnapshotManager) PushSnapshot(
	resources *resource.Resources,
	// secrets []*tlspb.Secret,
) error {
	res := map[resourcev3.Type][]typev3.Resource{
		resourcev3.ListenerType: make([]typev3.Resource, 0, len(resources.Listeners)),
		resourcev3.RouteType:    make([]typev3.Resource, 0, len(resources.Routes)),
		resourcev3.ClusterType:  make([]typev3.Resource, 0, len(resources.Clusters)),
		resourcev3.EndpointType: make([]typev3.Resource, 0, len(resources.Endpoints)),
		resourcev3.SecretType:   make([]typev3.Resource, 0),
	}

	for _, c := range resources.Listeners {
		res[resourcev3.ListenerType] = append(res[resourcev3.ListenerType], c)
	}

	for _, c := range resources.Clusters {
		res[resourcev3.ClusterType] = append(res[resourcev3.ClusterType], c)
	}

	for _, c := range resources.Endpoints {
		copied := proto.Clone(c).(*endpointpb.ClusterLoadAssignment)

		res[resourcev3.EndpointType] = append(res[resourcev3.EndpointType], copied)
	}

	for _, c := range resources.Routes {
		res[resourcev3.RouteType] = append(res[resourcev3.RouteType], c)
	}

	_, _version, err := getVersion("NewSnapshot")

	if err != nil {
		logx.Infof("new snapshot failed: %v", err)

		return err
	}

	snap, err := cachev3.NewSnapshot(_version, res)

	if err != nil {
		logx.Infof("new snapshot failed: %v", err)

		return err
	}

	if err := snap.Consistent(); err != nil {
		// LDS=7 CDS=16 EDS=7 RDS=8/8,
		// Error=mismatched "type.googleapis.com/envoy.config.route.v3.RouteConfiguration"
		// reference and resource lengths: len(map[
		// binance_stream_route:true
		// blog2013_route:true
		// grpc_route:true
		// infura_mainnet_route:true
		// zero4go_grpc_route:true
		// zero4go_route:true
		// zero4rs_route:true
		// ]) != 8
		// LDS 里的 Listener 只引用了 7 个 RouteConfiguration：
		// 但你在 Snapshot 的 RDS Resources 中塞了 8 个 RouteConfiguration。
		if strings.Contains(err.Error(), `mismatched "type.googleapis.com/envoy.config.route.v3.RouteConfiguration"`) {
			listenerRoutes := resources.CollectReferencedRoutes()

			logx.Errorf("📦 Push-Snapshot-failed: Error=%+v", err)
			logx.Errorf("📦 Push-Snapshot-failed: LDS 里的 Listener 只引用了 [%d] 个 RouteConfiguration, 但你在 Snapshot 的 RDS Resources 中塞了 [%d] 个 RouteConfiguration。", len(listenerRoutes), len(resources.Routes))
			logx.Errorf("📦 Push-Snapshot-failed: AllRoutes: MapKeys=%s", utils.ToJsonString(utils.MapKeys(resources.Routes)))
			logx.Errorf("📦 Push-Snapshot-failed: ListenerRoutes: MapKeys=%s", utils.ToJsonString(utils.MapKeys(listenerRoutes)))
		} else if strings.Contains(err.Error(), `mismatched "type.googleapis.com/envoy.config.endpoint.v3.ClusterLoadAssignment"`) {
			clusterNames := resources.CollectReferencedClusterNames()
			edptClusters := resources.CollectReferencedEndpoints()

			logx.Errorf("📦 Push-Snapshot-failed: Error=%+v", err)
			logx.Errorf("📦 Push-Snapshot-failed: CDS 里的 Cluster 只定义了 [%d] 个 Cluster, 但你在 Snapshot 的 EDS Resources 中塞了 [%d] 个 ClusterLoadAssignment。", len(clusterNames), len(edptClusters))
			logx.Errorf("📦 Push-Snapshot-failed: ClusterNames: MapKeys=%s", utils.ToJsonString(utils.MapKeys(clusterNames)))
			logx.Errorf("📦 Push-Snapshot-failed: EdptClusters: MapKeys=%s", utils.ToJsonString(utils.MapKeys(edptClusters)))
		} else {
			logx.Infof("📦 Push-Snapshot-failed: LDS=%d CDS=%d EDS=%d RDS=%d, Error=%+v",
				len(res[resourcev3.ListenerType]),
				len(res[resourcev3.ClusterType]),
				len(res[resourcev3.EndpointType]),
				len(res[resourcev3.RouteType]),
				err,
			)
		}

		return err
	}

	if err := m.cache.SetSnapshot(context.Background(), resources.NodeID, snap); err != nil {
		logx.Infof("📦 Push-Snapshot-failed: Error=%+v", err)

		return err
	}

	logx.Infof(
		"📦 PushSnapshot-OK: TenantID=%s, key=%s, version=%s, LDS=%d CDS=%d EDS=%d RDS=%d",
		resources.NodeID, "N/a", _version,
		len(res[resourcev3.ListenerType]),
		len(res[resourcev3.ClusterType]),
		len(res[resourcev3.EndpointType]),
		len(res[resourcev3.RouteType]),
	)

	return nil
}
