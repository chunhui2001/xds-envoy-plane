package records

type ClusterRecord struct {
	ID                uint64 `db:"f_id" json:"id"`
	ClusterName       string `db:"f_cluster_name" json:"cluster_name"`
	ServiceName       string `db:"f_service_name" json:"service_name"`
	Protocol          string `db:"f_protocol" json:"protocol"`
	DiscoverType      string `db:"f_discover_type" json:"discover_type"`
	HostWriteLiteral  string `db:"f_host_write_literal" json:"host_write_literal"`
	HealthCheckURI    string `db:"f_health_check_uri" json:"health_check_uri"`
	HealthCheckEnable int8   `db:"f_health_check_enable" json:"health_check_enable"`
	Description       string `db:"f_description" json:"description"`
	CreatedAt         uint64 `db:"f_created_at" json:"created_at"`
	LastUpdatedAt     uint64 `db:"f_last_updated_at" json:"last_updated_at"`
}

type APIKeyRecord struct {
	ID         uint64 `json:"id" db:"f_id"`
	UserID     int64  `json:"user_id" db:"f_user_id"`
	KeyName    string `json:"key_name" db:"f_key_name"`
	KeyScope   string `json:"key_scope" db:"f_key_scope"`
	KeyValue   string `json:"key_value" db:"f_key_value"`
	ExpriedAt  uint64 `json:"expried_at" db:"f_expried_at"`
	LastUsedAt int64  `json:"last_used_at" db:"f_last_used_at"`
	CreatedBy  string `json:"created_by" db:"f_created_by"`
	CreatedAt  uint64 `json:"created_at" db:"f_created_at"`
}
