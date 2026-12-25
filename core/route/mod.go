package route

import (
	"fmt"
	"strconv"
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

	"xds-envoy-plane/core/filters"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/logx"
)

func buildVirtualHosts(domains []string) []*routepb.VirtualHost {
	if domains == nil {
		return nil
	}

	vhosts := make([]*routepb.VirtualHost, 0, len(domains)+1)

	for _, domain := range domains {
		vhosts = append(
			vhosts,
			&routepb.VirtualHost{
				Name:    domain,
				Domains: []string{domain, domain + ":*"},
				Routes: []*routepb.Route{
					{
						Match: &routepb.RouteMatch{
							PathSpecifier: &routepb.RouteMatch_Prefix{
								Prefix: "/",
							},
						},
						Action: &routepb.Route_DirectResponse{
							DirectResponse: &routepb.DirectResponseAction{
								Status: 200,
								Body: &corev3.DataSource{
									Specifier: &corev3.DataSource_InlineString{
										InlineString: fmt.Sprintf("HTTP %s\n", domain),
									},
								},
							},
						},
						ResponseHeadersToAdd: []*corev3.HeaderValueOption{
							{
								Header: &corev3.HeaderValue{
									Key:   "content-type",
									Value: "text/plain; charset=UTF-8",
								},
							},
						},
					},
				},
			},
		)
	}

	// 兜底: 未匹配域名返回 404
	vhosts = append(
		vhosts,
		&routepb.VirtualHost{
			Name:    "default",
			Domains: []string{"*"},
			Routes: []*routepb.Route{
				{
					Match: &routepb.RouteMatch{
						PathSpecifier: &routepb.RouteMatch_Prefix{
							Prefix: "/",
						},
					},
					Action: &routepb.Route_DirectResponse{
						DirectResponse: &routepb.DirectResponseAction{
							Status: 404,
							Body: &corev3.DataSource{
								Specifier: &corev3.DataSource_InlineString{
									InlineString: "unknown host\n",
								},
							},
						},
					},
					ResponseHeadersToAdd: []*corev3.HeaderValueOption{
						{
							Header: &corev3.HeaderValue{
								Key:   "content-type",
								Value: "text/plain; charset=UTF-8",
							},
						},
					},
				},
			},
		},
	)

	return vhosts
}

func NewRoute0(routeName string, domains ...string) *routepb.RouteConfiguration {
	if len(domains) != 0 {
		return &routepb.RouteConfiguration{
			Name:                           routeName,
			MaxDirectResponseBodySizeBytes: wrapperspb.UInt32(maxDirectResponseBodySizeBytes),
			VirtualHosts:                   buildVirtualHosts(domains),
		}
	}

	routes := make([]*routepb.Route, 0)

	routes = append(
		routes,
		directFaviconRoute(routeName, "/favicon.ico", faviconIcoBytes1),
		directResponseRoute(routeName, "/info", "Yeah, your server running and kicked."),
		// /get 只挂在 NewRoute0 占位 RDS（本函数）。NewRoute1 / NewRoute2 没有这条路由，
		// 生产 listener 访问 /get 一般是 404，而不是回显 header。
		// DirectResponse body 是静态的；真正回显靠 per-route Lua（见 directGetHeadersRoute）。
		// 需在 listener HTTP Filters 勾选 LuaInjectHeaderFilter，HCM 才会挂 BuildLuaGetHeadersFilter。
		directGetHeadersRoute(routeName, "/get"),
		// DirectResponse 压测占位：无上游，固定 ~8KiB HTML，便于 wrk/hey 测 Envoy 本机吞吐
		directResponseRoute(routeName, "/benchmark", benchmarkHTMLSeed),
		// 本机硬件：转到 health_check_cluster（127.0.0.1:13689 /probe_hw），每次请求现场采集。
		// 不能用 DirectResponse：RDS 是快照，推送后硬件信息会冻住。
		probeHWRoute(routeName, "/probe_hw"),
		// envoy 支持的替换变量（Command Operators）很多，
		directResponseRoute(routeName, "/CommandOperators", commandOperatorsHTML),
	)

	return &routepb.RouteConfiguration{
		Name:                           routeName,
		MaxDirectResponseBodySizeBytes: wrapperspb.UInt32(maxDirectResponseBodySizeBytes),
		VirtualHosts: []*routepb.VirtualHost{
			{
				Name:    "default_vhost",
				Domains: []string{"*"},
				Routes:  routes,
			},
		},
	}
}

