package callbacks

import (
	"context"
	"fmt"
	"sync"
	"time"
	"xds-envoy-plane/core/resource"
	"xds-envoy-plane/entities"
	"xds-envoy-plane/pkg/logx"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	discoveryv3 "github.com/envoyproxy/go-control-plane/envoy/service/discovery/v3"
	"github.com/envoyproxy/go-control-plane/pkg/server/v3"
)

var _ server.Callbacks = (*XdsCallbacks)(nil)

type XdsCallbacks struct {
	mu            sync.RWMutex
	StreamRequest resource.StreamRequest
	envoys        map[string]*entities.EnvoyInfo
	streamMap     map[int64]string // streamID -> nodeID
}

func (cb *XdsCallbacks) ListEnvoys() []entities.EnvoyInfo {
	cb.mu.RLock()
	defer cb.mu.RUnlock()

	result := make([]entities.EnvoyInfo, 0, len(cb.envoys))

	for _, v := range cb.envoys {
		result = append(result, *v)
	}

	return result
}

func NewXdsCallbacks(streamRequest resource.StreamRequest) *XdsCallbacks {
	return &XdsCallbacks{
		StreamRequest: streamRequest,
		envoys:        make(map[string]*entities.EnvoyInfo),
		streamMap:     make(map[int64]string),
	}
}

func (x *XdsCallbacks) OnDeltaStreamClosed(streamID int64, node *corev3.Node) {
	logx.Infof("OnDeltaStreamClosed, not support!: streamId=%d, NodeId=%s", streamID, node.GetId())
}

func (x *XdsCallbacks) OnDeltaStreamOpen(ctx context.Context, streamId int64, typeURL string) error {
	logx.Warnf("Delta xDS not supported, ignoring")

	return nil
}

func (x *XdsCallbacks) OnFetchRequest(ctx context.Context, req *discoveryv3.DiscoveryRequest) error {
	logx.Infof("OnFetchRequest: NodeId=%s, typeURL=%s", req.Node.GetId(), req.GetTypeUrl())

	return nil
}

func (x *XdsCallbacks) OnFetchResponse(req *discoveryv3.DiscoveryRequest, res *discoveryv3.DiscoveryResponse) {
	logx.Infof("OnFetchResponse: NodeId=%s, typeURL=%s", req.Node.GetId(), req.GetTypeUrl())
}

func (x *XdsCallbacks) OnStreamClosed(streamID int64, node *corev3.Node) {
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

func (x *XdsCallbacks) OnStreamDeltaRequest(streamID int64, req *discoveryv3.DeltaDiscoveryRequest) error {
	logx.Warnf("Delta xDS request ignored")

	return nil
}

func (x *XdsCallbacks) OnStreamDeltaResponse(streamId int64, req *discoveryv3.DeltaDiscoveryRequest, res *discoveryv3.DeltaDiscoveryResponse) {
	logx.Infof("OnStreamDeltaResponse: streamId=%d, NodeId=%s, typeURL=%s", streamId, req.Node.GetId(), req.GetTypeUrl())
}

func (x *XdsCallbacks) OnStreamOpen(ctx context.Context, streamId int64, typeURL string) error {
	logx.Infof("OnStreamOpen: streamId=%d, typeURL=%s", streamId, typeURL)

	return nil
}

func (x *XdsCallbacks) OnStreamRequest(streamID int64, req *discoveryv3.DiscoveryRequest) error {
	if req.Node == nil {
		return nil
	}

	version := req.Node.GetUserAgentVersion()
	// name := node.GetUserAgentName()
	region := req.Node.Locality.Region
	zone := req.Node.Locality.Zone
	subzone := req.Node.Locality.SubZone

	if version == "" && req.Node.GetUserAgentBuildVersion() != nil {
		v := req.Node.GetUserAgentBuildVersion().Version

		version = fmt.Sprintf("%d.%d.%d", v.GetMajorNumber(), v.GetMinorNumber(), v.GetPatch())
	}

	nodeID := req.Node.GetId()
	adminAddr := extractAdminAddr(req.Node)
	serverAddr := extractServerPort(req.Node)

	x.mu.Lock()
	defer x.mu.Unlock()

	x.streamMap[streamID] = nodeID

	info, exists := x.envoys[nodeID]

	if !exists || !info.Connected {
		info = &entities.EnvoyInfo{
			StreamID: streamID,
			NodeID:   nodeID,
		}

		x.envoys[nodeID] = info

		x.StreamRequest.OnStreamRequest(nodeID)
	}

	info.ServerAddr = serverAddr
	info.AdminAddr = adminAddr
	info.Connected = true
	info.LastSeen = time.Now()
	info.BuildVersion = version
	info.Region = region
	info.Zone = zone
	info.SubZone = subzone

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

func (x *XdsCallbacks) OnStreamResponse(ctx context.Context, streamId int64, req *discoveryv3.DiscoveryRequest, res *discoveryv3.DiscoveryResponse) {
	// logx.Infof("OnStreamResponse: streamId=%d, NodeId=%s, typeURL=%s, push_version=%s", streamId, req.Node.GetId(), req.GetTypeUrl(), res.VersionInfo)
}

func extractAdminAddr(node *corev3.Node) string {
	meta := node.GetMetadata()

	if meta == nil {
		return ""
	}

	fields := meta.GetFields()

	hostVal, ok1 := fields["admin_host"]
	portVal, ok2 := fields["admin_port"]

	if !ok1 || !ok2 {
		return ""
	}

	host := hostVal.GetStringValue()
	port := portVal.GetNumberValue()

	if host == "" || port == 0 {
		return ""
	}

	return fmt.Sprintf("%s:%d", host, int(port))
}

func extractServerPort(node *corev3.Node) string {
	meta := node.GetMetadata()

	if meta == nil {
		return ""
	}

	fields := meta.GetFields()

	hostVal, ok1 := fields["server_host"]
	portVal, ok2 := fields["server_port"]

	if !ok1 || !ok2 {
		return ""
	}

	host := hostVal.GetStringValue()
	port := portVal.GetNumberValue()

	if host == "" || port == 0 {
		return ""
	}

	return fmt.Sprintf("%s:%d", host, int(port))
}
