package controllers

import (
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/samber/lo"

	"xds-envoy-plane/core/types"
	"xds-envoy-plane/entities"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/xds_server"

	"xds-envoy-plane/requester"
	"xds-envoy-plane/service"
)

func AddListenerForm(c *request.Context, xds_server *xds_server.XdsServer) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	c.Jet(
		200,
		"add_listener.html",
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

	c.Jet(
		200,
		"add_cluster.html",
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

	if payload, spec, err := service.AddCluster(req); err == nil {
		xds_server.Builder.AddCluster(*payload, spec...)

		if strings.ToLower(req.DiscoverType) == "eds" {
			xds_server.Builder.AddEndpoint(payload.ClusterName, string(payload.Protocol), spec...)
		}

		xds_server.Builder.PushSnapshot(tenantID)

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func AddRouteForm(c *request.Context, xds_server *xds_server.XdsServer, envoys []entities.EnvoyInfo) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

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
			"tenantID":     tenantID,
			"allRoutes":    allRoutes,
			"clusterNames": clusterNames,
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

	if routeName, payloads, err := service.AddRoute(req); err != nil {
		c.Failc(500, "%+v", err)

		return
	} else if routeName != "" {
		xds_server.Builder.AddRoute(routeName, payloads...)
	}

	xds_server.Builder.PushSnapshot(tenantID)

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
