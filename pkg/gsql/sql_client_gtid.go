package gsql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"time"

	"xds-envoy-plane/pkg/logx"
)

const (
	// replicaLagWatchTimeout 后台 WAIT_FOR_EXECUTED_GTID_SET 最多等多久；超时打 Warn 并释放连接。
	replicaLagWatchTimeout = 10 * time.Second
)

// lagWatchers 同一数据源 + 从库 + GTID 只挂一个观察协程，避免读放大时刷屏。
var lagWatchers sync.Map

// GTIDWrite 主库一次写入的结果。GTID 是写完后该连接读到的 @@GLOBAL.gtid_executed，
// 表示「至少包含这次写入」的位点，交给 Select*GTID 判断从库是否已追上。
type GTIDWrite struct {
	LastInsertID int64
	RowsAffected int64
	GTID         string
}

type gtidRowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// WriteFor 在主库执行写模板（autocommit），同一连接上读取 gtid_executed。
// 不要把未提交的 *sql.Tx 传进来：GTID 在事务提交时才分配。
func WriteFor(ctx context.Context, dbname, tplName string, params map[string]any) (*GTIDWrite, error) {
	client, err := clientOf(dbname)

	if err != nil {
		return nil, err
	}

	sqlStr, binds, err := client.RenderSQL(tplName, params)

	if err != nil {
		return nil, err
	}

	return client.ExecFor(ctx, sqlStr, binds...)
}

// InsertFor 等价于 WriteFor，只把 LastInsertID 和 GTID 拆开返回，方便接现有 Insert 调用方。
func InsertFor(ctx context.Context, dbname, tplName string, params map[string]any) (int64, string, error) {
	out, err := WriteFor(ctx, dbname, tplName, params)

	if err != nil {
		return -1, "", err
	}

	return out.LastInsertID, out.GTID, nil
}

// ExecFor 在主库执行原始写 SQL，同一连接读取 @@GLOBAL.gtid_executed。
func (s *MySQLClient) ExecFor(ctx context.Context, query string, args ...any) (*GTIDWrite, error) {
	if s == nil || s.writeDB() == nil {
		return nil, fmt.Errorf("mysql write pool is not initialized")
	}

	ctx = gtidCtx(ctx)

	conn, err := s.writeDB().Conn(ctx)

	if err != nil {
		logx.Errorf("MySQL-ExecGTID-Error: DataSource=%s, Error=%s", s.conf.Name, err.Error())

		return nil, err
	}

	defer conn.Close()

	result, err := conn.ExecContext(ctx, query, args...)

	if err != nil {
		logx.Errorf("MySQL-ExecFor-Error: DataSource=%s, sql=%s, Error=%s", s.conf.Name, query, err.Error())

		return nil, err
	}

	out := &GTIDWrite{}
	out.LastInsertID, _ = result.LastInsertId()
	out.RowsAffected, _ = result.RowsAffected()
	out.GTID, err = fetchGTID(ctx, conn)

	if err != nil {
		logx.Errorf("MySQL-ExecFor-Error: DataSource=%s, gtid: %s", s.conf.Name, err.Error())

		return nil, err
	}

	return out, nil
}

// QueryFor 按位点选读库。
// 未开分流走主库；已开分流且未传 gtid 默认走从库；传了 gtid 则从库追上走从库，否则立刻回主库并异步打 Lag。
func (s *MySQLClient) QueryFor(ctx context.Context, gtid string) *sql.DB {
	db, _ := s.routeQuery(ctx, gtid, "QueryFor", "")

	return db
}

// routeQuery 选读库。fallback 表示本次因位点未追上改走了主库。
// 延迟观察仅在 rw_split.lag_stats=true 时启动。
func (s *MySQLClient) routeQuery(ctx context.Context, gtid, op, tplName string) (*sql.DB, bool) {
	if s == nil || s.DB == nil {
		return nil, false
	}

	if !s.rwEnabled() {
		return s.writeDB(), false
	}

	replica := s.readDB()

	if replica == nil || replica == s.DB {
		return s.DB, false
	}

	if strings.TrimSpace(gtid) == "" {
		return replica, false
	}

	if replicaHasGTID(gtidCtx(ctx), replica, gtid) {

		return replica, false
	}

	if s.lagStatsEnabled() {
		s.watchReplicaLag(replica, gtid, op, tplName)
	}

	return s.DB, true
}

