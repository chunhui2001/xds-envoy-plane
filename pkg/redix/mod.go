package redix

import (
	"github.com/redis/go-redis/v9"

	"xds-envoy/pkg/conf"
	"xds-envoy/pkg/logx"
)

var Client *redis.Client

func init() {
	if conf.Conf == nil || conf.Conf.Redis.RedisMode == "disable" {

		return
	}

	Client = redis.NewClient(&redis.Options{
		Addr: conf.Conf.Redis.RedisHost,
	})

	logx.Infof("Redis-Client: server=%s", conf.Conf.Redis.RedisHost)
}
