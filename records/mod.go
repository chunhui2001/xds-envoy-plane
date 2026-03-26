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
