package servers

import (
	"fmt"
	"log"

	"xds-envoy-plane/api"
	"xds-envoy-plane/controllers"
	"xds-envoy-plane/core"

	"xds-envoy-plane/pkg/gind"
	"xds-envoy-plane/pkg/request"
)

// runHTTPServer 提供控制面 HTTP API，用于动态推送 snapshot
func RunHTTPServer(port int, x core.ADSServer) {
	r := gind.NewGin()

	r.GET("/", func(c *request.Context) {
		controllers.PlaneIndex(c, x)
	})

	r.GET("/flash", func(c *request.Context) {
		controllers.PlaneIndex(c, x)
	})

	r.GET("/access-log", controllers.AalsList)

	r.GET("/push-changed/:tenantID", func(c *request.Context) {
		api.PushChanged(c, x)
	})

	r.POST("/add-listener/:tenantID", func(c *request.Context) {
		api.AddListener(c, x)
	})

	r.POST("/add-cluster/:tenantID", func(c *request.Context) {
		api.AddCluster(c, x)
	})

	r.POST("/add-endpoint/:tenantID/:clusterName", func(c *request.Context) {
		api.AddEndpoint(c)
	})

	r.POST("/add-route/:tenantID", func(c *request.Context) {
		api.AddRoute(c)
	})

	r.GET("/get-routes/:tenantID", func(c *request.Context) {
		api.SelectRoutesByRouteName(c)
	})

	r.GET("/AddListener/:tenantID", func(c *request.Context) {
		controllers.AddListenerForm(c)
	})

	r.POST("/AddListener/:tenantID", func(c *request.Context) {
		controllers.AddListenerPost(c, x)
	})

	r.DELETE("/del-listener/:tenantID", func(c *request.Context) {
		controllers.DelListener(c, x)
	})

	r.GET("/AddCluster/:tenantID", func(c *request.Context) {
		controllers.AddClusterForm(c)
	})

	r.POST("/AddCluster/:tenantID", func(c *request.Context) {
		controllers.AddClusterPost(c, x)
	})

	r.DELETE("/del-cluster/:tenantID", func(c *request.Context) {
		controllers.DelCluster(c, x)
	})

	r.GET("/AddRoute/:tenantID", func(c *request.Context) {
		controllers.AddRouteForm(c, x)
	})

	r.POST("/AddRoute/:tenantID", func(c *request.Context) {
		controllers.AddRoutePost(c, x)
	})

	r.DELETE("/del-route/:tenantID", func(c *request.Context) {
		controllers.DelRoute(c, x)
	})

	r.GET("/upstream-list/:tenantID", func(c *request.Context) {
		controllers.Upstreams(c, x.ListNodes())
	})

	_port := fmt.Sprintf("0.0.0.0:%d", port)

	log.Printf("🖥️  xDS control plane HTTP API on %s", _port)

	r.Run(_port)
}
