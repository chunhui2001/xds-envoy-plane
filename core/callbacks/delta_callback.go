package callbacks

import (
	"context"
	"sync"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	discovery "github.com/envoyproxy/go-control-plane/envoy/service/discovery/v3"
	serverv3 "github.com/envoyproxy/go-control-plane/pkg/server/v3"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/nodereg"
	"xds-envoy-plane/core/resource"
	"xds-envoy-plane/pkg/conf"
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
		StreamDeltaRequestFunc: func(ctx context.Context, streamID int64, req *discovery.DeltaDiscoveryRequest) error {
			if req.GetErrorDetail() != nil {
				logx.Infof("StreamDeltaRequest-NACK: streamID=%d, type=%s, node=%s, error=%s",
					streamID, req.GetTypeUrl(), req.GetNode().GetId(), req.GetErrorDetail().GetMessage())
				cb.touchIfConnected(req.GetNode().GetId())

				return nil
			}

			if req.GetNode() == nil {
				return nil
			}

			info := CreateConnector(streamID, req.Node)
			if info == nil {
				return nil
			}

			info.TenantID = core.ResolveTenant(info.TenantID, info.NodeID)
			if conf.Conf != nil {
				info.PlaneID = conf.Conf.Server.EffectivePlaneID()
			}
			info.ConnectedLocalIP = nodereg.ConnectedLocalIP(ctx)
			if info.ConnectedLocalIP == "" {
				cb.mu.RLock()
				if val, exists := cb.streams[NodeID(info.NodeID)]; exists {
					info.ConnectedLocalIP = val.ConnectedLocalIP
				}
				cb.mu.RUnlock()
			}
			nodereg.AttachPlaneURLs(info)

			opened := false
			cb.mu.Lock()
			if val, exists := cb.streams[NodeID(info.NodeID)]; !exists || !val.Connected {
				cb.streams[NodeID(info.NodeID)] = info
				if _, ok := cb.nodes[TenantID(info.TenantID)]; !ok {
					cb.nodes[TenantID(info.TenantID)] = make(map[NodeID]bool)
				}
				cb.nodes[TenantID(info.TenantID)][NodeID(info.NodeID)] = true
				opened = true
			} else {
				val.LastSeen = info.LastSeen
				val.PlaneID = info.PlaneID
				if info.ConnectedLocalIP != "" {
					val.ConnectedLocalIP = info.ConnectedLocalIP
				}
				val.ListenersInside = info.ListenersInside
				val.ListenersOutside = info.ListenersOutside
				info = val
			}
			cb.mu.Unlock()

			if opened {
				streamRequest.OnStreamRequest(info)
			}

			nodereg.Touch(info)

			logx.Infof("StreamDeltaRequest-ACK: streamID=%d, type=%s, cluster=%s, nodeID=%s, nonce=%s",
				streamID, req.GetTypeUrl(), req.GetNode().Cluster, req.GetNode().GetId(), req.GetResponseNonce())

			return nil
		},
		StreamDeltaResponseFunc: func(_ context.Context, streamID int64, req *discovery.DeltaDiscoveryRequest, resp *discovery.DeltaDiscoveryResponse) {
			logx.Infof("StreamDeltaResponse: streamID=%d, type=%s, resources=%d, removed=%d, nonce=%s",
				streamID, resp.GetTypeUrl(), len(resp.GetResources()), len(resp.GetRemovedResources()), resp.GetNonce())
		},
		DeltaStreamClosedFunc: func(_ context.Context, streamID int64, node *corev3.Node) {
			var tenantID, nodeID string
			cb.mu.Lock()
			if val, ok := cb.streams[NodeID(node.GetId())]; ok {
				logx.Infof("DeltaStreamClosed: TenantID=%s, NodeID=%s, streamID=%d", val.TenantID, node.GetId(), streamID)

				val.Connected = false
				tenantID, nodeID = val.TenantID, val.NodeID
				if byTenant, ok := cb.nodes[TenantID(val.TenantID)]; ok {
					byTenant[NodeID(val.NodeID)] = false
				}
			}
			cb.mu.Unlock()

			nodereg.Remove(tenantID, nodeID)
		},
	}

	go cb.heartbeat()

	return cb
}

func (c *DeltaCallback) touchIfConnected(nodeID string) {
	if nodeID == "" {
		return
	}

	c.mu.RLock()
	val := c.streams[NodeID(nodeID)]
	c.mu.RUnlock()
	if val != nil && val.Connected {
		nodereg.Touch(val)
	}
}

// heartbeat 在 Envoy 空闲不再发 DeltaRequest 时仍刷新 Redis last_seen，
// 避免其它副本 List 超过 StaleAfter 后把数据面从 UI 抹掉。
func (c *DeltaCallback) heartbeat() {
	ticker := time.NewTicker(nodereg.HeartbeatEvery)
	defer ticker.Stop()

	for range ticker.C {
		for _, n := range c.Streams() {
			if n != nil && n.Connected {
				nodereg.Touch(n)
			}
		}
	}
}
