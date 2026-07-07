package filters

import (
	"xds-envoy-plane/pkg/utils"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	fextprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
)

func ExtRewriteFilter() *hcmpb.HttpFilter {
	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.ext_proc",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: utils.MustAny(&fextprocv3.ExternalProcessor{
				FailureModeAllow: true, // 授权服务挂了是否放行
				GrpcService: &corev3.GrpcService{
					TargetSpecifier: &corev3.GrpcService_EnvoyGrpc_{
						EnvoyGrpc: &corev3.GrpcService_EnvoyGrpc{
							ClusterName: "ext-proc-rewrite",
						},
					},
				},
				RouteCacheAction:  fextprocv3.ExternalProcessor_RETAIN,
				AllowModeOverride: true, // 允许在响应头阶段动态覆盖 body 处理模式
				ProcessingMode: &fextprocv3.ProcessingMode{
					RequestHeaderMode:  fextprocv3.ProcessingMode_SEND,
					RequestBodyMode:    fextprocv3.ProcessingMode_NONE,
					ResponseHeaderMode: fextprocv3.ProcessingMode_SEND,
					ResponseBodyMode:   fextprocv3.ProcessingMode_NONE,
				},
			}),
		},
	}
}
