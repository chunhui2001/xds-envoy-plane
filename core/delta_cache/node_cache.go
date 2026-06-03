package delta_cache

import (
	"sync"

	cachetypes "github.com/envoyproxy/go-control-plane/pkg/cache/types"
	cachev3 "github.com/envoyproxy/go-control-plane/pkg/cache/v3"
	resourcev3 "github.com/envoyproxy/go-control-plane/pkg/resource/v3"
)

// nodeEntry holds one LinearCache per xDS resource type for a single Envoy node.
type nodeEntry struct {
	cluster  *cachev3.LinearCache
	endpoint *cachev3.LinearCache
	listener *cachev3.LinearCache
	route    *cachev3.LinearCache
}

func newNodeEntry(nodeID string) *nodeEntry {
	return &nodeEntry{
		cluster:  cachev3.NewLinearCache(resourcev3.ClusterType, cachev3.WithVersionPrefix(nodeID+"_c_")),
		endpoint: cachev3.NewLinearCache(resourcev3.EndpointType, cachev3.WithVersionPrefix(nodeID+"_e_")),
		listener: cachev3.NewLinearCache(resourcev3.ListenerType, cachev3.WithVersionPrefix(nodeID+"_l_")),
		route:    cachev3.NewLinearCache(resourcev3.RouteType, cachev3.WithVersionPrefix(nodeID+"_r_")),
	}
}

type NodeID string

// NodeCache manages per-node LinearCache instances.
type NodeCache struct {
	mu    sync.RWMutex
	nodes map[NodeID]*nodeEntry
}

func NewNodeCache() *NodeCache {
	return &NodeCache{nodes: make(map[NodeID]*nodeEntry)}
}

// GetOrCreate returns the nodeEntry for the given node ID, creating it if necessary.
func (n *NodeCache) GetOrCreate(nodeID string) *nodeEntry {
	n.mu.RLock()
	entry, ok := n.nodes[NodeID(nodeID)]
	n.mu.RUnlock()

	if ok {
		return entry
	}

	n.mu.Lock()
	defer n.mu.Unlock()

	if entry, ok = n.nodes[NodeID(nodeID)]; ok {
		return entry
	}

	entry = newNodeEntry(nodeID)
	n.nodes[NodeID(nodeID)] = entry

	return entry
}

// NodeIDs returns all known node IDs.
func (n *NodeCache) NodeIDs() []string {
	n.mu.RLock()
	defer n.mu.RUnlock()

	ids := make([]string, 0, len(n.nodes))

	for id := range n.nodes {
		ids = append(ids, string(id))
	}

	return ids
}

// UpdateCluster upserts a cluster resource for the given node.
func (n *NodeCache) UpdateCluster(nodeID, name string, res cachetypes.Resource) error {
	return n.GetOrCreate(nodeID).cluster.UpdateResource(name, res)
}

// DeleteCluster removes a cluster resource for the given node.
func (n *NodeCache) DeleteCluster(nodeID, name string) error {
	return n.GetOrCreate(nodeID).cluster.DeleteResource(name)
}

// UpdateEndpoint upserts an endpoint resource for the given node.
func (n *NodeCache) UpdateEndpoint(nodeID, name string, res cachetypes.Resource) error {
	return n.GetOrCreate(nodeID).endpoint.UpdateResource(name, res)
}

// DeleteEndpoint removes an endpoint resource for the given node.
func (n *NodeCache) DeleteEndpoint(nodeID, name string) error {
	return n.GetOrCreate(nodeID).endpoint.DeleteResource(name)
}

// UpdateListener upserts a listener resource for the given node.
func (n *NodeCache) UpdateListener(nodeID, name string, res cachetypes.Resource) error {
	return n.GetOrCreate(nodeID).listener.UpdateResource(name, res)
}

// DeleteListener removes a listener resource for the given node.
func (n *NodeCache) DeleteListener(nodeID, name string) error {
	return n.GetOrCreate(nodeID).listener.DeleteResource(name)
}

// UpdateRoute upserts a route resource for the given node.
func (n *NodeCache) UpdateRoute(nodeID, name string, res cachetypes.Resource) error {
	return n.GetOrCreate(nodeID).route.UpdateResource(name, res)
}

// DeleteRoute removes a route resource for the given node.
func (n *NodeCache) DeleteRoute(nodeID, name string) error {
	return n.GetOrCreate(nodeID).route.DeleteResource(name)
}

// Resources returns all resources for a node grouped by type URL.
func (n *NodeCache) Resources(nodeID string) map[string]map[string]cachetypes.Resource {
	n.mu.RLock()
	entry, ok := n.nodes[NodeID(nodeID)]
	n.mu.RUnlock()

	if !ok {
		return nil
	}

	return map[string]map[string]cachetypes.Resource{
		resourcev3.ClusterType:  entry.cluster.GetResources(),
		resourcev3.EndpointType: entry.endpoint.GetResources(),
		resourcev3.ListenerType: entry.listener.GetResources(),
		resourcev3.RouteType:    entry.route.GetResources(),
	}
}
