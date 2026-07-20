package api

import (
	"context"
	"xds-envoy-plane/core"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/requester"
	"xds-envoy-plane/service"
)

func PushChanged(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	x.PushSnapshot(tenantID)

	c.OK(true)
}

func AddListener(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")
	listenerName := c.Query("listenerName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	var payload = types.ListenerSpec{}

	if err := c.BindJSON(&payload); err != nil {
		c.Failc(413, "Error=%+v", err)

		return
	}

	logx.Infof("payload: %s", payload.DomainNames)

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

	if _, _, err := service.AddListener(tenantID, currListener, payload); err == nil {

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func AddCluster(c *request.Context, x core.ADSServer) {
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
			c.Failc(413, "无效的 cluster 名字: %s", clusterName)

			c.OK(true)
		}
	}

	if _, _, _, err := service.AddCluster(tenantID, exists, req); err == nil {

		c.OK(true)
	} else {

		c.Failc(500, "%+v", err)
	}
}

func AddEndpoint(c *request.Context) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	clusterName := c.Param("clusterName")

	if clusterName == "" {
		c.Failc(413, "%s", "clusterName required")

		return
	}

	var payload = types.EndpointSpec{}

	if err := c.BindJSON(&payload); err != nil {
		c.Failc(413, "Error=%+v", err)

		return
	}

	clss, err := service.SelectClusterByName(tenantID, clusterName)

	if err != nil {
		c.Failc(400, "Error=%+v", err)

		return
	}

	if clss == nil {
		c.Failc(413, "%s", "clusterName not exists")

		return
	}

	endpoints, err := service.SaveEndpoints(
		context.Background(),
		nil,
		tenantID,
		clusterName,
		requester.IpConfig{
			IpAddress: payload.Address,
			PortValue: int(payload.PortValue),
			Weight:    int(payload.Weight),
		},
	)

	service.DeleteEndpoints(clusterName, endpoints)

	if err == nil {

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func AddRoute(c *request.Context) {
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
			c.FlashMessage("无效的 routeName 名字: '" + routeName + "'")

			c.OK(true)
		} else {
			existsRoute = routeName
		}
	}

	if _, _, err := service.AddRoute(tenantID, existsRoute, req); err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	c.OK(true)
}

func SelectRoutesByRouteName(c *request.Context) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	routeName := c.Query("routeName")

	if routeName == "" {
		c.Failc(413, "%s", "routeName required")

		return
	}

	rows, err := service.SelectRoutesByRouteName(tenantID, routeName)

	if err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	c.OK(rows)
}
