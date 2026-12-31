package core

import (
	"strings"
	"time"

	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/conf"

	serverv3 "github.com/envoyproxy/go-control-plane/pkg/server/v3"
)

// 每个 Envoy 的状态
type NodeInfo struct {
	StreamID         int64
	TenantID         string
	NodeID           string
	PlaneID          string
	BuildVersion     string
	Region           string
	Zone             string
	SubZone          string
	Connected        bool
	LastSeen         time.Time
	ListenersOutside string
	ListenersInside  string
	ConnectedLocalIP string
}

// ResolveTenant returns tenantID if set, otherwise nodeID.
func ResolveTenant(tenantID, nodeID string) string {
	if tenantID != "" {
		return tenantID
	}

	return nodeID
}

type ADSServer interface {
	GetServer() serverv3.Server
	PushSnapshot(tenantID string) error
	ListNodes() []NodeInfo

	AddRDsListener(tenantID string, listener *conf.ListenerConf, spec *types.ListenerSpec, updateRoutes map[string][]types.RouteSpec)
	DelRDsListener(tenantID string, listenerName string)

	AddCluster(tenantID string, clusterName string, spec *types.ClusterSpec, updateRoutes map[string][]types.RouteSpec, endpoints ...types.EndpointSpec)
	DelCluster(tenantID string, clusterName string)

	AddEndpoint(tenantID string, discoverType string, clusterName string, protocol string, spec ...types.EndpointSpec)
	AddRoute(tenantID string, routeName string, spec ...types.RouteSpec)
	DelRoute(tenantID string, routeName string)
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
