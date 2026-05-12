package route

import (
	"strings"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	routepb "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	luapb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/lua/v3"
	matcherv3 "github.com/envoyproxy/go-control-plane/envoy/type/matcher/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"

	// fextprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	// extauthzv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_authz/v3"

	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/logx"
)

func NewRoute(routeName string, specs ...types.RouteSpec) *routepb.RouteConfiguration {
	routes := make([]*routepb.Route, 0)
	isGrpc := false

	for _, spec := range specs {
		for prefix, rewrite := range spec.RouteMapping {
			_match := &routepb.RouteMatch{}

			// if spec.Cluster == "zero4rs_cluster" {
			// 	_match.Headers = append(
			// 		_match.Headers,
			// 		&routepb.HeaderMatcher{
			// 			Name:                      "lb-user-role",
			// 			TreatMissingHeaderAsEmpty: true,
			// 			HeaderMatchSpecifier: &routepb.HeaderMatcher_StringMatch{
			// 				StringMatch: &matcherv3.StringMatcher{
			// 					MatchPattern: &matcherv3.StringMatcher_Prefix{
			// 						Prefix: "normal",
			// 					},
			// 				},
			// 			},
			// 		},
			// 	)
			// }

			if spec.Protocol == types.ProtoGRPC {
				isGrpc = true

				_match.Grpc = &routepb.RouteMatch_GrpcRouteMatchOptions{} // 只匹配 gRPC 请求
				_match.PathSpecifier = &routepb.RouteMatch_Prefix{
					Prefix: "/",
				}

				if prefix != "" && prefix != "/" {
					_match.Headers = append(
						_match.Headers,
						&routepb.HeaderMatcher{
							Name:                      "network",
							TreatMissingHeaderAsEmpty: true,
							HeaderMatchSpecifier: &routepb.HeaderMatcher_StringMatch{
								StringMatch: &matcherv3.StringMatcher{
									MatchPattern: &matcherv3.StringMatcher_SafeRegex{
										SafeRegex: &matcherv3.RegexMatcher{
											// Regex: "^([\\s\\S]*|:::" + strings.TrimPrefix(prefix, "/") + ")$",
											// Regex: "^([^:]*|:::" + strings.TrimPrefix(prefix, "/") + ")$",
											Regex: ":::" + strings.TrimPrefix(prefix, "/"),
										},
									},
								},
							},
						},
					)
				}
			} else {
				_match.PathSpecifier = &routepb.RouteMatch_Prefix{
					Prefix: prefix,
				}
			}

			if len(spec.Headers) > 0 {
				// 只有 apikey=my-secret-key 才匹配该 route
				// Headers: []*routepb.HeaderMatcher{
				// 	{
				// 		Name: "apikey",
				// 		HeaderMatchSpecifier: &routepb.HeaderMatcher_ExactMatch{
				// 			ExactMatch: "my-secret-key",
				// 		},
				// 	},
				// },
				for k, v := range spec.Headers {
					_match.Headers = append(
						_match.Headers,
						&routepb.HeaderMatcher{
							Name: k,
							HeaderMatchSpecifier: &routepb.HeaderMatcher_StringMatch{
								StringMatch: &matcherv3.StringMatcher{
									MatchPattern: &matcherv3.StringMatcher_Prefix{
										Prefix: v,
									},
								},
							},
						},
					)
				}
			}

			action := &routepb.RouteAction{
				ClusterSpecifier: &routepb.RouteAction_Cluster{
					Cluster: spec.Cluster,
				},
				Timeout: durationpb.New(0),
			}

			// 对内集群需要设置 metadata_match, 以便 subset 筛选
			// if spec.Cluster == "zero4rs_cluster" {
			// 	action.MetadataMatch = &corev3.Metadata{
			// 		FilterMetadata: map[string]*structpb.Struct{
			// 			"envoy.lb": {
			// 				Fields: map[string]*structpb.Value{
			// 					"role": structpb.NewStringValue("internal"),
			// 				},
			// 			},
			// 		},
			// 	}
			// }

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
				if spec.Protocol == types.ProtoGRPC {
					action.PrefixRewrite = rewrite
				} else {
					action.RegexRewrite = &matcherv3.RegexMatchAndSubstitute{
						Pattern: &matcherv3.RegexMatcher{
							Regex: "^" + prefix + "/?(.*)",
						},
						Substitution: "/\\1",
					}
				}
			} else {

				action.PrefixRewrite = rewrite
			}

			if spec.HostRewrite != "" {
				action.HostRewriteSpecifier = &routepb.RouteAction_HostRewriteLiteral{
					HostRewriteLiteral: spec.HostRewrite,
				}
			}

			// 设计限流 key
			ApplyRateLimits(spec.Cluster, action)

			if spec.RetryPolicy != "" {
				action.RetryPolicy = &routepb.RetryPolicy{
					RetryOn:       spec.RetryPolicy,
					NumRetries:    &wrapperspb.UInt32Value{Value: 3},
					PerTryTimeout: durationpb.New(5 * time.Second),
				}
			}

			if spec.MirrorCluster != "" {
				policy := &routepb.RouteAction_RequestMirrorPolicy{
					Cluster: spec.MirrorCluster,
					RuntimeFraction: &corev3.RuntimeFractionalPercent{
						DefaultValue: &typev3.FractionalPercent{
							Numerator:   uint32(spec.MirrorPercent), // 100% 流量镜像
							Denominator: typev3.FractionalPercent_HUNDRED,
						},
						RuntimeKey: "", // 可用 runtime key 动态控制百分比
					},
				}

				action.RequestMirrorPolicies = append(action.RequestMirrorPolicies, policy)
			}

			_route := &routepb.Route{
				Name:  routeName,
				Match: _match,
				Action: &routepb.Route_Route{
					Route: action,
				},
			}

			if spec.ServiceName != "" {
				_route.Metadata = &corev3.Metadata{
					FilterMetadata: map[string]*structpb.Struct{
						"als.access_log.rt": {
							Fields: map[string]*structpb.Value{
								"service_name": structpb.NewStringValue(spec.ServiceName),
							},
						},
					},
				}
			}

			if spec.Protocol == types.ProtoGRPC {
				_route.TypedPerFilterConfig = map[string]*anypb.Any{
					// "envoy.filters.http.ext_authz": NewPb(
					// 	&extauthzv3.ExtAuthzPerRoute{
					// 		Override: &extauthzv3.ExtAuthzPerRoute_Disabled{
					// 			Disabled: true,
					// 		},
					// 	},
					// ),
					// "envoy.filters.http.ext_proc": NewPb(
					// 	&fextprocv3.ExtProcPerRoute{
					// 		Override: &fextprocv3.ExtProcPerRoute_Disabled{
					// 			Disabled: true,
					// 		},
					// 	},
					// ),
					"envoy.filters.http.lua": NewPb(
						&luapb.LuaPerRoute{
							Override: &luapb.LuaPerRoute_Disabled{
								Disabled: true,
							},
						},
					),
				}
			}

			routes = append(routes, _route)
		}
	}

	if isGrpc && false {
		routes = append(routes, NotExistsRoute(routeName))
	}

	route := &routepb.RouteConfiguration{
		Name: routeName,
		VirtualHosts: []*routepb.VirtualHost{
			{
				Name:    "default_vhost",
				Domains: []string{"*"},
				Routes:  routes,
			},
		},
	}

	logx.Infof("📡 Added Route: Name=%s, Size=%d, routes=%d", routeName, len(specs), len(routes))

	return route
}

