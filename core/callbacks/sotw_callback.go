package callbacks

import (
	"context"
	"sync"
	"xds-envoy-plane/core"
	"xds-envoy-plane/core/resource"
	"xds-envoy-plane/pkg/logx"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	discoveryv3 "github.com/envoyproxy/go-control-plane/envoy/service/discovery/v3"
	"github.com/envoyproxy/go-control-plane/pkg/server/v3"
)

var _ server.Callbacks = (*XdsCallbacks)(nil)

type XdsCallbacks struct {
	mu            sync.RWMutex
	StreamRequest resource.StreamRequest
	envoys        map[string]*core.NodeInfo
	streamMap     map[int64]string // streamID -> nodeID
}

func (cb *XdsCallbacks) GetNodeIDs(tenantID string) []string {
	cb.mu.RLock()
	defer cb.mu.RUnlock()

	ids := make([]string, 0)

	for _, n := range cb.envoys {
		if !n.Connected {
			continue
		}

		if n.TenantID == tenantID || n.NodeID == tenantID {
			ids = append(ids, n.NodeID)
		}
	}

	return ids
}

func (cb *XdsCallbacks) ListNodes() []core.NodeInfo {
	cb.mu.RLock()
	defer cb.mu.RUnlock()

	result := make([]core.NodeInfo, 0, len(cb.envoys))

	for _, v := range cb.envoys {
		result = append(result, *v)
	}

	return result
}

func NewXdsCallbacks(streamRequest resource.StreamRequest) *XdsCallbacks {
	return &XdsCallbacks{
		StreamRequest: streamRequest,
		envoys:        make(map[string]*core.NodeInfo),
		streamMap:     make(map[int64]string),
	}
}

func (x *XdsCallbacks) OnStreamOpen(ctx context.Context, streamId int64, typeURL string) error {
	logx.Infof("OnStreamOpen: streamId=%d, typeURL=%s", streamId, typeURL)

	return nil
}

func (x *XdsCallbacks) OnDeltaStreamOpen(ctx context.Context, streamId int64, typeURL string) error {
	logx.Infof("OnDeltaStreamOpen: streamId=%d, typeURL=%s", streamId, typeURL)

	return nil
}

func (x *XdsCallbacks) OnStreamDeltaRequest(_ context.Context, streamID int64, req *discoveryv3.DeltaDiscoveryRequest) error {
	logx.Infof("OnStreamDeltaRequest: streamId=%d, NodeId=%s, typeURL=%s", streamID, req.Node.GetId(), req.GetTypeUrl())

	return nil
}

func (x *XdsCallbacks) OnStreamResponse(ctx context.Context, streamId int64, req *discoveryv3.DiscoveryRequest, res *discoveryv3.DiscoveryResponse) {
	// logx.Infof("OnStreamResponse: streamId=%d, NodeId=%s, typeURL=%s, push_version=%s", streamId, req.Node.GetId(), req.GetTypeUrl(), res.VersionInfo)
}

func (x *XdsCallbacks) OnStreamDeltaResponse(_ context.Context, streamId int64, req *discoveryv3.DeltaDiscoveryRequest, res *discoveryv3.DeltaDiscoveryResponse) {
	logx.Infof("OnStreamDeltaResponse: streamId=%d, NodeId=%s, typeURL=%s", streamId, req.Node.GetId(), req.GetTypeUrl())
}

func (x *XdsCallbacks) OnStreamRequest(_ context.Context, streamID int64, req *discoveryv3.DiscoveryRequest) error {
	if req.Node == nil {
		return nil
	}

	nodeID := req.Node.GetId()

	x.mu.Lock()
	defer x.mu.Unlock()

	x.streamMap[streamID] = nodeID

	info, exists := x.envoys[nodeID]

	if !exists || !info.Connected {
		if _info := CreateConnector(streamID, req.Node); _info != nil {
			_info.TenantID = core.ResolveTenant(_info.TenantID, _info.NodeID)
			x.envoys[nodeID] = _info

			x.StreamRequest.OnStreamRequest(_info)
		}
	}

	// ACK / NACK
	if req.ErrorDetail != nil {
		logx.Errorf("❌ NACK: node=%s, type=%s, err=%s",
			nodeID, req.TypeUrl, req.ErrorDetail.Message,
		)
	} else if req.VersionInfo == "" {
		logx.Infof("📥 InitialRequest: node=%s, type=%s",
			nodeID, req.TypeUrl,
		)
	} else {
		// logx.Infof("✅ ACK: node=%s type=%s, version=%s",
		// 	nodeID, req.TypeUrl, req.VersionInfo,
		// )
	}

	return nil
}

func (x *XdsCallbacks) OnDeltaStreamClosed(_ context.Context, streamID int64, node *corev3.Node) {
	logx.Infof("OnDeltaStreamClosed, not support!: streamId=%d, NodeId=%s", streamID, node.GetId())
}

func (x *XdsCallbacks) OnFetchRequest(ctx context.Context, req *discoveryv3.DiscoveryRequest) error {
	logx.Infof("OnFetchRequest: NodeId=%s, typeURL=%s", req.Node.GetId(), req.GetTypeUrl())

	return nil
}

func (x *XdsCallbacks) OnFetchResponse(req *discoveryv3.DiscoveryRequest, res *discoveryv3.DiscoveryResponse) {
	logx.Infof("OnFetchResponse: NodeId=%s, typeURL=%s", req.Node.GetId(), req.GetTypeUrl())
}

func (x *XdsCallbacks) OnStreamClosed(_ context.Context, streamID int64, node *corev3.Node) {
	x.mu.Lock()
	defer x.mu.Unlock()

	nodeId := x.streamMap[streamID]

	for _, item := range x.envoys {
		if item.NodeID == nodeId {
			item.Connected = false
		}
	}

	logx.Infof("OnStreamClosed: streamId=%d, NodeId=%s", streamID, node.GetId())
}
