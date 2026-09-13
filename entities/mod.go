package entities

import (
	"fmt"
	"time"
	"xds-envoy-plane/pkg/utils"
)

type UserInfo struct {
	// Principal string
	UserID    string
	ApiKEY    string
	Network   string
	UserToken string
	UserRole  string
	LbRole    string
	// Path      string
	// Authority string
	Cluster *ClusterSpen
}

type ClusterSpen struct {
	TenantID      string
	ClusterName   string
	ServiceName   string
	EnableAuthz   bool
	HttpAuthUname string
	HttpAuthPassd string
}

// 每个 Envoy 的状态
type Connection struct {
	StreamID     int64
	TenantID     string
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
	ListenerType  string
	RouteNames    string
	Protocol      string
	DomainNames   string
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

// ServerInfo 对应整个 JSON 结构
type ServerInfo struct {
	Version            string   `json:"version"`
	State              string   `json:"state"`
	UptimeCurrentEpoch string   `json:"uptime_current_epoch"`
	UptimeAllEpochs    string   `json:"uptime_all_epochs"`
	HotRestartVersion  string   `json:"hot_restart_version"`
	Node               NodeInfo `json:"node"`
}

// NodeInfo 对应 node 字段
type NodeInfo struct {
	ID       string         `json:"id"`
	Cluster  string         `json:"cluster"`
	Metadata map[string]any `json:"metadata"`
	Locality struct {
		Region  string `json:"region"`
		Zone    string `json:"zone"`
		SubZone string `json:"sub_zone"`
	} `json:"locality"`
	UserAgentName         string                `json:"user_agent_name"`
	UserAgentBuildVersion UserAgentBuildVersion `json:"user_agent_build_version"`
	ClientFeatures        []any                 `json:"client_features"`
	ListeningAddresses    []any                 `json:"listening_addresses"`
	DynamicParameters     map[string]any        `json:"dynamic_parameters"`
}

// UserAgentBuildVersion 对应 user_agent_build_version 字段
type UserAgentBuildVersion struct {
	Metadata map[string]any `json:"metadata"`
	Version  struct {
		MajorNumber int `json:"major_number"`
		MinorNumber int `json:"minor_number"`
		Patch       int `json:"patch"`
	} `json:"version"`
}
