package main

import (
	"xds-envoy-plane/pkg/conf"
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
	"https://mainnet.infura.io/v3/4f26ec4a8ee24e2596112b826b3dba62", // internal
	"https://mainnet.infura.io/v3/8b5de70d6cdc460e911a3bb141dc1a79", // external
	"https://mainnet.infura.io/v3/84d4fb302f824d55a53944f40fa8ef18", // internal
	"https://mainnet.infura.io/v3/8b5de70d6cdc460e911a3bb141dc1a79", // external
}

// Envoy config dependency 顺序：
// Cluster
// ↓
// Endpoint
// ↓
// Listener
// ↓
// Route
// 确保实现接口
func main() {
	// srv := xds_server.NewXdsServer()
	srv := xds_server.NewSotwServer()

	go xds_server.Run(conf.Conf.Server.XdsServerPort, srv.Server, srv.Type)
	go servers.RunHealthServer(conf.Conf.Server.HealthServerPort)
	go servers.RunHTTPServer(conf.Conf.Server.XdsPlanePort, srv)
	go xds_server.RunShadowServer(conf.Conf.Server.ShadowServerPort)
	go servers.RunInfuraServer(conf.Conf.Server.InfuraProxyPortInternal, urls_internal)
	go servers.RunInfuraServer(conf.Conf.Server.InfuraProxyPortExternal, urls_external)
	go servers.RunInfuraServer(conf.Conf.Server.InfuraProxyPortDefault, urls_default)

	select {}
}
