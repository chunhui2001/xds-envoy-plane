package request

import (
	"fmt"
	"time"
	"xds-envoy-plane/pkg/cli"

	"github.com/gin-gonic/gin"
)

type Context struct {
	*gin.Context
}

func (c *Context) UserID() string {

	return c.GetString("user_id")
}

func (c *Context) OK(data any) {
	c.JSON(200, gin.H{"code": 200, "data": data})
}

func (c *Context) Fail(err any) {
	c.JSON(200, gin.H{"code": 400, "msgs": err})
}

func (c *Context) Failf(format string, err ...any) {
	c.JSON(200, gin.H{"code": 400, "msg": fmt.Sprintf(format, err...)})
}

func (c *Context) Failc(code int, format string, err ...any) {
	c.JSON(400, gin.H{"code": code, "msg": fmt.Sprintf(format, err...)})
}

func (c *Context) Text(s any) {

	switch s := s.(type) {
	case float64, float32:
		c.Data(200, "text/plain; charset=utf-8", fmt.Append(nil, s))
	case string:
		c.Data(200, "text/plain; charset=utf-8", []byte(s))
	case bool:
		c.Data(200, "text/plain; charset=utf-8", fmt.Appendf(nil, "%t", s))
	case byte:
		c.Data(200, "text/plain; charset=utf-8", fmt.Appendf(nil, "%x", s))
	case []uint8:
		c.Data(200, "text/plain; charset=utf-8", s)
	default:
		c.Data(200, "text/plain; charset=utf-8", fmt.Appendf(nil, "%d", s))
	}
}

func (c *Context) Render(code int, name string, data map[string]any) {
	if cli.Time == "" {
		data["now"] = time.Now().UnixNano()
	} else {
		data["now"] = cli.Time
	}

	c.HTML(code, name, data)
}
