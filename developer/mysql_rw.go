package developer

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/gsql"
	"xds-envoy-plane/pkg/request"
)

const (
	defaultRWDataSource = "xds_envoy_db"
	maxRWProbeReads     = 50
	mysqlIdentitySQL    = `SELECT @@hostname AS hostname, @@port AS port, @@server_id AS server_id, @@read_only AS read_only, @@version AS version`
)

type mysqlIdentity struct {
	Role     string `json:"role"`
	Hostname string `json:"hostname"`
	Port     int64  `json:"port"`
	ServerID int64  `json:"server_id"`
	ReadOnly bool   `json:"read_only"`
	Version  string `json:"version"`
}

// DemoMySQLRW 一次对照：配置、写连接身份、连续 n 次读连接身份。
//
//	GET /developer/mysql-rw?db=xds_envoy_db&n=6
func DemoMySQLRW(c *request.Context) {
	name, n := rwQueryParams(c)
	client, cfg, err := mysqlClientOf(name)

	if err != nil {
		c.Failf("%s", err.Error())

		return
	}

	writeID, err := queryIdentity(client.DB.Query)

	if err != nil {
		c.Failf("write pool: %s", err.Error())

		return
	}

	reads, err := queryIdentities(client.Query, n)

	if err != nil {
		c.Failf("read pool: %s", err.Error())

		return
	}

	c.OK(
		map[string]any{
			"db":           name,
			"config":       rwConfigView(cfg),
			"write":        writeID,
			"reads":        reads,
			"read_hosts":   countHosts(reads),
			"split_active": cfg != nil && cfg.RWSplitEnabled() && writeID.Hostname != "" && hasReplicaRead(writeID, reads),
			"hint":         rwHint(cfg, writeID, reads),
		},
	)
}

// DemoMySQLRWRead 只走读路径（MySQLClient.Query，rw_split 开启时打从库）。
//
//	GET /developer/mysql-rw/read?db=xds_envoy_db&n=6
func DemoMySQLRWRead(c *request.Context) {
	name, n := rwQueryParams(c)
	client, cfg, err := mysqlClientOf(name)

	if err != nil {
		c.Failf("%s", err.Error())

		return
	}

	reads, err := queryIdentities(client.Query, n)

	if err != nil {
		c.Failf("%s", err.Error())

		return
	}

	c.OK(
		map[string]any{
			"db":         name,
			"path":       "read",
			"rw_enabled": cfg != nil && cfg.RWSplitEnabled(),
			"reads":      reads,
			"read_hosts": countHosts(reads),
		},
	)
}

// DemoMySQLRWWrite 只走写路径（嵌入的主库 *sql.DB，不经过 Query 覆盖）。
//
//	GET /developer/mysql-rw/write?db=xds_envoy_db
func DemoMySQLRWWrite(c *request.Context) {
	name, _ := rwQueryParams(c)
	client, cfg, err := mysqlClientOf(name)

	if err != nil {
		c.Failf("%s", err.Error())

		return
	}

	writeID, err := queryIdentity(client.DB.Query)

	if err != nil {
		c.Failf("%s", err.Error())

		return
	}

	c.OK(
		map[string]any{
			"db":         name,
			"path":       "write",
			"rw_enabled": cfg != nil && cfg.RWSplitEnabled(),
			"write":      writeID,
		},
	)
}

// DemoMySQLRWProbe 主库插入并拿到 GTID，再按位点选库查询：从库追上走从库，否则走主库。
//
//	GET /developer/mysql-rw/probe?db=xds_envoy_db
func DemoMySQLRWProbe(c *request.Context) {
	name, _ := rwQueryParams(c)
	client, cfg, err := mysqlClientOf(name)

	if err != nil {
		c.Failf("%s", err.Error())

		return
	}

	ctx := c.Request.Context()

	if _, err := client.DB.Exec(`
		CREATE TABLE IF NOT EXISTS t_rw_probe (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			note VARCHAR(128) NOT NULL,
			created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
		)
	`); err != nil {
		c.Failf("create t_rw_probe: %s", err.Error())

		return
	}

	write, err := client.ExecFor(ctx, `INSERT INTO t_rw_probe (note) VALUES (?)`, "developer-rw")

	if err != nil {
		c.Failf("insert t_rw_probe: %s", err.Error())

		return
	}

	writeID, err := queryIdentity(client.DB.Query)

	if err != nil {
		c.Failf("write identity: %s", err.Error())

		return
	}

	db := client.QueryFor(ctx, write.GTID)
	readFrom := "replica"
	gtidFallback := false

	if db == client.DB {
		readFrom = "master"
		// 开了分流且传了 gtid 仍落到主库，说明从库位点未追上。
		gtidFallback = cfg != nil && cfg.RWSplitEnabled() && strings.TrimSpace(write.GTID) != ""
	}

	readID, err := queryIdentity(db.Query)

	if err != nil {
		c.Failf("read identity: %s", err.Error())

		return
	}

	var note string
	var createdAt string
	err = db.QueryRow(`SELECT note, created_at FROM t_rw_probe WHERE id = ?`, write.LastInsertID).Scan(&note, &createdAt)
	rowFound := err == nil

	c.OK(
		map[string]any{
			"db":            name,
			"rw_enabled":    cfg != nil && cfg.RWSplitEnabled(),
			"inserted_id":   write.LastInsertID,
			"gtid":          write.GTID,
			"read_from":     readFrom,
			"gtid_fallback": gtidFallback,
			"write":         writeID,
			"read":          readID,
			"row": map[string]any{
				"id":         write.LastInsertID,
				"note":       note,
				"created_at": createdAt,
				"found":      rowFound,
			},
			"replica_row": map[string]any{
				"id":         write.LastInsertID,
				"note":       note,
				"created_at": createdAt,
				"found":      rowFound && readFrom == "replica",
			},
			"replica_err":  errString(err),
			"split_active": writeID.Hostname != "" && readID.Hostname != "" && writeID.Hostname != readID.Hostname,
		},
	)
}

