package gind

import (
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-contrib/static"
	"github.com/gin-gonic/gin"

	"xds-envoy-plane/pkg/middlewares"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/pkg/server"
	"xds-envoy-plane/pkg/utils"
)

func init() {
	gin.SetMode(gin.ReleaseMode)
}

func NewGin() *server.Application {
	r := &server.Application{
		Engine: gin.New(),
	}

	// 自动处理 /foo/ -> /foo, //foo -> /foo
	r.RedirectTrailingSlash = true
	r.RemoveExtraSlash = true

	store := cookie.NewStore([]byte("secret"))
	r.Use(sessions.Sessions("mysession", store))
	r.Use(static.Serve("/RichMedias", static.LocalFile(utils.Join(utils.RootDir(), "./RichMedias"), false)))
	r.Use(middlewares.CSP())
	r.Use(middlewares.AccessLog("/favicon.ico", "/static"))

	r.Use(gin.CustomRecovery(func(c *gin.Context, err any) {
		c.JSON(500, gin.H{"error": err})
	}))

	r.StaticFile("/favicon.ico", utils.Join(utils.RootDir(), "./RichMedias", "favicon.svg"))

	r.GET("/info", func(c *request.Context) {
		c.Text("Yeah, your server is running.")
	})

	return r
}
