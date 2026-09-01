package xds_server

import (
	"fmt"
	"net"

	"xds-envoy-plane/pkg/logx"

	als "github.com/envoyproxy/go-control-plane/envoy/service/accesslog/v3"
	authv3 "github.com/envoyproxy/go-control-plane/envoy/service/auth/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	rls "github.com/envoyproxy/go-control-plane/envoy/service/ratelimit/v3"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func RunSidecarAls(port int) *grpc.Server {
	if port == 0 {
		return nil
	}

	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", port))

	if err != nil {
		logx.Fatalf("failed to listen sidecar als: Port=%d, Error=%v", port, err)
	}

	grpcServer := newGRPCServer()
	als.RegisterAccessLogServiceServer(grpcServer, NewAccessLogServer(port)) // als
	reflection.Register(grpcServer)

	serveGRPC(grpcServer, lis, "sidecar als")

	return grpcServer
}

func RunSidecarExtAuthz(port int) *grpc.Server {
	if port == 0 {
		return nil
	}

	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", port))

	if err != nil {
		logx.Fatalf("failed to listen sidecar ext_authz: Port=%d, Error=%v", port, err)
	}

	grpcServer := newGRPCServer()
	authv3.RegisterAuthorizationServer(grpcServer, NewAuthorizationServer(port)) // ext_authz
	reflection.Register(grpcServer)

	serveGRPC(grpcServer, lis, "sidecar")

	return grpcServer
}

func RunSidecarExtProc(port int) *grpc.Server {
	if port == 0 {
		return nil
	}

	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", port))

	if err != nil {
		logx.Fatalf("failed to listen sidecar ext_proc: Port=%d, Error=%v", port, err)
	}

	grpcServer := newGRPCServer()
	extprocv3.RegisterExternalProcessorServer(grpcServer, NewExtProcRewrite(port)) // ext_proc
	reflection.Register(grpcServer)

	serveGRPC(grpcServer, lis, "sidecar")

	return grpcServer
}

func RunSidecarRls(port int) *grpc.Server {
	if port == 0 {
		return nil
	}

	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", port))

	if err != nil {
		logx.Fatalf("failed to listen sidecar rls: Port=%d, Error=%v", port, err)
	}

	grpcServer := newGRPCServer()
	rls.RegisterRateLimitServiceServer(grpcServer, NewRLsServer(port)) // rls
	reflection.Register(grpcServer)

	serveGRPC(grpcServer, lis, "sidecar rls")

	return grpcServer
}
