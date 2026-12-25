package main

import (
	"context"
	"os/signal"
	"syscall"
	"time"

	_ "xds-envoy-plane/pkg/cli"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/lifecycle"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/servers"
	"xds-envoy-plane/xds_server"
)

var urls_internal = []string{
	"https://mainnet.infura.io/v3/6d76e84d4722424c906c26b3c78a4a65", // internal
	"https://mainnet.infura.io/v3/fedf665469c044ffa50606459bfd8c54", // internal
	"https://mainnet.infura.io/v3/95d3e329fed74a1fbf3ef9b56a0b4bdd", // internal
	"https://mainnet.infura.io/v3/8b5de70d6cdc460e911a3bb141dc1a79", // internal
}

var urls_external = []string{
	"https://mainnet.infura.io/v3/9835b7c856614fcc8c569d67fc8b1427", // external
	"https://mainnet.infura.io/v3/4199f800bd5e47cd985499cf50ef4dde", // external
	"https://mainnet.infura.io/v3/031e253140e6401794fc3db9048e9e77", // external
	"https://mainnet.infura.io/v3/d794d2820c2a49f4a1ffa1871ce35318", // external
	"https://mainnet.infura.io/v3/a7d50d8999914e5cba1055f83161bd4c", // external
	"https://mainnet.infura.io/v3/4f26ec4a8ee24e2596112b826b3dba62", // external
}

var urls_default = []string{
	"https://mainnet.infura.io/v3/4f26ec4a8ee24e2596112b826b3dba62",
	"https://mainnet.infura.io/v3/8b5de70d6cdc460e911a3bb141dc1a79",
	"https://mainnet.infura.io/v3/84d4fb302f824d55a53944f40fa8ef18",
	"https://mainnet.infura.io/v3/8b5de70d6cdc460e911a3bb141dc1a79",
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	reg := &lifecycle.Registry{}
	srvConf := conf.Conf.Server

	if srvConf.RunXDS() {
		ads, grpcSrv := xds_server.RunXDS()

		reg.AddGRPC(grpcSrv)

		if _srv := xds_server.RunShadowServer(srvConf.ShadowServerPort); _srv != nil {
			reg.AddHTTP(_srv)
		}

		if _srv := servers.RunHealthServer(srvConf.HealthServerPort); _srv != nil {
			reg.AddHTTP(_srv)
		}

		if _srv := servers.RunHTTPServer(srvConf.XdsPlanePort, ads); _srv != nil {
			reg.AddHTTP(_srv)
		}
	}

	reg.AddGRPC(xds_server.RunSidecarExtAuthz(srvConf.SidecarServerPortExtAuthz))
	reg.AddGRPC(xds_server.RunSidecarRls(srvConf.SidecarServerPortRls))
	reg.AddGRPC(xds_server.RunSidecarAls(srvConf.SidecarServerPortAls))
	reg.AddGRPC(xds_server.RunSidecarExtProc(srvConf.SidecarServerPortExtProc))

	if srvConf.EnableInfura {
		reg.AddHTTP(servers.RunInfuraServer(srvConf.InfuraProxyPortInternal, urls_internal))
		reg.AddHTTP(servers.RunInfuraServer(srvConf.InfuraProxyPortExternal, urls_external))
		reg.AddHTTP(servers.RunInfuraServer(srvConf.InfuraProxyPortDefault, urls_default))
	}

	logx.Infof("role=%s plane_id=%s, waiting for signal", srvConf.EffectiveRole(), srvConf.EffectivePlaneID())

	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	reg.Shutdown(shutdownCtx)

	logx.Infof("shutdown complete")
}
