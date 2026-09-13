package xds_server

import (
	"context"
	"fmt"
	"hash/fnv"
	"io"
	"log"
	"net"
	"runtime"
	"strings"
	"sync"
	"time"

	als "github.com/envoyproxy/go-control-plane/envoy/service/accesslog/v3"
	"github.com/redis/go-redis/v9"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"xds-envoy-plane/entities"
	"xds-envoy-plane/service"

	"xds-envoy-plane/pkg/glk"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/redix"
	// "xds-envoy-plane/pkg/utils"
)

func NewAccessLogServer(port int) *AccessLogServer {
	log.Printf("🖥️  sidecar ALS gRPC server listening on %d", port)

	return &AccessLogServer{}
}

// alsRemoteIP：DownstreamRemoteAddress → x-envoy-external-address → XFF 最右一跳。
// SkipXffAppend 时请求常常没有 x-forwarded-for，不能只靠这个头。
func alsRemoteIP(downstream string, headers map[string]string) string {
	if downstream != "" {
		return downstream
	}

	if ip := headerHost(headers["x-envoy-external-address"]); ip != "" {
		return ip
	}

	if xff := headers["x-forwarded-for"]; xff != "" {
		parts := strings.Split(xff, ",")

		if ip := headerHost(parts[len(parts)-1]); ip != "" {
			return ip
		}
	}

	return ""
}

func headerHost(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}

	if host, _, err := net.SplitHostPort(s); err == nil {
		return host
	}

	return s
}

func (s *AccessLogServer) StreamAccessLogs(stream als.AccessLogService_StreamAccessLogsServer) error {
	for {
		msg, err := stream.Recv()

		if err != nil {
			if err == io.EOF {
				logx.Infof("ALS client disconnected")

				return nil
			}

			st, ok := status.FromError(err)

			if ok && (st.Code() == codes.Canceled || st.Code() == codes.DeadlineExceeded) {

				return nil
			}

			logx.Errorf("ALS stream fatal error: %v", err)

			return err
		}

		for _, logEntry := range msg.GetHttpLogs().LogEntry {
			req := logEntry.GetRequest()
			prop := logEntry.GetCommonProperties()
			headers := logEntry.GetRequest().GetRequestHeaders()

			md := prop.GetMetadata()
			route_name := prop.GetRouteName()

			_user_id := headers["x-user-id"]
			_role := headers["x-user-role"]
			_service_name := headers["x-service-name"]

			meta := logEntry.GetCommonProperties().GetMetadata()
			rpcMeta := meta.GetFilterMetadata()["rpc"]
			rpc_method := rpcMeta.GetFields()["method"].GetStringValue()

			if _user_id == "" && md != nil {
				filterMd := md.GetFilterMetadata()

				if extAuthzMd, ok := filterMd["envoy.filters.http.ext_authz"]; ok {
					_role = extAuthzMd.GetFields()["user_id"].GetStringValue()
				}
			}

			if _role == "" && md != nil {
				filterMd := md.GetFilterMetadata()

				if extAuthzMd, ok := filterMd["envoy.filters.http.ext_authz"]; ok {
					_role = extAuthzMd.GetFields()["user_role"].GetStringValue()
				}
			}

			if _service_name == "" && md != nil {
				filterMd := md.GetFilterMetadata()

				if extAuthzMd, ok := filterMd["envoy.filters.http.ext_authz"]; ok {
					_service_name = extAuthzMd.GetFields()["service_name"].GetStringValue()
				}
			}

			host := ""

			if sa := prop.GetUpstreamRemoteAddress().GetSocketAddress(); sa != nil {
				host = fmt.Sprintf("%s:%d", sa.GetAddress(), sa.GetPortValue())
			}

			downstream := ""

			if sa := prop.GetDownstreamRemoteAddress().GetSocketAddress(); sa != nil {
				downstream = sa.GetAddress()
			}

			path1 := req.GetOriginalPath()
			path2 := req.GetPath()

			if prop.GetUpstreamCluster() == "" {
				if req.GetOriginalPath() == "" && req.GetPath() != "" {
					path1 = req.GetPath()
					path2 = ""
				}
			}

			// flags := logEntry.GetCommonProperties().GetResponseFlags()
			item := entities.AccessLogItem{
				StartTime:           prop.GetStartTime().AsTime().In(time.Local),
				ResponseCode:        logEntry.GetResponse().GetResponseCode().GetValue(),
				ResponseCodeDetails: logEntry.GetResponse().GetResponseCodeDetails(),
				Duration:            prop.GetTimeToLastDownstreamTxByte().AsDuration(),
				ServiceName:         _service_name,
				UpstreamCluster:     prop.GetUpstreamCluster(),
				UpstreamHost:        host,
				RouteName:           route_name,
				HttpMethod:          req.GetRequestMethod().String(),
				RpcMethod:           rpc_method,
				Path1:               path1,
				Path2:               path2,
				BytesSent:           prop.GetDownstreamWireBytesSent(),
				BytesReceived:       prop.GetDownstreamWireBytesReceived(),
				RequestID:           headers["x-request-id"],
				UserID:              _user_id,
				UserRole:            _role,
				ApiKEY:              headers["x-api-key"],
				UserAgent:           headers["user-agent"],
				RemoteIP:            alsRemoteIP(downstream, headers),
			}

			// L1 统计
			processLog(item)

			// ClickHouse 未启用时不入队，避免日志堆积在 logChan
			if glk.Client == nil {
				continue
			}

			// 非阻塞写入
			select {
			// loopLogs 负责写入数据库
			case logChan <- item:
			default:
				// 队列满，丢弃 + 统计, 报警
				// TODO
			}
		}
	}
}

