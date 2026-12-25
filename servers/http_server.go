package servers

import (
	"fmt"
	"net/http"

	"xds-envoy-plane/api"
	"xds-envoy-plane/controllers"
	"xds-envoy-plane/core"
	"xds-envoy-plane/developer"
	"xds-envoy-plane/pkg/gind"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/pkg/server"
)

func RunHTTPServer(port int, x core.ADSServer) *http.Server {
	r := gind.NewGin()

	registerUI(r, x)
	registerJSONAPI(r, x)
	registerJSONAliases(r, x)

	// 演示用 api
	registerDeveloperAPI(r, x)

	addr := fmt.Sprintf("0.0.0.0:%d", port)
	logx.Infof("🖥️  xDS control plane HTTP API on %s", addr)

	return server.ListenAndServe(addr, r)
}

func registerUI(r *server.Application, x core.ADSServer) {
	r.GET("/", func(c *request.Context) {
		controllers.PlaneIndex(c, x)
	})

	r.GET("/flash", func(c *request.Context) {
		controllers.PlaneIndex(c, x)
	})

	r.GET("/access-log", controllers.AalsList)

	r.GET("/AddListener/:tenantID", func(c *request.Context) {
		controllers.AddListenerForm(c)
	})

	r.GET("/listener-favicon/:tenantID", func(c *request.Context) {
		controllers.AddListenerFavicon(c)
	})

	r.GET("/tls-file/:tenantID/:id", controllers.DownloadTlsFile)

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
}

func registerDeveloperAPI(r *server.Application, x core.ADSServer) {
	g := r.Group("/developer")

	g.GET("/promise-nodejs-style", developer.DemoPromise)
	g.GET("/promise-go-style", developer.DemoGo)

	// mysql
	g.GET("/mysql-rw", developer.DemoMySQLRW)
	g.GET("/mysql-rw/read", developer.DemoMySQLRWRead)
	g.GET("/mysql-rw/write", developer.DemoMySQLRWWrite)
	g.GET("/mysql-rw/probe", developer.DemoMySQLRWProbe)
}

func registerJSONAPI(r *server.Application, x core.ADSServer) {
	g := r.Group("/api")

	g.GET("/developer/promise", developer.DemoPromise)
	g.GET("/developer/go", developer.DemoGo)
	g.GET("/developer/mysql-rw", developer.DemoMySQLRW)
	g.GET("/developer/mysql-rw/read", developer.DemoMySQLRWRead)
	g.GET("/developer/mysql-rw/write", developer.DemoMySQLRWWrite)
	g.POST("/developer/mysql-rw/probe", developer.DemoMySQLRWProbe)

	g.GET("/push-changed/:tenantID", func(c *request.Context) {
		api.PushChanged(c, x)
	})

	g.POST("/listeners/:tenantID", func(c *request.Context) {
		api.AddListener(c, x)
	})
	g.GET("/listeners/:tenantID", func(c *request.Context) {
		api.ListListeners(c)
	})
	g.GET("/listeners/port-used/:tenantID", func(c *request.Context) {
		api.SelectListenerPortUsed(c, x)
	})
	g.DELETE("/listeners/:tenantID", func(c *request.Context) {
		api.DelListener(c, x)
	})

	g.POST("/clusters/:tenantID", func(c *request.Context) {
		api.AddCluster(c, x)
	})
	g.GET("/clusters/:tenantID", func(c *request.Context) {
		api.ListClusters(c)
	})
	g.DELETE("/clusters/:tenantID", func(c *request.Context) {
		api.DelCluster(c, x)
	})

	g.POST("/endpoints/:tenantID/:clusterName", func(c *request.Context) {
		api.AddEndpoint(c, x)
	})
	g.GET("/endpoints/:tenantID/:clusterName/healthy", func(c *request.Context) {
		api.HealthyEndpoints(c, x)
	})

	g.GET("/revision/:tenantID", api.GetRevision)

	g.POST("/routes/:tenantID", func(c *request.Context) {
		api.AddRoute(c, x)
	})
	g.GET("/routes/:tenantID", func(c *request.Context) {
		api.SelectRoutesByRouteName(c)
	})
	g.DELETE("/routes/:tenantID", func(c *request.Context) {
		api.DelRoute(c, x)
	})
}

func registerJSONAliases(r *server.Application, x core.ADSServer) {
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
		api.AddEndpoint(c, x)
	})

	r.POST("/add-route/:tenantID", func(c *request.Context) {
		api.AddRoute(c, x)
	})

	r.GET("/get-routes/:tenantID", func(c *request.Context) {
		api.SelectRoutesByRouteName(c)
	})
}
