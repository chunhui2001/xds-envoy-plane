package redix

import (
	"log"

	"github.com/redis/go-redis/v9"

	"xds-envoy/pkg/conf"
	"xds-envoy/pkg/logx"
)

var Client *redis.Client

func init() {
	log.Printf("1112")
	if conf.Conf == nil {
		log.Printf("1111")
		return
	}

	Client = redis.NewClient(&redis.Options{
		Addr: conf.Conf.Redis.RedisHost,
	})

	logx.Infof("Redis-Client: server=%s", conf.Conf.Redis.RedisHost)
}
