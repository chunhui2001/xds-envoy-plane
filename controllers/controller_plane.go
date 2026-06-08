package controllers

import (
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	"xds-envoy-plane/core"
	"xds-envoy-plane/entities"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/service"
)

func PlaneIndex(c *request.Context, x core.ADSServer) {
	adminAddr := c.Query("admin-addr")
	clusters := make([]entities.ClusterStatus, 0)
	nodeId := ""
	tenantID := ""

	envoys := make([]core.NodeInfo, 0)

	if x != nil {
		envoys = x.ListNodes()
	}

	var envoy *core.NodeInfo = nil

	if adminAddr != "" {
		var err error
		envoy, err = service.QueryMetadata(adminAddr)

		if err != nil {
			logx.Errorf("Error: %+v", err)
		} else {
			envoys = []core.NodeInfo{*envoy}
			nodeId = envoy.NodeID
			tenantID = envoy.TenantID
		}
	} else {
		if len(envoys) == 0 || !envoys[0].Connected {
			c.Jet(
				200,
				"index.html",
				gin.H{
					"adminAddr": strings.TrimSpace(adminAddr),
					"envoys":    envoys,
					"nodeId":    nodeId,
					"tenantID":  tenantID,
				},
			)

			return
		}

		nodeId = envoys[0].NodeID
		tenantID = envoys[0].TenantID

		for _, node := range envoys {
			if node.NodeID == nodeId {
				envoy = &node

				break
			}
		}
	}

	if envoy == nil {
		c.Jet(
			200,
			"index.html",
			gin.H{
				"adminAddr": strings.TrimSpace(adminAddr),
				"envoys":    envoys,
				"nodeId":    nodeId,
				"tenantID":  tenantID,
			},
		)

		return
	}

	_admir_addr := envoy.AdminListener(envoy.ListenersOutside)

	if conf.Conf.Server.ServerDocker {
		_admir_addr = envoy.AdminListener(envoy.ListenersInside)
	}

	if adminAddr != "" {
		_admir_addr = adminAddr
	}

	cl, err := service.QueryClusters(_admir_addr)

	if err != nil {
		logx.Infof("Error: %+v", err)

		c.Jet(
			200,
			"index.html",
			gin.H{
				"adminAddr": strings.TrimSpace(adminAddr),
				"envoys":    envoys,
				"nodeId":    nodeId,
				"tenantID":  tenantID,
			},
		)

		return
	}

	listeners, routers, err := service.QueryConfig(_admir_addr)

	if err != nil {
		logx.Infof("Error: %+v", err)

		c.Jet(
			200,
			"index.html",
			gin.H{
				"adminAddr": strings.TrimSpace(adminAddr),
				"envoys":    envoys,
				"nodeId":    nodeId,
				"tenantID":  tenantID,
				"clusters":  clusters,
			},
		)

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
			"adminAddr": strings.TrimSpace(adminAddr),
			"envoys":    envoys,
			"nodeId":    nodeId,
			"tenantID":  tenantID,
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
