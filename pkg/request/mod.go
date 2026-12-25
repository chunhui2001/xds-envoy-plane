package request

import (
	// "bytes"
	"fmt"
	"time"
	"xds-envoy-plane/pkg/cli"
	"xds-envoy-plane/pkg/jetx"

	"github.com/CloudyKit/jet/v6"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	// "github.com/yosssi/gohtml"
	// "github.com/tdewolff/minify/v2"
	// "github.com/tdewolff/minify/v2/html"
)

type Context struct {
	*gin.Context
}

func (c *Context) UserID() string {

	return c.GetString("user_id")
}

func (c *Context) FlashMessage(msg string) {
	session := sessions.Default(c.Context)
	session.Set("__FLASH_MESSAGE", msg)
	session.Save()
}

func (c *Context) GetFlashMessage() string {
	session := sessions.Default(c.Context)

	v := session.Get("__FLASH_MESSAGE")

	if v == nil {
		return ""
	}

	session.Delete("__FLASH_MESSAGE")
	session.Save()

	return v.(string)
}

func (c *Context) OK(data any) {
	c.JSON(200, gin.H{"code": 200, "data": data})
}

func (c *Context) OKRev(data any, revision uint64) {
	c.JSON(200, gin.H{"code": 200, "data": data, "revision": revision})
}

func (c *Context) Fail(err any) {
	c.JSON(200, gin.H{"code": 400, "msgs": err})
}

func (c *Context) Failf(format string, err ...any) {
	c.JSON(200, gin.H{"code": 400, "msg": fmt.Sprintf(format, err...)})
}

func (c *Context) Failc(code int, format string, err ...any) {
	c.JSON(200, gin.H{"code": code, "msg": fmt.Sprintf(format, err...)})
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

func (c *Context) Jet(code int, name string, data map[string]any) {
	view, err := jetx.Views.GetTemplate(name)

	if err != nil {
		c.String(500, err.Error())

		return
	}

	vars := make(jet.VarMap)

	for k, v := range data {
		vars.Set(k, v)
	}

	if cli.Time == "" {
		vars.Set("now", time.Now().UnixNano())
	} else {
		vars.Set("now", cli.Time)
	}

	if msg := c.GetFlashMessage(); msg != "" {
		vars.Set("__FLASH_MESSAGE", msg)
	}

	c.Status(code)

	if err := view.Execute(c.Writer, vars, nil); err != nil {
		c.String(500, err.Error())

		return
	}

	// pretty html output
	// var buf bytes.Buffer

	// if err := view.Execute(&buf, vars, nil); err != nil {
	// 	c.String(500, err.Error())

	// 	return
	// }

	// gohtml
	// c.Header("Content-Type", "text/html; charset=utf-8")
	// c.Writer.WriteString(gohtml.Format(buf.String()))

	// minify
	// m := minify.New()
	// m.AddFunc("text/html", html.Minify)

	// pretty, _ := m.String("text/html", buf.String())

	// c.Header("Content-Type", "text/html; charset=utf-8")
	// c.Writer.WriteString(pretty)
}
