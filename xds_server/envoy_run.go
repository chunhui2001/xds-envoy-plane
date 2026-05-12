package xds_server

import (
	"fmt"
	"net"
	"xds-envoy-plane/pkg/logx"

	als "github.com/envoyproxy/go-control-plane/envoy/service/accesslog/v3"
	authv3 "github.com/envoyproxy/go-control-plane/envoy/service/auth/v3"
	discovery "github.com/envoyproxy/go-control-plane/envoy/service/discovery/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	rls "github.com/envoyproxy/go-control-plane/envoy/service/ratelimit/v3"
	server "github.com/envoyproxy/go-control-plane/pkg/server/v3"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

// Run 启动 gRPC 服务
func Run(port int, srv server.Server, _type string) {
	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", +port))

	if err != nil {
		logx.Fatalf("failed to listen: Port=%d, Error=%v", port, err)
	}

	grpcServer := grpc.NewServer()

	// ADS = Aggregated Discovery Service
	// ADS = Envoy 只连一个 gRPC 服务，就能拿到所有 xDS（LDS / RDS / CDS / EDS）
	discovery.RegisterAggregatedDiscoveryServiceServer(grpcServer, srv)

	// access log service
	als.RegisterAccessLogServiceServer(grpcServer, NewAccessLogServer(port))

	// 授权服务
	authv3.RegisterAuthorizationServer(grpcServer, NewAuthorizationServer(port))

	// 限流服务
	rls.RegisterRateLimitServiceServer(grpcServer, NewRLsServer(port))

	// 外部 ext_proc gRPC 服务
	extprocv3.RegisterExternalProcessorServer(grpcServer, NewExtProcServer(port))

	reflection.Register(grpcServer)

	logx.Infof("🖥️  [%s] xDS gRPC server running at :%d", _type, port)

	if err := grpcServer.Serve(lis); err != nil {
		logx.Fatalf("failed to serve: %v", err)
	}
}
