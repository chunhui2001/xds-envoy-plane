package gsql

import (
	"fmt"
	"path/filepath"
	"text/template"
	"time"

	"database/sql"

	_ "github.com/go-sql-driver/mysql"

	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/utils"
)

var DataSouces map[string]*MySQLClient

func init() {
	if conf.Conf == nil {
		return
	}

	if len(conf.Conf.DataSources) > 0 {
		// 构建多数据源
		SetupDataSource()
	}
}

func SetupDataSource() {
	DataSouces = make(map[string]*MySQLClient, len(conf.Conf.DataSources))

	for _, m := range conf.Conf.DataSources {
		db, err := sql.Open("mysql", m.String(m.Passwd))

		if err != nil {
			logx.Errorf("MySQL-failed: Name=%s, Error=%s, ConnectionString=%s", m.Name, err.Error(), m.String("****"))

			continue
		}

		// See "Important settings" section.
		db.SetConnMaxLifetime(time.Minute * 3)
		db.SetMaxOpenConns(10)
		db.SetMaxIdleConns(10)

		if err := db.Ping(); err != nil {
			logx.Error(fmt.Sprintf("MySQL-failed: Name=%s, Error=%s, ConnectionString=%s", m.Name, err.Error(), m.String("****")))

			continue
		}

		var location = filepath.Join(utils.RootDir(), m.Location)

		if tpl, err := template.New("").Funcs(funcMaps()).ParseGlob(location); err != nil {
			logx.Error(fmt.Sprintf("MySQL-failed: Name=%s, Error=%s, ConnectionString=%s", m.Name, err.Error(), m.String("****")))

			continue
		} else {
			client := MySQLClient{
				DB:     db,
				render: tpl,
				conf:   &m,
			}

			if version, err := client.Version(); err == nil {
				logx.Info(fmt.Sprintf("MySQL-Succeed: Name=%s, ServerVersion=%s, ConnString=%s", m.Name, version, m.String("****")))
			}

			DataSouces[m.Name] = &client
		}
	}
}
