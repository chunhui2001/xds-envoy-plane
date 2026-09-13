package rlsconfig

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/redix"
)

const cacheTTL = 5 * time.Second

type cachedCfg struct {
	cfg      types.RlsAlgorithm
	expireAt time.Time
}

var (
	cacheMu sync.Mutex
	cache   = map[string]cachedCfg{}
)

func redisKey(listenerName string) string {
	return "__rls_cfg:" + listenerName
}

func Save(listenerName string, cfg types.RlsAlgorithm) {
	if listenerName == "" {
		return
	}

	cfg = cfg.Normalize()
	raw := cfg.JSON()

	cacheMu.Lock()
	cache[listenerName] = cachedCfg{cfg: cfg, expireAt: time.Now().Add(cacheTTL)}
	cacheMu.Unlock()

	if redix.Client == nil {
		return
	}

	if err := redix.Client.Set(context.Background(), redisKey(listenerName), raw, 0).Err(); err != nil {
		logx.Errorf("rlsconfig.Save: listener=%s err=%v", listenerName, err)
	}
}

func Delete(listenerName string) {
	if listenerName == "" {
		return
	}

	cacheMu.Lock()
	delete(cache, listenerName)
	cacheMu.Unlock()

	if redix.Client == nil {
		return
	}

	if err := redix.Client.Del(context.Background(), redisKey(listenerName)).Err(); err != nil {
		logx.Errorf("rlsconfig.Delete: listener=%s err=%v", listenerName, err)
	}
}

// Load 读取 listener 的限流配置（算法、L1/L2、Global / User 配额），RLS 每条 descriptor 判定都会调用。
// 来源：进程内缓存 → Redis __rls_cfg:<listener>（由控制面 Save 写入，内容同 MySQL t_listeners.f_rls_algorithm）→ 默认配置。
// 结果缓存 cacheTTL，因此控制面修改配置后最多 5s 才在 RLS 生效。
func Load(listenerName string) types.RlsAlgorithm {
	if listenerName == "" {
		return types.DefaultRlsAlgorithm()
	}

	now := time.Now()

	// 命中且未过期直接返回，避免每个请求都访问 Redis
	cacheMu.Lock()

	if hit, ok := cache[listenerName]; ok && hit.expireAt.After(now) {
		cfg := hit.cfg
		cacheMu.Unlock()

		return cfg
	}

	cacheMu.Unlock()

	// 未启用 Redis、key 不存在、读取失败或 JSON 非法时都使用默认配置（User 100/s · Burst 200）
	cfg := types.DefaultRlsAlgorithm()

	if redix.Client != nil {
		raw, err := redix.Client.Get(context.Background(), redisKey(listenerName)).Result()

		if err == nil {
			// 解析时会 Normalize：缺失或 <= 0 的字段回退到默认值
			cfg = types.ParseRlsAlgorithm(raw)
		} else if err != redis.Nil {
			logx.Errorf("rlsconfig.Load: listener=%s err=%v", listenerName, err)
		}
	}

	// 默认配置也会被缓存：Redis 故障期间这 5s 内按默认配额限流
	cacheMu.Lock()
	cache[listenerName] = cachedCfg{cfg: cfg, expireAt: now.Add(cacheTTL)}
	cacheMu.Unlock()

	return cfg
}
