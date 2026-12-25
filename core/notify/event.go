package notify

import (
	"strconv"
	"strings"
)

const StreamName = "xds:notify"

type Event struct {
	Revision uint64
	TenantID string
	Op       string
	Name     string
	Origin   string
	TS       int64
}

type TenantRev struct {
	TenantID string `db:"f_tenant_id"`
	Revision uint64 `db:"f_revision"`
}

func parseUint64(v any) uint64 {
	switch t := v.(type) {
	case uint64:
		return t
	case int64:
		if t < 0 {
			return 0
		}

		return uint64(t)
	case int:
		if t < 0 {
			return 0
		}

		return uint64(t)
	case string:
		n, _ := strconv.ParseUint(strings.TrimSpace(t), 10, 64)

		return n
	default:
		return 0
	}
}

func parseInt64(v any) int64 {
	switch t := v.(type) {
	case int64:
		return t
	case int:
		return int64(t)
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(t), 10, 64)

		return n
	default:
		return int64(parseUint64(v))
	}
}

func parseString(v any) string {
	s, _ := v.(string)

	return strings.TrimSpace(s)
}

func EventFromValues(values map[string]any) Event {
	return Event{
		Revision: parseUint64(values["revision"]),
		TenantID: parseString(values["tenant_id"]),
		Op:       parseString(values["op"]),
		Name:     parseString(values["name"]),
		Origin:   parseString(values["origin"]),
		TS:       parseInt64(values["ts"]),
	}
}
