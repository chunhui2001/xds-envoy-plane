package api

import (
	"context"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/requester"
	"xds-envoy-plane/service"
	"xds-envoy-plane/xds_builder"
	"xds-envoy-plane/xds_server"
)

func PushChanged(c *request.Context, x *xds_server.SotwServer) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	x.Snapshot.PushSnapshot(xds_builder.ReBuild(tenantID))

	c.OK(true)
}

func AddListener(c *request.Context, x *xds_server.SotwServer) {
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

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func AddCluster(c *request.Context, x *xds_server.SotwServer) {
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
