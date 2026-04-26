package servers

import (
	"fmt"
	"log"

	"github.com/gin-gonic/gin"

	"xds-envoy-plane/api"
	"xds-envoy-plane/controllers"
	"xds-envoy-plane/xds_server"

	"xds-envoy-plane/pkg/gind"
	"xds-envoy-plane/pkg/request"
)

// runHTTPServer 提供控制面 HTTP API，用于动态推送 snapshot
func RunHTTPServer(port int, xds_server *xds_server.XdsServer) {
	r := gind.NewGin()

	r.GET("/", func(c *request.Context) {
		controllers.PlaneIndex(c, xds_server.Callback.ListEnvoys())
	})

	r.GET("/access-log", controllers.AalsList)

	r.GET("/push-changed/:tenantID", func(c *request.Context) {
		api.PushChanged(c, xds_server)
	})

	r.POST("/add-listener/:tenantID", func(c *request.Context) {
		api.AddListener(c, xds_server)
	})

	r.DELETE("/remove-listener/:tenantID", func(c *request.Context) {
		api.RemoveListener(c, xds_server)
	})

	r.POST("/add-cluster/:tenantID", func(c *request.Context) {
		api.AddCluster(c, xds_server)
	})

	r.DELETE("/remove-cluster/:tenantID", func(c *request.Context) {
		api.RemoveCluster(c, xds_server)
	})

	r.POST("/add-endpoint/:tenantID/:clusterName", func(c *request.Context) {
		api.AddEndpoint(c, xds_server)
	})

	r.DELETE("/remove-endpoint/:tenantID", func(c *request.Context) {
		api.RemoveEndpoint(c, xds_server)
	})

	r.DELETE("/remove-upstream/:tenantID", func(c *request.Context) {
		api.RemoveUpstream(c, xds_server)
	})

	r.POST("/add-route/:tenantID", func(c *request.Context) {
		api.AddRoute(c, xds_server)
	})

	r.DELETE("/remove-route/:tenantID", func(c *request.Context) {
		api.RemoveRoute(c, xds_server)
	})

	r.PUT("/upstream-weight/:tenantID", func(c *request.Context) {
		api.UpdateUpstreamWeight(c, xds_server)
	})

	r.GET("/get-routes/:tenantID", func(c *request.Context) {
		api.SelectRoutesByRouteName(c)
	})

	r.GET("/AddListener/:tenantID", func(c *request.Context) {
		controllers.AddListenerForm(c, xds_server)
	})

	r.POST("/AddListener/:tenantID", func(c *request.Context) {
		controllers.AddListenerPost(c, xds_server)
	})

	r.GET("/AddCluster/:tenantID", func(c *request.Context) {
		controllers.AddClusterForm(c, xds_server)
	})

	r.POST("/AddCluster/:tenantID", func(c *request.Context) {
		controllers.AddClusterPost(c, xds_server)
	})

	r.GET("/AddRoute/:tenantID", func(c *request.Context) {
		envoys := xds_server.Callback.ListEnvoys()

		controllers.AddRouteForm(c, xds_server, envoys)
	})

	r.POST("/AddRoute/:tenantID", func(c *request.Context) {
		controllers.AddRoutePost(c, xds_server)
	})

	r.GET("/upstream-list/:tenantID", func(c *request.Context) {
		controllers.Upstreams(c, xds_server.Callback.ListEnvoys())
	})

	r.Use(gin.Recovery())

	_port := fmt.Sprintf("0.0.0.0:%d", port)

	log.Printf("🖥️  xDS control plane HTTP API on %s", _port)

	r.Run(_port)
}