func directFaviconRoute(routeName string, path string, favicon []byte) *routepb.Route {
	return directFaviconRouteWithMime(routeName, path, favicon, "image/x-icon")
}

func directFaviconRouteWithMime(routeName string, path string, favicon []byte, mimeType string) *routepb.Route {
	headers := []*corev3.HeaderValueOption{
		{
			Header: &corev3.HeaderValue{
				Key:   "content-type",
				Value: mimeType,
			},
		},
		{
			Header: &corev3.HeaderValue{
				Key:   "cache-control",
				Value: "no-store",
			},
		},
	}
	if mimeType == "image/svg+xml" {
		headers = append(headers, &corev3.HeaderValueOption{
			Header: &corev3.HeaderValue{
				Key:   "content-security-policy",
				Value: "sandbox; default-src 'none'; img-src data:; style-src 'unsafe-inline'",
			},
		})
	}

	return &routepb.Route{
		Name: routeName,
		Match: &routepb.RouteMatch{
			PathSpecifier: &routepb.RouteMatch_Path{
				Path: path,
			},
		},
		Action: &routepb.Route_DirectResponse{
			DirectResponse: &routepb.DirectResponseAction{
				Status: 200,
				Body: &corev3.DataSource{
					Specifier: &corev3.DataSource_InlineBytes{
						InlineBytes: favicon,
					},
				},
			},
		},
		ResponseHeadersToAdd: headers,
	}
}

func NewRoute0WithFavicon(routeName, mimeType string, favicon []byte) *routepb.RouteConfiguration {
	rc := NewRoute0(routeName)
	if len(rc.VirtualHosts) > 0 && len(rc.VirtualHosts[0].Routes) > 0 && len(favicon) > 0 {
		rc.VirtualHosts[0].Routes[0] = directFaviconRouteWithMime(routeName, "/favicon.ico", favicon, mimeType)
	}
	return rc
}

