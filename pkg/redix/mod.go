package redix

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
)

const (
	ModeDisable    = "disable"
	ModeStandalone = "standalone"
	ModeCluster    = "cluster"
	ModeSentinel   = "sentinel"
)

// Client 为 nil 表示未启用 Redis。
// 三种模式分别对应 *redis.Client / *redis.ClusterClient / 哨兵 *redis.Client，统一按 UniversalClient 使用。
// cluster 模式下多 key 的 Lua / 事务要求 key 落在同一 slot，需使用 {hash tag}。
var Client redis.UniversalClient

// Addr 仅用于日志展示。
var Addr string

// ConnInfo 为连接信息摘要（不含密码），用于报错日志定位。
var ConnInfo string

func init() {
	Ensure()
}

// Ensure initializes Client once conf is loaded. Safe to call repeatedly.
// Client stays nil when redis_mode is disable or conf is missing.
func Ensure() {
	if Client != nil || conf.Conf == nil {
		return
	}

	c := conf.Conf.Redis
	mode := strings.ToLower(strings.TrimSpace(c.RedisMode))

	if mode == "" {
		mode = ModeStandalone
	}

	if mode == ModeDisable {
		return
	}

	client, addr, err := newClient(mode, c)

	if err != nil {
		logx.Errorf("Redis-Client: mode=%s, Error=%+v", mode, err)

		return
	}

	if client == nil {
		return
	}

	Client = client
	Addr = addr
	ConnInfo = fmt.Sprintf("mode=%s, server=%s, db=%d, auth=%t", mode, Addr, c.RedisDatabase, c.RedisPassword != "" || c.RedisURL != "")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// 连通性 / 认证失败只记日志不置空，调用方按 Redis 不可用 fail-open 处理
	if err := Client.Ping(ctx).Err(); err != nil {
		logx.Errorf("Redis-Client: %s, ping Error=%+v", ConnInfo, err)
	}

	logx.Infof("Redis-Client: %s", ConnInfo)
}

func Enabled() bool {
	Ensure()

	return Client != nil
}

func newClient(mode string, c conf.RedisConf) (redis.UniversalClient, string, error) {
	switch mode {
	case ModeStandalone:
		return newStandalone(c)
	case ModeCluster:
		return newCluster(c)
	case ModeSentinel:
		return newSentinel(c)
	default:
		return nil, "", fmt.Errorf("unknown redis_mode %q, want standalone / cluster / sentinel / disable", mode)
	}
}

// standalone：redis_url 优先（redis://<user>:<pass>@host:port/<db>），否则用 redis_host。
func newStandalone(c conf.RedisConf) (redis.UniversalClient, string, error) {
	if c.RedisURL != "" {
		opts, err := redis.ParseURL(c.RedisURL)

		if err != nil {
			return nil, "", fmt.Errorf("invalid redis_url: %w", err)
		}

		return redis.NewClient(opts), opts.Addr, nil
	}

	if c.RedisHost == "" {
		return nil, "", nil
	}

	opts := &redis.Options{
		Addr:            c.RedisHost,
		Password:        c.RedisPassword,
		DB:              c.RedisDatabase,
		PoolSize:        c.RedisMaxActive,
		MaxIdleConns:    c.RedisMaxIdle,
		ConnMaxIdleTime: c.RedisIdleTimeout,
	}

	return redis.NewClient(opts), opts.Addr, nil
}

// cluster：redis_url 优先（redis://<user>:<pass>@host1:port?addr=host2:port&addr=host3:port），
// 否则用 redis_addrs（逗号分隔的种子节点，为空时退回 redis_host）。集群不支持 db，redis_database 被忽略。
func newCluster(c conf.RedisConf) (redis.UniversalClient, string, error) {
	if c.RedisURL != "" {
		opts, err := redis.ParseClusterURL(c.RedisURL)
		if err != nil {
			return nil, "", fmt.Errorf("invalid redis_url: %w", err)
		}

		return redis.NewClusterClient(opts), strings.Join(opts.Addrs, ","), nil
	}

	addrs := splitAddrs(c.RedisAddrs, c.RedisHost)

	if len(addrs) == 0 {
		return nil, "", fmt.Errorf("cluster mode requires redis_addrs or redis_host")
	}

	opts := &redis.ClusterOptions{
		Addrs:           addrs,
		Password:        c.RedisPassword,
		PoolSize:        c.RedisMaxActive,
		MaxIdleConns:    c.RedisMaxIdle,
		ConnMaxIdleTime: c.RedisIdleTimeout,
		// 两者任一开启都会把只读命令路由到从节点
		RouteByLatency: c.RedisRouteByLatency,
		RouteRandomly:  c.RedisRouteRandomly,
	}

	return redis.NewClusterClient(opts), strings.Join(addrs, ","), nil
}

// sentinel：redis_addrs 为哨兵地址，redis_master_name 为主节点名，自动跟随主从切换。
// redis_password 用于主从节点认证，哨兵本身按无密码处理。
func newSentinel(c conf.RedisConf) (redis.UniversalClient, string, error) {
	addrs := splitAddrs(c.RedisAddrs, c.RedisHost)

	if len(addrs) == 0 {
		return nil, "", fmt.Errorf("sentinel mode requires redis_addrs or redis_host")
	}

	if c.RedisMasterName == "" {
		return nil, "", fmt.Errorf("sentinel mode requires redis_master_name")
	}

	opts := &redis.FailoverOptions{
		MasterName:      c.RedisMasterName,
		SentinelAddrs:   addrs,
		Password:        c.RedisPassword,
		DB:              c.RedisDatabase,
		PoolSize:        c.RedisMaxActive,
		MaxIdleConns:    c.RedisMaxIdle,
		ConnMaxIdleTime: c.RedisIdleTimeout,
	}

	return redis.NewFailoverClient(opts), c.RedisMasterName + "@" + strings.Join(addrs, ","), nil
}

func splitAddrs(addrs, fallback string) []string {
	out := make([]string, 0)

	for a := range strings.SplitSeq(addrs, ",") {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}

	if len(out) == 0 && strings.TrimSpace(fallback) != "" {
		out = append(out, strings.TrimSpace(fallback))
	}

	return out
}

// ExecPipeline 用 fn 往 pipeline 中追加命令后统一执行，一次网络往返。
// Client 未初始化或 fn 未追加任何命令时直接返回 nil。
func ExecPipeline(ctx context.Context, fn func(pipe redis.Pipeliner)) error {
	if Client == nil {

		return nil
	}

	pipe := Client.Pipeline()
	fn(pipe)

	if pipe.Len() == 0 {

		return nil
	}

	n := pipe.Len()
	_, err := pipe.Exec(ctx)

	if err != nil {
		logx.Errorf("ExecPipeline-Failed: %s, cmds=%d, Error=%+v", ConnInfo, n, err)
	}

	return err
}
