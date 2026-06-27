package controllers

import (
	"fmt"
	"sort"

	"github.com/gin-gonic/gin"
	"github.com/samber/lo"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/entities"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/records"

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

func AddListenerPost(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")
	listenerName := c.Query("listenerName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	var payload = &types.ListenerSpec{}

	if err := c.ShouldBind(&payload); err != nil {
		c.Failc(413, "Error=%+v", err)

		return
	}

	var currListener *conf.ListenerConf = nil

	if listenerName != "" {
		if listenerName != "" {
			if list_listener, _ := service.SelectListeners(tenantID, &listenerName); len(list_listener) > 0 {
				currListener = &list_listener[0]
			} else {
				c.FlashMessage("无效的 listenerName: '" + listenerName + "'")
			}
		}
	}

	if spec, updateRoutes, err := service.AddListener(tenantID, currListener, *payload); err == nil {
		logx.Infof("AddListener: RouteName=%s, updateRoutes: size=%d", spec.RouteName, len(updateRoutes))

		x.AddRDsListener(tenantID, currListener, spec, updateRoutes)

		if listenerName != "" {
			c.FlashMessage("Listener 更新成功: '" + payload.Name + "'")
		} else {
			c.FlashMessage("Listener 创建成功: '" + payload.Name + "'")
		}

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func DelListener(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")
	listenerName := c.Query("listenerName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	if err := service.DelListener(tenantID, listenerName); err == nil {
		x.DelRDsListener(tenantID, listenerName)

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

func AddClusterPost(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")
	clusterName := c.Query("clusterName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	var req requester.AddClusterRequest

	if err := c.ShouldBind(&req); err != nil {
		c.Failc(413, "%+v", err.Error())

		return
	}

	var exists *conf.ClusterConf

	if clusterName != "" {
		if list, _ := service.SelectClusters(tenantID, &clusterName); len(list) > 0 {
			clusterName = list[0].ClusterName
			exists = &list[0]
		} else {
			c.FlashMessage("无效的 cluster 名字: '" + clusterName + "'")

			c.OK(true)
		}
	}

	if cls, edpts, updateRoute, err := service.AddCluster(tenantID, exists, req); err == nil {
		x.AddCluster(tenantID, clusterName, cls, updateRoute, edpts...)

		if clusterName != "" {
			c.FlashMessage("Cluster 更新成功: '" + req.ClusterName + "'")
		} else {
			c.FlashMessage("Cluster 创建成功: '" + req.ClusterName + "'")
		}

		c.OK(true)
	} else {
		c.FlashMessage(fmt.Sprintf("Cluster 创建失败: '%s', Error=%+v", req.ClusterName, err))

		c.Failc(500, "%+v", err)
	}
}

func DelCluster(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")
	clusterName := c.Query("clusterName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	if err := service.DelCluster(tenantID, clusterName); err == nil {
		x.DelCluster(tenantID, clusterName)

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func DelRoute(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")
	routeName := c.Query("routeName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	if err := service.DelRoute(tenantID, routeName); err == nil {
		x.DelRoute(tenantID, routeName)

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func AddRouteForm(c *request.Context, x core.ADSServer) {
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

	envoys := x.ListNodes()

	if len(envoys) == 0 {
		c.Failc(400, "%s", "稍后在试试..")

		return
	}

	var envoy *core.NodeInfo = nil

	for _, item := range envoys {
		if item.TenantID == tenantID {
			envoy = &item
		}
	}

	if envoy == nil {
		c.Failc(413, "%s", "invalid tenantID")

		return
	}

	_admir_addr := envoy.AdminListener(envoy.ListenersOutside)

	if conf.Conf.Server.ServerDocker {
		_admir_addr = envoy.AdminListener(envoy.ListenersInside)
	}

	_, routers, err := service.QueryConfig(_admir_addr)

	if err != nil {
		c.Failc(500, "%s", "稍后在试试..")

		return
	}

	var allRoutes = make([]string, 0)

	for _, route := range routers {
		allRoutes = append(allRoutes, route.Name)
	}

	clusterNames := make([]string, 0)

	if cl, err := service.QueryClusters(_admir_addr); err == nil {
		clusterNames = lo.Uniq(lo.Map(cl, func(v entities.ClusterStatus, _ int) string {
			return v.Name
		}))
	}

	routeNames, _ := service.SelectUnRefrencedRouteNames(tenantID, allRoutes)

	if routeNames != nil {
		allRoutes = append(allRoutes, routeNames...)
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

func AddRoutePost(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")
	routeName := c.Query("routeName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	var req requester.AddRouteRequest

	if err := c.ShouldBind(&req); err != nil {
		c.Failc(413, "%+v", err.Error())

		return
	}

	existsRoute := ""

	if routeName != "" {
		if list, _ := service.SelectRoutesByRouteName(tenantID, routeName); len(list) == 0 {
			// c.FlashMessage("无效的 routeName 名字: '" + routeName + "'")

			routeName = ""
		} else {
			existsRoute = routeName
		}
	}

	if _routeName, spec, err := service.AddRoute(tenantID, existsRoute, req); err != nil {
		c.FlashMessage(fmt.Sprintf("Route 更新失败: '"+_routeName+"', Error=%+v", err))

		c.OK(false)
		return
	} else {

		x.AddRoute(tenantID, _routeName, spec...)

		if existsRoute != "" {
			c.FlashMessage("Route 更新成功: '" + _routeName + "'")
		} else {

			c.FlashMessage("Route 创建成功: '" + _routeName + "'")
		}
	}

	c.OK(true)
}

func Upstreams(c *request.Context, envoys []core.NodeInfo) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	clusters := make([]entities.ClusterStatus, 0)

	var envoy *core.NodeInfo = nil

	for _, node := range envoys {
		if node.TenantID == tenantID {
			envoy = &node

			break
		}
	}

	if envoy == nil {
		c.Failc(413, "%s", "invalid tenantID")

		return
	}

	_admir_addr := envoy.AdminListener(envoy.ListenersOutside)

	if conf.Conf.Server.ServerDocker {
		_admir_addr = envoy.AdminListener(envoy.ListenersInside)
	}

	if cl, err := service.QueryClusters(_admir_addr); err == nil {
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
