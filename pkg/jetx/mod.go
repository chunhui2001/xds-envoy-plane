package jetx

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/CloudyKit/jet/v6"

	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/utils"
)

var Views *jet.Set

func init() {
	Views = NewView()
}

func NewView() *jet.Set {
	_loader := utils.Join(utils.RootDir(), "views")

	views := jet.NewSet(
		jet.NewOSFileSystemLoader(_loader),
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

	views.AddGlobal("_json", func(value any) string {
		b, _ := json.Marshal(value)

		return string(b)
	})

	views.AddGlobal("_join", func(value []string, sep string) string {
		return strings.Join(value, sep)
	})

	views.AddGlobal("splitLines", func(value string, sep string) []string {
		if value == "" {
			return nil
		}
		parts := strings.Split(value, sep)
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		return parts
	})

	logx.Infof("Template: Loader=%s", _loader)

	return views
}