func NotExistsRoute(routeName string) *routepb.Route {
	_match := &routepb.RouteMatch{}

	_match.Grpc = &routepb.RouteMatch_GrpcRouteMatchOptions{} // 只匹配 gRPC 请求
	_match.PathSpecifier = &routepb.RouteMatch_Prefix{
		Prefix: "/grpc.reflection.v1alpha.ServerReflection/ServerReflectionInfo",
	}

	_match.Headers = append(
		_match.Headers,
		&routepb.HeaderMatcher{
			Name:                      "network2",
			TreatMissingHeaderAsEmpty: true,
			HeaderMatchSpecifier: &routepb.HeaderMatcher_StringMatch{
				StringMatch: &matcherv3.StringMatcher{
					MatchPattern: &matcherv3.StringMatcher_SafeRegex{
						SafeRegex: &matcherv3.RegexMatcher{
							Regex: "^([\\s\\S]*)$",
						},
					},
				},
			},
		},
	)

	action := &routepb.Route_DirectResponse{
		DirectResponse: &routepb.DirectResponseAction{
			Status: 404,
			Body: &corev3.DataSource{
				Specifier: &corev3.DataSource_InlineString{
					InlineString: `{"code":"METHOD_NOT_FOUND","message":"接口不存在"}`,
				},
			},
		},
	}

	_route := &routepb.Route{
		Name:   routeName,
		Match:  _match,
		Action: action,
	}

	logx.Infof("📡 Added Grpc Route: Name=%s, Size=%d", routeName, 1)

	return _route
}

