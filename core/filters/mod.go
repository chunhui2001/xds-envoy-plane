package filters

import (
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	ratelimitcfg "github.com/envoyproxy/go-control-plane/envoy/config/ratelimit/v3"
	rbacconfigv3 "github.com/envoyproxy/go-control-plane/envoy/config/rbac/v3"
	bufferpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/buffer/v3"
	extauthzv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_authz/v3"
	fextprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	luapb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/lua/v3"
	ratelimitfilter "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ratelimit/v3"
	rbacv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/rbac/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// buffer filter 会把整个请求体缓存在内存或磁盘中，再发给上游, 对大文件不友好
// 如果上游支持流式上传，可以 移除 buffer filter，这样 Envoy 直接转发请求流，不会触发 413。
func maxRequestBytesFilter() *hcmpb.HttpFilter {
	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.buffer",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: mustAny(&bufferpb.Buffer{
				MaxRequestBytes: wrapperspb.UInt32(3 * 1024 * 1024 * 1024), // 3GiB
			}),
		},
	}
}

func rlsFilter() *hcmpb.HttpFilter {
	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.ratelimit",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: mustAny(&ratelimitfilter.RateLimit{
				Domain:          "global_qps",
				FailureModeDeny: false, // ⭐ fail-open
				Timeout:         durationpb.New(200 * time.Millisecond),
				RateLimitService: &ratelimitcfg.RateLimitServiceConfig{
					GrpcService: &corev3.GrpcService{
						TargetSpecifier: &corev3.GrpcService_EnvoyGrpc_{
							EnvoyGrpc: &corev3.GrpcService_EnvoyGrpc{
								ClusterName: "rls_server",
							},
						},
					},
					TransportApiVersion: corev3.ApiVersion_V3,
				},
			}),
		},
	}
}

func extAuthzFilter(enableGrpc bool) *hcmpb.HttpFilter {
	extAuth := extauthzv3.ExtAuthz{
		IncludePeerCertificate: true, // 可选
		TransportApiVersion:    corev3.ApiVersion_V3,
		Services: &extauthzv3.ExtAuthz_GrpcService{
			GrpcService: &corev3.GrpcService{
				TargetSpecifier: &corev3.GrpcService_EnvoyGrpc_{
					EnvoyGrpc: &corev3.GrpcService_EnvoyGrpc{
						ClusterName: "ext-authz-cluster",
					},
				},
			},
		},
		FailureModeAllow: false, // 授权服务挂了是否放行
		// MetadataContextNamespaces:      []string{"metax"},
		RouteMetadataContextNamespaces: []string{"metax"}, // 不写: 拿不到 route metadata 的。
	}

	// HTTP body 是 finite entity
	// gRPC body 是 framed stream
	// ext_authz body buffering 是按 HTTP 设计的
	// --------------------------------------------------------------
	// ext_authz 的 WithRequestBody 会强制 Envoy 先完整缓冲 HTTP body
	// 但 gRPC 本质是 HTTP/2 framed stream
	// grpcurl 的发送行为和 Go 原生 client 不完全一样
	// 于是触发了流控等待 → 双方僵住
	// 推荐配置：
	// PerConnectionBufferLimitBytes: 100MB
	// ext_authz 不缓冲 body
	// HTTP buffer filter 限制 100MB
	if !enableGrpc {
		// -- 修复 Envoy filter chain + gRPC framing 级别问题
		// (***让Envoy变成纯流式转发，而不是缓存, 否则上传大文件会返回403***)
		// 流式转发会导致 grpcurl 错误
		// extAuth.WithRequestBody = &extauthzv3.BufferSettings{
		// 	MaxRequestBytes:     1024 * 1024 * 1024, // 1MiB
		// 	AllowPartialMessage: true,
		// }
	}

	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.ext_authz",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: mustAny(&extAuth),
		},
	}
}

