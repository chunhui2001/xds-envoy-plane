package conf

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/utils"

	"github.com/goccy/go-yaml"
)

var Conf *Config

func Init(configFile string) *Config {
	data, err := os.ReadFile(configFile)

	if err != nil {
		panic(err)
	}

	_conf := Config{}

	if err := yaml.Unmarshal(data, &_conf); err != nil {
		panic(err)
	}

	Conf = &_conf

	return &_conf
}

type Config struct {
	Logger      LoggerConf     `yaml:"logger"`
	Server      ServerConf     `yaml:"server"`
	Redis       RedisConf      `yaml:"redis"`
	ClickHouse  ClickHouseConf `yaml:"click_house"`
	EtcdConf    ClickHouseConf `yaml:"etcd_conf"`
	Listeners   []ListenerConf `yaml:"listeners"`
	Clusters    []ClusterConf  `yaml:"clusters"`
	DataSources []MySQLConf    `yaml:"data_sources"`
}

type ServerConf struct {
	ServerMode                string        `yaml:"server_mode"`
	ServerDocker              bool          `yaml:"server_docker"`
	ServerTimeZone            string        `yaml:"server_time_zone"`
	Role                      string        `yaml:"role"`     // all | xds | sidecar
	PlaneID                   string        `yaml:"plane_id"` // 实例身份；空则用 hostname。XDS_PLANE_ID 可覆盖
	XdsServerPort             int           `yaml:"xds_server_port"`
	SidecarServerPort         int           `yaml:"sidecar_server_port"`
	SidecarServerPortExtAuthz int           `yaml:"sidecar_server_port_ext_authz"`
	SidecarServerPortAls      int           `yaml:"sidecar_server_port_als"`
	SidecarServerPortRls      int           `yaml:"sidecar_server_port_rls"`
	SidecarServerPortExtProc  int           `yaml:"sidecar_server_port_ext_proc"`
	XdsPlanePort              int           `yaml:"xds_plane_port"`
	XdsPlaneAddr              string        `yaml:"xds_plane_addr"` // sidecar 访问控制面 HTTP 的地址 host:port；为空时用 127.0.0.1:xds_plane_port
	ShadowServerPort          int           `yaml:"shadow_server_port"`
	EnableInfura              bool          `yaml:"enable_infura"`
	InfuraProxyPortInternal   int           `yaml:"infura_proxy_port_internal"`
	InfuraProxyPortExternal   int           `yaml:"infura_proxy_port_external"`
	InfuraProxyPortDefault    int           `yaml:"infura_proxy_port_default"`
	HealthServerPort          int           `yaml:"health_server_port"`
	AdminUser                 string        `yaml:"admin_user"`
	AdminPassword             string        `yaml:"admin_password"`
	SessionSecret             string        `yaml:"session_secret"`
	ReconcileInterval         time.Duration `yaml:"reconcile_interval"` // 对账周期；0 表示 20s，<0 关闭
}

func (s ServerConf) EffectiveRole() string {
	switch strings.ToLower(strings.TrimSpace(s.Role)) {
	case "xds", "sidecar":
		return strings.ToLower(strings.TrimSpace(s.Role))
	default:
		return "all"
	}
}

// PlaneIDEnv 覆盖 yaml plane_id / hostname。I7 临时第二副本用它，避免改生产 compose。
const PlaneIDEnv = "XDS_PLANE_ID"

// EffectivePlaneID 返回本进程稳定身份：XDS_PLANE_ID > yaml plane_id > hostname。
func (s ServerConf) EffectivePlaneID() string {
	if id := strings.TrimSpace(os.Getenv(PlaneIDEnv)); id != "" {
		return id
	}

	if id := strings.TrimSpace(s.PlaneID); id != "" {
		return id
	}

	hostname, err := os.Hostname()
	if err != nil || strings.TrimSpace(hostname) == "" {
		return "unknown"
	}

	return hostname
}

const DefaultReconcileInterval = 20 * time.Second

// EffectiveReconcileInterval 对账周期。yaml 未配或 0 用 20s；负值关闭对账。
func (s ServerConf) EffectiveReconcileInterval() time.Duration {
	if s.ReconcileInterval < 0 {
		return 0
	}

	if s.ReconcileInterval == 0 {
		return DefaultReconcileInterval
	}

	return s.ReconcileInterval
}

func (s ServerConf) RunXDS() bool {
	role := s.EffectiveRole()
	return role == "all" || role == "xds"
}

func (s ServerConf) RunSidecar() bool {
	role := s.EffectiveRole()
	return role == "all" || role == "sidecar"
}

