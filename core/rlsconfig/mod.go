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

func Load(listenerName string) types.RlsAlgorithm {
	if listenerName == "" {
		return types.DefaultRlsAlgorithm()
	}

	now := time.Now()

	cacheMu.Lock()
	if hit, ok := cache[listenerName]; ok && hit.expireAt.After(now) {
		cfg := hit.cfg
		cacheMu.Unlock()

		return cfg
	}
	cacheMu.Unlock()

	cfg := types.DefaultRlsAlgorithm()

	if redix.Client != nil {
		raw, err := redix.Client.Get(context.Background(), redisKey(listenerName)).Result()

		if err == nil {
			cfg = types.ParseRlsAlgorithm(raw)
		} else if err != redis.Nil {
			logx.Errorf("rlsconfig.Load: listener=%s err=%v", listenerName, err)
		}
	}

	cacheMu.Lock()
	cache[listenerName] = cachedCfg{cfg: cfg, expireAt: now.Add(cacheTTL)}
	cacheMu.Unlock()

	return cfg
}