func buildLuaRpcFilter() *hcmpb.HttpFilter {
	luaCode := `
function envoy_on_request(request_handle)
  local headers = request_handle:headers()

  -- websocket upgrade 直接放行
  local upgrade = headers:get("upgrade")

  if upgrade ~= nil and string.lower(upgrade) == "websocket" then
    return
  end

  -- 只处理 JSON RPC
  -- local content_type = headers:get("content-type")

  -- if content_type == nil or not string.find(content_type, "application/json") then

  --   return
  -- end

  -- 只处理 POST
  local method = headers:get(":method")

  if method ~= "POST" then

    return
  end

  local body = request_handle:body()

  if body == nil then

    return
  end

  local size = math.min(body:length(), 512)
  local data = body:getBytes(0, size)
  local method = string.match(data, '"method"%s*:%s*"([^"]+)"')

  -- request_handle:logInfo("added x-rpc-method")

  if method ~= nil then
    -- 给 ratelimit 用
    request_handle:headers():replace("x-rpc-method", method)
    -- 给 als 用
    request_handle:streamInfo():dynamicMetadata():set("rpc", "method", method)
  end
end
`
	luaConfig := &luapb.Lua{
		DefaultSourceCode: &corev3.DataSource{
			Specifier: &corev3.DataSource_InlineString{
				InlineString: luaCode,
			},
		},
	}

	anyLuaConfig, _ := anypb.New(luaConfig)

	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.lua",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: anyLuaConfig,
		},
	}
}

func buildLuaHeaderFilter() *hcmpb.HttpFilter {
	luaCode := `
function envoy_on_response(response_handle)
  local headers = response_handle:headers()
  headers:remove("x-envoy-upstream-service-time")
end
`
	luaConfig := &luapb.Lua{
		SourceCodes: map[string]*corev3.DataSource{
			"inline.lua": {
				Specifier: &corev3.DataSource_InlineString{
					InlineString: luaCode,
				},
			},
		},
	}

	anyLuaConfig, _ := anypb.New(luaConfig)

	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.lua",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: anyLuaConfig,
		},
	}
}

func rbacHTTPFilter() *hcmpb.HttpFilter {
	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.rbac",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: mustAny(
				&rbacv3.RBAC{
					Rules: &rbacconfigv3.RBAC{
						Action: rbacconfigv3.RBAC_ALLOW,
						Policies: map[string]*rbacconfigv3.Policy{
							"allow-all": {
								Permissions: []*rbacconfigv3.Permission{
									{
										Rule: &rbacconfigv3.Permission_Any{
											Any: true,
										},
									},
								},
								Principals: []*rbacconfigv3.Principal{
									{
										Identifier: &rbacconfigv3.Principal_Any{
											Any: true,
										},
									},
								},
							},
							"deny-all": {
								Permissions: []*rbacconfigv3.Permission{
									{
										Rule: &rbacconfigv3.Permission_Any{
											Any: true,
										},
									},
								},
								Principals: []*rbacconfigv3.Principal{
									{
										Identifier: &rbacconfigv3.Principal_Any{
											Any: true,
										},
									},
								},
							},
						},
					},
				},
			),
		},
	}
}

func extProcFilter() *hcmpb.HttpFilter {
	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.ext_proc",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: mustAny(&fextprocv3.ExternalProcessor{
				GrpcService: &corev3.GrpcService{
					TargetSpecifier: &corev3.GrpcService_EnvoyGrpc_{
						EnvoyGrpc: &corev3.GrpcService_EnvoyGrpc{
							ClusterName: "ext_proc_cluster",
						},
					},
				},
				// 让 Envoy 先完成 endpoint 选择，再执行 ext_proc
				RouteCacheAction: fextprocv3.ExternalProcessor_CLEAR,
				// 告诉 Envoy 把 namespace = rpc 的 metadata 发送给 ext_proc
				MetadataOptions: &fextprocv3.MetadataOptions{
					ClusterMetadataForwardingNamespaces: &fextprocv3.MetadataOptions_MetadataNamespaces{
						Untyped: []string{"rpc"},
					},
				},
				ProcessingMode: &fextprocv3.ProcessingMode{
					RequestHeaderMode:  fextprocv3.ProcessingMode_SEND,
					ResponseHeaderMode: fextprocv3.ProcessingMode_SEND,
					ResponseBodyMode:   fextprocv3.ProcessingMode_STREAMED, // response 可以流式
					// RequestBodyMode:    fextprocv3.ProcessingMode_STREAMED,
					// RequestBodyMode: fextprocv3.ProcessingMode_BUFFERED, // request JSON 必须完整
					RequestBodyMode: fextprocv3.ProcessingMode_STREAMED,
					// // 不处理 response body
					// ResponseBodyMode: fextprocv3.ProcessingMode_NONE,
				},
			}),
		},
	}
}

func mustAny(m proto.Message) *anypb.Any {
	a, err := anypb.New(m)

	if err != nil {
		panic(err)
	}

	return a
}