func NewPb(src proto.Message) *anypb.Any {
	any, _ := anypb.New(src)

	return any
}

// 开启 RateLimit descriptor
func ApplyRateLimits(cluster string, action *routepb.RouteAction) {
	action.RateLimits = []*routepb.RateLimit{
		// ✅ 规则 1：全局限流
		{
			Actions: []*routepb.RateLimit_Action{
				{
					ActionSpecifier: &routepb.RateLimit_Action_GenericKey_{
						GenericKey: &routepb.RateLimit_Action_GenericKey{
							DescriptorValue: "global",
						},
					},
				},
				{
					ActionSpecifier: &routepb.RateLimit_Action_GenericKey_{
						GenericKey: &routepb.RateLimit_Action_GenericKey{
							DescriptorKey:   "cluster",
							DescriptorValue: cluster,
						},
					},
				},
			},
		},
		// ✅ 规则 2, 未登录用户限流：（ip + path + method）
		{
			Actions: []*routepb.RateLimit_Action{
				// 1️⃣ client IP
				{
					ActionSpecifier: &routepb.RateLimit_Action_RemoteAddress_{
						RemoteAddress: &routepb.RateLimit_Action_RemoteAddress{},
					},
				},
				{
					ActionSpecifier: &routepb.RateLimit_Action_HeaderValueMatch_{
						HeaderValueMatch: &routepb.RateLimit_Action_HeaderValueMatch{
							DescriptorValue: "anonymous",
							ExpectMatch:     wrapperspb.Bool(true),
							Headers: []*routepb.HeaderMatcher{
								{
									Name: "x-user-id",
									HeaderMatchSpecifier: &routepb.HeaderMatcher_PresentMatch{
										PresentMatch: false,
									},
								},
							},
						},
					},
				},
			},
		},
		// ✅ 规则 3, 已登录用户限流：（用户 + path + method）
		{
			Actions: []*routepb.RateLimit_Action{
				{
					ActionSpecifier: &routepb.RateLimit_Action_HeaderValueMatch_{
						HeaderValueMatch: &routepb.RateLimit_Action_HeaderValueMatch{
							DescriptorValue: "user",
							ExpectMatch:     wrapperspb.Bool(true),
							Headers: []*routepb.HeaderMatcher{
								{
									Name: "x-user-id",
									HeaderMatchSpecifier: &routepb.HeaderMatcher_PresentMatch{
										PresentMatch: true,
									},
								},
								{
									Name: "x-plan",
									HeaderMatchSpecifier: &routepb.HeaderMatcher_PresentMatch{
										PresentMatch: false,
									},
								},
							},
						},
					},
				},
				{
					ActionSpecifier: &routepb.RateLimit_Action_RequestHeaders_{
						RequestHeaders: &routepb.RateLimit_Action_RequestHeaders{
							HeaderName:    "x-user-id",
							DescriptorKey: "user-id",
						},
					},
				},
			},
		},
		// ✅ 规则 4, 套餐限流
		{
			Actions: []*routepb.RateLimit_Action{
				{
					ActionSpecifier: &routepb.RateLimit_Action_RequestHeaders_{
						RequestHeaders: &routepb.RateLimit_Action_RequestHeaders{
							HeaderName:    "x-user-id",
							DescriptorKey: "user-id",
						},
					},
				},
				{
					ActionSpecifier: &routepb.RateLimit_Action_RequestHeaders_{
						RequestHeaders: &routepb.RateLimit_Action_RequestHeaders{
							HeaderName:    "x-plan",
							DescriptorKey: "plan",
						},
					},
				},
			},
		},
		// ✅ 规则 5, jsonRpc method 限流
		{
			Actions: []*routepb.RateLimit_Action{
				{
					ActionSpecifier: &routepb.RateLimit_Action_RequestHeaders_{
						RequestHeaders: &routepb.RateLimit_Action_RequestHeaders{
							HeaderName:    "x-rpc-method",
							DescriptorKey: "rpc_method",
						},
					},
				},
			},
		},
		// 仅传递 x-request-id, 不触发这个限流
		// {
		// 	Actions: []*routepb.RateLimit_Action{
		// 		{
		// 			ActionSpecifier: &routepb.RateLimit_Action_HeaderValueMatch_{
		// 				HeaderValueMatch: &routepb.RateLimit_Action_HeaderValueMatch{
		// 					DescriptorValue: "request_id",
		// 					ExpectMatch:     wrapperspb.Bool(true),
		// 					Headers: []*routepb.HeaderMatcher{
		// 						{
		// 							Name: "x-request-id",
		// 							HeaderMatchSpecifier: &routepb.HeaderMatcher_PresentMatch{
		// 								PresentMatch: true,
		// 							},
		// 						},
		// 					},
		// 				},
		// 			},
		// 		},
		// 		{
		// 			ActionSpecifier: &routepb.RateLimit_Action_RequestHeaders_{
		// 				RequestHeaders: &routepb.RateLimit_Action_RequestHeaders{
		// 					HeaderName:    "x-request-id",
		// 					DescriptorKey: "request_id",
		// 				},
		// 			},
		// 		},
		// 	},
		// },
		// ::API key 限流 TODO
		// x-plan = free
		// x-plan = pro
		// x-plan = enterprise
		//
		// ::RPC method 限流 TODO
		// > ext_proc 解析 JSON
		// > 外部 gRPC 服务解析 JSON。
		// > 1. 可以解析复杂 JSON
		// > 2. 可以做缓存 / DoS 防护
		// > 延迟多 0.3-1ms
		// > OR
		// > WASM filter
		// > proxy-wasm
		// eth_getLogs → 5 rps
		// eth_call → 100 rps
		//
		// ::SkipIfAbsent
		// {
		// 	Actions: []*routepb.RateLimit_Action{
		// 		// 1️⃣ client IP
		// 		{
		// 			ActionSpecifier: &routepb.RateLimit_Action_RemoteAddress_{
		// 				RemoteAddress: &routepb.RateLimit_Action_RemoteAddress{},
		// 			},
		// 		},
		// 		// 2️⃣ 用户 header
		// 		{
		// 			ActionSpecifier: &routepb.RateLimit_Action_RequestHeaders_{
		// 				RequestHeaders: &routepb.RateLimit_Action_RequestHeaders{
		// 					HeaderName:    "x-user-id",
		// 					DescriptorKey: "user_id",
		// 					// 关键点
		// 					SkipIfAbsent: true,
		// 				},
		// 			},
		// 		},
		// 		// {
		// 		// 	ActionSpecifier: &routepb.RateLimit_Action_RequestHeaders_{
		// 		// 		RequestHeaders: &routepb.RateLimit_Action_RequestHeaders{
		// 		// 			HeaderName:    ":path",
		// 		// 			DescriptorKey: "path",
		// 		// 		},
		// 		// 	},
		// 		// },
		// 	},
		// },
	}
}
