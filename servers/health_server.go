package servers

import (
	"fmt"
	"log"
	"path/filepath"

	"github.com/gin-gonic/gin"

	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/pkg/server"
	"xds-envoy-plane/pkg/utils"
)

func RunHealthServer(port int) {
	r := &server.Application{
		Engine: gin.New(),
	}

	r.StaticFile("/favicon.ico", filepath.Join(utils.RootDir(), "./RichMedias", "favicon.svg"))

	r.GET("/health_check", func(c *request.Context) {
		c.OK(true)
	})

	r.Use(gin.Recovery())

	_port := fmt.Sprintf("0.0.0.0:%d", port)

	log.Printf("🖥️  Health Server listening on %s", _port)

	r.Run(_port)
}
