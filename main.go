package main

import (
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/servers"
	"xds-envoy-plane/xds_server"
)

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
	xds := xds_server.NewXdsServer()

	go xds.Run(conf.Conf.Server.XdsServerPort)
	go servers.RunHealthServer(conf.Conf.Server.HealthServerPort)
	go servers.RunHTTPServer(conf.Conf.Server.XdsPlanePort, xds)
	go servers.RunInfuraServer(conf.Conf.Server.InfuraProxyPort)
	go xds_server.RunShadowServer(conf.Conf.Server.ShadowServerPort)

	select {}
}
