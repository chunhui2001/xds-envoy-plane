package api

import (
	"context"
	"strings"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/requester"
	"xds-envoy-plane/service"
	"xds-envoy-plane/xds_server"
)

func PushChanged(c *request.Context, xds_server *xds_server.XdsServer) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	xds_server.Builder.PushSnapshot(tenantID)

	c.OK(true)
}

func AddListener(c *request.Context, xds_server *xds_server.XdsServer) {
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

	if err := service.AddListener(payload); err == nil {
		xds_server.Builder.AddRDsListener(payload)

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func RemoveListener(c *request.Context, xds_server *xds_server.XdsServer) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	listenerName := c.Query("listenerName")

	if listenerName == "" {
		c.Failc(413, "%s", "listenerName required")

		return
	}

	xds_server.Builder.RemoveListener(listenerName)

	c.OK(true)
}

func AddCluster(c *request.Context, xds_server *xds_server.XdsServer) {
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

	if payload, spec, err := service.AddCluster(req); err == nil {
		xds_server.Builder.AddCluster(*payload, spec...)

		if strings.ToLower(req.DiscoverType) == "eds" {
			xds_server.Builder.AddEndpoint(payload.ClusterName, string(payload.Protocol), spec...)
		}

		c.OK(true)
	} else {

		c.Failc(500, "%+v", err)
	}
}

func RemoveCluster(c *request.Context, xds_server *xds_server.XdsServer) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	clusterName := c.Query("clusterName")

	if clusterName == "" {
		c.Failc(413, "%s", "clusterName required")

		return
	}

	xds_server.Builder.RemoveCluster(clusterName)

	c.OK(true)
}

func AddEndpoint(c *request.Context, xds_server *xds_server.XdsServer) {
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

	clss, err := service.SelectClusterByName(clusterName)

	if err != nil {
		c.Failc(400, "Error=%+v", err)

		return
	}

	if clss == nil {
		c.Failc(413, "%s", "clusterName not exists")

		return
	}

	if err := service.SaveEndpoints(
		context.Background(),
		nil,
		clusterName,
		requester.IpConfig{
			IpAddress: payload.Address,
			PortValue: int(payload.PortValue),
			Weight:    int(payload.Weight),
		},
	); err == nil {
		xds_server.Builder.AddEndpoint(clusterName, clss.Protocol, payload)

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func RemoveEndpoint(c *request.Context, xds_server *xds_server.XdsServer) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	clusterName := c.Query("clusterName")

	if clusterName == "" {
		c.Failc(413, "%s", "clusterName required")

		return
	}

	xds_server.Builder.RemoveEndpoint(clusterName)

	c.OK(true)
}

func RemoveUpstream(c *request.Context, xds_server *xds_server.XdsServer) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	clusterName := c.Query("clusterName")

	if clusterName == "" {
		c.Failc(413, "%s", "clusterName required")

		return
	}

	var payload = types.EndpointSpec{}

	if err := c.BindJSON(&payload); err != nil {
		c.Failc(413, "Error=%+v", err)

		return
	}

	xds_server.Builder.RemoveUpstream(clusterName, payload)

	c.OK(true)
}

func AddRoute(c *request.Context, xds *xds_server.XdsServer) {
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

	if routeName, payloads, err := service.AddRoute(req); err != nil {
		c.Failc(500, "%+v", err)

		return
	} else if routeName != "" {
		xds.Builder.AddRoute(routeName, payloads...)
	}

	c.OK(true)
}

func RemoveRoute(c *request.Context, xds_server *xds_server.XdsServer) {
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

	xds_server.Builder.RemoveRoute(routeName)

	c.OK(true)
}

func UpdateUpstreamWeight(c *request.Context, xds_server *xds_server.XdsServer) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	clusterName := c.Query("clusterName")

	if clusterName == "" {
		c.Failc(413, "%s", "clusterName required")

		return
	}

	var payload = types.EndpointSpec{}

	if err := c.BindJSON(&payload); err != nil {
		c.Failc(413, "Error=%+v", err)

		return
	}

	updated := xds_server.Builder.UpdateUpstreamWeight(
		clusterName,
		payload,
	)

	c.OK(updated)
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
