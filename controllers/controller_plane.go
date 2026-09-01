package controllers

import (
	"github.com/gin-gonic/gin"

	"xds-envoy-plane/core"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/service"
)

func PlaneIndex(c *request.Context, x core.ADSServer) {
	c.Jet(200, "index.html", service.LoadPlaneView(x, c.Query("admin-addr")).Vars())
}

func AalsList(c *request.Context) {
	keyword := c.Query("keyword")

	c.Jet(200, "access_log.html", gin.H{
		"accessLogList": service.AccessLogList(keyword),
		"keyword":       keyword,
	})
}