type LoggerConf struct {
	LogLevel          string `yaml:"log_level"`
	LogOutput         string `yaml:"log_output"`
	LogDir            string `yaml:"log_dir"`
	LogFileName       string `yaml:"log_file_name"`
	LogFileFormat     string `yaml:"log_file_format"`
	LogFileMaxBackups int    `yaml:"log_file_max_backups"`
	LogFileMaxSize    int    `yaml:"log_file_max_size"`
	LogFileMaxAge     int    `yaml:"log_file_max_age"`
}

func (l LoggerConf) LogFile() string {
	return filepath.Join(utils.RootDir(), l.LogDir, utils.Default(l.LogFileName, "default.log"))
}

type RedisConf struct {
	RedisMode           string        `yaml:"redis_mode"`
	RedisHost           string        `yaml:"redis_host"`
	RedisURL            string        `yaml:"redis_url"`
	RedisPassword       string        `yaml:"redis_password"`
	RedisDatabase       int           `yaml:"redis_database"`
	RedisMaxIdle        int           `yaml:"redis_max_idle"`
	RedisMaxActive      int           `yaml:"redis_max_active"`
	RedisIdleTimeout    time.Duration `yaml:"redis_idle_timeout"`
	RedisMasterName     string        `yaml:"redis_master_name"`
	RedisAddrs          string        `yaml:"redis_addrs"`
	RedisRouteByLatency bool          `yaml:"redis_route_by_latency"`
	RedisRouteRandomly  bool          `yaml:"redis_route_randomly"`
}

type ClickHouseConf struct {
	Server      string        `yaml:"server"`
	Database    string        `yaml:"database"`
	Username    string        `yaml:"username"`
	Password    string        `yaml:"password"`
	DialTimeout time.Duration `yaml:"dial_timeout"`
	Disabled    bool          `yaml:"disable"`
}

type ListenerConf struct {
	TenantID                      string             `json:"tenant_id"`
	ListenerName                  string             `yaml:"listener_name"`
	ListenerPort                  int                `yaml:"listener_port"`
	RouteName                     string             `yaml:"route_name"`
	DomainNames                   string             `yaml:"domain_names"`
	Enable                        bool               `yaml:"enable"`
	Filters                       []string           `yaml:"filters"`
	RlsAlgorithm                  types.RlsAlgorithm `json:"rls_algorithm"`
	Clusters                      []ClusterConf      `yaml:"clusters"`
	Protocol                      string             `yaml:"protocol"` // http / https
	NetworkRbacAllow              string             `yaml:"network_rbac_allow"`
	HTTPRbacAllow                 string             `yaml:"http_rbac_allow"`
	HTTPRbacBlockUserIP           string             `yaml:"http_rbac_block_user_ip"`
	StreamIdleTimeout             uint32             `yaml:"stream_idle_timeout"`
	IdleTimeout                   uint32             `yaml:"idle_timeout"`
	MaxConcurrentStreams          uint32             `yaml:"max_concurrent_streams"`
	PerConnectionBufferLimitBytes uint32             `yaml:"per_connection_buffer_limit_bytes"`
	Description                   string             `yaml:"description"`
}

type ClusterConf struct {
	Disabled         bool   `yaml:"disabled"`
	TenantID         string `yaml:"tenant_id"`
	ClusterID        uint64 `yaml:"cluster_id"`
	ClusterName      string `yaml:"cluster_name"`
	ServiceName      string `yaml:"service_name"`
	HostWriteLiteral string `yaml:"host_write_literal"`
	HostName         string `yaml:"host_name"`
	Port             int    `yaml:"port,omitempty"`
	// SNI              string `yaml:"sni,omitempty"`
	DiscoverType string `yaml:"discover_type"` // dns / eds
	Protocol     string `yaml:"protocol"`      // http / https
	// InsecureSkipVerify bool             `yaml:"insecure_skip_verify"`
	RetryPolicy   string           `yaml:"retry_policy,omitempty"` // ⚠️ 保持 YAML 拼写
	MirrorCluster string           `yaml:"mirror_cluster,omitempty"`
	MirrorPercent int              `yaml:"mirror_percent,omitempty"`
	Routers       []RouterConf     `yaml:"routers"`
	Endpoints     []EndpointConf   `yaml:"endpoints,omitempty"`
	HealthCheck   *HealthCheckConf `yaml:"health_check,omitempty"`
	HttpAuthUname string           `yaml:"http_auth_uname"`
	HttpAuthPassd string           `yaml:"http_auth_passd"`
	Description   string           `yaml:"description"`
}

type RouterConf struct {
	TenantID      string `json:"tenant_id"`
	Prefix        string `yaml:"prefix"`
	PrefixRewrite string `yaml:"prefix_rewrite"`
}

type EndpointConf struct {
	TenantID string `json:"tenant_id"`
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	LbRole   string `yaml:"lb_role"`
	Weight   int    `yaml:"weight"`
}

