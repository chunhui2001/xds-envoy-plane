package xds_server

import (
	"fmt"
	"net"
	"xds-envoy-plane/core"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"

	als "github.com/envoyproxy/go-control-plane/envoy/service/accesslog/v3"
	authv3 "github.com/envoyproxy/go-control-plane/envoy/service/auth/v3"
	discovery "github.com/envoyproxy/go-control-plane/envoy/service/discovery/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	rls "github.com/envoyproxy/go-control-plane/envoy/service/ratelimit/v3"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

// Run 启动 gRPC 服务
func RunGRPC() core.ADSServer {
	_conf := conf.Conf.Server
	port := conf.Conf.Server.XdsServerPort
	_type := _conf.ServerMode

	var srv core.ADSServer

	if _conf.ServerMode == "sotw" {
		srv = NewSotwServer()
	} else {
		srv = NewDeltaServer()
	}

	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", +port))

	if err != nil {
		logx.Fatalf("failed to listen: Port=%d, Error=%v", port, err)
	}

	grpcServer := grpc.NewServer(
		grpc.MaxConcurrentStreams(1000),
	)

	// ADS = Aggregated Discovery Service
	// ADS = Envoy 只连一个 gRPC 服务，就能拿到所有 xDS（LDS / RDS / CDS / EDS）
	discovery.RegisterAggregatedDiscoveryServiceServer(grpcServer, srv.GetServer())

	// access log service
	als.RegisterAccessLogServiceServer(grpcServer, NewAccessLogServer(port))

	// 授权服务
	authv3.RegisterAuthorizationServer(grpcServer, NewAuthorizationServer(port))

	// 限流服务
	rls.RegisterRateLimitServiceServer(grpcServer, NewRLsServer(port))

	// 外部 ext_proc gRPC 服务, 修改 rewrite
	extprocv3.RegisterExternalProcessorServer(grpcServer, NewExtProcRewrite(port))

	// 外部 ext_proc gRPC 服务, 处理缓存
	// extprocv3.RegisterExternalProcessorServer(grpcServer, NewExtProcServer(port))

	reflection.Register(grpcServer)

	logx.Infof("🖥️  [%s] xDS gRPC server running at :%d", _type, port)

	go func() {
		if err := grpcServer.Serve(lis); err != nil {
			logx.Fatalf("failed to serve: %v", err)
		}
	}()

	return srv
}
