package gsql

import (
	"fmt"
	"path/filepath"
	"sync"
	"text/template"
	"time"

	"database/sql"

	_ "github.com/go-sql-driver/mysql"

	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/utils"
)

var (
	DataSouces    map[string]*MySQLClient
	dataSourcesMu sync.RWMutex
)

func init() {
	if conf.Conf == nil {
		return
	}

	if len(conf.Conf.DataSources) > 0 {
		// 构建多数据源
		SetupDataSource()
	}
}

func Client(name string) *MySQLClient {
	dataSourcesMu.RLock()
	defer dataSourcesMu.RUnlock()

	if DataSouces == nil {
		return nil
	}

	return DataSouces[name]
}

func clientOf(name string) (*MySQLClient, error) {
	client := Client(name)

	if client == nil || client.DB == nil {
		return nil, fmt.Errorf("datasource %q is not initialized", name)
	}

	return client, nil
}

func SetupDataSource() {
	dataSourcesMu.Lock()
	defer dataSourcesMu.Unlock()

	if DataSouces != nil {
		return
	}

	next := make(map[string]*MySQLClient, len(conf.Conf.DataSources))

	for _, src := range conf.Conf.DataSources {
		cfg := src

		if !cfg.Enable {
			continue
		}

		client, err := openMaster(&cfg)

		if err != nil {
			continue
		}

		client.setupReplicas(&cfg)

		next[cfg.Name] = client
	}

	DataSouces = next
}

func openMaster(cfg *conf.MySQLConf) (*MySQLClient, error) {
	maxOpen, maxIdle, lifetime := cfg.PoolSettings()

	db, err := openMySQL(cfg.String(cfg.Passwd), maxOpen, maxIdle, lifetime)

	if err != nil {
		logx.Errorf("MySQL-failed: Name=%s, Role=master, Error=%s, ConnectionString=%s", cfg.Name, err.Error(), cfg.String("****"))

		return nil, err
	}

	location := filepath.Join(utils.RootDir(), cfg.Location)

	tpl, err := template.New("").Funcs(funcMaps()).ParseGlob(location)

	if err != nil {
		db.Close()
		logx.Error(fmt.Sprintf("MySQL-failed: Name=%s, Role=master, Error=%s, ConnectionString=%s", cfg.Name, err.Error(), cfg.String("****")))

		return nil, err
	}

	client := &MySQLClient{
		DB:     db,
		render: tpl,
		conf:   cfg,
	}

	if version, err := client.Version(); err == nil {
		logx.Info(fmt.Sprintf("MySQL-Succeed: Name=%s, Role=master, ServerVersion=%s, ConnString=%s", cfg.Name, version, cfg.String("****")))
	}

	return client, nil
}

func (s *MySQLClient) setupReplicas(cfg *conf.MySQLConf) {
	replicas := cfg.EnabledReplicas()

	if len(replicas) == 0 {
		return
	}

	s.replicas = make([]*replicaNode, 0, len(replicas))

	for _, replica := range replicas {
		node, err := openReplica(cfg, replica)

		if err != nil {
			continue
		}

		s.replicas = append(s.replicas, node)
	}
}

func openReplica(cfg *conf.MySQLConf, replica conf.MySQLReplicaConf) (*replicaNode, error) {
	maxOpen, maxIdle, lifetime := cfg.ReplicaPoolSettings(replica)

	db, err := openMySQL(cfg.ReplicaDSN(replica), maxOpen, maxIdle, lifetime)

	if err != nil {
		logx.Errorf("MySQL-failed: Name=%s, Role=replica, Replica=%s, Server=%s, Error=%s", cfg.Name, replicaName(replica), replica.Server, err.Error())

		return nil, err
	}

	node := &replicaNode{
		DB:   db,
		conf: replica,
	}

	if version, err := dbVersion(db); err == nil {
		logx.Info(fmt.Sprintf("MySQL-Succeed: Name=%s, Role=replica, Replica=%s, Server=%s, ServerVersion=%s", cfg.Name, replicaName(replica), replica.Server, version))
	}

	return node, nil
}

func openMySQL(dsn string, maxOpen, maxIdle int, lifetime time.Duration) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)

	if err != nil {
		return nil, err
	}

	db.SetConnMaxLifetime(lifetime)
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxIdle)

	if err := db.Ping(); err != nil {
		db.Close()

		return nil, err
	}

	return db, nil
}

func dbVersion(db *sql.DB) (string, error) {
	var version string
	err := db.QueryRow("SELECT VERSION()").Scan(&version)

	return version, err
}

func replicaName(replica conf.MySQLReplicaConf) string {
	if replica.Name != "" {
		return replica.Name
	}

	return replica.Server
}
