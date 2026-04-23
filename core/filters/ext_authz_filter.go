package filters

import (
	"xds-envoy-plane/pkg/utils"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extauthzv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_authz/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
)

func ExtAuthzFilter() *hcmpb.HttpFilter {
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
		// MetadataContextNamespaces:      []string{"als.access_log.rt"},
		RouteMetadataContextNamespaces: []string{"als.access_log.rt"}, // 不写: 拿不到 route metadata 的。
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
	// if !enableGrpc {
	// 	// -- 修复 Envoy filter chain + gRPC framing 级别问题
	// 	// (***让Envoy变成纯流式转发，而不是缓存, 否则上传大文件会返回403***)
	// 	// 流式转发会导致 grpcurl 错误
	// 	// extAuth.WithRequestBody = &extauthzv3.BufferSettings{
	// 	// 	MaxRequestBytes:     1024 * 1024 * 1024, // 1MiB
	// 	// 	AllowPartialMessage: true,
	// 	// }
	// }

	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.ext_authz",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: utils.MustAny(&extAuth),
		},
	}
}