func (s *MySQLClient) lagStatsEnabled() bool {
	return s != nil && s.conf != nil && s.conf.RWSplit.LagStats
}

// watchReplicaLag 从「判定落后」这一刻开始计时，占用从库 1 条连接，用 WAIT_FOR_EXECUTED_GTID_SET 等到追上。
// 追上则 Infof 延迟；超时则 Warnf。不阻塞 QueryFor。
// 不用 1µs ticker 轮询：查询 RTT 远大于 1µs，ticker 会变成打满连接池的紧循环。
func (s *MySQLClient) watchReplicaLag(replica *sql.DB, gtid, op, tplName string) {
	if !s.lagStatsEnabled() || replica == nil || strings.TrimSpace(gtid) == "" {
		return
	}

	dsName := s.conf.Name
	rName := s.replicaNameOf(replica)
	key := dsName + "|" + rName + "|" + gtid

	if _, loaded := lagWatchers.LoadOrStore(key, struct{}{}); loaded {
		return
	}

	started := time.Now()
	timeoutSec := replicaLagWatchTimeout.Seconds()

	go func() {
		defer lagWatchers.Delete(key)

		ctx, cancel := context.WithTimeout(context.Background(), replicaLagWatchTimeout)
		defer cancel()

		conn, err := replica.Conn(ctx)

		if err != nil {
			logx.Warnf(
				"MySQL-replica-lag-error: Name=%s, Replica=%s, Op=%s, Tpl=%s, Error=%s",
				dsName, rName, op, tplName, err.Error(),
			)

			return
		}

		defer conn.Close()

		var status int
		err = conn.QueryRowContext(ctx, `SELECT WAIT_FOR_EXECUTED_GTID_SET(?, ?)`, gtid, timeoutSec).Scan(&status)
		lag := time.Since(started)

		if err != nil {
			logx.Warnf(
				"MySQL-replica-lag-error: Name=%s, Replica=%s, Op=%s, Tpl=%s, Waited=%s, Error=%s",
				dsName, rName, op, tplName, lag, err.Error(),
			)

			return
		}

		if status == 0 {
			logx.Infof(
				"MySQL-replica-lag: Name=%s, Replica=%s, Op=%s, Tpl=%s, Lag=%s, GTID=%s",
				dsName, rName, op, tplName, lag, gtid,
			)

			return
		}

		logx.Warnf(
			"MySQL-replica-lag-timeout: Name=%s, Replica=%s, Op=%s, Tpl=%s, Waited=%s, GTID=%s",
			dsName, rName, op, tplName, lag, gtid,
		)
	}()
}

func (s *MySQLClient) replicaNameOf(db *sql.DB) string {
	for _, replica := range s.replicas {
		if replica != nil && replica.DB == db {
			return replicaName(replica.conf)
		}
	}

	return "replica"
}

// SelectRowFor 按 gtid 选库后查一行。从库没追上则立刻查主库，并异步统计该从库追上的延迟。
func SelectRowFor[T any](ctx context.Context, dbname, gtid, tplName string, params map[string]any) (*T, error) {
	client, err := clientOf(dbname)

	if err != nil {
		return nil, err
	}

	sqlStr, binds, err := client.RenderSQL(tplName, params)

	if err != nil {
		return nil, err
	}

	rows, err := client.queryRouted(ctx, gtid, "SelectRowFor", tplName, sqlStr, binds)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	return decodeSelectRow[T](client, rows, tplName, sqlStr)
}

