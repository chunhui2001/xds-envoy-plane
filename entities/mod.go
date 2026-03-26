package entities

import (
	"fmt"
	"time"
	"xds-envoy/pkg/utils"
)

// 每个 Envoy 的状态
type EnvoyInfo struct {
	StreamID     int64
	NodeID       string
	ServerAddr   string
	BuildVersion string
	Region       string
	Zone         string
	SubZone      string

	AdminAddr string
	Connected bool
	LastSeen  time.Time
}

type FilterSpec struct {
}

type ListenerSpec struct {
	ListenerName  string
	SocketAddress string
	ListererType  string
	RouteNames    string
}

type AccessLogItem struct {
	StartTime           time.Time
	ResponseCode        uint32
	ResponseCodeDetails string
	Duration            time.Duration
	ServiceName         string
	UpstreamCluster     string
	UpstreamHost        string
	HttpMethod          string
	RpcMethod           string
	RouteName           string
	Path1               string
	Path2               string
	BytesSent           uint64
	BytesReceived       uint64
	RequestID           string
	UserRole            string
	UserToken           string
	ApiKEY              string
	UserAgent           string
	RemoteIP            string
}

func (item *AccessLogItem) String() string {
	s := fmt.Sprintf(`"%s" - "%s(%s)" → |%d(%s)|%s|%s|%s|%s|%s|RX:%s|TX:%s| "%s '%s' → '%s'"`,
		// item.StartTime.Format(TimeStampFormat),
		item.RemoteIP,
		// item.UserAgent,
		utils.Default[string](item.UserToken, item.ApiKEY),
		item.UserRole,
		item.ResponseCode,
		item.ResponseCodeDetails,
		item.Duration.String(),
		utils.Default[string](item.ServiceName, "--"),
		utils.Default[string](item.RouteName, "--"),
		utils.Default[string](item.UpstreamCluster, "--"),
		utils.Default[string](item.UpstreamHost, "--"),
		utils.HumanBytes(item.BytesReceived),
		utils.HumanBytes(item.BytesSent),
		item.HttpMethod,
		utils.Default[string](item.Path1, "/"),
		item.Path2,
	)

	return s
}

type AccessLogVo struct {
	Day          string
	UserID       string
	RemoteIP     string
	ServiceName  string
	RouteName    string
	ClusterName  string
	RpcMethod    string
	RequestPath  string
	UpstreamPath string
	StatusCode   uint16
	RQ           string
	RX           string
	TX           string
}
