package gind

import (
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-contrib/static"
	"github.com/gin-gonic/gin"

	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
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

	r.RedirectTrailingSlash = true
	r.RemoveExtraSlash = true

	secret := conf.Conf.Server.SessionSecret
	if secret == "" {
		secret = "insecure-dev-session-secret"
		logx.Warnf("session_secret is empty; using insecure default")
	}

	store := cookie.NewStore([]byte(secret))
	r.Use(sessions.Sessions("mysession", store))
	r.Use(static.Serve("/RichMedias", static.LocalFile(utils.Join(utils.RootDir(), "./RichMedias"), false)))
	r.Use(middlewares.CSP())
	r.Use(middlewares.AccessLog("/favicon.ico", "/static", "/info"))

	if user := conf.Conf.Server.AdminUser; user != "" {
		r.Use(middlewares.BasicAuth(user, conf.Conf.Server.AdminPassword, "/info", "/favicon.ico"))
	} else {
		logx.Warnf("admin_user is empty; HTTP plane has no authentication")
	}

	r.Use(gin.CustomRecovery(func(c *gin.Context, err any) {
		logx.Errorf("panic: %v", err)
		c.JSON(500, gin.H{"error": "internal server error"})
	}))

	r.StaticFile("/favicon.ico", utils.Join(utils.RootDir(), "./RichMedias", "favicon.svg"))

	r.GET("/info", func(c *request.Context) {
		c.Text("Yeah, your server is running.")
	})

	return r
}
