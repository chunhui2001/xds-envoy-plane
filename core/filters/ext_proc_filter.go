package filters

import (
	"xds-envoy-plane/pkg/utils"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	fextprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
)

func ExtProcFilter() *hcmpb.HttpFilter {
	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.ext_proc",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: utils.MustAny(&fextprocv3.ExternalProcessor{
				FailureModeAllow: true, // 授权服务挂了是否放行
				GrpcService: &corev3.GrpcService{
					TargetSpecifier: &corev3.GrpcService_EnvoyGrpc_{
						EnvoyGrpc: &corev3.GrpcService_EnvoyGrpc{
							ClusterName: "ext-proc-cluster",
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
