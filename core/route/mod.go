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

	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/logx"
)

func NewRoute0(routeName string) *routepb.RouteConfiguration {
	routes := make([]*routepb.Route, 0)

	routes = append(
		routes,

		// envoy 支持的替换变量（Command Operators）很多，
		&routepb.Route{
			Name: routeName,
			Match: &routepb.RouteMatch{
				PathSpecifier: &routepb.RouteMatch_Path{
					Path: "/CommandOperators",
				},
			},
			Action: &routepb.Route_DirectResponse{
				DirectResponse: &routepb.DirectResponseAction{
					Status: 200,
					Body: &corev3.DataSource{
						Specifier: &corev3.DataSource_InlineString{
							InlineString: commandOperatorsHTML,
						},
					},
				},
			},
			ResponseHeadersToAdd: []*corev3.HeaderValueOption{
				{
					Header: &corev3.HeaderValue{
						Key:   "content-type",
						Value: "text/html; charset=utf-8",
					},
				},
			},
		},
		&routepb.Route{
			Name: routeName,
			Match: &routepb.RouteMatch{
				PathSpecifier: &routepb.RouteMatch_Path{
					Path: "/",
				},
			},
			Action: &routepb.Route_DirectResponse{
				DirectResponse: &routepb.DirectResponseAction{
					Status: 200,
					Body: &corev3.DataSource{
						Specifier: &corev3.DataSource_InlineString{
							InlineString: "ok",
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

	return &routepb.RouteConfiguration{
		Name: routeName,
		VirtualHosts: []*routepb.VirtualHost{
			{
				Name:    "default_vhost",
				Domains: []string{"*"},
				Routes:  routes,
			},
		},
	}
}

func NewRoute1(routeName string, specs ...types.RouteSpec) *routepb.RouteConfiguration {
	routes := make([]*routepb.Route, 0)

	for _, spec := range specs {
		for prefix, rewrite := range spec.RouteMapping {
			_match := &routepb.RouteMatch{}

			if spec.Protocol == types.ProtoGRPC {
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
				// ClusterSpecifier: &routepb.RouteAction_ClusterHeader{
				// 	ClusterHeader: "x-target-cluster",
				// },
				// ClusterSpecifier: &routepb.RouteAction_Cluster{
				// 	Cluster: spec.Cluster,
				// },
				ClusterSpecifier: &routepb.RouteAction_WeightedClusters{
					WeightedClusters: &routepb.WeightedCluster{
						Clusters: []*routepb.WeightedCluster_ClusterWeight{
							{
								Name:   spec.Cluster,
								Weight: wrapperspb.UInt32(100),
							},
							// {
							//     Name:   "chain-public",
							//     Weight: wrapperspb.UInt32(0),
							// },
						},
					},
				},
				Timeout: durationpb.New(0),
			}

			switch spec.Protocol {
			case types.ProtoGRPC:
				action.Timeout = durationpb.New(0)
			// case types.ProtoWS:
			// 	action.UpgradeConfigs = []*routepb.RouteAction_UpgradeConfig{
			// 		// {UpgradeType: "h2c"},
			// 		{UpgradeType: "websocket"},
			// 	}
			// case types.ProtoWSs:
			// 	action.UpgradeConfigs = []*routepb.RouteAction_UpgradeConfig{
			// 		{UpgradeType: "h2c"},
			// 		{UpgradeType: "websocket"},
			// 	}
			case types.ProtoHTTP:
				action.UpgradeConfigs = []*routepb.RouteAction_UpgradeConfig{
					// {UpgradeType: "h2c"},
					{UpgradeType: "websocket"},
				}
			case types.ProtoHTTPs:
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
				_fields := make(map[string]*structpb.Value, 0)
				_fields["service_name"] = structpb.NewStringValue(spec.ServiceName)

				if spec.HttpAuthUname != "" {
					_fields["http_auth_uname"] = structpb.NewStringValue(spec.HttpAuthUname)
					_fields["http_auth_passd"] = structpb.NewStringValue(spec.HttpAuthPassd)
				}

				_metadata := make(map[string]*structpb.Struct, 0)

				_metadata["als.access_log.rt"] = &structpb.Struct{
					Fields: _fields,
				}

				_route.Metadata = &corev3.Metadata{
					FilterMetadata: _metadata,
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

const commandOperatorsHTML = `<!DOCTYPE html><html lang=zh><head><meta charset=UTF-8><title>Envoy Operators</title><style>body{font:13px monospace;background:#1e1e1e;color:#d4d4d4;padding:16px}h1{color:#569cd6}h2{color:#9cdcfe;margin-top:20px;border-left:3px solid #569cd6;padding-left:6px}table{border-collapse:collapse;width:100%;margin-bottom:12px}th{background:#2d2d2d;color:#9cdcfe;padding:6px 10px;text-align:left;border:1px solid #3c3c3c}td{padding:5px 10px;border:1px solid #3c3c3c}tr:nth-child(even)td{background:#252526}code{color:#4ec9b0}</style></head><body>
<h1>Envoy Command Operators</h1>
<h2>请求</h2><table><tr><th>变量</th><th>说明</th></tr>
<tr><td><code>%REQ(:METHOD)%</code></td><td>GET/POST</td></tr>
<tr><td><code>%REQ(:PATH)%</code></td><td>路径含query</td></tr>
<tr><td><code>%REQ(:AUTHORITY)%</code></td><td>Host header</td></tr>
<tr><td><code>%REQ(:SCHEME)%</code></td><td>http/https</td></tr>
<tr><td><code>%REQ(X-FORWARDED-FOR)%</code></td><td>客户端真实IP</td></tr>
<tr><td><code>%REQ(X-REQUEST-ID)%</code></td><td>追踪ID</td></tr>
<tr><td><code>%REQ(USER-AGENT)%</code></td><td>UA</td></tr>
<tr><td><code>%PROTOCOL%</code></td><td>HTTP/1.1 HTTP/2</td></tr>
<tr><td><code>%BYTES_RECEIVED%</code></td><td>请求体字节数</td></tr>
<tr><td><code>%REQUEST_DURATION%</code></td><td>收完请求体耗时ms</td></tr></table>
<h2>响应</h2><table><tr><th>变量</th><th>说明</th></tr>
<tr><td><code>%RESPONSE_CODE%</code></td><td>状态码200/502</td></tr>
<tr><td><code>%RESPONSE_CODE_DETAILS%</code></td><td>详情 via_upstream</td></tr>
<tr><td><code>%RESPONSE_FLAGS%</code></td><td>标志位 DO/NR/UH/UT</td></tr>
<tr><td><code>%BYTES_SENT%</code></td><td>响应体字节数</td></tr>
<tr><td><code>%RESP(X-ENVOY-UPSTREAM-SERVICE-TIME)%</code></td><td>上游耗时ms</td></tr>
<tr><td><code>%RESPONSE_DURATION%</code></td><td>首字节耗时ms</td></tr>
<tr><td><code>%RESPONSE_TX_DURATION%</code></td><td>发完响应耗时ms</td></tr></table>
<h2>上游</h2><table><tr><th>变量</th><th>说明</th></tr>
<tr><td><code>%UPSTREAM_HOST%</code></td><td>上游ip:port</td></tr>
<tr><td><code>%UPSTREAM_CLUSTER%</code></td><td>cluster名</td></tr>
<tr><td><code>%UPSTREAM_LOCAL_ADDRESS%</code></td><td>Envoy连上游本地地址</td></tr>
<tr><td><code>%UPSTREAM_TRANSPORT_FAILURE_REASON%</code></td><td>传输层失败原因</td></tr></table>
<h2>下游连接</h2><table><tr><th>变量</th><th>说明</th></tr>
<tr><td><code>%DOWNSTREAM_REMOTE_ADDRESS%</code></td><td>客户端ip:port</td></tr>
<tr><td><code>%DOWNSTREAM_REMOTE_ADDRESS_WITHOUT_PORT%</code></td><td>客户端纯IP</td></tr>
<tr><td><code>%DOWNSTREAM_LOCAL_ADDRESS%</code></td><td>Envoy监听地址</td></tr>
<tr><td><code>%DOWNSTREAM_TLS_SNI%</code></td><td>SNI域名</td></tr>
<tr><td><code>%CONNECTION_ID%</code></td><td>TCP连接ID</td></tr></table>
<h2>时间</h2><table><tr><th>变量</th><th>说明</th></tr>
<tr><td><code>%START_TIME(%Y-%m-%dT%H:%M:%S.%6fZ)%</code></td><td>自定义时间戳</td></tr>
<tr><td><code>%DURATION%</code></td><td>总耗时ms</td></tr></table>
<h2>路由/元数据</h2><table><tr><th>变量</th><th>说明</th></tr>
<tr><td><code>%ROUTE_NAME%</code></td><td>route名</td></tr>
<tr><td><code>%DYNAMIC_METADATA(ns:key)%</code></td><td>动态元数据</td></tr>
<tr><td><code>%GRPC_STATUS%</code></td><td>gRPC状态OK/UNAVAILABLE</td></tr></table>
<h2>Response Flags</h2><table><tr><th>Flag</th><th>说明</th></tr>
<tr><td><code>DO</code></td><td>RBAC拒绝</td></tr>
<tr><td><code>NR</code></td><td>无匹配路由</td></tr>
<tr><td><code>UH</code></td><td>上游无健康节点</td></tr>
<tr><td><code>UF</code></td><td>上游连接失败</td></tr>
<tr><td><code>UC</code></td><td>上游连接重置</td></tr>
<tr><td><code>UT</code></td><td>上游超时</td></tr>
<tr><td><code>UO</code></td><td>上游队列溢出</td></tr>
<tr><td><code>RL</code></td><td>限流</td></tr>
<tr><td><code>UAEX</code></td><td>ext_authz拒绝</td></tr>
<tr><td><code>DC</code></td><td>客户端断开</td></tr>
<tr><td><code>NC</code></td><td>无cluster</td></tr></table>
</body></html>`
