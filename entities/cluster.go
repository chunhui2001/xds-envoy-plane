package entities

type ClusterStatsResponse struct {
	ClusterStatuses []ClusterStatus `json:"cluster_statuses"`
}

type ClusterStatus struct {
	Name              string          `json:"name"`
	ServiceName       string          `json:"service_name"`
	ClusterType       string          `json:"cluster_type"`
	AddedViaAPI       bool            `json:"added_via_api,omitempty"`
	HostStatuses      []HostStatus    `json:"host_statuses"`
	CircuitBreakers   CircuitBreakers `json:"circuit_breakers"`
	ObservabilityName string          `json:"observability_name"`
	EdsServiceName    string          `json:"eds_service_name,omitempty"`
}

type HostStatus struct {
	Address      Address      `json:"address"`
	Stats        []Stat       `json:"stats"`
	HealthStatus HealthStatus `json:"health_status"`
	Weight       int          `json:"weight"`
	Hostname     string       `json:"hostname,omitempty"`
	Locality     Locality     `json:"locality"`
	Protocal     string
	LbRole       string
}

type Address struct {
	SocketAddress SocketAddress `json:"socket_address"`
}

type SocketAddress struct {
	Address   string `json:"address"`
	PortValue int    `json:"port_value"`
}

type Stat struct {
	Type  string `json:"type,omitempty"` // GAUGE
	Name  string `json:"name"`
	Value string `json:"value,omitempty"` // 有些没有 value
}

type HealthStatus struct {
	FailedActiveHealthCheck bool   `json:"failed_active_health_check"`
	FailedOutlierCheck      bool   `json:"failed_outlier_check"`
	PendingDynamicRemoval   bool   `json:"pending_dynamic_removal"`
	EdsHealthStatus         string `json:"eds_health_status"`
}

// Healthy 与 Envoy 选主机的判定一致：主动健康检查 / 离群检测未失败，且 EDS 状态不是 UNHEALTHY / DRAINING / TIMEOUT。
// UNKNOWN、DEGRADED 仍会被 Envoy 选中，视为健康。
func (h HealthStatus) Healthy() bool {
	if h.FailedActiveHealthCheck || h.FailedOutlierCheck || h.PendingDynamicRemoval {
		return false
	}

	switch h.EdsHealthStatus {
	case "UNHEALTHY", "DRAINING", "TIMEOUT":
		return false
	default:
		return true
	}
}

type Locality struct {
	// 当前 JSON 为空对象，如后续有 region/zone/sub_zone 可补充
}

type CircuitBreakers struct {
	Thresholds []Threshold `json:"thresholds"`
}

type Threshold struct {
	Priority           string `json:"priority,omitempty"` // 可能为空
	MaxConnections     int    `json:"max_connections"`
	MaxPendingRequests int    `json:"max_pending_requests"`
	MaxRequests        int    `json:"max_requests"`
	MaxRetries         int    `json:"max_retries"`
}

type ClusterSpec struct {
	ClusterName       string          `json:"cluster_name"`
	ClusterType       string          `json:"cluster_type"`
	AddedViaAPI       bool            `json:"added_via_api,omitempty"`
	HostStatuses      []HostStatus    `json:"host_statuses"`
	CircuitBreakers   CircuitBreakers `json:"circuit_breakers"`
	ObservabilityName string          `json:"observability_name"`
	EdsServiceName    string          `json:"eds_service_name,omitempty"`
}
