package controllers

import (
	"strings"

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

	var payload = &types.ClusterSpec{
		ClusterName:  req.ClusterName,
		ServiceName:  req.ServiceName,
		DiscoverType: strings.ToLower(req.DiscoverType),
		Protocol:     types.Protocol(req.Protocol),
		HealthCheck: &types.HealthCheckSpec{
			URi:    req.HealthCheckUri,
			Log:    "/tmp/logs/health.log",
			Enable: req.HealthCheckEnable,
		},
	}

	var spec = make([]types.EndpointSpec, 0)

	for _, item := range req.IpConfigs {
		spec = append(
			spec,
			types.EndpointSpec{
				Address:   item.IpAddress,
				PortValue: uint32(item.PortValue),
				Weight:    100, //uint32(item.Weight),
			},
		)
	}

	if err := service.AddCluster(req); err == nil {
		xds_server.Builder.AddCluster(*payload, spec...)

		if strings.ToLower(req.DiscoverType) == "eds" {
			xds_server.Builder.AddEndpoint(payload.ClusterName, spec...)
		}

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

	payloads := make([]types.RouteSpec, 0)
	maps := make(map[string]*types.RouteSpec, 0)

	for _, item := range req.RouteConfigs {
		if cl, err := service.SelectClusterByName(item.ClusterName); err == nil {
			if cl == nil {
				c.Failc(413, "cluster not exists '%s'", item.ClusterName)

				return
			}

			if m, ok := maps[item.ClusterName]; !ok {
				maps[item.ClusterName] = &types.RouteSpec{
					Cluster:     item.ClusterName,
					ServiceName: cl.ServiceName,
					Protocol:    types.Protocol(cl.Protocol),
					// Envoy 转发时 upstream 收到的请求头不符合 WebSocket policy
					HostRewrite: cl.HostWriteLiteral,
					RouteMapping: map[string]string{
						item.MatchPrefix: item.RewriteTO,
					},
				}
			} else {
				m.RouteMapping[item.MatchPrefix] = item.RewriteTO
			}
		} else {
			c.Failc(500, "%+v", err)

			return
		}
	}

	for _, v := range maps {
		payloads = append(payloads, *v)
	}

	_, err := service.SaveRoute(req.RouteName, maps)

	if err != nil {
		c.Failc(500, "%+v", err)
	}

	xds_server.Builder.AddRoute(req.RouteName, payloads...)
	xds_server.Builder.PushSnapshot(tenantID)

	c.OK(true)
}
