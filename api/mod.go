package api

import (
	"context"
	"strings"
	"xds-envoy/core/types"
	"xds-envoy/core/xds_server"
	"xds-envoy/pkg/request"
	"xds-envoy/requester"
	"xds-envoy/service"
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
		spec = append(spec, types.EndpointSpec{
			Address:   item.IpAddress,
			PortValue: uint32(item.PortValue),
			Weight:    uint32(item.Weight),
		})
	}

	if err := service.AddCluster(req); err == nil {
		xds_server.Builder.AddCluster(*payload, spec...)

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

	if err := service.SaveEndpoints(
		context.Background(),
		clusterName,
		requester.IpConfig{
			IpAddress: payload.Address,
			PortValue: int(payload.PortValue),
			Weight:    int(payload.Weight),
		},
	); err == nil {
		xds_server.Builder.AddEndpoint(clusterName, payload)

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

func AddRoute(c *request.Context, xds_server *xds_server.XdsServer) {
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

		return
	}

	xds_server.Builder.AddRoute(req.RouteName, payloads...)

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
