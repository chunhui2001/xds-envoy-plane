package types

type Protocol string

const (
	ProtoHTTP  Protocol = "http"
	ProtoHTTPs Protocol = "https"
	ProtoGRPC  Protocol = "grpc"
	ProtoWS    Protocol = "ws"
	ProtoRaw   Protocol = "raw"
)

type ListenerSpec struct {
	Name      string `json:"name"`
	Port      uint32 `json:"port"`
	RouteName string `json:"route_name"`
}

type ClusterSpec struct {
	ClusterName        string           `json:"name"`
	Host               string           `json:"host"`
	Port               uint32           `json:"port"`
	SNI                string           `json:"sni"`
	DiscoverType       string           `json:"discover_type"` // dns OR eds
	InsecureSkipVerify bool             `json:"insecure_skip_verify"`
	Protocol           Protocol         `json:"protocol"` // "http" | "grpc" | "https"
	UseSDS             bool             `json:"use_sds"`
	HealthCheck        *HealthCheckSpec // 健康检查路径
}

type EndpointSpec struct {
	Address   string
	PortValue uint32
}

type RouteSpec struct {
	Name          string            `json:"route_name"`
	Cluster       string            `json:"cluster_name"`
	ServiceName   string            `json:"service_name"`
	RouteMapping  map[string]string `json:"route_mapping"`
	Protocol      Protocol          `json:"protocol"`
	TimeoutSec    int               `json:"timeout_sec"`    // 0 = default, grpc 强制 override
	RetryPolicy   string            `json:"retry_policy"`   // 5xx,connect-failure,refused-stream
	MirrorCluster string            `json:"mirror_cluster"` // 流量镜像, 目标 cluster
	MirrorPercent float64           `json:"mirror_percent"` // 流量镜像, 百分比: 0-100, 0=不镜像, 100=全量, 例如: 50%
	HostRewrite   string            `json:"host_rewrite"`
	Headers       map[string]string `json:"headers"`
	// Weight        uint32            `json:"weight"`
}

type HealthCheckSpec struct {
	Path   string
	Log    string
	Enable bool
}
