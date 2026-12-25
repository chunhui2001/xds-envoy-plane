package delta_cache

import (
	"context"
	"errors"
	"xds-envoy-plane/core"
	"xds-envoy-plane/core/resource"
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

	tenantID := core.ResolveTenant(node.TenantID, node.NodeID)

	return m.Apply(node.NodeID, xds_builder.ReBuild(tenantID))
}

func (m *DeltaCache) Apply(nodeID string, res *resource.Resources) error {
	if res == nil {
		return nil
	}

	wantedClusters := make(map[string]struct{}, len(res.Clusters))
	for _, cls := range res.Clusters {
		wantedClusters[cls.Name] = struct{}{}
		if err := m.nodes.UpdateCluster(nodeID, cls.Name, cls); err != nil {
			logx.Errorf("UpdateCluster-Failed: NodeID=%s, ClusterName=%s, Error=%+v", nodeID, cls.Name, err)
		}
	}

	wantedEndpoints := make(map[string]struct{}, len(res.Endpoints))
	for _, edpt := range res.Endpoints {
		wantedEndpoints[edpt.ClusterName] = struct{}{}
		if err := m.nodes.UpdateEndpoint(nodeID, edpt.ClusterName, edpt); err != nil {
			logx.Errorf("UpdateEndpoint-Failed: NodeID=%s, ClusterName=%s, Error=%+v", nodeID, edpt.ClusterName, err)
		}
	}

	wantedRoutes := make(map[string]struct{}, len(res.Routes))
	for _, route := range res.Routes {
		wantedRoutes[route.Name] = struct{}{}
		if err := m.nodes.UpdateRoute(nodeID, route.Name, route); err != nil {
			logx.Errorf("UpdateRoute-Failed: NodeID=%s, RouteName=%s, Error=%+v", nodeID, route.Name, err)
		}
	}

	wantedListeners := make(map[string]struct{}, len(res.Listeners))
	for _, lis := range res.Listeners {
		wantedListeners[lis.Name] = struct{}{}
		if err := m.nodes.UpdateListener(nodeID, lis.Name, lis); err != nil {
			logx.Errorf("UpdateListener-Failed: NodeID=%s, ListenerName=%s, Error=%+v", nodeID, lis.Name, err)
		}
	}

	m.pruneStale(nodeID, wantedClusters, wantedEndpoints, wantedRoutes, wantedListeners)

	return nil
}

func (m *DeltaCache) pruneStale(
	nodeID string,
	wantedClusters, wantedEndpoints, wantedRoutes, wantedListeners map[string]struct{},
) {
	cached := m.nodes.Resources(nodeID)
	if cached == nil {
		return
	}

	prune := func(typeURL string, wanted map[string]struct{}, del func(string) error, kind string) {
		for name := range cached[typeURL] {
			if _, ok := wanted[name]; ok {
				continue
			}

			if err := del(name); err != nil {
				logx.Errorf("Apply prune %s failed: NodeID=%s, Name=%s, Error=%+v", kind, nodeID, name, err)
			} else {
				logx.Infof("Apply prune %s: NodeID=%s, Name=%s", kind, nodeID, name)
			}
		}
	}

	prune(resourcev3.ClusterType, wantedClusters, func(name string) error {
		return m.nodes.DeleteCluster(nodeID, name)
	}, "cluster")
	prune(resourcev3.EndpointType, wantedEndpoints, func(name string) error {
		return m.nodes.DeleteEndpoint(nodeID, name)
	}, "endpoint")
	prune(resourcev3.RouteType, wantedRoutes, func(name string) error {
		return m.nodes.DeleteRoute(nodeID, name)
	}, "route")
	prune(resourcev3.ListenerType, wantedListeners, func(name string) error {
		return m.nodes.DeleteListener(nodeID, name)
	}, "listener")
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
