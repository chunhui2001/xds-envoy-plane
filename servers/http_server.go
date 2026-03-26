package servers

import (
	"github.com/gin-gonic/gin"

	"xds-envoy/core/xds_server"

	"xds-envoy/pkg/gind"
	"xds-envoy/pkg/logx"
	"xds-envoy/pkg/request"
)

// runHTTPServer 提供控制面 HTTP API，用于动态推送 snapshot
func RunHTTPServer(xds *xds_server.XdsServer) {
	r := gind.NewGin()

	r.GET("/", func(c *request.Context) {
		// controllers.PlaneIndex(c, callbacks.ListEnvoys())
	})

	// 只启用 Recovery，不要 Gin access log
	r.Use(gin.Recovery())

	logx.Infof("xDS control plane Http API on 0.0.0.0:8000")

	r.Run("0.0.0.0:8000")
}
