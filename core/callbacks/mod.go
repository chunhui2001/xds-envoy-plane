package callbacks

import (
	"context"
	"sync"
	"xds-envoy/pkg/logx"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	discoveryv3 "github.com/envoyproxy/go-control-plane/envoy/service/discovery/v3"
	"github.com/envoyproxy/go-control-plane/pkg/server/v3"
)

var _ server.Callbacks = (*XdsCallbacks)(nil)

type XdsCallbacks struct {
	mu        sync.RWMutex
	streamMap map[int64]string // streamID -> nodeID
}

func NewXdsCallbacks() *XdsCallbacks {
	return &XdsCallbacks{
		streamMap: make(map[int64]string),
	}
}

func (x *XdsCallbacks) OnDeltaStreamClosed(streamId int64, node *corev3.Node) {
	logx.Infof("OnDeltaStreamClosed: streamId=%d, NodeId=%s", streamId, node.GetId())
}

func (x *XdsCallbacks) OnDeltaStreamOpen(ctx context.Context, streamId int64, typeURL string) error {
	logx.Infof("OnDeltaStreamOpen: streamId=%d, typeURL=%s", streamId, typeURL)

	return nil
}

func (x *XdsCallbacks) OnFetchRequest(ctx context.Context, req *discoveryv3.DiscoveryRequest) error {
	logx.Infof("OnFetchRequest: NodeId=%s, typeURL=%s", req.Node.GetId(), req.GetTypeUrl())

	return nil
}

func (x *XdsCallbacks) OnFetchResponse(req *discoveryv3.DiscoveryRequest, res *discoveryv3.DiscoveryResponse) {
	logx.Infof("OnFetchResponse: NodeId=%s, typeURL=%s", req.Node.GetId(), req.GetTypeUrl())
}

func (x *XdsCallbacks) OnStreamClosed(streamId int64, node *corev3.Node) {
	logx.Infof("OnFetchResponse: streamId=%d, NodeId=%s", streamId, node.GetId())
}

func (x *XdsCallbacks) OnStreamDeltaRequest(streamId int64, req *discoveryv3.DeltaDiscoveryRequest) error {
	logx.Infof("OnStreamDeltaRequest: streamId=%d, NodeId=%s, typeURL=%s", streamId, req.Node.GetId(), req.GetTypeUrl())

	return nil
}

func (x *XdsCallbacks) OnStreamDeltaResponse(streamId int64, req *discoveryv3.DeltaDiscoveryRequest, res *discoveryv3.DeltaDiscoveryResponse) {
	logx.Infof("OnStreamDeltaResponse: streamId=%d, NodeId=%s, typeURL=%s", streamId, req.Node.GetId(), req.GetTypeUrl())
}

func (x *XdsCallbacks) OnStreamOpen(ctx context.Context, streamId int64, typeURL string) error {
	logx.Infof("OnStreamOpen: streamId=%d, typeURL=%s", streamId, typeURL)

	return nil
}

func (x *XdsCallbacks) OnStreamRequest(streamId int64, req *discoveryv3.DiscoveryRequest) error {
	logx.Infof("OnStreamRequest: streamId=%d, NodeId=%s, typeURL=%s", streamId, req.Node.GetId(), req.GetTypeUrl())

	return nil
}

func (x *XdsCallbacks) OnStreamResponse(ctx context.Context, streamId int64, req *discoveryv3.DiscoveryRequest, res *discoveryv3.DiscoveryResponse) {
	logx.Infof("OnStreamRequest: streamId=%d, NodeId=%s, typeURL=%s", streamId, req.Node.GetId(), req.GetTypeUrl())
}
