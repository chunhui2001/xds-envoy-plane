package hcm

import (
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	routepb "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	routerpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/router/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"

	"xds-envoy/pkg/utils"
)

func NewDirectHcm(name string, routeName string, routes map[string]string) *hcmpb.HttpConnectionManager {
	_routes := make([]*routepb.Route, 0)

	for key, val := range routes {
		_routes = append(
			_routes,
			&routepb.Route{
				Match: &routepb.RouteMatch{
					PathSpecifier: &routepb.RouteMatch_Prefix{
						Prefix: key,
					},
				},
				Action: &routepb.Route_DirectResponse{
					DirectResponse: &routepb.DirectResponseAction{
						Status: 200,
						Body: &corev3.DataSource{
							Specifier: &corev3.DataSource_InlineString{
								InlineString: val,
							},
						},
					},
				},
				ResponseHeadersToAdd: []*corev3.HeaderValueOption{
					{
						Header: &corev3.HeaderValue{
							Key:   "content-type",
							Value: "text/plain; charset=utf-8",
						},
					},
				},
			},
		)
	}

	return &hcmpb.HttpConnectionManager{
		StatPrefix: "ingress_" + name,
		RouteSpecifier: &hcmpb.HttpConnectionManager_RouteConfig{
			RouteConfig: &routepb.RouteConfiguration{
				Name: routeName,
				VirtualHosts: []*routepb.VirtualHost{
					{
						Name:    "direct_vhost_" + name,
						Domains: []string{"*"},
						Routes:  _routes,
					},
				},
			},
		},
		HttpFilters: []*hcmpb.HttpFilter{
			{
				Name: "envoy.filters.http.router",
				ConfigType: &hcmpb.HttpFilter_TypedConfig{
					TypedConfig: utils.MustAny(&routerpb.Router{}),
				},
			},
		},
	}
}

func NewRdsHcm(name string, routeName string) *hcmpb.HttpConnectionManager {
	return &hcmpb.HttpConnectionManager{
		StatPrefix: "ingress_" + name,
		RouteSpecifier: &hcmpb.HttpConnectionManager_Rds{
			Rds: &hcmpb.Rds{
				RouteConfigName: routeName,
				ConfigSource: &corev3.ConfigSource{
					ConfigSourceSpecifier: &corev3.ConfigSource_Ads{},
				},
			},
		},
		HttpFilters: []*hcmpb.HttpFilter{
			{
				Name: "envoy.filters.http.router",
				ConfigType: &hcmpb.HttpFilter_TypedConfig{
					TypedConfig: utils.MustAny(&routerpb.Router{}),
				},
			},
		},
	}
}
