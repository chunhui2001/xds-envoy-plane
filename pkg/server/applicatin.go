package server

import (
	"fmt"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/CloudyKit/jet/v6"
	"github.com/gin-gonic/gin"

	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/pkg/utils"
)

var views *jet.Set

func init() {
	views = jet.NewSet(
		jet.NewOSFileSystemLoader(utils.Join(utils.RootDir(), "views")),
		jet.InDevelopmentMode(),
		jet.WithDelims("{%", "%}"),
	)

	views.AddGlobal("formatDate", func(value any) string {
		var t time.Time

		switch v := value.(type) {
		case int64: // UnixNano
			t = time.Unix(0, v)
		case time.Time:
			t = v
		case string:
			if i, err := strconv.ParseInt(v, 10, 64); err == nil {
				t = time.Unix(0, i)
			} else {
				return v
			}
		default:
			return fmt.Sprintf("%v", value)
		}

		return t.Format("2006-01-02T15:04:05.000Z07:00")
	})

	views.AddGlobal("_default", func(s any, d any) any {
		if s == nil {
			return d
		}

		switch v := s.(type) {
		case string:
			if v == "" {
				return d
			}
		case int:
			if v == 0 {
				return d
			}
		case int64:
			if v == 0 {
				return d
			}
		case float64:
			if v == 0 {
				return d
			}
		case bool:
			if !v {
				return d
			}
		}

		return s
	})

	views.AddGlobal("printf", func(format string, d ...any) string {

		return fmt.Sprintf(format, d...)
	})
}

type Application struct {
	*gin.Engine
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
				handler(&request.Context{Context: c, Views: views})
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
