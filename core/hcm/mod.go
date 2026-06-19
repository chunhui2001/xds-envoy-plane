package hcm

import (
	accesslogv3 "github.com/envoyproxy/go-control-plane/envoy/config/accesslog/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	routepb "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"
	filelog "github.com/envoyproxy/go-control-plane/envoy/extensions/access_loggers/file/v3"
	streamv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/access_loggers/stream/v3"
	routerpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/router/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"

	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"xds-envoy-plane/core/filters"
	"xds-envoy-plane/pkg/utils"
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
	_filters := make([]*hcmpb.HttpFilter, 0)

	// _filters = append(_filters, filters.MaxRequestBytesFilter())
	_filters = append(_filters, filters.BuildLuaRpcFilter())
	_filters = append(_filters, filters.ExtAuthzFilter())
	_filters = append(_filters, filters.BuildLuaHeaderFilter())
	// _filters = append(_filters, filters.BuildWasmHTTPFilter("xds_log_filter", utils.Join(utils.RootDir(), "./META-INF", "xds_log_wasm.wasm")))
	_filters = append(_filters, filters.RlsFilter())
	// _filters = append(_filters, filters.RbacHTTPFilter())
	_filters = append(_filters, filters.ExtProcFilter())
	// _filters = append(_filters, filters.CompressorFilter())

	_filters = append(
		_filters,
		&hcmpb.HttpFilter{
			Name: "envoy.filters.http.router",
			ConfigType: &hcmpb.HttpFilter_TypedConfig{
				TypedConfig: utils.MustAny(&routerpb.Router{}),
			},
		},
	)

	hcm := &hcmpb.HttpConnectionManager{
		CodecType:                  hcmpb.HttpConnectionManager_AUTO,
		ServerName:                 "nginx",
		ServerHeaderTransformation: hcmpb.HttpConnectionManager_OVERWRITE,
		GenerateRequestId:          wrapperspb.Bool(true),
		NormalizePath:              wrapperspb.Bool(true), // /a/../b > /b
		MergeSlashes:               true,                  // /a//b > /a/b, /eth-mainnet-full// > /eth-mainnet-full/
		StatPrefix:                 "ingress_" + name,

		// 让 Envoy 使用直接连接的客户端 IP（TCP 层的 remote address）来确定真实来源 IP，而不是信任 X-Forwarded-For 头。
		// - Envoy 会把这个 IP 追加到 X-Forwarded-For 头中，再转发给上游
		// - 同时会设置 X-Envoy-External-Address 为真实客户端 IP
		// - 必须开启，否则 Envoy 默认信任请求中已有的 XFF 头，容易被伪造
		//
		// 典型场景: 客户端 → LB → Envoy → 上游，
		// 开启 UseRemoteAddress 后 Envoy 能正确识别 LB 传来的真实客户端 IP，
		// XffNumTrustedHops=1, 表示信任上游传来的一跳 XFF。
		UseRemoteAddress: wrapperspb.Bool(true),
		// 阻止 Envoy 将自己的地址或客户端 IP 追加到 X-Forwarded-For 头。
		SkipXffAppend:     true,              // 以 TCP remote address 为准，写入 XFF
		XffNumTrustedHops: 1,                 // 信任 XFF 中倒数第 1 跳（适合前面还有一层 LB 的场景）
		StreamIdleTimeout: durationpb.New(0), // 禁用空闲超时
		RequestTimeout:    durationpb.New(0), // 禁用单请求超时
		Http2ProtocolOptions: &corev3.Http2ProtocolOptions{
			MaxConcurrentStreams: wrapperspb.UInt32(500),
		},
		CommonHttpProtocolOptions: &corev3.HttpProtocolOptions{
			IdleTimeout: durationpb.New(0), // 禁用空闲超时
		},
		// 允许升级到 websocket
		UpgradeConfigs: []*hcmpb.HttpConnectionManager_UpgradeConfig{
			{
				UpgradeType: "CONNECT",
			},
			{
				UpgradeType: "websocket",
			},
		},
		AccessLog: []*accesslogv3.AccessLog{
			filters.AccessLogALS(),
			{
				Name: "envoy.access_loggers.stdout",
				ConfigType: &accesslogv3.AccessLog_TypedConfig{
					TypedConfig: utils.MustAny(
						&streamv3.StdoutAccessLog{
							AccessLogFormat: &streamv3.StdoutAccessLog_LogFormat{
								LogFormat: &corev3.SubstitutionFormatString{
									// Format: &corev3.SubstitutionFormatString_TextFormat{
									// 	// TextFormat: `[%START_TIME(%Y-%m-%dT%H:%M:%S.%6fZ)%] "%REQ(:METHOD)% %REQ(X-ENVOY-ORIGINAL-PATH?:PATH)% %PROTOCOL%" %RESPONSE_CODE% %RESPONSE_FLAGS% %BYTES_RECEIVED% %BYTES_SENT% %DURATION% %RESP(X-ENVOY-UPSTREAM-SERVICE-TIME)% "%REQ(X-FORWARDED-FOR)%" "%REQ(USER-AGENT)%" "%REQ(X-REQUEST-ID)%" "%REQ(:AUTHORITY)%" "%UPSTREAM_HOST%"` + "\r\n",
									// 	TextFormat: `[%START_TIME(%Y-%m-%dT%H:%M:%S.%6fZ)%] "%REQ(:METHOD)% %REQ(X-ENVOY-ORIGINAL-PATH?:PATH)% %PROTOCOL%" %RESPONSE_CODE% %RESPONSE_FLAGS% TX:%BYTES_RECEIVED% RX:%BYTES_SENT% %DURATION%ms %RESP(X-ENVOY-UPSTREAM-SERVICE-TIME)% "%REQ(X-FORWARDED-FOR)%" "%REQ(:AUTHORITY)%" "%UPSTREAM_HOST%"` + "\r\n",
									// },
									Format: &corev3.SubstitutionFormatString_TextFormatSource{
										TextFormatSource: &corev3.DataSource{
											Specifier: &corev3.DataSource_InlineString{
												InlineString: `[%START_TIME(%Y-%m-%dT%H:%M:%S.%6fZ)%] "%REQ(:METHOD)% %REQ(X-ENVOY-ORIGINAL-PATH?:PATH)% %PROTOCOL%" %RESPONSE_CODE% %RESPONSE_FLAGS% TX:%BYTES_RECEIVED% RX:%BYTES_SENT% %DURATION%ms %RESP(X-ENVOY-UPSTREAM-SERVICE-TIME)% "%REQ(X-FORWARDED-FOR)%" "%REQ(:AUTHORITY)%" "%UPSTREAM_HOST%"` + "\r\n",
											},
										},
									},
								},
							},
						},
					),
				},
			},
			{
				Name: "envoy.access_loggers.file",
				ConfigType: &accesslogv3.AccessLog_TypedConfig{
					TypedConfig: utils.MustAny(
						&filelog.FileAccessLog{
							Path: "/tmp/envoy_" + name + "_access.log",
							AccessLogFormat: &filelog.FileAccessLog_LogFormat{
								LogFormat: &corev3.SubstitutionFormatString{
									Format: &corev3.SubstitutionFormatString_JsonFormat{
										JsonFormat: &structpb.Struct{
											Fields: map[string]*structpb.Value{
												"method":        structpb.NewStringValue("%REQ(:METHOD)%"),
												"path":          structpb.NewStringValue("%REQ(:PATH)%"),
												"protocol":      structpb.NewStringValue("%PROTOCOL%"),
												"response_code": structpb.NewStringValue("%RESPONSE_CODE%"),
												"duration_ms":   structpb.NewStringValue("%DURATION%"),
												"upstream_host": structpb.NewStringValue("%UPSTREAM_HOST%"),
												// "grpc_status":   structpb.NewStringValue("%GRPC_STATUS%"),
											},
										},
									},
								},
							},
						},
					),
				},
			},
		},
	}

	hcm.RouteSpecifier = &hcmpb.HttpConnectionManager_Rds{
		Rds: &hcmpb.Rds{
			RouteConfigName: routeName,
			ConfigSource: &corev3.ConfigSource{
				ConfigSourceSpecifier: &corev3.ConfigSource_Ads{},
			},
		},
	}

	hcm.HttpFilters = _filters

	// 错误页面
	applyLocalReplyConfig(hcm)

	return hcm
}

