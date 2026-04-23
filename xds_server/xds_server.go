package xds_server

import (
	"context"
	"fmt"
	"net"

	als "github.com/envoyproxy/go-control-plane/envoy/service/accesslog/v3"
	authv3 "github.com/envoyproxy/go-control-plane/envoy/service/auth/v3"
	discovery "github.com/envoyproxy/go-control-plane/envoy/service/discovery/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	rls "github.com/envoyproxy/go-control-plane/envoy/service/ratelimit/v3"
	server "github.com/envoyproxy/go-control-plane/pkg/server/v3"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	_ "xds-envoy-plane/pkg/cli"

	"xds-envoy-plane/core/callbacks"
	"xds-envoy-plane/core/snapshot"
	"xds-envoy-plane/pkg/logx"
)

const tenant0Name = "tenant-0"

// var callback *callbacks.XdsCallbacks

type XdsServer struct {
	srv      server.Server
	Callback *callbacks.XdsCallbacks
	Builder  *snapshot.SnapshotBuilder
}

// NewXdsServer 创建 Delta xDS Server
func NewXdsServer() *XdsServer {
	cache := snapshot.NewCompositeCache()
	cb := callbacks.NewXdsCallbacks()
	srv := server.NewServer(context.Background(), cache, cb)

	x := &XdsServer{
		srv:      srv,
		Callback: cb,
		Builder:  snapshot.NewSnapshotBuilder(cache),
	}

	Bootstrap(tenant0Name, x)

	WatchChange(tenant0Name)

	return x
}

// Run 启动 gRPC 服务
func (x *XdsServer) Run(port int) {
	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", +port))

	if err != nil {
		logx.Fatalf("failed to listen: Port=%d, Error=%v", port, err)
	}

	grpcServer := grpc.NewServer()

	// ADS = Aggregated Discovery Service
	// ADS = Envoy 只连一个 gRPC 服务，就能拿到所有 xDS（LDS / RDS / CDS / EDS）
	discovery.RegisterAggregatedDiscoveryServiceServer(grpcServer, x.srv)

	// access log service
	als.RegisterAccessLogServiceServer(grpcServer, NewAccessLogServer(port))

	// 授权服务
	authv3.RegisterAuthorizationServer(grpcServer, NewAuthorizationServer(port))

	// 限流服务
	rls.RegisterRateLimitServiceServer(grpcServer, NewRLsServer(port))

	// 外部 ext_proc gRPC 服务
	extprocv3.RegisterExternalProcessorServer(grpcServer, NewExtProcServer(port))

	reflection.Register(grpcServer)

	logx.Infof("🖥️  xDS gRPC server running at :%d", port)

	if err := grpcServer.Serve(lis); err != nil {
		logx.Fatalf("failed to serve: %v", err)
	}
}