// 1️⃣ ClickHouse 表设计（避免 merge 风暴）
// 2️⃣ Redis 统计 O(1) 聚合写入模型
// 3️⃣ ALS ingest 高吞吐 worker 模型（百万 logs/s）
const TimeStampFormat = "2006-01-02T15:04:05.000Z07:00"
const ALS_SHARD_COUNT = 64

const (
	window = time.Hour
)

type trafficCounter struct {
	rq uint64
	rx uint64
	tx uint64
}

type trafficShard struct {
	mu sync.Mutex
	m  map[string]*trafficCounter
}

var logChan = make(chan entities.AccessLogItem, 100000) // 有界，防止OOM
var batchSize = 5000
var shards [ALS_SHARD_COUNT]trafficShard

func shardFor(key string) *trafficShard {
	h := fnv.New32a()
	h.Write([]byte(key))

	return &shards[h.Sum32()%ALS_SHARD_COUNT]
}

func init() {
	for i := range shards {
		shards[i].m = make(map[string]*trafficCounter)
	}

	// glk 的 init 先于本包执行，此处 glk.Client 已确定
	if glk.Client != nil {
		for i := 0; i < runtime.NumCPU()*2; i++ {
			go loopLogs()
		}
	}

	go loopFlush()
}

func processLog(item entities.AccessLogItem) {
	userKey := item.ApiKEY
	day := time.Now().UTC().Format("20060102")

	if userKey == "" {
		userKey = item.RemoteIP
	}

	if userKey == "" {
		// if utils.SampleLogByKey(item.RequestID, 100) {
		logx.Infof(`Access - "%s"`, item.String())
		// }

		return
	}

	key := "{cluster_" + item.UpstreamCluster + ":user_" + userKey + "}:" + day

	shard := shardFor(key)

	shard.mu.Lock()
	defer shard.mu.Unlock()

	counter, ok := shard.m[key]

	if !ok {
		counter = &trafficCounter{}
		shard.m[key] = counter
	}

	counter.rq++
	counter.rx += item.BytesReceived
	counter.tx += item.BytesSent

	// 可选调试打印（不要每条）
	// if utils.SampleLogByKey(item.RequestID, 100) {
	logx.Infof(`[ALS] - %s`, item.String())
	// }
}

type AccessLogServer struct {
	als.UnimplementedAccessLogServiceServer
}

// loopFlush 每秒把 processLog 在本地分片中累加的流量计数（L1）批量刷到 Redis（L2），
// 供限流 / 配额等模块按 "cluster + 用户 + 日期" 维度读取全局用量。
// 本地先聚合再刷写，把每条日志一次 Redis 写入降为每秒每个 key 一次。
func loopFlush() {
	// 未配置 Redis 时只保留本地统计，不做刷写
	if redix.Client == nil {

		return
	}

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for range ticker.C {
		ctx := context.Background()

		// 所有命令走同一个 pipeline，一次网络往返提交；
		// 执行失败时本轮 snapshot 已从本地移除，这一秒的统计会丢失
		err := redix.ExecPipeline(
			ctx,
			func(pipe redis.Pipeliner) {
				for i := range shards {
					shard := &shards[i]

					// 锁内只做 map 交换（O(1)），尽量缩短持锁时间，避免阻塞 processLog；
					// 之后遍历 snapshot 无需持锁
					shard.mu.Lock()
					snapshot := shard.m
					shard.m = make(map[string]*trafficCounter)
					shard.mu.Unlock()

					for key, v := range snapshot {
						// key 形如 {cluster_xxx:user_yyy}:20261012，花括号为 Redis Cluster hash tag，
						// 保证同一用户的 rq/rx/tx 三个 key 落在同一个 slot
						rqKey := "__rl:" + key + ":rq" // 请求数
						rxKey := "__rl:" + key + ":rx" // 下游接收字节数
						txKey := "__rl:" + key + ":tx" // 下游发送字节数

						// 增量累加：多个控制面实例同时刷写也能正确合并
						pipe.IncrBy(ctx, rqKey, int64(v.rq))
						pipe.IncrBy(ctx, rxKey, int64(v.rx))
						pipe.IncrBy(ctx, txKey, int64(v.tx))

						// 仅在 key 尚无 TTL 时设置过期（Redis >= 7.0），过期时间从首次写入起算、不会被后续写入续期，
						// 因此计数实际是 window 时长的固定窗口，而非整天
						pipe.ExpireNX(ctx, rqKey, window)
						pipe.ExpireNX(ctx, rxKey, window)
						pipe.ExpireNX(ctx, txKey, window)
					}
				}
			},
		)

		if err != nil {
			logx.Errorf("Error=%+v", err)
		}
	}
}

func loopLogs() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	buffer := make([]entities.AccessLogItem, 0, batchSize)

	for {
		select {
		case item := <-logChan:
			buffer = append(buffer, item)

			if len(buffer) >= batchSize {
				service.InsertBuikAccessLog(glk.Client, buffer)
				buffer = buffer[:0]
			}
		case <-ticker.C:
			if len(buffer) > 0 {
				service.InsertBuikAccessLog(glk.Client, buffer)
				buffer = buffer[:0]
			}
		}
	}
}