func Apply301Redirect() *hcmpb.HttpConnectionManager_RouteConfig {
	return &hcmpb.HttpConnectionManager_RouteConfig{
		RouteConfig: &routepb.RouteConfiguration{
			Name: "redirect_route",
			VirtualHosts: []*routepb.VirtualHost{
				{
					Name:    "redirect_to_https",
					Domains: []string{"*"},
					Routes: []*routepb.Route{
						{
							Match: &routepb.RouteMatch{
								PathSpecifier: &routepb.RouteMatch_Prefix{
									Prefix: "/",
								},
							},
							Action: &routepb.Route_Redirect{
								Redirect: &routepb.RedirectAction{
									SchemeRewriteSpecifier: &routepb.RedirectAction_HttpsRedirect{
										HttpsRedirect: true,
									},
									ResponseCode: routepb.RedirectAction_MOVED_PERMANENTLY,
								},
							},
						},
					},
				},
			},
		},
	}
}

func applyLocalReplyConfig(hcmConfig *hcmpb.HttpConnectionManager) {
	hcmConfig.LocalReplyConfig = &hcmpb.LocalReplyConfig{
		Mappers: []*hcmpb.ResponseMapper{
			// 403 - RBAC / authz
			// errorMapper([]string{"AP"}, 403, "Auth Panic"),
			// 404 - No Route
			errorMapper([]string{"NR"}, 404, "Not Found"),
			// 521 - Upstream connect failure
			errorMapper([]string{"UF"}, 521, "Web Server Down"),
			// 523 - No healthy upstream
			errorMapper([]string{"UH"}, 523, "Origin Unreachable"),
			// 504 - Timeout
			errorMapper([]string{"UT"}, 504, "Gateway Timeout"),
			// 502 - Upstream reset
			errorMapper([]string{"UC"}, 502, "Bad Gateway"),
			// 503 - Overflow
			errorMapper([]string{"UO"}, 503, "Service Unavailable"),

			// ===== fallback 5xx =====
			// {
			// 	Filter: &hcmpb.ResponseMapper_StatusCodeFilter{
			// 		StatusCodeFilter: &typev3.Int32Range{
			// 			Start: 500,
			// 			End:   599,
			// 		},
			// 	},
			// 	StatusCode: wrapperspb.UInt32(500),
			// },
		},
	}
}

