package endpoint

import (
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	endpointpb "github.com/envoyproxy/go-control-plane/envoy/config/endpoint/v3"

	"xds-envoy/core/types"
)

func NewEndpoint(clusterName string, endpoints ...types.EndpointSpec) *endpointpb.ClusterLoadAssignment {
	endpont := &endpointpb.ClusterLoadAssignment{
		ClusterName: clusterName,
		Endpoints:   []*endpointpb.LocalityLbEndpoints{},
	}

	for _, item := range endpoints {
		end := endpointpb.LocalityLbEndpoints{
			LbEndpoints: []*endpointpb.LbEndpoint{
				{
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
				},
			},
		}

		endpont.Endpoints = append(endpont.Endpoints, &end)
	}

	return endpont
}