// SelectRowsFor 按 gtid 选库后查多行。从库没追上则立刻查主库，并异步统计该从库追上的延迟。
func SelectRowsFor[T any](ctx context.Context, dbname, gtid, tplName string, params map[string]any) ([]T, error) {
	client, err := clientOf(dbname)

	if err != nil {
		return nil, err
	}

	sqlStr, binds, err := client.RenderSQL(tplName, params)

	if err != nil {
		return nil, err
	}

	rows, err := client.queryRouted(ctx, gtid, "SelectRowsFor", tplName, sqlStr, binds)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	return decodeSelectRows[T](client, rows, tplName, sqlStr)
}

// queryRouted 选库、执行查询，并打本次查询耗时。从库落后时 routeQuery 会启动 Lag 观察。
func (s *MySQLClient) queryRouted(ctx context.Context, gtid, op, tplName, sqlStr string, binds []any) (*sql.Rows, error) {
	started := time.Now()
	db, fallback := s.routeQuery(ctx, gtid, op, tplName)

	if db == nil {
		return nil, fmt.Errorf("mysql read pool is not initialized")
	}

	path := "replica"

	if db == s.DB {
		path = "master"
	}

	rows, err := db.Query(sqlStr, binds...)
	elapsed := time.Since(started).Round(time.Microsecond)

	if err != nil {
		logx.Errorf(
			"MySQL-%s-Error: DataSource=%s, Tpl=%s, Path=%s, Fallback=%t, QueryElapsed=%s, sqlStr=%s, Error=%s",
			op, s.conf.Name, tplName, path, fallback, elapsed, sqlStr, err.Error(),
		)

		return nil, err
	}

	logx.Infof(
		"MySQL-%s: Name=%s, Tpl=%s, Path=%s, Fallback=%t, QueryElapsed=%s",
		op, s.conf.Name, tplName, path, fallback, elapsed,
	)

	return rows, nil
}

func fetchGTID(ctx context.Context, q gtidRowQuerier) (string, error) {
	var gtid string
	err := q.QueryRowContext(ctx, `SELECT @@GLOBAL.gtid_executed`).Scan(&gtid)

	return gtid, err
}

// replicaHasGTID 用 GTID_SUBSET(需要的位点, 从库已执行) 判断从库是否已包含这次写入。
func replicaHasGTID(ctx context.Context, db *sql.DB, gtid string) bool {
	if db == nil || strings.TrimSpace(gtid) == "" {
		return false
	}

	var ok int
	err := db.QueryRowContext(ctx, `SELECT IFNULL(GTID_SUBSET(?, @@GLOBAL.gtid_executed), 0)`, gtid).Scan(&ok)

	return err == nil && ok == 1
}

func gtidCtx(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}

	return ctx
}

func decodeSelectRow[T any](client *MySQLClient, rows *sql.Rows, tplName, sqlStr string) (*T, error) {
	if !rows.Next() {
		return nil, nil
	}

	cols, err := rows.Columns()

	if err != nil {
		logx.Errorf("MySQL-SelectRow-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", client.conf.Name, tplName, sqlStr, err.Error())

		return nil, err
	}

	decoder, err := NewRowDecoder[T](cols)

	if err != nil {
		return nil, err
	}

	result, err := decoder.Decode(rows, cols)

	if err != nil {
		return nil, err
	}

	return &result, nil
}

func decodeSelectRows[T any](client *MySQLClient, rows *sql.Rows, tplName, sqlStr string) ([]T, error) {
	cols, err := rows.Columns()

	if err != nil {
		logx.Errorf("MySQL-SelectRows-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", client.conf.Name, tplName, sqlStr, err.Error())

		return nil, err
	}

	decoder, err := NewRowDecoder[T](cols)

	if err != nil {
		logx.Errorf("MySQL-SelectRows-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", client.conf.Name, tplName, sqlStr, err.Error())

		return nil, err
	}

	results := make([]T, 0)

	for rows.Next() {
		v, err := decoder.Decode(rows, cols)

		if err != nil {
			logx.Errorf("MySQL-SelectRows-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", client.conf.Name, tplName, sqlStr, err.Error())

			return nil, err
		}

		results = append(results, v)
	}

	return results, nil
}
