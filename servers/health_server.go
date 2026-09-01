package servers

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"xds-envoy-plane/pkg/hwprobe"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/pkg/server"
	"xds-envoy-plane/pkg/utils"
)

func RunHealthServer(port int) *http.Server {
	if port == 0 {
		return nil
	}

	r := &server.Application{
		Engine: gin.New(),
	}

	r.StaticFile("/favicon.ico", utils.Join(utils.RootDir(), "./RichMedias", "favicon.svg"))

	r.GET("/health_check", func(c *request.Context) {
		c.OK(true)
	})

	r.GET("/probe_hw", func(c *request.Context) {
		c.Text(hwprobe.Text())
	})

	r.Use(gin.Recovery())

	addr := fmt.Sprintf("0.0.0.0:%d", port)
	logx.Infof("🖥️  Health Server listening on %s", addr)

	return server.ListenAndServe(addr, r)
}
