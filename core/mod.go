package core

import (
	"strings"
	"time"

	serverv3 "github.com/envoyproxy/go-control-plane/pkg/server/v3"
	"xds-envoy-plane/core/types"
)

// 每个 Envoy 的状态
type NodeInfo struct {
	StreamID         int64
	TenantID         string
	NodeID           string
	BuildVersion     string
	Region           string
	Zone             string
	SubZone          string
	Connected        bool
	LastSeen         time.Time
	ListenersOutside string
	ListenersInside  string
}

type ADSServer interface {
	GetServer() serverv3.Server
	PushSnapshot(nodeID string) error
	ListNodes() []NodeInfo

	AddRDsListener(tenantID string, listenerName string, spec *types.ListenerSpec)
	DelRDsListener(tenantID string, listenerName string)

	AddCluster(tenantID string, clusterName string, spec *types.ClusterSpec, updateRoutes map[string][]types.RouteSpec, endpoints ...types.EndpointSpec)
	AddEndpoint(tenantID string, discoverType string, clusterName string, protocol string, spec ...types.EndpointSpec)
	AddRoute(tenantID string, routeName string, spec ...types.RouteSpec)
}

func (n *NodeInfo) ServerListener(val string) string {
	for s := range strings.SplitSeq(val, ",") {
		if after, ok := strings.CutPrefix(strings.TrimSpace(s), "server://"); ok {

			return "http://" + after
		}
	}

	return "--"
}

func (n *NodeInfo) AdminListener(val string) string {
	for s := range strings.SplitSeq(val, ",") {
		if after, ok := strings.CutPrefix(strings.TrimSpace(s), "admin://"); ok {

			return "http://" + after
		}
	}

	return "--"
}

func (n *NodeInfo) PlaneListener(val string) string {
	for s := range strings.SplitSeq(val, ",") {
		if after, ok := strings.CutPrefix(strings.TrimSpace(s), "plane://"); ok {

			return "http://" + after
		}
	}

	return "--"
}

func (n *NodeInfo) GrpcListener(val string) string {
	for s := range strings.SplitSeq(val, ",") {
		if after, ok := strings.CutPrefix(strings.TrimSpace(s), "grpc://"); ok {

			return "grpc://" + after
		}
	}

	return "--"
}
