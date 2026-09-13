package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"xds-envoy-plane/entities"
	"xds-envoy-plane/pkg/glk"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/utils"
)

// CREATE TABLE access_log_daily
// (
//
//	    day Date,
//	    user_id String,
//	    user_api_key String,
//	    remote_ip String,
//	    service_name LowCardinality(String),
//	    route_name LowCardinality(String),
//	    cluster_name LowCardinality(String),
//	    rpc_method String,
//	    request_path String,
//	    upstream_path String,
//	    status_code UInt16,
//	    response_code_details String,
//		rx UInt64,
//		tx UInt64,
//		rq UInt64
//
// )
// ENGINE = SummingMergeTree
// PARTITION BY toYYYYMM(day)
// ORDER BY (day, user_id, user_api_key, remote_ip, service_name, route_name, cluster_name, rpc_method, request_path, upstream_path, status_code, response_code_details);
func InsertBuikAccessLog(conn driver.Conn, items []entities.AccessLogItem) {
	if conn == nil {
		return
	}

	ctx := context.Background()

	batch, err := conn.PrepareBatch(
		ctx,
		`
INSERT INTO access_log_daily
(
	day,
	user_id,
	user_api_key,
	remote_ip,
	service_name,
	route_name,
	cluster_name,
	rpc_method,
	request_path,
	upstream_path,
	status_code,
	response_code_details,
	rq,
	tx,
	rx
)
`,
	)

	if err != nil {
		logx.Errorf("Error=%+v", err)

		return
	}

	for _, log := range items {
		batch.Append(
			log.StartTime.UTC().Format("2006-01-02"),
			utils.Default(log.UserID, ""),
			log.ApiKEY,
			utils.Default(log.RemoteIP, ""),
			log.ServiceName,
			log.RouteName,
			log.UpstreamCluster,
			log.RpcMethod,
			utils.Default(log.Path1, "/"),
			utils.Default(log.Path2, ""),
			uint16(log.ResponseCode),
			log.ResponseCodeDetails,
			uint64(1),
			uint64(log.BytesSent),
			uint64(log.BytesReceived),
		)
	}

	err = batch.Send()

	if err != nil {
		logx.Errorf("Error=%+v", err)

		return
	}
}

// SELECT
//
//	toDate(ts, 'Asia/Singapore') AS day_local,
//	user_id,
//	SUM(rx) AS rx,
//	SUM(tx) AS tx,
//	SUM(rq) AS rq
//
// FROM access_log_daily
// GROUP BY day_local, user_id;
var accessLogKeywordColumns = []string{
	"user_id",
	"remote_ip",
	"service_name",
	"route_name",
	"rpc_method",
	"cluster_name",
	"request_path",
	"upstream_path",
}

func AccessLogList(keyword string) []entities.AccessLogVo {
	result := make([]entities.AccessLogVo, 0)

	if glk.Client == nil {
		return result
	}

	ctx := context.Background()
	_keyword := strings.Trim(keyword, " ")

	var _condition strings.Builder
	args := make([]any, 0, len(accessLogKeywordColumns)+1)

	if _keyword != "" {
		// keyword 来自用户输入，只能走参数绑定，不能拼进 SQL
		like := "%" + _keyword + "%"

		_condition.WriteString(` (`)

		for i, col := range accessLogKeywordColumns {
			if i > 0 {
				_condition.WriteString(` or `)
			}

			_condition.WriteString(col)
			_condition.WriteString(` like ?`)
			args = append(args, like)
		}

		if code, err := strconv.ParseUint(_keyword, 10, 16); err == nil {
			_condition.WriteString(` or status_code = ?`)
			args = append(args, uint16(code))
		}

		_condition.WriteString(`) `)
	} else {
		_condition.WriteString(` (1=1)`)
	}

	// day >= '2026-01-01' AND day <= '2026-08-07'

	rows, err := glk.Client.Query(ctx, `
		SELECT
			day,
			user_id,
			user_api_key,
			remote_ip,
			service_name,
			route_name,
			cluster_name,
			rpc_method,
			request_path,
			upstream_path,
			status_code,
			response_code_details,
			SUM(rq) AS rq_sum,
			SUM(rx) AS rx_sum,
			SUM(tx) AS tx_sum
		FROM
			access_log_daily
		WHERE
			`+_condition.String()+`
		GROUP BY
			day, user_id, user_api_key, remote_ip, service_name, route_name, cluster_name, rpc_method, request_path, upstream_path, status_code, response_code_details
		ORDER BY
			day, user_id
		LIMIT
			100
	`, args...)

	if err != nil {
		logx.Errorf("Query failed: Error=%+v", err)

		return result
	}

	defer rows.Close()

	for rows.Next() {
		var day time.Time
		var userID string
		var apiKey string
		var remoteIP string
		var serviceName string
		var routeName string
		var clusterName string
		var rpcMethod string
		var requestPath string
		var upstreamPath string
		var statusCode uint16
		var responseDetails string
		var rq, rx, tx uint64

		if err := rows.Scan(&day, &userID, &apiKey, &remoteIP, &serviceName, &routeName, &clusterName, &rpcMethod, &requestPath, &upstreamPath, &statusCode, &responseDetails, &rq, &rx, &tx); err != nil {
			logx.Errorf("Scan failed: %v", err)

			break
		}

		result = append(
			result,
			entities.AccessLogVo{
				Day:                 day.Format("2006-01-02"),
				UserID:              userID,
				ApiKey:              apiKey,
				RemoteIP:            remoteIP,
				ServiceName:         serviceName,
				RouteName:           routeName,
				ClusterName:         clusterName,
				RpcMethod:           rpcMethod,
				RequestPath:         requestPath,
				UpstreamPath:        upstreamPath,
				StatusCode:          statusCode,
				ResponseCodeDetails: responseDetails,
				RQ:                  fmt.Sprintf("%d", rq),
				RX:                  utils.HumanBytes(rx),
				TX:                  utils.HumanBytes(tx),
			},
		)
	}

	if err := rows.Err(); err != nil {
		logx.Errorf("Rows error: %v", err)
	}

	return result
}
