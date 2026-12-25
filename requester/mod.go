package requester

type IpConfig struct {
	IpAddress string `json:"ip_address" form:"ip_address" binding:"required,ip" comment:"IP地址"`
	PortValue int    `json:"port_value" form:"port_value" binding:"required,min=1,max=65535" comment:"端口号"`
	Weight    int    `json:"weight" form:"weight" comment:"权重"`
	LbRole    string `json:"lb_role" form:"lb_role" comment:"lb_role"`
}

// AddClusterRequest 添加集群请求参数
type AddClusterRequest struct {
	// 集群名称
	ClusterName string `json:"cluster_name" form:"cluster_name" binding:"required,min=2,max=50" comment:"集群名称"`

	// 服务名称
	ServiceName string `json:"service_name" form:"service_name" binding:"required,min=2,max=100" comment:"服务名称"`

	// 协议类型: HTTP, HTTPS, TCP
	Protocol string `json:"protocol" form:"protocol" binding:"required,oneof=HTTP HTTPs gRPC" comment:"协议类型"`

	// 发现类型: DNS, IP, Static
	DiscoverType string `json:"discover_type" form:"discover_type" binding:"required,oneof=DNS EDS" comment:"发现类型"`

	// 域名转发
	HostWriteLiteral string `json:"host_write_literal" form:"host_write_literal" comment:"域名转发"`

	// IP地址
	IpConfigs []IpConfig `form:"ip_configs" json:"ip_configs"`

	// 健康检查URI
	HealthCheckUri string `json:"health_check_uri" form:"health_check_uri" binding:"omitempty,startswith=/" comment:"健康检查URI"`

	// 是否启用健康检查
	HealthCheckEnable bool `json:"health_check_enable" form:"health_check_enable" comment:"是否启用健康检查"`

	// Http Authorization [用户名]
	HttpAuthUname string `json:"http_auth_uname" form:"http_auth_uname" binding:"omitempty" comment:"Http Authorization [用户名]"`

	// Http Authorization [密码]
	HttpAuthPassd string `json:"http_auth_passd" form:"http_auth_passd" binding:"omitempty" comment:"Http Authorization [密码]"`

	// 描述信息
	Description string `json:"description" form:"description" binding:"omitempty,max=500" comment:"描述信息"`
}

// AddRouteRequest 添加路由请求参数
type AddRouteRequest struct {
	RouteName    string  `json:"route_name" form:"route_name" binding:"required,min=2,max=100" comment:"RouteName"`
	BaseRevision *uint64 `json:"base_revision,omitempty" form:"base_revision" comment:"乐观锁：须等于当前租户 revision；省略则不检查"`
	RouteConfigs []struct {
		ClusterName   string `json:"cluster_name" form:"cluster_name" binding:"required,min=2,max=50" comment:"集群名称"`
		ClusterWeight uint32 `json:"cluster_weight" form:"cluster_weight" binding:"required,min=1,max=3" comment:"集群权重"`
		MatchPrefix   string `form:"match_prefix" json:"match_prefix" binding:"required"`
		RewriteTO     string `form:"rewrite_to" json:"rewrite_to"`
	} `json:"route_configs" form:"route_configs" binding:"required" comment:"RouteConfigs"`
}

type RouteConfig struct {
	RouteFrom string `json:"route_from" form:"route_from" binding:"required" comment:"RouteFrom"`
	RouteTO   string `json:"route_to" form:"route_to" comment:"RouteTO"`
}

// 对应的枚举类型（可选）
type ProtocolType string

const (
	ProtocolHTTP  ProtocolType = "HTTP"
	ProtocolHTTPS ProtocolType = "HTTPs"
	ProtocolGRPC  ProtocolType = "gRPC"
)

type DiscoverType string

const (
	DiscoverTypeDNS DiscoverType = "DNS"
	DiscoverTypeEDS DiscoverType = "EDS"
)