// directGetHeadersRoute 仅由 NewRoute0 使用。
// 需 listener 勾选 LuaInjectHeaderFilter（BuildLuaGetHeadersFilter）后，本 route 的
// LuaPerRoute 才会遍历 header / remote / peer 并 respond；未勾选则走静态 DirectResponse。
func directGetHeadersRoute(routeName string, path string) *routepb.Route {
	return &routepb.Route{
		Name: routeName,
		Match: &routepb.RouteMatch{
			PathSpecifier: &routepb.RouteMatch_Path{
				Path: path,
			},
		},
		Action: &routepb.Route_DirectResponse{
			DirectResponse: &routepb.DirectResponseAction{
				Status: 200,
				Body: &corev3.DataSource{
					Specifier: &corev3.DataSource_InlineString{
						InlineString: "<!DOCTYPE html><html><head><meta charset=\"UTF-8\"><title>421 Misdirected Request</title></head>" +
							"<body><h1>DirectResponse body is static; enable Lua to echo request headers</h1>" +
							"</body></html>" + "\n",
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
			{
				Header: &corev3.HeaderValue{
					Key:   "cache-control",
					Value: "no-store",
				},
			},
		},
		TypedPerFilterConfig: map[string]*anypb.Any{
			filters.LuaGetHeadersFilterName: NewPb(
				&luapb.LuaPerRoute{
					Override: &luapb.LuaPerRoute_SourceCode{
						SourceCode: &corev3.DataSource{
							Specifier: &corev3.DataSource_InlineString{
								InlineString: luaGetHeadersScript,
							},
						},
					},
				},
			),
		},
	}
}

func probeHWRoute(routeName string, path string) *routepb.Route {
	return &routepb.Route{
		Name: routeName,
		Match: &routepb.RouteMatch{
			PathSpecifier: &routepb.RouteMatch_Path{
				Path: path,
			},
		},
		Action: &routepb.Route_Route{
			Route: &routepb.RouteAction{
				Timeout: durationpb.New(3 * time.Second),
				ClusterSpecifier: &routepb.RouteAction_Cluster{
					Cluster: HealthProbeCluster,
				},
			},
		},
	}
}

func directResponseRoute(routeName string, path string, html string) *routepb.Route {
	return &routepb.Route{
		Name: routeName,
		Match: &routepb.RouteMatch{
			PathSpecifier: &routepb.RouteMatch_Path{
				Path: path,
			},
		},
		Action: &routepb.Route_DirectResponse{
			DirectResponse: &routepb.DirectResponseAction{
				Status: 200,
				Body: &corev3.DataSource{
					Specifier: &corev3.DataSource_InlineString{
						InlineString: html,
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
			{
				Header: &corev3.HeaderValue{
					Key:   "cache-control",
					Value: "no-store",
				},
			},
		},
	}
}

func applyMatchRewriteGrpc(route *routepb.Route, spec types.RouteSpec, prefix string) {
	if spec.Protocol != types.ProtoGRPC {

		return
	}

	route.GetRoute().PrefixRewrite = "/"

	route.Match.Grpc = &routepb.RouteMatch_GrpcRouteMatchOptions{} // 只匹配 gRPC 请求
	route.Match.PathSpecifier = &routepb.RouteMatch_Prefix{
		Prefix: "/",
	}

	route.Match.Headers = append(
		route.Match.Headers,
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

func applyRouteHeaderMatch(route *routepb.Route, spec types.RouteSpec) {
	if len(spec.Headers) == 0 {
		return
	}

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
		route.Match.Headers = append(
			route.Match.Headers,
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

func applyRouteUpgrade(route *routepb.Route, spec types.RouteSpec) {
	if spec.TimeoutSec > 0 {
		route.GetRoute().Timeout = durationpb.New(time.Duration(spec.TimeoutSec) * time.Second)
	} else {
		// -1 表示禁用 timeout（0s），用于 SSE / WebSocket 等长连接
		route.GetRoute().Timeout = durationpb.New(0)
	}

	switch spec.Protocol {
	case types.ProtoGRPC:
		route.GetRoute().Timeout = durationpb.New(0)
	case types.ProtoHTTP:
		route.GetRoute().UpgradeConfigs = []*routepb.RouteAction_UpgradeConfig{
			{UpgradeType: "websocket"},
		}
	case types.ProtoHTTPs:
		route.GetRoute().UpgradeConfigs = []*routepb.RouteAction_UpgradeConfig{
			{UpgradeType: "h2c"},
			{UpgradeType: "websocket"},
		}
	default:
		// ..
	}
}

func applyRouteMatchRewrite(route *routepb.Route, spec types.RouteSpec, prefix string, rewrite string) {
	if spec.Protocol == types.ProtoGRPC {

		return
	}

	route.Match.PathSpecifier = &routepb.RouteMatch_Prefix{
		Prefix: prefix,
	}

	if prefix == "/" && rewrite != "" {
		route.Match.PathSpecifier = &routepb.RouteMatch_Prefix{
			Prefix: prefix,
		}

		route.GetRoute().RegexRewrite = &matcherv3.RegexMatchAndSubstitute{
			Pattern: &matcherv3.RegexMatcher{
				Regex: "^" + prefix + "/?(.*)",
			},
			Substitution: "/\\1",
		}
	}

	if prefix != "/" && rewrite != "/" && rewrite != "" {
		route.Match.PathSpecifier = &routepb.RouteMatch_Prefix{
			Prefix: prefix,
		}

		route.GetRoute().RegexRewrite = &matcherv3.RegexMatchAndSubstitute{
			Pattern: &matcherv3.RegexMatcher{
				Regex: "^" + prefix + "(.*)",
			},
			Substitution: rewrite + "\\1",
		}
	}

	if before, ok := strings.CutSuffix(prefix, "/*/"); ok {
		route.Match.PathSpecifier = &routepb.RouteMatch_Prefix{
			Prefix: before,
		}

		route.GetRoute().RegexRewrite = &matcherv3.RegexMatchAndSubstitute{
			Pattern: &matcherv3.RegexMatcher{
				Regex: "^" + before + "/([^/]+)/?(.*)",
			},
		}

		if rewrite != "" {
			if rewrite == "/" {
				route.GetRoute().RegexRewrite.Substitution = "/\\2"
			} else {
				route.GetRoute().RegexRewrite.Substitution = rewrite + "/\\2"
			}
		}
	}
}

func applyHostRewrite(route *routepb.Route, spec types.RouteSpec) {
	if spec.HostRewrite != "" {
		route.GetRoute().HostRewriteSpecifier = &routepb.RouteAction_HostRewriteLiteral{
			HostRewriteLiteral: spec.HostRewrite,
		}
	}
}

// 5xx,409,connect-failure,refused-stream
// Envoy 的 retry_on 不支持直接写 HTTP 状态码（如 409）。
// 要对特定状态码重试，需要用 retriable-status-codes 策略，并通过 retriable_status_codes 字段单独列出。
// POST / DELETE 通过 retriable_request_headers invert(:method=POST|DELETE) 排除，避免非幂等请求被重试。
func applyRouteRetryPolicy(route *routepb.Route, spec types.RouteSpec) {
	if spec.RetryPolicy != "" {
		var statusCodes []uint32
		var policyTokens []string

		for token := range strings.SplitSeq(spec.RetryPolicy, ",") {
			token = strings.TrimSpace(token)

			if code, err := strconv.ParseUint(token, 10, 32); err == nil {
				statusCodes = append(statusCodes, uint32(code))
			} else {
				policyTokens = append(policyTokens, token)
			}
		}

		if len(statusCodes) > 0 {
			policyTokens = append(policyTokens, "retriable-status-codes")
		}

		rp := &routepb.RetryPolicy{
			RetryOn:    strings.Join(policyTokens, ","),
			NumRetries: &wrapperspb.UInt32Value{Value: 3},
			// POST / DELETE 非幂等，重试会重复提交或重复删除。
			// invert(:method=POST|DELETE)，只有其它方法才允许进入 retry_on / retriable_status_codes。
			RetriableRequestHeaders: []*routepb.HeaderMatcher{
				{
					Name:        ":method",
					InvertMatch: true,
					HeaderMatchSpecifier: &routepb.HeaderMatcher_StringMatch{
						StringMatch: &matcherv3.StringMatcher{
							MatchPattern: &matcherv3.StringMatcher_SafeRegex{
								SafeRegex: &matcherv3.RegexMatcher{
									Regex: "^(POST|DELETE)$",
								},
							},
						},
					},
				},
			},
		}

		if len(statusCodes) > 0 {
			rp.RetriableStatusCodes = statusCodes
		}

		// timeout_sec=0 表示禁用路由超时；再写 per_try_timeout 会把首次尝试也卡死（如 TTS POST）。
		if spec.TimeoutSec > 0 {
			rp.PerTryTimeout = durationpb.New(time.Duration(spec.TimeoutSec) * time.Second)
		}

		route.GetRoute().RetryPolicy = rp
	}

	logx.Debugf("RouteName=%s, spec.MirrorCluster=%s, spec.MirrorPercent=100", route.Name, spec.MirrorCluster)

	if spec.MirrorCluster != "" {
		policy := &routepb.RouteAction_RequestMirrorPolicy{
			Cluster:                       spec.MirrorCluster,
			DisableShadowHostSuffixAppend: true,
			RuntimeFraction: &corev3.RuntimeFractionalPercent{
				RuntimeKey: "", // 可用 runtime key 动态控制百分比
				DefaultValue: &typev3.FractionalPercent{
					Numerator:   100,
					Denominator: typev3.FractionalPercent_HUNDRED,
				},
			},
		}

		route.GetRoute().RequestMirrorPolicies = append(route.GetRoute().RequestMirrorPolicies, policy)
	}
}

func applyRouteService(route *routepb.Route, spec types.RouteSpec) {
	if spec.ServiceName != "" {
		_fields := make(map[string]*structpb.Value, 0)
		_fields["tenant_id"] = structpb.NewStringValue(spec.TenantID)
		_fields["cluster_name"] = structpb.NewStringValue(spec.ClusterName)
		_fields["service_name"] = structpb.NewStringValue(spec.ServiceName)

		if spec.EnableAuthz {
			_fields["enable_authz"] = structpb.NewBoolValue(spec.EnableAuthz)
		}

		if spec.HttpAuthUname != "" {
			_fields["http_auth_uname"] = structpb.NewStringValue(spec.HttpAuthUname)
			_fields["http_auth_passd"] = structpb.NewStringValue(spec.HttpAuthPassd)
		}

		_metadata := make(map[string]*structpb.Struct, 0)

		_metadata["als.access_log.rt"] = &structpb.Struct{
			Fields: _fields,
		}

		route.Metadata = &corev3.Metadata{
			FilterMetadata: _metadata,
		}
	}
}

func applyRouteFilter(route *routepb.Route, spec types.RouteSpec) {
	if spec.Protocol == types.ProtoGRPC {
		route.TypedPerFilterConfig = map[string]*anypb.Any{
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
}

func newRoute(routeName string, spec types.RouteSpec) *routepb.Route {
	return &routepb.Route{
		Name:  routeName,
		Match: &routepb.RouteMatch{},
		Action: &routepb.Route_Route{
			Route: &routepb.RouteAction{
				// ClusterSpecifier: &routepb.RouteAction_ClusterHeader{
				// 	ClusterHeader: "x-target-cluster",
				// },
				// ClusterSpecifier: &routepb.RouteAction_Cluster{
				// 	Cluster: spec.Cluster,
				// },
				// Envoy 在 timeout=0 时将请求视为流式/无限等待，不走重试逻辑，即使 retry_policy 配置正确也不会触发。
				// Timeout: durationpb.New(0)，// 导致所有 HTTP 路由的 timeout 都是 0s。
				ClusterSpecifier: &routepb.RouteAction_WeightedClusters{
					WeightedClusters: &routepb.WeightedCluster{
						Clusters: []*routepb.WeightedCluster_ClusterWeight{
							{
								Name: spec.ClusterName,
								Weight: func(weight uint32) *wrapperspb.UInt32Value {
									if weight == 0 {
										return wrapperspb.UInt32(100)
									}

									return wrapperspb.UInt32(weight)
								}(spec.ClusterWeight),
							},
						},
					},
				},
			},
		},
	}
}

func NewRoute1(routeName string, specs ...types.RouteSpec) *routepb.RouteConfiguration {
	routes := make([]*routepb.Route, 0)

	favicon, mimeType := []byte(nil), ""
	for _, spec := range specs {
		if len(spec.Favicon) > 0 {
			favicon, mimeType = spec.Favicon, spec.FaviconMimeType
			break
		}
	}
	if len(favicon) == 0 {
		favicon = faviconIcoBytes2
		mimeType = "image/x-icon"
	}
	routes = append(
		routes,
		directFaviconRouteWithMime(routeName, "/favicon.ico", favicon, mimeType),
	)

	for _, spec := range specs {
		for _, rewrite := range spec.RouteMapping {
			route := newRoute(routeName, spec)

			applyMatchRewriteGrpc(route, spec, rewrite[0])
			applyRouteHeaderMatch(route, spec)
			applyRouteUpgrade(route, spec)
			applyRouteMatchRewrite(route, spec, rewrite[0], rewrite[1])
			applyHostRewrite(route, spec)
			ApplyRateLimits(spec.TenantID, spec.ClusterName, route.GetRoute()) // 设计限流 key
			applyRouteRetryPolicy(route, spec)
			applyRouteService(route, spec)
			applyRouteFilter(route, spec)

			routes = append(routes, route)
		}
	}

	mirror := "none"
	shadow := "off"

	for _, spec := range specs {
		if spec.MirrorCluster != "" {
			mirror = spec.MirrorCluster
			shadow = "on"

			break
		}
	}

	route := &routepb.RouteConfiguration{
		Name:                           routeName,
		MaxDirectResponseBodySizeBytes: wrapperspb.UInt32(maxDirectResponseBodySizeBytes),
		Metadata: &corev3.Metadata{
			FilterMetadata: map[string]*structpb.Struct{
				"xds.listener_extras": {
					Fields: map[string]*structpb.Value{
						"shadow": structpb.NewStringValue(shadow),
					},
				},
			},
		},
		VirtualHosts: []*routepb.VirtualHost{
			{
				Name:    "default_vhost",
				Domains: []string{"*"},
				Routes:  routes,
			},
		},
	}

	logx.Debugf("📡 Added Route: Name=%s, Size=%d, routes=%d, MirrorCluster=%s", routeName, len(specs), len(routes), mirror)

	return route
}

func NewRoute2(routeName string, specs map[string][]types.RouteSpec) *routepb.RouteConfiguration {
	route := &routepb.RouteConfiguration{
		Name:         routeName,
		VirtualHosts: make([]*routepb.VirtualHost, 0),
	}

	for domainName, _spec := range specs {
		routes := make([]*routepb.Route, 0)

		for _, spec := range _spec {
			for _, rewrite := range spec.RouteMapping {
				route := newRoute(routeName, spec)

				applyMatchRewriteGrpc(route, spec, rewrite[0])
				applyRouteHeaderMatch(route, spec)
				applyRouteUpgrade(route, spec)
				applyRouteMatchRewrite(route, spec, rewrite[0], rewrite[1])
				applyHostRewrite(route, spec)
				ApplyRateLimits(spec.TenantID, spec.ClusterName, route.GetRoute()) // 设计限流 key
				applyRouteRetryPolicy(route, spec)
				applyRouteService(route, spec)
				applyRouteFilter(route, spec)

				routes = append(routes, route)
			}
		}

		_domains := []string{"*"}

		if domainName != "" && domainName != "*" {
			_domains = []string{domainName, fmt.Sprintf("%s:*", domainName)}
		}

		route.VirtualHosts = append(
			route.VirtualHosts,
			&routepb.VirtualHost{
				Name:    "default_vhost",
				Domains: _domains,
				Routes:  routes,
			},
		)

		logx.Debugf("📡 Added Route: RouteName=%s, DomainName=%s, Size=%d, routes=%d", routeName, domainName, len(specs), len(routes))
	}

	return route
}

func NewPb(src proto.Message) *anypb.Any {
	any, _ := anypb.New(src)

	return any
}

// 开启 RateLimit descriptor
// 规则 1 每个请求都会生成，携带 cluster / tenant_id 供 RLS 识别当前路由（见 xds_server requestRouteInfo）。
func ApplyRateLimits(tenantID string, cluster string, action *routepb.RouteAction) {
	globalActions := []*routepb.RateLimit_Action{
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
	}

	// Envoy 要求 descriptor_value 非空，否则整个 RDS 被 NACK
	if tenantID != "" {
		globalActions = append(
			globalActions,
			&routepb.RateLimit_Action{
				ActionSpecifier: &routepb.RateLimit_Action_GenericKey_{
					GenericKey: &routepb.RateLimit_Action_GenericKey{
						DescriptorKey:   "tenant_id",
						DescriptorValue: tenantID,
					},
				},
			},
		)
	}

	action.RateLimits = []*routepb.RateLimit{
		// ✅ 规则 1：全局限流
		{
			Actions: globalActions,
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
