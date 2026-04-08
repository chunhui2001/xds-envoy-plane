package main

import (
	"xds-envoy/core/xds_server"
	"xds-envoy/servers"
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

	go xds.Run(18100)
	go servers.RunHTTPServer(8000, xds)
	go servers.RunInfuraServer(19873)
	go xds_server.RunShadowServer(16374)

	select {}
}
