package listener

import (
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	listenerpb "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"

	"xds-envoy/core/hcm"
	"xds-envoy/core/types"
	"xds-envoy/pkg/logx"
	"xds-envoy/pkg/utils"
)

func NewDirectListener(
	spec types.ListenerSpec,
	routes map[string]string,
) *listenerpb.Listener {
	_hcm := hcm.NewDirectHcm(spec.Name, spec.RouteName, routes)

	listener := &listenerpb.Listener{
		Name: spec.Name,
		Address: &corev3.Address{
			Address: &corev3.Address_SocketAddress{
				SocketAddress: &corev3.SocketAddress{
					Address: "0.0.0.0",
					PortSpecifier: &corev3.SocketAddress_PortValue{
						PortValue: spec.Port,
					},
				},
			},
		},
		FilterChains: []*listenerpb.FilterChain{
			{
				Filters: []*listenerpb.Filter{
					{
						Name: "envoy.filters.network.http_connection_manager",
						ConfigType: &listenerpb.Filter_TypedConfig{
							TypedConfig: utils.MustAny(_hcm),
						},
					},
				},
			},
		},
	}

	logx.Infof("🔌 Added Listener: name=%s, Port=%d, RouteName=%s", spec.Name, spec.Port, spec.RouteName)

	return listener
}

func NewADsListener(
	spec types.ListenerSpec,
) *listenerpb.Listener {
	_hcm := hcm.NewRdsHcm(spec.Name, spec.RouteName)

	listener := &listenerpb.Listener{
		Name: spec.Name,
		Address: &corev3.Address{
			Address: &corev3.Address_SocketAddress{
				SocketAddress: &corev3.SocketAddress{
					Address: "0.0.0.0",
					PortSpecifier: &corev3.SocketAddress_PortValue{
						PortValue: spec.Port,
					},
				},
			},
		},
		FilterChains: []*listenerpb.FilterChain{
			{
				Filters: []*listenerpb.Filter{
					{
						Name: "envoy.filters.network.http_connection_manager",
						ConfigType: &listenerpb.Filter_TypedConfig{
							TypedConfig: utils.MustAny(_hcm),
						},
					},
				},
			},
		},
	}

	logx.Infof("🔌 Added Listener: name=%s, Port=%d, RouteName=%s", spec.Name, spec.Port, spec.RouteName)

	return listener
}