func errorMapper(flags []string, code uint32, title string) *hcmpb.ResponseMapper {
	return &hcmpb.ResponseMapper{
		Filter: &accesslogv3.AccessLogFilter{
			FilterSpecifier: &accesslogv3.AccessLogFilter_ResponseFlagFilter{
				ResponseFlagFilter: &accesslogv3.ResponseFlagFilter{
					Flags: flags,
				},
			},
		},
		StatusCode: wrapperspb.UInt32(code),
		HeadersToAdd: []*corev3.HeaderValueOption{
			{
				Header: &corev3.HeaderValue{
					Key:   "content-type",
					Value: "text/html; charset=utf-8",
				},
			},
		},
		BodyFormatOverride: &corev3.SubstitutionFormatString{
			OmitEmptyValues: true,
			ContentType:     "text/html; charset=UTF-8",
			Format: &corev3.SubstitutionFormatString_TextFormatSource{
				TextFormatSource: &corev3.DataSource{
					Specifier: &corev3.DataSource_InlineString{
						InlineString: `
<!DOCTYPE html>
<html>
<head>
<meta charset="UTF-8">
<title>Error</title>
</head>
<body>
<h1>%RESPONSE_CODE% ` + title + `</h1>
<p>Trace ID: %REQ(X-REQUEST-ID)%</p>
<p>Cluster: %UPSTREAM_CLUSTER%</p>
<p>Client IP: %DOWNSTREAM_REMOTE_ADDRESS%</p>
<p>Error Flags: %RESPONSE_FLAGS%</p>
<p>Time: [%START_TIME(%Y-%m-%dT%H:%M:%S.%6fZ)%]</p>
</body>
</html>
`,
					},
				},
			},
		},
	}
}
