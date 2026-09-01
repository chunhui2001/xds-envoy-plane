package xds_server

import "strconv"

func toFloat64(v any) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case float32:
		return float64(val)
	case int:
		return float64(val)
	case int32:
		return float64(val)
	case int64:
		return float64(val)
	case uint:
		return float64(val)
	case uint32:
		return float64(val)
	case uint64:
		return float64(val)
	case string:
		if n, err := strconv.ParseFloat(val, 64); err == nil {
			return n
		}

		return 0
	default:
		return 0
	}
}

// toInt64 把 Redis Lua 返回值收成 int64。EVAL 数字类型不固定（int / int64 / string）。
func toInt64(v any) int64 {
	switch val := v.(type) {
	case int:
		return int64(val)
	case int32:
		return int64(val)
	case int64:
		return val
	case uint:
		return int64(val)
	case uint32:
		return int64(val)
	case uint64:
		return int64(val)
	case float32:
		return int64(val)
	case float64:
		return int64(val)
	case string:
		// Redis 可能返回字符串形式的数字
		if n, err := strconv.ParseInt(val, 10, 64); err == nil {
			return n
		}

		return 0
	default:
		return 0
	}
}
