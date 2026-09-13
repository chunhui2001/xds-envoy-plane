package types

import (
	"encoding/json"
	"strings"
)

const (
	RlsAlgoTokenBucket      = "token_bucket"
	RlsAlgoLeakyBucket      = "leaky_bucket"
	RlsAlgoFixedWindow      = "fixed_window"
	RlsAlgoSlidingWindow    = "sliding_window"
	RlsAlgoSlidingWindowLog = "sliding_window_log"
	RlsAlgoGCRA             = "gcra"
	RlsAlgoConcurrency      = "concurrency"
)

// RlsQuota 一个 scope（global / user）的配额。按算法只用其中一组，另一组在 JSON() 时清零：
// 令牌桶 / 漏桶 / GCRA 用 RatePerSec + Burst；固定窗口 / 滑动窗口 / 滑动日志 / 并发用 Limit + WindowSec。
// 字段 <= 0 时 normalize 回退到默认值。
type RlsQuota struct {
	RatePerSec int64 `json:"rate_per_sec,omitempty"` // 每秒补充的令牌数（漏桶为每秒漏出数），即长期平均 QPS
	Burst      int64 `json:"burst,omitempty"`        // 桶容量：空闲后可瞬时放行的最大请求数
	Limit      int64 `json:"limit,omitempty"`        // 窗口算法：每个窗口内允许的请求数；并发算法：最大同时在途数
	WindowSec  int64 `json:"window_sec,omitempty"`   // 窗口长度（秒）；并发算法为每个请求占用槽位的时长
}

type RlsAlgorithm struct {
	Algorithm    string   `json:"algorithm"`
	EnableL1     bool     `json:"enable_l1"`
	EnableL2     bool     `json:"enable_l2"`
	EnableGlobal bool     `json:"enable_global"`
	EnableUser   bool     `json:"enable_user"`
	Global       RlsQuota `json:"global"`
	User         RlsQuota `json:"user"`
}

func DefaultRlsAlgorithm() RlsAlgorithm {
	return RlsAlgorithm{
		Algorithm:    RlsAlgoTokenBucket,
		EnableL1:     true,
		EnableL2:     false, // 令牌桶默认只走 L1；开 L2 时 miss 会回源 Redis，独立 RLS 进程冷启动看不到 L1 日志
		EnableGlobal: true,
		EnableUser:   true,
		Global: RlsQuota{
			RatePerSec: 10000,
			Burst:      20000,
			Limit:      10000,
			WindowSec:  1,
		},
		User: RlsQuota{
			RatePerSec: 100,
			Burst:      200,
			Limit:      100,
			WindowSec:  1,
		},
	}
}

func ParseRlsAlgorithm(raw string) RlsAlgorithm {
	raw = strings.TrimSpace(raw)
	cfg := DefaultRlsAlgorithm()

	if raw == "" {
		return cfg
	}

	var parsed RlsAlgorithm

	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return cfg
	}

	var keys map[string]json.RawMessage

	if err := json.Unmarshal([]byte(raw), &keys); err == nil {
		if _, ok := keys["enable_global"]; !ok {
			parsed.EnableGlobal = true
		}

		if _, ok := keys["enable_user"]; !ok {
			parsed.EnableUser = true
		}
	}

	return parsed.Normalize()
}

func (c RlsAlgorithm) Normalize() RlsAlgorithm {
	d := DefaultRlsAlgorithm()

	switch c.Algorithm {
	case RlsAlgoTokenBucket, RlsAlgoLeakyBucket, RlsAlgoFixedWindow, RlsAlgoSlidingWindow,
		RlsAlgoSlidingWindowLog, RlsAlgoGCRA, RlsAlgoConcurrency:
	default:
		c.Algorithm = d.Algorithm
	}

	c.Global = c.Global.normalize(d.Global)
	c.User = c.User.normalize(d.User)

	if !c.EnableL1 && !c.EnableL2 {
		c.EnableL1 = true
		c.EnableL2 = defaultEnableL2(c.Algorithm)
	}

	if !c.EnableGlobal && !c.EnableUser {
		c.EnableGlobal = true
		c.EnableUser = true
	}

	return c
}

func defaultEnableL2(algo string) bool {
	switch algo {
	case RlsAlgoTokenBucket, RlsAlgoLeakyBucket:
		return false
	default:
		return true
	}
}

// WithDefaults 用 d 补齐 q 中 <= 0 的字段。
func (q RlsQuota) WithDefaults(d RlsQuota) RlsQuota {
	return q.normalize(d)
}

func (q RlsQuota) normalize(d RlsQuota) RlsQuota {
	if q.RatePerSec <= 0 {
		q.RatePerSec = d.RatePerSec
	}

	if q.Burst <= 0 {
		q.Burst = d.Burst
	}

	if q.Limit <= 0 {
		q.Limit = d.Limit
	}

	if q.WindowSec <= 0 {
		q.WindowSec = d.WindowSec
	}

	return q
}

func (c RlsAlgorithm) JSON() string {
	c = c.Normalize().compact()
	b, err := json.Marshal(c)

	if err != nil {
		return ""
	}

	return string(b)
}

func (c RlsAlgorithm) compact() RlsAlgorithm {
	if c.IsWindow() {
		c.Global.RatePerSec = 0
		c.Global.Burst = 0
		c.User.RatePerSec = 0
		c.User.Burst = 0
	} else {
		c.Global.Limit = 0
		c.Global.WindowSec = 0
		c.User.Limit = 0
		c.User.WindowSec = 0
	}

	return c
}

func (c RlsAlgorithm) IsWindow() bool {

	return IsWindowAlgo(c.Algorithm)
}

func IsWindowAlgo(algo string) bool {
	switch algo {
	case RlsAlgoFixedWindow, RlsAlgoSlidingWindow, RlsAlgoSlidingWindowLog, RlsAlgoConcurrency:
		return true
	default:
		return false
	}
}

func (s ListenerSpec) BuildRlsAlgorithm() RlsAlgorithm {
	return RlsAlgorithm{
		Algorithm:    s.RlsAlgorithm,
		EnableL1:     s.RlsEnableL1,
		EnableL2:     s.RlsEnableL2,
		EnableGlobal: s.RlsEnableGlobal,
		EnableUser:   s.RlsEnableUser,
		Global: RlsQuota{
			RatePerSec: s.RlsGlobalRatePerSec,
			Burst:      s.RlsGlobalBurst,
			Limit:      s.RlsGlobalLimit,
			WindowSec:  s.RlsGlobalWindowSec,
		},
		User: RlsQuota{
			RatePerSec: s.RlsUserRatePerSec,
			Burst:      s.RlsUserBurst,
			Limit:      s.RlsUserLimit,
			WindowSec:  s.RlsUserWindowSec,
		},
	}.Normalize()
}
