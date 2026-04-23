package entities

import (
	"fmt"
	"time"
	"xds-envoy-plane/pkg/utils"
)

type UserInfo struct {
	// Principal string
	Service   string
	UserID    string
	ApiKEY    string
	Network   string
	UserToken string
	UserRole  string
	// Path      string
	// Authority string
}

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
	StartTime    time.Time
	ResponseCode uint32
	// ResponseFlag        string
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
	UserID              string
	UserRole            string
	ApiKEY              string
	UserAgent           string
	RemoteIP            string
}

func (item *AccessLogItem) String() string {

	s := fmt.Sprintf(`"%s" - "%s|%s" → |%d|%s|%s|%s|%s|%s|%s|RX:%s|TX:%s| "%s '%s' → '%s'"`,
		// item.StartTime.Format(TimeStampFormat),
		item.RemoteIP,
		// item.UserAgent,
		item.UserRole,
		item.UserID,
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
	Day                 string
	UserID              string
	ApiKey              string
	RemoteIP            string
	ServiceName         string
	RouteName           string
	ClusterName         string
	RpcMethod           string
	RequestPath         string
	UpstreamPath        string
	StatusCode          uint16
	ResponseCodeDetails string
	RQ                  string
	RX                  string
	TX                  string
}
