package records

type ListenerRecord struct {
	ID                            uint64 `db:"f_id" json:"id"`
	TenantID                      string `db:"f_tenant_id" json:"tenant_id"`
	ListenerName                  string `db:"f_listener_name" json:"listener_name"`
	ListenerPort                  uint32 `db:"f_listener_port" json:"listener_port"`
	Protocol                      string `db:"f_protocol" json:"protocol"`
	RouteName                     string `db:"f_route_name" json:"route_name"`
	DomainNames                   string `db:"f_domain_names" json:"domain_names"`
	NetworkRbacAllow              string `db:"f_network_rbac_allow" json:"network_rbac_allow"`
	HTTPRbacAllow                 string `db:"f_http_rbac_allow" json:"http_rbac_allow"`
	HTTPRbacBlockUserIP           string `db:"f_http_rbac_block_user_ip" json:"http_rbac_block_user_ip"`
	StreamIdleTimeout             uint32 `db:"f_stream_idle_timeout" json:"stream_idle_timeout"`
	IdleTimeout                   uint32 `db:"f_idle_timeout" json:"idle_timeout"`
	MaxConcurrentStreams          uint32 `db:"f_max_concurrent_streams" json:"max_concurrent_streams"`
	PerConnectionBufferLimitBytes uint32 `db:"f_per_connection_buffer_limit_bytes" json:"per_connection_buffer_limit_bytes"`
	Filters                       string `db:"f_filters" json:"filters"`
	RlsAlgorithm                  string `db:"f_rls_algorithm" json:"rls_algorithm"`
	FaviconMimeType               string `db:"f_favicon_mime_type" json:"-"`
	Favicon                       []byte `db:"f_favicon" json:"-"`
	Description                   string `db:"f_description" json:"description"`
	CreatedAt                     uint64 `db:"f_created_at" json:"created_at"`
	LastUpdatedAt                 uint64 `db:"f_last_updated_at" json:"last_updated_at"`
}

type ListenerFaviconRecord struct {
	MimeType string `db:"f_favicon_mime_type"`
	Data     []byte `db:"f_favicon"`
}

type ClusterRecord struct {
	ID                uint64 `db:"f_id" json:"id"`
	TenantID          string `db:"f_tenant_id" json:"tenant_id"`
	ClusterName       string `db:"f_cluster_name" json:"cluster_name"`
	ServiceName       string `db:"f_service_name" json:"service_name"`
	Protocol          string `db:"f_protocol" json:"protocol"`
	DiscoverType      string `db:"f_discover_type" json:"discover_type"`
	HostWriteLiteral  string `db:"f_host_write_literal" json:"host_write_literal"`
	HealthCheckURI    string `db:"f_health_check_uri" json:"health_check_uri"`
	HealthCheckEnable int8   `db:"f_health_check_enable" json:"health_check_enable"`
	HttpAuthUname     string `db:"f_http_auth_uname" json:"http_auth_uname"`
	HttpAuthPassd     string `db:"f_http_auth_passd" json:"http_auth_passd"`
	Description       string `db:"f_description" json:"description"`
	CreatedAt         uint64 `db:"f_created_at" json:"created_at"`
	LastUpdatedAt     uint64 `db:"f_last_updated_at" json:"last_updated_at"`
}

type APIKeyRecord struct {
	ID         uint64 `json:"id" db:"f_id"`
	UserID     int64  `json:"user_id" db:"f_user_id"`
	UserRole   string `json:"user_roles" db:"f_user_roles"`
	KeyName    string `json:"key_name" db:"f_key_name"`
	KeyScope   string `json:"key_scope" db:"f_key_scope"`
	KeyValue   string `json:"key_value" db:"f_key_value"`
	ExpriedAt  uint64 `json:"expried_at" db:"f_expried_at"`
	LastUsedAt int64  `json:"last_used_at" db:"f_last_used_at"`
	CreatedBy  string `json:"created_by" db:"f_created_by"`
	CreatedAt  uint64 `json:"created_at" db:"f_created_at"`
}

