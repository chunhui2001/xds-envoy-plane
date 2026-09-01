package server

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"

	"github.com/gin-gonic/gin"

	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/request"
)

type Application struct {
	*gin.Engine
}

type RouterGroup struct {
	group *gin.RouterGroup
}

func (a *Application) Group(relativePath string, handlers ...any) *RouterGroup {
	return &RouterGroup{group: a.Engine.Group(relativePath, Wrap(handlers...)...)}
}

func (g *RouterGroup) POST(relativePath string, handlers ...any) gin.IRoutes {
	logx.Log.Infoe1().Msgf("%s, Path=%s, Handlers=%s", "POST", g.group.BasePath()+relativePath, JoinHandlersString(handlers))

	return g.group.POST(relativePath, Wrap(handlers...)...)
}

func (g *RouterGroup) GET(relativePath string, handlers ...any) gin.IRoutes {
	logx.Log.Infoe1().Msgf("%s, Path=%s, Handlers=%s", "GET", g.group.BasePath()+relativePath, JoinHandlersString(handlers))

	return g.group.GET(relativePath, Wrap(handlers...)...)
}

func (g *RouterGroup) PUT(relativePath string, handlers ...any) gin.IRoutes {
	logx.Log.Infoe1().Msgf("%s, Path=%s, Handlers=%s", "PUT", g.group.BasePath()+relativePath, JoinHandlersString(handlers))

	return g.group.PUT(relativePath, Wrap(handlers...)...)
}

func (g *RouterGroup) DELETE(relativePath string, handlers ...any) gin.IRoutes {
	logx.Log.Infoe1().Msgf("%s, Path=%s, Handlers=%s", "DELETE", g.group.BasePath()+relativePath, JoinHandlersString(handlers))

	return g.group.DELETE(relativePath, Wrap(handlers...)...)
}

func (a *Application) POST(relativePath string, handlers ...any) gin.IRoutes {
	logx.Log.Infoe1().Msgf("%s, Path=%s, Handlers=%s", "POST", relativePath, JoinHandlersString(handlers))

	return a.Engine.POST(relativePath, Wrap(handlers...)...)
}

func (a *Application) GET(relativePath string, handlers ...any) gin.IRoutes {
	logx.Log.Infoe1().Msgf("%s, Path=%s, Handlers=%s", "GET", relativePath, JoinHandlersString(handlers))

	return a.Engine.GET(relativePath, Wrap(handlers...)...)
}

func (a *Application) PUT(relativePath string, handlers ...any) gin.IRoutes {
	logx.Log.Infoe1().Msgf("%s, Path=%s, Handlers=%s", "PUT", relativePath, JoinHandlersString(handlers))

	return a.Engine.PUT(relativePath, Wrap(handlers...)...)
}

func (a *Application) DELETE(relativePath string, handlers ...any) gin.IRoutes {
	logx.Log.Infoe1().Msgf("%s, Path=%s, Handlers=%s", "DELETE", relativePath, JoinHandlersString(handlers))

	return a.Engine.DELETE(relativePath, Wrap(handlers...)...)
}

func (a *Application) WSS(relativePath string, handlers ...any) gin.IRoutes {
	logx.Log.Infoe1().Msgf("%s, Path=%s, Handlers=%s", "WSS", relativePath, JoinHandlersString(handlers))

	return a.Engine.GET(relativePath, Wrap(handlers...)...)
}

func Wrap(handlers ...any) []gin.HandlerFunc {
	wrapped := make([]gin.HandlerFunc, 0, len(handlers))

	for _, h := range handlers {
		switch handler := h.(type) {
		case func(*request.Context):
			// 用户自定义 handler
			wrapped = append(wrapped, func(c *gin.Context) {
				handler(&request.Context{Context: c})
			})
		case func(*gin.Context):
			wrapped = append(wrapped, handler)
		case gin.HandlerFunc: // == func(*gin.Context)
			wrapped = append(wrapped, handler)
		default:
			panic(fmt.Sprintf("unsupported handler type: %T", h))
		}
	}

	return wrapped
}

func JoinHandlersString(handlers ...any) string {
	var names []string

	for _, h := range handlers {
		names = append(names, extractFuncNames(h)...)
	}

	return strings.Join(names, ", ")
}

func extractFuncNames(h any) []string {
	v := reflect.ValueOf(h)
	t := reflect.TypeOf(h)

	// 如果是函数 —— 直接获取名字
	if t.Kind() == reflect.Func {
		return []string{GetFunctionName(h)}
	}

	// 如果是 slice / array —— 递归处理每个元素
	if t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
		var out []string

		for i := range v.Len() {
			out = append(out, extractFuncNames(v.Index(i).Interface())...)
		}

		return out
	}

	// 其他类型 —— 忽略
	return []string{}
}

func GetFunctionName(i any) string {
	v := reflect.ValueOf(i)

	if v.Kind() != reflect.Func {
		return ""
	}

	fn := runtime.FuncForPC(v.Pointer())

	if fn == nil {
		return "unknown"
	}

	return fn.Name()
}
