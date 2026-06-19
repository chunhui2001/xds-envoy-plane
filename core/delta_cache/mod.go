package delta_cache

import (
	"context"
	"errors"
	"xds-envoy-plane/core"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/xds_builder"

	cachev3 "github.com/envoyproxy/go-control-plane/pkg/cache/v3"
	resourcev3 "github.com/envoyproxy/go-control-plane/pkg/resource/v3"
)

// DeltaCache implements cache.Cache by routing requests to the correct
// per-node, per-type LinearCache instance.
type DeltaCache struct {
	nodes *NodeCache
}

// Fetch implements cache.ConfigFetcher. LinearCache does not support fetch.
func (c *DeltaCache) Fetch(_ context.Context, _ *cachev3.Request) (cachev3.Response, error) {
	return nil, errors.New("fetch is not supported by CompositeCache")
}

func NewDeltaCache() *DeltaCache {
	return &DeltaCache{nodes: NewNodeCache()}
}

func (m *DeltaCache) GetNodes() *NodeCache {

	return m.nodes
}

func (m *DeltaCache) OnStreamRequest(node *core.NodeInfo) error {
	logx.Infof("📥 OnStreamRequest: TenantID=%s, nodeID=%s, StreamID=%d", node.TenantID, node.NodeID, node.StreamID)

	tenantID := node.TenantID
	res := xds_builder.ReBuild(tenantID)

	for _, cls := range res.Clusters {
		if err := m.nodes.UpdateCluster(node.NodeID, cls.Name, cls); err != nil {
			logx.Errorf("UpdateCluster-Failed: NodeID=%s, ListenerName=%s, Error=%+v", node.NodeID, cls.Name, err)
		}
	}

	for _, edpt := range res.Endpoints {
		if err := m.nodes.UpdateEndpoint(node.NodeID, edpt.ClusterName, edpt); err != nil {
			logx.Errorf("UpdateEndpoint-Failed: NodeID=%s, ListenerName=%s, Error=%+v", node.NodeID, edpt.ClusterName, err)
		}
	}

	for _, route := range res.Routes {
		if err := m.nodes.UpdateRoute(node.NodeID, route.Name, route); err != nil {
			logx.Errorf("UpdateRoute-Failed: NodeID=%s, ListenerName=%s, Error=%+v", node.NodeID, route.Name, err)
		}
	}

	for _, lis := range res.Listeners {
		if err := m.nodes.UpdateListener(node.NodeID, lis.Name, lis); err != nil {
			logx.Errorf("UpdateListener-Failed: NodeID=%s, ListenerName=%s, Error=%+v", node.NodeID, lis.Name, err)
		}
	}

	return nil
}

// CreateWatch implements cache.ConfigWatcher for SotW streams.
func (c *DeltaCache) CreateWatch(req *cachev3.Request, sub cachev3.Subscription, ch chan cachev3.Response) (func(), error) {
	nodeID := req.GetNode().GetId()

	if nodeID == "" {
		return nil, nil
	}

	lc := c.linearCacheForType(nodeID, req.GetTypeUrl())

	if lc == nil {
		return nil, nil
	}

	return lc.CreateWatch(req, sub, ch)
}

// CreateDeltaWatch implements cache.ConfigWatcher for delta xDS streams.
func (c *DeltaCache) CreateDeltaWatch(req *cachev3.DeltaRequest, sub cachev3.Subscription, ch chan cachev3.DeltaResponse) (func(), error) {
	nodeID := req.GetNode().GetId()

	if nodeID == "" {
		return nil, nil
	}

	lc := c.linearCacheForType(nodeID, req.GetTypeUrl())

	if lc == nil {
		return nil, nil
	}

	return lc.CreateDeltaWatch(req, sub, ch)
}

func (c *DeltaCache) linearCacheForType(nodeID, typeURL string) *cachev3.LinearCache {
	entry := c.nodes.GetOrCreate(nodeID)

	switch typeURL {
	case resourcev3.ClusterType:
		return entry.cluster
	case resourcev3.EndpointType:
		return entry.endpoint
	case resourcev3.ListenerType:
		return entry.listener
	case resourcev3.RouteType:
		return entry.route
	default:
		return nil
	}
}