type EndpointRecord struct {
	ID              uint64 `db:"f_id" json:"id" comment:"主键"`
	TenantID        string `db:"f_tenant_id" json:"tenant_id"`
	ClusterName     string `db:"f_cluster_name" json:"cluster_name" comment:"f_cluster_name"`
	SocketAddress   string `db:"f_socket_address" json:"socket_address" comment:"ip 地址或域名"`
	SocketPortValue uint32 `db:"f_socket_port_value" json:"socket_port_value" comment:"端口"`
	LbRole          string `db:"f_lb_role" json:"lb_role" comment:"lb_role"`
	Weight          uint32 `db:"f_weight" json:"weight" comment:"f_weight"`
	CreatedAt       uint64 `db:"f_created_at" json:"created_at" comment:"创建时间"`
	LastUpdatedAt   uint64 `db:"f_last_updated_at" json:"last_updated_at" comment:"最后更新时间"`
}

type RouteRecord struct {
	ID               uint64 `db:"f_id" json:"id"` // 主键
	TenantID         string `db:"f_tenant_id" json:"tenant_id"`
	RouteName        string `db:"f_route_name" json:"route_name"`         // 路由名称
	ClusterName      string `db:"f_cluster_name" json:"cluster_name"`     // 集群名称
	ClusterWeight    uint32 `db:"f_cluster_weight" json:"cluster_weight"` // 集群名称
	ServiceName      string `db:"f_service_name" json:"service_name"`     // 服务名称
	HttpAuthUname    string `db:"f_http_auth_uname" json:"http_auth_uname"`
	HttpAuthPassd    string `db:"f_http_auth_passd" json:"http_auth_passd"`
	Protocol         string `db:"f_protocol" json:"protocol"`                     // 协议
	HostWriteLiteral string `db:"f_host_write_literal" json:"host_write_literal"` // 域名转发
	RouteIndex       int    `db:"f_route_index" json:"route_index"`               // 匹配顺序
	RouteConfig      string `db:"f_route_config" json:"route_config"`             // match, rewrite
	CreatedAt        uint64 `db:"f_created_at" json:"created_at"`                 // 创建时间
	LastUpdatedAt    uint64 `db:"f_last_updated_at" json:"last_updated_at"`       // 最后更新时间
}

type TlsFileRecord struct {
	ID            uint64 `db:"f_id" json:"id"`
	TenantID      string `db:"f_tenant_id" json:"tenant_id"`
	ListenerName  string `db:"f_listener_name" json:"listener_name"`
	RouteName     string `db:"f_route_name" json:"route_name"`
	DomainName    string `db:"f_domain_name" json:"domain_name"`
	ClassifyRole  string `db:"f_classify_role" json:"classify_role"`
	EKU           string `db:"f_eku" json:"eku"`
	SpiffeIDs     string `db:"f_spiffe_ids" json:"spiffe_ids"`
	Subject       string `db:"f_subject" json:"subject"`
	Issuer        string `db:"f_issuer" json:"issuer"`
	NotBefore     uint64 `db:"f_not_before" json:"not_before"`
	NotAfter      uint64 `db:"f_not_after" json:"not_after"`
	Algorithm     string `db:"f_algorithm" json:"algorithm"`
	Serial        string `db:"f_serial" json:"serial"`
	SANs          string `db:"f_sans" json:"sans"`
	CrtFilename   string `db:"f_crt_filename" json:"crt_filename"`
	KeyFilename   string `db:"f_key_filename" json:"key_filename"`
	CaFilename    string `db:"f_ca_filename" json:"ca_filename"`
	CrtPlain      string `db:"f_crt_plain" json:"crt_plain"`
	KeyPlain      string `db:"f_key_plain" json:"key_plain"`
	CaPlain       string `db:"f_ca_plain" json:"ca_plain"`
	CreatedAt     uint64 `db:"f_created_at" json:"created_at"`
	LastUpdatedAt uint64 `db:"f_last_updated_at" json:"last_updated_at"`
}
