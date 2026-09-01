package glk

import (
	"context"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
)

var Client driver.Conn

func init() {
	if conf.Conf == nil || conf.Conf.ClickHouse.Server == "" || conf.Conf.ClickHouse.Disabled {

		return
	}

	conn, err := clickhouse.Open(
		&clickhouse.Options{
			Addr: []string{conf.Conf.ClickHouse.Server},
			Auth: clickhouse.Auth{
				Database: conf.Conf.ClickHouse.Database,
				Username: conf.Conf.ClickHouse.Username,
				Password: conf.Conf.ClickHouse.Password,
			},
			DialTimeout: conf.Conf.ClickHouse.DialTimeout,
		},
	)

	if err != nil {
		logx.Errorf("Error=%+v", err)

		return
	}

	ctx := context.Background()

	if err := conn.Ping(ctx); err != nil {
		logx.Errorf("server=%s, disabled=%v, Error=%+v", conf.Conf.ClickHouse.Server, conf.Conf.ClickHouse.Disabled, err)

		return
	}

	logx.Infof(
		"connected to clickhouse: Server=%s, Database=%s, DialTimeout=%s, Disabled=%t",
		conf.Conf.ClickHouse.Server, conf.Conf.ClickHouse.Database, conf.Conf.ClickHouse.DialTimeout, conf.Conf.ClickHouse.Disabled,
	)

	conn.PrepareBatch(ctx, `
	INSERT INTO access_log_daily
	(day,user_token,remote_ip,bytes_received,bytes_sent,request_count)
	`)

	Client = conn
}

func InsertOne() {

}

func InsertBulk() {

}
