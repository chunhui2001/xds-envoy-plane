package xds_server

import (
	"context"
	"fmt"
	"net"

	discovery "github.com/envoyproxy/go-control-plane/envoy/service/discovery/v3"
	server "github.com/envoyproxy/go-control-plane/pkg/server/v3"

	"google.golang.org/grpc"

	_ "xds-envoy/pkg/cli"

	"xds-envoy/core/callbacks"
	"xds-envoy/core/snapshot"
	"xds-envoy/pkg/logx"
)

var xds *XdsServer

type XdsServer struct {
	srv   server.Server
	Cache *snapshot.CompositeCache
}

// NewXdsServer 创建 Delta xDS Server
func NewXdsServer() *XdsServer {
	cache := snapshot.NewCompositeCache()

	srv := server.NewServer(
		context.Background(),
		cache,
		callbacks.NewXdsCallbacks(),
	)

	xds = &XdsServer{
		srv:   srv,
		Cache: cache,
	}

	WatchChange()

	return xds
}

// Run 启动 gRPC 服务
func (x *XdsServer) Run(port int) {
	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", +port))

	if err != nil {
		logx.Fatalf("failed to listen: Port=%d, Error=%v", port, err)
	}

	grpcServer := grpc.NewServer()
	discovery.RegisterAggregatedDiscoveryServiceServer(grpcServer, x.srv)

	logx.Infof("xDS gRPC server running at :%d", port)

	if err := grpcServer.Serve(lis); err != nil {
		logx.Fatalf("failed to serve: %v", err)
	}
}
