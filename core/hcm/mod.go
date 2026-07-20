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

	"time"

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

type HcmOptions struct {
	StreamIdleTimeout             uint32 // 秒, 0=默认 300
	IdleTimeout                   uint32 // 秒, 0=默认 300
	MaxConcurrentStreams          uint32 // 0=默认 1000
	PerConnectionBufferLimitBytes uint32 // 字节, 0=默认 4MB（由 listener 层控制，此处仅透传语义）
}

func NewRdsHcm(listenerName string, routeName string, httpRbacBlockUserIP string, httpRbacAllow string, opts HcmOptions) *hcmpb.HttpConnectionManager {
	if opts.StreamIdleTimeout == 0 {
		opts.StreamIdleTimeout = 300
	}
	if opts.IdleTimeout == 0 {
		opts.IdleTimeout = 300
	}
	if opts.MaxConcurrentStreams == 0 {
		opts.MaxConcurrentStreams = 1000
	}

	_filters := make([]*hcmpb.HttpFilter, 0)

	if httpRbacBlockUserIP != "" {
		_filters = append(_filters, filters.RbacHTTPFilterDenyBlacklist(httpRbacBlockUserIP))
	}

	if httpRbacAllow != "" {
		_filters = append(_filters, filters.RbacHTTPFilterAllowCloudflare(httpRbacAllow))
	}

	// Envoy 的 retry 策略对 POST 方法有保护机制：只有在 request body 已经被 buffer 的情况下才会重试 POST。
	// _filters = append(_filters, filters.MaxRequestBytesFilter())
	// _filters = append(_filters, filters.BuildLuaTargetClusterFilter())
	// _filters = append(_filters, filters.BuildLuaRpcFilter())
	_filters = append(_filters, filters.ExtAuthzFilter())
	// _filters = append(_filters, filters.BuildLuaHeaderFilter())
	_filters = append(_filters, filters.RlsFilter())
	// _filters = append(_filters, filters.ExtProcFilter())
	_filters = append(_filters, filters.ExtRewriteFilter())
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
		StatPrefix:                 "ingress_" + listenerName,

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
		SkipXffAppend:     true, // 以 TCP remote address 为准，写入 XFF
		XffNumTrustedHops: 1,    // 信任 XFF 中倒数第 1 跳（适合前面还有一层 LB 的场景）
		StreamIdleTimeout: durationpb.New(time.Duration(opts.StreamIdleTimeout) * time.Second),
		RequestTimeout:    durationpb.New(0), // 单请求总超时：禁用，避免截断慢请求污染 P99
		Http2ProtocolOptions: &corev3.Http2ProtocolOptions{
			MaxConcurrentStreams: wrapperspb.UInt32(opts.MaxConcurrentStreams),
		},
		CommonHttpProtocolOptions: &corev3.HttpProtocolOptions{
			IdleTimeout: durationpb.New(time.Duration(opts.IdleTimeout) * time.Second),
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
												InlineString: `[%START_TIME(%Y-%m-%dT%H:%M:%S.%6fZ)%] "%REQ(:METHOD)% %REQ(X-ENVOY-ORIGINAL-PATH?:PATH)% %PROTOCOL%" %RESPONSE_CODE% %RESPONSE_FLAGS% TX:%BYTES_RECEIVED% RX:%BYTES_SENT% %DURATION%ms %RESP(X-ENVOY-UPSTREAM-SERVICE-TIME)% "X-FORWARDED-FOR:%REQ(X-FORWARDED-FOR)%" "DOWNSTREAM_REMOTE_ADDRESS:[%DOWNSTREAM_REMOTE_ADDRESS%]" "AUTHORITY:%REQ(:AUTHORITY)%" "UPSTREAM_HOST:%UPSTREAM_HOST%"` + "\r\n",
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
							Path: "/tmp/envoy_" + listenerName + "_access.log",
							AccessLogFormat: &filelog.FileAccessLog_LogFormat{
								LogFormat: &corev3.SubstitutionFormatString{
									Format: &corev3.SubstitutionFormatString_JsonFormat{
										JsonFormat: &structpb.Struct{
											Fields: map[string]*structpb.Value{
												"@timestamp":                structpb.NewStringValue("%START_TIME(%Y-%m-%dT%H:%M:%S.%6fZ)%"),
												"method":                    structpb.NewStringValue("%REQ(:METHOD)%"),
												"path":                      structpb.NewStringValue("%REQ(X-ENVOY-ORIGINAL-PATH?:PATH)%"),
												"protocol":                  structpb.NewStringValue("%PROTOCOL%"),
												"response_code":             structpb.NewStringValue("%RESPONSE_CODE%"),
												"response_flags":            structpb.NewStringValue("%RESPONSE_FLAGS%"),
												"x_forwarded_for":           structpb.NewStringValue("%REQ(X-FORWARDED-FOR)%"),
												"DOWNSTREAM_REMOTE_ADDRESS": structpb.NewStringValue("%DOWNSTREAM_REMOTE_ADDRESS%"),
												"duration_ms":               structpb.NewStringValue("%DURATION%"),
												"upstream_host":             structpb.NewStringValue("%UPSTREAM_HOST%"),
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
			// LH UH UT LR UR UF UC UO NR DI FI RL UAEX RLSE DC URX SI IH DPE UMSDR RFCF NFCF DT UPE NC OM DF DO DR UDO
			// | Flag  | 全称                                   | 含义                   | 常见场景                 |
			// | ----- | ------------------------------------ | -------------------- | -------------------- |
			// | LH    | Local Health failure                 | 本地健康检查失败             | upstream 不健康         |
			// | UH    | Upstream connection failure          | 上游连接失败               | 连不上后端                |
			// | UT    | Upstream timeout                     | 上游超时                 | 请求超时                 |
			// | UF    | Upstream overflow                    | 上游过载/拒绝              | 限流/连接池满              |
			// | UC    | Upstream connection termination      | 上游连接被关闭              | upstream reset       |
			// | UO    | Upstream overflow (queue)            | 队列溢出                 | upstream backlog     |
			// | NR    | No route found                       | 找不到路由                | route_config miss    |
			// | DI    | Direct response issued               | 直接返回                 | local_reply          |
			// | FI    | Failed injection                     | filter 注入失败          | filter error         |
			// | RL    | Rate limited                         | 被限流                  | rate limit filter    |
			// | UAEX  | Upstream auth extension failure      | ext_authz失败          | 外部鉴权拒绝               |
			// | RLSE  | Rate limit service error             | 限流服务错误               | RLS异常                |
			// | DC    | Downstream connection termination    | 客户端断开连接              | client abort         |
			// | URX   | Upstream retry overflow              | 重试超限                 | retry exhausted      |
			// | SI    | Shadow upstream invalid              | shadow cluster error | 灰度异常                 |
			// | IH    | Invalid HTTP request                 | 非法 HTTP 请求           | malformed request    |
			// | DPE   | Downstream protocol error            | 协议错误                 | HTTP2/gRPC异常         |
			// | UMSDR | Upstream max stream duration reached | 流超时                  | HTTP2 stream timeout |
			// | RFCF  | Route fallback config failure        | route fallback失败     | route config         |
			// | NFCF  | No filter chain found                | 找不到 filter chain     | listener mismatch    |
			// | DT    | Downstream termination               | 客户端断开                | client disconnect    |
			// | UPE   | Upstream pending exceeded            | pending queue满       | upstream backlog     |
			// | NC    | No cluster                           | 找不到 cluster          | cluster miss         |
			// | OM    | Out of memory                        | 内存不足                 | OOM                  |
			// | DF    | Downstream filter error              | filter处理失败           | RBAC/Lua错误           |
			// | DO    | Denied by RBAC/other filter          | **被拒绝（重点）**          | RBAC deny            |
			// | DR    | Direct response reject               | 直接拒绝响应               | local reject         |
			// | UDO   | Upstream disconnect overflow         | upstream断开溢出         | connection flood     |
			errorMapper([]string{"DO"}, 403, "Access Forbidden"),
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

// NewUnknownHostHcm 返回一个 inline route_config 的 HCM, 所有请求直接返回 421 Misdirected Request。
// 用于 SNI 未匹配任何域名时的兜底 TLS filter chain, 完成 TLS handshake 后给客户端明确提示。
func NewUnknownHostHcm(name string) *hcmpb.HttpConnectionManager {
	body := "<!DOCTYPE html><html><head><meta charset=\"UTF-8\"><title>421 Misdirected Request</title></head>" +
		"<body><h1>421 Misdirected Request</h1>" +
		"<p>请求的域名(SNI)未匹配到该 listener 的任何已配置证书, 请使用正确的域名访问。</p>" +
		"</body></html>"

	return &hcmpb.HttpConnectionManager{
		StatPrefix: "unknown_" + name,
		RouteSpecifier: &hcmpb.HttpConnectionManager_RouteConfig{
			RouteConfig: &routepb.RouteConfiguration{
				Name: "unknown_route_" + name,
				VirtualHosts: []*routepb.VirtualHost{
					{
						Name:    "unknown_vhost_" + name,
						Domains: []string{"*"},
						Routes: []*routepb.Route{
							{
								Match: &routepb.RouteMatch{
									PathSpecifier: &routepb.RouteMatch_Prefix{Prefix: "/"},
								},
								Action: &routepb.Route_DirectResponse{
									DirectResponse: &routepb.DirectResponseAction{
										Status: 421,
										Body: &corev3.DataSource{
											Specifier: &corev3.DataSource_InlineString{
												InlineString: body,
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
						},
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
