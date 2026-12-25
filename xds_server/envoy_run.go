package xds_server

import (
	"context"
	"fmt"
	"net"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/notify"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/service"

	discovery "github.com/envoyproxy/go-control-plane/envoy/service/discovery/v3"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func newGRPCServer() *grpc.Server {
	return grpc.NewServer(
		grpc.MaxConcurrentStreams(1000),
	)
}

func serveGRPC(grpcServer *grpc.Server, lis net.Listener, label string) {
	go func() {
		if err := grpcServer.Serve(lis); err != nil {
			logx.Errorf("gRPC serve %s: %v", label, err)
		}
	}()
}

// RunXDS starts ADS only. Sidecar services belong on RunSidecar.
func RunXDS() (core.ADSServer, *grpc.Server) {
	_conf := conf.Conf.Server
	port := _conf.XdsServerPort
	_type := _conf.ServerMode

	var srv core.ADSServer

	if _conf.ServerMode == "sotw" {
		srv = NewSotwServer()
	} else {
		srv = NewDeltaServer()
	}

	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", port))

	if err != nil {
		logx.Fatalf("failed to listen: Port=%d, Error=%v", port, err)
	}

	grpcServer := newGRPCServer()
	discovery.RegisterAggregatedDiscoveryServiceServer(grpcServer, srv.GetServer())
	reflection.Register(grpcServer)

	logx.Infof("🖥️  [%s] gRPC server running at %d", _type+" xDS", port)

	serveGRPC(grpcServer, lis, "xDs")

	notify.Start(context.Background(), srv, notify.Deps{
		ListTenants: service.ListTenantRevisions,
		GetRevision: service.CurrentRevision,
	})

	return srv, grpcServer
}
