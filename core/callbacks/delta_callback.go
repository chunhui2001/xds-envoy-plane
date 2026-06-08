package callbacks

import (
	"context"
	"log"
	"sync"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	discovery "github.com/envoyproxy/go-control-plane/envoy/service/discovery/v3"
	serverv3 "github.com/envoyproxy/go-control-plane/pkg/server/v3"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/resource"
	"xds-envoy-plane/pkg/logx"
)

var mu sync.RWMutex
var streams map[NodeID]*core.NodeInfo = make(map[NodeID]*core.NodeInfo)
var nodes map[TenantID]map[NodeID]bool = make(map[TenantID]map[NodeID]bool)

type NodeID string
type TenantID string

type DeltaCallback struct {
	Callback serverv3.CallbackFuncs
}

func (c *DeltaCallback) Streams() map[NodeID]*core.NodeInfo {
	return streams
}

func (c *DeltaCallback) GetNodeIDs(tenantID string) []string {
	result := make([]string, 0)

	if val, ok := nodes[TenantID(tenantID)]; ok {

		for node, connected := range val {
			if connected {
				result = append(result, string(node))
			}
		}
	}

	return result
}

func NewDeltaCallback(streamRequest resource.StreamRequest) *DeltaCallback {
	var _cb *DeltaCallback = nil

	_fn := serverv3.CallbackFuncs{
		DeltaStreamOpenFunc: func(_ context.Context, streamID int64, typeURL string) error {
			logx.Infof("DeltaStreamOpen: streamID=%d, type=%s", streamID, typeURL)

			return nil
		},
		StreamDeltaRequestFunc: func(streamID int64, req *discovery.DeltaDiscoveryRequest) error {
			if req.GetErrorDetail() != nil {
				logx.Infof("StreamDeltaRequest-NACK: streamID=%d, type=%s, node=%s, error=%s",
					streamID, req.GetTypeUrl(), req.GetNode().GetId(), req.GetErrorDetail().GetMessage())

				return nil
			}

			if req.GetNode() == nil {
				return nil
			}

			mu.Lock()
			defer mu.Unlock()

			if val, exists := streams[NodeID(req.GetNode().GetId())]; !exists || !val.Connected {
				if _info := CreateConnector(streamID, req.Node); _info != nil {
					streams[NodeID(req.GetNode().GetId())] = _info

					if _, ok := nodes[TenantID(_info.TenantID)]; !ok {
						nodes[TenantID(_info.TenantID)] = make(map[NodeID]bool)
					}

					nodes[TenantID(_info.TenantID)][NodeID(_info.NodeID)] = true

					streamRequest.OnStreamRequest(_info)
				}
			}

			logx.Infof("StreamDeltaRequest-ACK: streamID=%d, type=%s, cluster=%s, nodeID=%s, nonce=%s",
				streamID, req.GetTypeUrl(), req.GetNode().Cluster, req.GetNode().GetId(), req.GetResponseNonce())

			return nil
		},
		StreamDeltaResponseFunc: func(streamID int64, req *discovery.DeltaDiscoveryRequest, resp *discovery.DeltaDiscoveryResponse) {
			logx.Infof("StreamDeltaResponse: streamID=%d, type=%s, resources=%d, removed=%d, nonce=%s",
				streamID, resp.GetTypeUrl(), len(resp.GetResources()), len(resp.GetRemovedResources()), resp.GetNonce())
		},
		DeltaStreamClosedFunc: func(streamID int64, node *corev3.Node) {
			mu.Lock()
			defer mu.Unlock()

			if val, ok := streams[NodeID(node.GetId())]; ok {
				log.Printf("DeltaStreamClosed: TenantID=%s, NodeID=%s, streamID=%d", val.TenantID, node.GetId(), streamID)

				streams[NodeID(node.GetId())].Connected = false
				nodes[TenantID(val.TenantID)][NodeID(val.NodeID)] = false
			}
		},
	}

	_cb = &DeltaCallback{
		Callback: _fn,
	}

	return _cb
}
