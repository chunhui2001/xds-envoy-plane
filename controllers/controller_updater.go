package controllers

import (
	"github.com/gin-gonic/gin"

	"xds-envoy/core/types"
	"xds-envoy/core/xds_server"
	"xds-envoy/pkg/request"

	"xds-envoy/requester"
	"xds-envoy/service"
)

func AddListenerForm(c *request.Context, xds_server *xds_server.XdsServer) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	c.Render(
		200,
		"add_listener",
		gin.H{
			"tenantID": tenantID,
		},
	)
}

func AddListenerPost(c *request.Context, xds_server *xds_server.XdsServer) {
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
		xds_server.Builder.PushSnapshot(tenantID)

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func AddClusterForm(c *request.Context, xds_server *xds_server.XdsServer) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	c.Render(
		200,
		"add_cluster",
		gin.H{
			"tenantID": tenantID,
		},
	)
}

func AddClusterPost(c *request.Context, xds_server *xds_server.XdsServer) {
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

	if err := service.AddCluster(req, xds_server); err == nil {
		xds_server.Builder.PushSnapshot(tenantID)

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func AddRouteForm(c *request.Context, xds_server *xds_server.XdsServer) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	c.Render(
		200,
		"add_route",
		gin.H{
			"tenantID": tenantID,
		},
	)
}

func AddRoutePost(c *request.Context, xds_server *xds_server.XdsServer) {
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

	if err := service.AddRoute(req, xds_server); err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	xds_server.Builder.PushSnapshot(tenantID)

	c.OK(true)
}
