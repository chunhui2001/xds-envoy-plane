package route

import (
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	routepb "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"

	"xds-envoy/core/types"
	"xds-envoy/pkg/logx"
)

func NewRoute(spec types.RouteSpec) *routepb.RouteConfiguration {
	routes := make([]*routepb.Route, 0, len(spec.RouteMapping))

	for prefix, rewrite := range spec.RouteMapping {
		_match := &routepb.RouteMatch{
			PathSpecifier: &routepb.RouteMatch_Prefix{
				Prefix: prefix,
			},
		}

		if len(spec.Headers) > 0 {
			for k, v := range spec.Headers {
				_match.Headers = append(
					_match.Headers,
					&routepb.HeaderMatcher{
						Name: k,
						HeaderMatchSpecifier: &routepb.HeaderMatcher_ExactMatch{
							ExactMatch: v,
						},
					},
				)
			}
		}

		action := &routepb.RouteAction{
			ClusterSpecifier: &routepb.RouteAction_Cluster{
				Cluster: spec.Cluster,
			},
			Timeout:       durationpb.New(0),
			PrefixRewrite: rewrite,
		}

		switch spec.Protocol {
		case types.ProtoGRPC:
			action.Timeout = durationpb.New(0)
		case types.ProtoWS:
			action.UpgradeConfigs = []*routepb.RouteAction_UpgradeConfig{
				{UpgradeType: "h2c"},
				{UpgradeType: "websocket"},
			}
		default:
			if spec.TimeoutSec > 0 {
				action.Timeout = durationpb.New(time.Duration(spec.TimeoutSec) * time.Second)
			}
		}

		if rewrite == "/" {
			action.RegexRewrite = &matcherv3.RegexMatchAndSubstitute{
				Pattern: &matcherv3.RegexMatcher{
					Regex: "^" + prefix + "/?(.*)",
				},
				Substitution: "/\\1",
			}
		}

		if spec.HostRewrite != "" {
			action.HostRewriteSpecifier = &routepb.RouteAction_HostRewriteLiteral{
				HostRewriteLiteral: spec.HostRewrite,
			}
		}

		_route := &routepb.Route{
			Name:  spec.Name,
			Match: _match,
			Action: &routepb.Route_Route{
				Route: &routepb.RouteAction{
					ClusterSpecifier: &routepb.RouteAction_Cluster{
						Cluster: spec.Cluster,
					},
				},
			},
		}

		_route.Action = &routepb.Route_Route{
			Route: action,
		}

		if spec.ServiceName != "" {
			_route.Metadata = &corev3.Metadata{
				FilterMetadata: map[string]*structpb.Struct{
					"metax": {
						Fields: map[string]*structpb.Value{
							"service_name": structpb.NewStringValue(spec.ServiceName),
						},
					},
				},
			}
		}

		routes = append(routes, _route)
	}

	route := &routepb.RouteConfiguration{
		Name: spec.Name,
		VirtualHosts: []*routepb.VirtualHost{
			{
				Name:    "default_vhost",
				Domains: []string{"*"},
				Routes:  routes,
			},
		},
	}

	logx.Infof("📡 Added Route: Name=%s, Protocol=%s", spec.Name, spec.Protocol)

	return route
}
