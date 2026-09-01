package filters

import (
	accesslogv3 "github.com/envoyproxy/go-control-plane/envoy/config/accesslog/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	alsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/access_loggers/grpc/v3"

	"google.golang.org/protobuf/types/known/anypb"
)

func AccessLogALS() *accesslogv3.AccessLog {
	grpcAccessLog := &alsv3.HttpGrpcAccessLogConfig{
		CommonConfig: &alsv3.CommonGrpcAccessLogConfig{
			LogName: "access-log-als",
			// 指定 Envoy 连接的 cluster 名称
			GrpcService: &corev3.GrpcService{
				TargetSpecifier: &corev3.GrpcService_EnvoyGrpc_{
					EnvoyGrpc: &corev3.GrpcService_EnvoyGrpc{
						ClusterName: "access_log_cluster", // ⚠️ 必须有这个 cluster
					},
				},
			},
		},
		// 👇 关键
		AdditionalRequestHeadersToLog: []string{
			"x-request-id",
			"x-user-id",
			"x-api-key",
			"x-user-role",
			"x-forwarded-for",
			"x-envoy-external-address",
			"user-agent",
		},
	}

	grpcAny, _ := anypb.New(grpcAccessLog)

	return &accesslogv3.AccessLog{
		Name: "envoy.access_loggers.grpc",
		ConfigType: &accesslogv3.AccessLog_TypedConfig{
			TypedConfig: grpcAny,
		},
	}
}
