package gind

import (
	"html/template"
	"time"

	"github.com/foolin/goview"
	"github.com/foolin/goview/supports/ginview"
	"github.com/gin-contrib/static"
	"github.com/gin-gonic/gin"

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

	r.HTMLRender = ginview.New(
		goview.Config{
			Root:         utils.Join(utils.RootDir(), "views"),
			Extension:    ".html",
			Master:       "layouts/master",
			DisableCache: true,
			// Delims:       goview.Delims{Left: "{{", Right: "}}"},
			Delims: goview.Delims{Left: "{%", Right: "%}"},
			// Partials:  []string{"partials/ad"},
			Funcs: template.FuncMap{
				"_time_string": func(b uint32) string {
					return time.Unix(int64(b), 0).Format("2006-01-02T15:04:05Z07:00")
				},
				"_add": func(a, b int) int {
					return a + b
				},
				"_mul": func(a, b int) int {
					return a * b
				},
				"_format_date": func(tm time.Time) string {
					return utils.ToDateTimeUTCString(tm)
				},
				"_default": func(val any, def any) any {
					if val == nil {
						return def
					}

					if s, ok := val.(string); ok && s == "" {
						return def
					}

					return val
				},
			},
		},
	)

	r.StaticFile("/favicon.ico", utils.Join(utils.RootDir(), "./RichMedias", "favicon.svg"))

	r.Use(static.Serve("/RichMedias", static.LocalFile(utils.Join(utils.RootDir(), "./RichMedias"), false)))

	return r
}
