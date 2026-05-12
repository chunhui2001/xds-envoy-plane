package controllers

import (
	"sort"

	"github.com/gin-gonic/gin"
	"github.com/samber/lo"

	"xds-envoy-plane/core/types"
	"xds-envoy-plane/entities"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/records"
	"xds-envoy-plane/xds_builder"
	"xds-envoy-plane/xds_server"

	"xds-envoy-plane/requester"
	"xds-envoy-plane/service"
)

func AddListenerForm(c *request.Context) {
	tenantID := c.Param("tenantID")
	listenerName := c.Query("listenerName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	listeners, _ := service.SelectListeners(tenantID, nil)
	var currListener *conf.ListenerConf = nil

	if listenerName != "" {
		if list_listener, _ := service.SelectListeners(tenantID, &listenerName); len(list_listener) > 0 {
			currListener = &list_listener[0]
		} else {
			c.FlashMessage("无效的 listenerName: '" + listenerName + "'")
		}
	}

	c.Jet(
		200,
		"add_listener.html",
		gin.H{
			"tenantID":     tenantID,
			"listeners":    listeners,
			"currListener": currListener,
		},
	)
}

func AddListenerPost(c *request.Context, x *xds_server.SotwServer) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	var payload = types.ListenerSpec{}

	if err := c.BindJSON(&payload); err != nil {
		c.Failc(413, "Error=%+v", err)

		return
	}

	if err := service.AddListener(tenantID, payload); err == nil {
		x.Snapshot.PushSnapshot(xds_builder.ReBuild(tenantID))
		c.FlashMessage("Listener 更新成功: '" + payload.Name + "'")

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func AddClusterForm(c *request.Context) {
	tenantID := c.Param("tenantID")
	clusterName := c.Query("clusterName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	cls, _ := service.SelectClusters(tenantID, nil)
	var currCluster *conf.ClusterConf = nil

	if clusterName != "" {
		if list, _ := service.SelectClusters(tenantID, &clusterName); len(list) > 0 {
			currCluster = &list[0]
		}
	}

	c.Jet(
		200,
		"add_cluster.html",
		gin.H{
			"tenantID":    tenantID,
			"clusters":    cls,
			"currCluster": currCluster,
		},
	)
}

func AddClusterPost(c *request.Context, x *xds_server.SotwServer) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	var req requester.AddClusterRequest

	if err := c.ShouldBind(&req); err != nil {
		c.Failc(413, "%+v", err.Error())

		return
	}

	if _, err := service.AddCluster(tenantID, req); err == nil {
		x.Snapshot.PushSnapshot(xds_builder.ReBuild(tenantID))
		c.FlashMessage("Cluster 更新成功: '" + req.ClusterName + "'")

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func AddRouteForm(c *request.Context, x *xds_server.SotwServer) {
	tenantID := c.Param("tenantID")
	currRouteName := c.Query("routeName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	var currRoutes []records.RouteRecord = nil

	if currRouteName != "" {
		if rows, err := service.SelectRoutesByRouteName(tenantID, currRouteName); err == nil {
			currRoutes = rows
		}
	}

	envoys := x.ListEnvoys()

	if len(envoys) == 0 {
		c.Failc(400, "%s", "稍后在试试..")

		return
	}

	var envoy *entities.EnvoyInfo = nil

	for _, item := range envoys {
		if item.NodeID == tenantID {
			envoy = &item
		}
	}

	if envoy == nil {
		c.Failc(413, "%s", "invalid tenantID")

		return
	}

	_, routers, err := service.QueryConfig(envoy.AdminAddr)

	if err != nil {
		c.Failc(500, "%s", "稍后在试试..")

		return
	}

	var allRoutes = make([]string, 0)

	for _, route := range routers {
		allRoutes = append(allRoutes, route.Name)
	}

	clusterNames := make([]string, 0)

	if cl, err := service.QueryClusters(envoy.AdminAddr); err == nil {
		clusterNames = lo.Uniq(lo.Map(cl, func(v entities.ClusterStatus, _ int) string {
			return v.Name
		}))
	}

	c.Jet(
		200,
		"add_route.html",
		gin.H{
			"tenantID":      tenantID,
			"allRoutes":     allRoutes,
			"clusterNames":  clusterNames,
			"currRoutes":    currRoutes,
			"currRouteName": currRouteName,
		},
	)
}

func AddRoutePost(c *request.Context, x *xds_server.SotwServer) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	var req requester.AddRouteRequest

	if err := c.ShouldBind(&req); err != nil {
		c.Failc(413, "%+v", err.Error())

		return
	}

	if _, _, err := service.AddRoute(tenantID, req); err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	x.Snapshot.PushSnapshot(xds_builder.ReBuild(tenantID))

	c.OK(true)
}

func Upstreams(c *request.Context, envoys []entities.EnvoyInfo) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	clusters := make([]entities.ClusterStatus, 0)

	var envoy *entities.EnvoyInfo = nil

	for _, node := range envoys {
		if node.NodeID == tenantID {
			envoy = &node

			break
		}
	}

	if envoy == nil {
		c.Failc(413, "%s", "invalid tenantID")

		return
	}

	if cl, err := service.QueryClusters(envoy.AdminAddr); err == nil {
		clusters = cl
	}

	sort.Slice(
		clusters,
		func(i, j int) bool {
			vi := clusters[i].Name
			vj := clusters[j].Name

			return vi < vj
		},
	)

	c.Jet(
		200,
		"up_streams.html",
		gin.H{
			"tenantID": tenantID,
			"clusters": clusters,
		},
	)
}