type HealthCheckConf struct {
	Path   string `yaml:"path"`
	Log    string `yaml:"log"` // 注意 YAML 是大写 Log
	Enable bool   `yaml:"enable"`
}

type MySQLConf struct {
	Enable   bool   `yaml:"MYSQL_ENABLE"`
	Name     string `yaml:"MYSQL_NAME"`
	Server   string `yaml:"MYSQL_SERVER" json:"server"` // 主库；写与事务始终走这里
	Database string `yaml:"MYSQL_DATABASE" json:"database"`
	User     string `yaml:"MYSQL_USER_NAME" json:"user_name"`
	Passwd   string `yaml:"MYSQL_PASSWD" json:"passwd"`
	Location string `yaml:"MYSQL_MAPPER_LOCATION" json:"mapper_location"`

	MaxOpenConns    int           `yaml:"max_open_conns"`
	MaxIdleConns    int           `yaml:"max_idle_conns"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime"`

	RWSplit  MySQLRWSplitConf   `yaml:"rw_split"`
	Replicas []MySQLReplicaConf `yaml:"replicas"`
}

type MySQLRWSplitConf struct {
	Enable           bool   `yaml:"enable"`
	Policy           string `yaml:"policy"`             // round_robin | random | weight
	FallbackToMaster bool   `yaml:"fallback_to_master"` // 从库不可用时读回退主库
	ReadOnMaster     bool   `yaml:"read_on_master"`     // 主库是否参与读负载
	LagStats         bool   `yaml:"lag_stats"`          // 是否后台轮询并打印主从 GTID 延迟
}

type MySQLReplicaConf struct {
	Name     string `yaml:"name"`
	Enable   bool   `yaml:"enable"`
	Server   string `yaml:"server"`
	Database string `yaml:"database"`
	User     string `yaml:"user_name"`
	Passwd   string `yaml:"passwd"`
	Weight   int    `yaml:"weight"`

	MaxOpenConns    int           `yaml:"max_open_conns"`
	MaxIdleConns    int           `yaml:"max_idle_conns"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime"`
}

func (c *MySQLConf) String(passwd string) string {
	return fmt.Sprintf(`%s:%s@tcp(%s)/%s`, c.User, passwd, c.Server, c.Database)
}

func (c *MySQLConf) RWSplitEnabled() bool {
	if c == nil || !c.RWSplit.Enable {
		return false
	}

	for _, replica := range c.Replicas {
		if replica.Usable() {
			return true
		}
	}

	return false
}

func (c *MySQLConf) EnabledReplicas() []MySQLReplicaConf {
	if c == nil {
		return nil
	}

	out := make([]MySQLReplicaConf, 0, len(c.Replicas))

	for _, replica := range c.Replicas {
		if replica.Usable() {
			out = append(out, replica)
		}
	}

	return out
}

func (c *MySQLConf) ReplicaDSN(replica MySQLReplicaConf) string {
	user := firstNonEmpty(replica.User, c.User)
	passwd := firstNonEmpty(replica.Passwd, c.Passwd)
	database := firstNonEmpty(replica.Database, c.Database)

	return fmt.Sprintf(`%s:%s@tcp(%s)/%s`, user, passwd, replica.Server, database)
}

func (c *MySQLConf) PoolSettings() (maxOpen, maxIdle int, lifetime time.Duration) {
	return resolvePool(c.MaxOpenConns, c.MaxIdleConns, c.ConnMaxLifetime)
}

func (c *MySQLConf) ReplicaPoolSettings(replica MySQLReplicaConf) (maxOpen, maxIdle int, lifetime time.Duration) {
	return resolvePool(
		firstPositive(replica.MaxOpenConns, c.MaxOpenConns),
		firstPositive(replica.MaxIdleConns, c.MaxIdleConns),
		firstDuration(replica.ConnMaxLifetime, c.ConnMaxLifetime),
	)
}

func (c MySQLRWSplitConf) EffectivePolicy() string {
	switch strings.ToLower(strings.TrimSpace(c.Policy)) {
	case "random", "weight", "round_robin":
		return strings.ToLower(strings.TrimSpace(c.Policy))
	default:
		return "round_robin"
	}
}

func (r MySQLReplicaConf) Usable() bool {
	return r.Enable && strings.TrimSpace(r.Server) != ""
}

func resolvePool(maxOpen, maxIdle int, lifetime time.Duration) (int, int, time.Duration) {
	if maxOpen <= 0 {
		maxOpen = 10
	}

	if maxIdle <= 0 {
		maxIdle = 10
	}

	if lifetime <= 0 {
		lifetime = 3 * time.Minute
	}

	return maxOpen, maxIdle, lifetime
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}

	return ""
}

func firstPositive(values ...int) int {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}

	return 0
}

func firstDuration(values ...time.Duration) time.Duration {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}

	return 0
}
