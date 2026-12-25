package callbacks

import (
	"context"
	"sync"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	discovery "github.com/envoyproxy/go-control-plane/envoy/service/discovery/v3"
	serverv3 "github.com/envoyproxy/go-control-plane/pkg/server/v3"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/resource"
	"xds-envoy-plane/pkg/logx"
)

type NodeID string
type TenantID string

type DeltaCallback struct {
	Callback serverv3.CallbackFuncs
	mu       sync.RWMutex
	streams  map[NodeID]*core.NodeInfo
	nodes    map[TenantID]map[NodeID]bool
}

func (c *DeltaCallback) Streams() map[NodeID]*core.NodeInfo {
	c.mu.RLock()
	defer c.mu.RUnlock()

	out := make(map[NodeID]*core.NodeInfo, len(c.streams))
	for k, v := range c.streams {
		copy := *v
		out[k] = &copy
	}

	return out
}

func (c *DeltaCallback) GetNodeIDs(tenantID string) []string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	result := make([]string, 0)

	if val, ok := c.nodes[TenantID(tenantID)]; ok {
		for node, connected := range val {
			if connected {
				result = append(result, string(node))
			}
		}
	}

	if len(result) == 0 {
		if val, ok := c.streams[NodeID(tenantID)]; ok && val.Connected {
			result = append(result, tenantID)
		}
	}

	return result
}

func NewDeltaCallback(streamRequest resource.StreamRequest) *DeltaCallback {
	cb := &DeltaCallback{
		streams: make(map[NodeID]*core.NodeInfo),
		nodes:   make(map[TenantID]map[NodeID]bool),
	}

	cb.Callback = serverv3.CallbackFuncs{
		DeltaStreamOpenFunc: func(_ context.Context, streamID int64, typeURL string) error {
			logx.Infof("DeltaStreamOpen: streamID=%d, type=%s", streamID, typeURL)

			return nil
		},
		StreamDeltaRequestFunc: func(_ context.Context, streamID int64, req *discovery.DeltaDiscoveryRequest) error {
			if req.GetErrorDetail() != nil {
				logx.Infof("StreamDeltaRequest-NACK: streamID=%d, type=%s, node=%s, error=%s",
					streamID, req.GetTypeUrl(), req.GetNode().GetId(), req.GetErrorDetail().GetMessage())

				return nil
			}

			if req.GetNode() == nil {
				return nil
			}

			cb.mu.Lock()
			defer cb.mu.Unlock()

			if val, exists := cb.streams[NodeID(req.GetNode().GetId())]; !exists || !val.Connected {
				if _info := CreateConnector(streamID, req.Node); _info != nil {
					_info.TenantID = core.ResolveTenant(_info.TenantID, _info.NodeID)
					cb.streams[NodeID(req.GetNode().GetId())] = _info

					if _, ok := cb.nodes[TenantID(_info.TenantID)]; !ok {
						cb.nodes[TenantID(_info.TenantID)] = make(map[NodeID]bool)
					}

					cb.nodes[TenantID(_info.TenantID)][NodeID(_info.NodeID)] = true

					streamRequest.OnStreamRequest(_info)
				}
			}

			logx.Infof("StreamDeltaRequest-ACK: streamID=%d, type=%s, cluster=%s, nodeID=%s, nonce=%s",
				streamID, req.GetTypeUrl(), req.GetNode().Cluster, req.GetNode().GetId(), req.GetResponseNonce())

			return nil
		},
		StreamDeltaResponseFunc: func(_ context.Context, streamID int64, req *discovery.DeltaDiscoveryRequest, resp *discovery.DeltaDiscoveryResponse) {
			logx.Infof("StreamDeltaResponse: streamID=%d, type=%s, resources=%d, removed=%d, nonce=%s",
				streamID, resp.GetTypeUrl(), len(resp.GetResources()), len(resp.GetRemovedResources()), resp.GetNonce())
		},
		DeltaStreamClosedFunc: func(_ context.Context, streamID int64, node *corev3.Node) {
			cb.mu.Lock()
			defer cb.mu.Unlock()

			if val, ok := cb.streams[NodeID(node.GetId())]; ok {
				logx.Infof("DeltaStreamClosed: TenantID=%s, NodeID=%s, streamID=%d", val.TenantID, node.GetId(), streamID)

				val.Connected = false
				if byTenant, ok := cb.nodes[TenantID(val.TenantID)]; ok {
					byTenant[NodeID(val.NodeID)] = false
				}
			}
		},
	}

	return cb
}
