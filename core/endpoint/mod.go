package endpoint

import (
	"strings"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	endpointpb "github.com/envoyproxy/go-control-plane/envoy/config/endpoint/v3"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/utils"
)

func NewEndpoint(clusterName string, discoverType string, protocol string, endpoints ...types.EndpointSpec) *endpointpb.ClusterLoadAssignment {
	lbEndpoints := []*endpointpb.LbEndpoint{}

	for _, item := range endpoints {
		_endpoint := &endpointpb.LbEndpoint{
			// HealthStatus: corev3.HealthStatus_UNHEALTHY,
			HostIdentifier: &endpointpb.LbEndpoint_Endpoint{
				Endpoint: &endpointpb.Endpoint{
					Address: &corev3.Address{
						Address: &corev3.Address_SocketAddress{
							SocketAddress: &corev3.SocketAddress{
								Address: item.Address,
								PortSpecifier: &corev3.SocketAddress_PortValue{
									PortValue: item.PortValue,
								},
							},
						},
					},
				},
			},
			Metadata: &corev3.Metadata{
				FilterMetadata: map[string]*structpb.Struct{
					"edpt.envoy.lb": {
						Fields: map[string]*structpb.Value{
							"protocol": {Kind: &structpb.Value_StringValue{StringValue: strings.ToLower(protocol)}},
						},
					},
				},
			},
		}

		// 40 / (40 + 40 + 80) = 25%
		// 40 / (40 + 40 + 80) = 25%
		// 80 / (40 + 40 + 80) = 50%
		if item.Weight == 0 {
			// _endpoint.HealthStatus = corev3.HealthStatus_UNHEALTHY
		} else {
			// 健康 = 100
			// 轻微异常 = 50
			// 严重异常 = 10
			// 不可用 = 0
			_endpoint.LoadBalancingWeight = wrapperspb.UInt32(item.Weight)
		}

		// subset metadata, 必须：envoy.lb
		// route metadata_match, 也必须：envoy.lb
		// 处理对内集群或对外集群
		// if item.LbRole != "" {
		// 	switch item.LbRole {
		// 	case "internal":
		// 		_endpoint.Metadata.FilterMetadata["envoy.lb"] = &structpb.Struct{
		// 			Fields: map[string]*structpb.Value{
		// 				"role": {Kind: &structpb.Value_StringValue{StringValue: "internal"}},
		// 			},
		// 		}
		// 	case "external":
		// 		_endpoint.Metadata.FilterMetadata["envoy.lb"] = &structpb.Struct{
		// 			Fields: map[string]*structpb.Value{
		// 				"role": {Kind: &structpb.Value_StringValue{StringValue: "external"}},
		// 			},
		// 		}
		// 	default:
		// 		_endpoint.Metadata.FilterMetadata["envoy.lb"] = &structpb.Struct{
		// 			Fields: map[string]*structpb.Value{
		// 				"role": {Kind: &structpb.Value_StringValue{StringValue: "normal"}},
		// 			},
		// 		}
		// 	}
		// }

		lbEndpoints = append(lbEndpoints, _endpoint)
	}

	// priority = 0  → 主节点（primary）
	// priority = 1  → 备用节点（failover）
	// priority = 2  → 备用备用节点
	lbEndpoint := &endpointpb.LocalityLbEndpoints{
		Priority:    0,
		LbEndpoints: lbEndpoints,
	}

	logx.Infof("🪢 Added Endpoint: clusterName=%s, discoverType=%s, size=%d, spec=%s", clusterName, discoverType, len(lbEndpoints), utils.ToJsonString(endpoints))

	return &endpointpb.ClusterLoadAssignment{
		ClusterName: clusterName,
		Endpoints: []*endpointpb.LocalityLbEndpoints{
			lbEndpoint,
		},
	}
}
