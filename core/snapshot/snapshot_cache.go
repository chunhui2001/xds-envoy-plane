package snapshot

import (
	"context"
	"fmt"
	"sync"

	cache "github.com/envoyproxy/go-control-plane/pkg/cache/v3"
	resource "github.com/envoyproxy/go-control-plane/pkg/resource/v3"
)

type CompositeCache struct {
	mu sync.RWMutex

	nodes map[string]*NodeCache
}

type NodeCache struct {
	Listener *cache.LinearCache
	Cluster  *cache.LinearCache
	Route    *cache.LinearCache
	Endpoint *cache.LinearCache
}

func NewCompositeCache() *CompositeCache {
	return &CompositeCache{
		nodes: make(map[string]*NodeCache),
	}
}

func (c *CompositeCache) GetNode(nodeID string) *NodeCache {
	c.mu.Lock()
	defer c.mu.Unlock()

	if node, ok := c.nodes[nodeID]; ok {
		return node
	}

	node := &NodeCache{
		Listener: cache.NewLinearCache(resource.ListenerType),
		Cluster:  cache.NewLinearCache(resource.ClusterType),
		Route:    cache.NewLinearCache(resource.RouteType),
		Endpoint: cache.NewLinearCache(resource.EndpointType),
	}

	c.nodes[nodeID] = node

	return node
}

func (c *CompositeCache) CreateWatch(
	req *cache.Request,
	state cache.Subscription,
	value chan cache.Response,
) (func(), error) {
	node := c.GetNode(req.Node.Id)

	switch req.TypeUrl {
	case resource.ListenerType:
		return node.Listener.CreateWatch(req, state, value)
	case resource.ClusterType:
		return node.Cluster.CreateWatch(req, state, value)
	case resource.RouteType:
		return node.Route.CreateWatch(req, state, value)
	case resource.EndpointType:
		return node.Endpoint.CreateWatch(req, state, value)

	default:
		return nil, nil
	}
}

func (c *CompositeCache) CreateDeltaWatch(
	req *cache.DeltaRequest,
	state cache.Subscription,
	value chan cache.DeltaResponse,
) (func(), error) {
	return nil, fmt.Errorf("delta xDS not supported (SOTW only)")
}

func (c *CompositeCache) Fetch(
	ctx context.Context,
	req *cache.Request,
) (cache.Response, error) {
	node := c.GetNode(req.Node.Id)

	switch req.TypeUrl {
	case resource.ListenerType:
		return node.Listener.Fetch(ctx, req)
	case resource.ClusterType:
		return node.Cluster.Fetch(ctx, req)
	case resource.RouteType:
		return node.Route.Fetch(ctx, req)
	case resource.EndpointType:
		return node.Endpoint.Fetch(ctx, req)

	default:
		return nil, nil
	}
}
