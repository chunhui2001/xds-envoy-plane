package types

type Protocol string

const (
	ProtoHTTP  Protocol = "HTTP"
	ProtoHTTPs Protocol = "HTTPs"
	ProtoGRPC  Protocol = "gRPC"
	ProtoGRPCs Protocol = "gRPCs"
)

type DomainSpec struct {
	DomainName   string `json:"domain_name"  form:"domain_name"`
	TLsCertBytes []byte `json:"tls_cert_data"` // 内联 PEM
	TLsKeyBytes  []byte `json:"tls_key_data"`  // 内联 PEM
}

type ListenerSpec struct {
	TenantID                      string       `json:"tenant_id" form:"tenant_id"`
	Name                          string       `json:"listener_name" form:"listener_name"`
	Port                          uint32       `json:"listener_port" form:"listener_port"`
	RouteName                     string       `json:"route_name" form:"route_name"`
	DomainNames                   string       `json:"domain_names" form:"domain_names"`             // 多个域名使用逗号分隔
	Protocol                      Protocol     `json:"protocol" form:"protocol"`                     // "HTTP" | "gRPC" | "HTTPs" | "gRPCs"
	Domains                       []DomainSpec `json:"domains" form:"domains"`                       // 域名列表, 如 ["api.example.com", "www.example.com"]
	NetworkRbacAllow              string       `json:"network_rbac_allow" form:"network_rbac_allow"` // ip直连
	HTTPRbacAllow                 string       `json:"http_rbac_allow" form:"http_rbac_allow"`
	HTTPRbacBlockUserIP           string       `json:"http_rbac_block_user_ip" form:"http_rbac_block_user_ip"`
	StreamIdleTimeout             uint32       `json:"stream_idle_timeout" form:"stream_idle_timeout"`
	IdleTimeout                   uint32       `json:"idle_timeout" form:"idle_timeout"`
	MaxConcurrentStreams          uint32       `json:"max_concurrent_streams" form:"max_concurrent_streams"`
	PerConnectionBufferLimitBytes uint32       `json:"per_connection_buffer_limit_bytes" form:"per_connection_buffer_limit_bytes"`
	Filters                       []string     `json:"filters" form:"filters"`
	Description                   string       `json:"description" form:"description"`
	RlsAlgorithm                  string       `json:"rls_algorithm" form:"rls_algorithm"`
	FaviconAction                 string       `json:"-" form:"-"`
	FaviconMimeType               string       `json:"-" form:"-"`
	Favicon                       []byte       `json:"-" form:"-"`
	RlsEnableL1                   bool         `json:"rls_enable_l1" form:"rls_enable_l1"`
	RlsEnableL2                   bool         `json:"rls_enable_l2" form:"rls_enable_l2"`
	RlsEnableGlobal               bool         `json:"rls_enable_global" form:"rls_enable_global"`
	RlsEnableUser                 bool         `json:"rls_enable_user" form:"rls_enable_user"`
	RlsGlobalRatePerSec           int64        `json:"rls_global_rate_per_sec" form:"rls_global_rate_per_sec"`
	RlsGlobalBurst                int64        `json:"rls_global_burst" form:"rls_global_burst"`
	RlsGlobalLimit                int64        `json:"rls_global_limit" form:"rls_global_limit"`
	RlsGlobalWindowSec            int64        `json:"rls_global_window_sec" form:"rls_global_window_sec"`
	RlsUserRatePerSec             int64        `json:"rls_user_rate_per_sec" form:"rls_user_rate_per_sec"`
	RlsUserBurst                  int64        `json:"rls_user_burst" form:"rls_user_burst"`
	RlsUserLimit                  int64        `json:"rls_user_limit" form:"rls_user_limit"`
	RlsUserWindowSec              int64        `json:"rls_user_window_sec" form:"rls_user_window_sec"`
}

type ClusterSpec struct {
	TenantID      string           `json:"tenant_id"`
	ClusterName   string           `json:"cluster_name"`
	ServiceName   string           `json:"service_name"`
	EnableAuthz   bool             `json:"enable_authz"`
	Host          string           `json:"address_host"`
	Port          uint32           `json:"port_value"`
	DiscoverType  string           `json:"discover_type"` // dns OR eds
	Protocol      Protocol         `json:"protocol"`      // "http" | "grpc" | "https"
	HealthCheck   *HealthCheckSpec `json:"health_check"`  // 健康检查路径
	HttpAuthUname string           `json:"http_auth_uname" comment:"Http Authorization [用户名]"`
	HttpAuthPassd string           `json:"http_auth_passd" comment:"Http Authorization [密码]"`
	SNI           string           `json:"sni"`
}

type EndpointSpec struct {
	TenantID  string `json:"tenant_id"`
	Address   string `json:"socket_address"`
	PortValue uint32 `json:"port_value"`
	Weight    uint32 `json:"load_balancing_weight"`
	LbRole    string `json:"lb_role"` // 对内集群或对外集群, 对内集群 lb_role 为 "internal", 对外集群 lb_role 为 "external"
	// Priority  *uint32 `json:"route_name"`
}

type RouteSpec struct {
	TenantID        string `json:"tenant_id"`
	FaviconMimeType string `json:"-"`
	Favicon         []byte `json:"-"`
	// Name          string            `json:"route_name"`
	ClusterName   string `json:"cluster_name"`
	ServiceName   string `json:"service_name"`
	EnableAuthz   bool   `json:"enable_authz"`
	ClusterWeight uint32 `json:"cluster_weight"`
	HttpAuthUname string `json:"http_auth_uname"`
	HttpAuthPassd string `json:"http_auth_passd"`
	// RouteMapping  map[string]string `json:"route_mapping"`
	RouteMapping  [][]string `json:"route_mapping"`
	Protocol      Protocol   `json:"protocol"`
	TimeoutSec    int        `json:"timeout_sec"`    // 0 = default, grpc 强制 override
	RetryPolicy   string     `json:"retry_policy"`   // 5xx,connect-failure,refused-stream
	MirrorCluster string     `json:"mirror_cluster"` // 流量镜像, 目标 cluster
	// MirrorPercent float64           `json:"mirror_percent"` // 流量镜像, 百分比: 0-100, 0=不镜像, 100=全量, 例如: 50%
	HostRewrite string            `json:"host_rewrite"`
	Headers     map[string]string `json:"headers"`
	// Weight        uint32            `json:"weight"`
	RouteIndex int // 排序
}

type HealthCheckSpec struct {
	URi string `json:"health_check_uri"`
	// Host   string `json:"health_check_host"`
	// Log    string `json:"health_log_path"`
	Enable bool `json:"health_check_enable"`
}
