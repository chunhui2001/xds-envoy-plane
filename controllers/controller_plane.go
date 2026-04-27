package controllers

import (
	"sort"

	"github.com/gin-gonic/gin"

	"xds-envoy-plane/entities"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/service"
)

func PlaneIndex(c *request.Context, envoys []entities.EnvoyInfo) {
	clusters := make([]entities.ClusterStatus, 0)

	nodeId := ""

	if len(envoys) == 0 || !envoys[0].Connected {
		c.Render(200, "index", gin.H{"envoys": envoys, "nodeId": nodeId, "clusters": clusters})

		return
	}

	nodeId = envoys[0].NodeID
	var envoy *entities.EnvoyInfo = nil

	for _, node := range envoys {
		if node.NodeID == nodeId {
			envoy = &node

			break
		}
	}

	if envoy == nil {
		c.Render(200, "index", gin.H{"envoys": envoys, "nodeId": nodeId, "clusters": clusters})

		return
	}

	cl, err := service.QueryClusters(envoy.AdminAddr)

	if err != nil {
		logx.Infof("Error: %+v", err)
		c.Render(200, "index", gin.H{"envoys": envoys, "nodeId": nodeId, "clusters": clusters})

		return
	}

	listeners, routers, err := service.QueryConfig(envoy.AdminAddr)

	if err != nil {
		logx.Infof("Error: %+v", err)
		c.Render(200, "index", gin.H{"envoys": envoys, "nodeId": nodeId, "clusters": clusters})

		return
	}

	clusters = cl

	sort.Slice(
		clusters,
		func(i, j int) bool {
			vi := clusters[i].Name
			vj := clusters[j].Name

			return vi < vj
		},
	)

	sort.Slice(
		listeners,
		func(i, j int) bool {
			vi := listeners[i].ListenerName
			vj := listeners[j].ListenerName

			return vi < vj
		},
	)

	sort.Slice(
		routers,
		func(i, j int) bool {
			vi := routers[i].Name
			vj := routers[j].Name

			return vi < vj
		},
	)

	c.Jet(
		200,
		"index.html",
		gin.H{
			"envoys":    envoys,
			"nodeId":    nodeId,
			"clusters":  clusters,
			"listeners": listeners,
			"routers":   routers,
		},
	)
}

func AalsList(c *request.Context) {
	keyword := c.Query("keyword")

	list := service.AccessLogList(keyword)

	c.Jet(
		200,
		"access_log.html",
		gin.H{
			"accessLogList": list,
			"keyword":       keyword,
		},
	)
}