func rwQueryParams(c *request.Context) (string, int) {
	name := strings.TrimSpace(c.Query("db"))

	if name == "" {
		name = defaultRWDataSource
	}

	n, _ := strconv.Atoi(c.DefaultQuery("n", "6"))

	if n <= 0 {
		n = 6
	}

	if n > maxRWProbeReads {
		n = maxRWProbeReads
	}

	return name, n
}

func mysqlClientOf(name string) (*gsql.MySQLClient, *conf.MySQLConf, error) {
	if gsql.Client(name) == nil && conf.Conf != nil && len(conf.Conf.DataSources) > 0 {
		gsql.SetupDataSource()
	}

	client := gsql.Client(name)

	if client == nil || client.DB == nil {
		return nil, nil, fmt.Errorf("datasource %q is not initialized", name)
	}

	var cfg *conf.MySQLConf

	if conf.Conf != nil {
		for i := range conf.Conf.DataSources {
			if conf.Conf.DataSources[i].Name == name {
				cfg = &conf.Conf.DataSources[i]

				break
			}
		}
	}

	return client, cfg, nil
}

func rwConfigView(cfg *conf.MySQLConf) map[string]any {
	if cfg == nil {
		return map[string]any{"found": false}
	}

	replicas := make([]map[string]any, 0, len(cfg.Replicas))

	for _, replica := range cfg.Replicas {
		replicas = append(replicas, map[string]any{
			"name":   replica.Name,
			"enable": replica.Enable,
			"server": replica.Server,
			"weight": replica.Weight,
			"usable": replica.Usable(),
		})
	}

	return map[string]any{
		"name":               cfg.Name,
		"master":             cfg.Server,
		"rw_split_enable":    cfg.RWSplit.Enable,
		"rw_split_ready":     cfg.RWSplitEnabled(),
		"policy":             cfg.RWSplit.EffectivePolicy(),
		"fallback_to_master": cfg.RWSplit.FallbackToMaster,
		"read_on_master":     cfg.RWSplit.ReadOnMaster,
		"lag_stats":          cfg.RWSplit.LagStats,
		"replicas":           replicas,
	}
}

type queryFn func(query string, args ...any) (*sql.Rows, error)

func queryIdentities(query queryFn, n int) ([]mysqlIdentity, error) {
	out := make([]mysqlIdentity, 0, n)

	for range n {
		id, err := queryIdentity(query)

		if err != nil {
			return nil, err
		}

		out = append(out, id)
	}

	return out, nil
}

func queryIdentity(query queryFn) (mysqlIdentity, error) {
	rows, err := query(mysqlIdentitySQL)

	if err != nil {
		return mysqlIdentity{}, err
	}

	defer rows.Close()

	if !rows.Next() {
		return mysqlIdentity{}, fmt.Errorf("empty identity result")
	}

	var id mysqlIdentity
	var readOnly int64

	if err := rows.Scan(&id.Hostname, &id.Port, &id.ServerID, &readOnly, &id.Version); err != nil {
		return mysqlIdentity{}, err
	}

	id.ReadOnly = readOnly != 0

	if id.ReadOnly {
		id.Role = "replica"
	} else {
		id.Role = "master"
	}

	return id, nil
}

func countHosts(ids []mysqlIdentity) map[string]int {
	out := map[string]int{}

	for _, id := range ids {
		key := fmt.Sprintf("%s/%s", id.Role, id.Hostname)
		out[key]++
	}

	return out
}

func hasReplicaRead(write mysqlIdentity, reads []mysqlIdentity) bool {
	for _, read := range reads {
		if read.Hostname != write.Hostname || read.ReadOnly != write.ReadOnly {
			return true
		}
	}

	return false
}

func rwHint(cfg *conf.MySQLConf, write mysqlIdentity, reads []mysqlIdentity) string {
	if cfg == nil {
		return "datasource config not found"
	}

	if !cfg.RWSplit.Enable {
		return "rw_split.enable=false，读也会打主库。打开后重启再访问本接口。"
	}

	if !cfg.RWSplitEnabled() {
		return "rw_split.enable=true 但没有可用 replicas。"
	}

	if hasReplicaRead(write, reads) {
		return "读请求已落到与写库不同的节点。"
	}

	return "配置已打开，但本次读仍与写库相同。检查从库是否连上，或 replication 是否只读。"
}

func errString(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}
