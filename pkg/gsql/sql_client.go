package gsql

import (
	"bytes"
	"context"
	"database/sql"
	"text/template"

	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/utils"
)

type replicaNode struct {
	*sql.DB
	conf conf.MySQLReplicaConf
}

type MySQLClient struct {
	*sql.DB
	//render *pongo2.TemplateSet
	render   *template.Template
	conf     *conf.MySQLConf
	replicas []*replicaNode
}

// RenderSQL 1️⃣ 渲染 SQL + 获取绑定值。
// 只在 params 的浅拷贝上写入 CTX，调用方的 map 不会被改，也可被多个 goroutine 只读共享。
func (s *MySQLClient) RenderSQL(tplName string, params map[string]any) (string, []any, error) {
	bindCtx := NewSqlBindContext()
	execParams := cloneSQLParams(params)
	execParams["CTX"] = bindCtx

	var buf bytes.Buffer
	err := s.render.ExecuteTemplate(&buf, tplName, execParams)

	if err != nil {
		logx.Errorf("RenderSQL: DataSource=%s, tplName=%s, Error=%s", s.conf.Name, tplName, err.Error())

		return "", nil, err
	}

	// 取出绑定值
	binds := bindCtx.TakeBinds()

	var out = buf.String()

	var sqlStatement = trimEndSymbol(utils.NormalizeSpace(DebugSQLWithBinds(out, binds)))

	logx.Debugf("sqlStatement: DataSource=%s, tplName=%s, sql=%s", s.conf.Name, tplName, sqlStatement)

	return trimEndSymbol(out), binds, nil
}

func (s *MySQLClient) Version() (string, error) {
	var version string
	err2 := s.QueryRow("SELECT VERSION()").Scan(&version)

	return version, err2
}

func cloneSQLParams(params map[string]any) map[string]any {
	out := make(map[string]any, len(params)+1)

	for k, v := range params {
		out[k] = v
	}

	return out
}

func BeginTx(ctx context.Context, dbname string) (*sql.Tx, error) {
	_client, err := clientOf(dbname)

	if err != nil {
		return nil, err
	}

	// const (
	//     LevelDefault          IsolationLevel = 0  // 数据库默认隔离级别
	//     LevelReadUncommitted  IsolationLevel = 1  // 读未提交
	//     LevelReadCommitted    IsolationLevel = 2  // 读已提交（常用）
	//     LevelRepeatableRead   IsolationLevel = 3  // 可重复读（MySQL默认）
	//     LevelSerializable     IsolationLevel = 4  // 串行化（最高级别）
	// )

	return _client.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelReadCommitted,
		ReadOnly:  false,
	})
}

// tx, err := gsql.BeginTx(ctx, dbName)
func Insert(ctx context.Context, tx *sql.Tx, dbname string, tplName string, params map[string]any) (int64, error) {
	_client, err := clientOf(dbname)

	if err != nil {
		return -1, err
	}

	sqlStr, binds, err := _client.RenderSQL(tplName, params)

	if err != nil {
		return 0, err
	}

	// prepare the statement
	stmt, err := func(_tx *sql.Tx) (*sql.Stmt, error) {
		if _tx != nil {
			return _tx.PrepareContext(ctx, sqlStr)
		}

		return _client.Prepare(sqlStr)
	}(tx)

	if err != nil {
		logx.Errorf("MySQL-Insert-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

		return -1, err
	}

	defer stmt.Close()

	// format all args at once
	result, err := stmt.ExecContext(ctx, binds...)

	if err != nil {
		logx.Errorf("MySQL-Insert-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

		return -1, err
	}

	return result.LastInsertId()
}

func Update(ctx context.Context, dbname string, tplName string, params map[string]any) (int64, error) {
	_client, err := clientOf(dbname)

	if err != nil {
		return 0, err
	}

	sqlStr, binds, err := _client.RenderSQL(tplName, params)

	if err != nil {
		logx.Errorf("MySQL-Update-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

		return 0, err
	}

	// prepare the statement
	stmt, err := _client.Prepare(sqlStr)

	if err != nil {
		logx.Errorf("MySQL-Update-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

		return -1, err
	}

	defer stmt.Close()

	// format all args at once
	result, err := stmt.ExecContext(ctx, binds...)

	if err != nil {
		logx.Errorf("MySQL-Update-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

		return -1, err
	}

	return result.RowsAffected()
}

// tx, err := gsql.BeginTx(ctx, dbName)
func UpdateWithTx(ctx context.Context, tx *sql.Tx, dbname string, tplName string, params map[string]any) (int64, error) {
	_client, err := clientOf(dbname)

	if err != nil {
		return 0, err
	}

	sqlStr, binds, err := _client.RenderSQL(tplName, params)

	if err != nil {
		logx.Errorf("MySQL-Update-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

		return 0, err
	}

	// prepare the statement
	stmt, err := func(_tx *sql.Tx) (*sql.Stmt, error) {
		if _tx != nil {
			return _tx.PrepareContext(ctx, sqlStr)
		}

		return _client.Prepare(sqlStr)
	}(tx)

	if err != nil {
		logx.Errorf("MySQL-Update-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

		return -1, err
	}

	defer stmt.Close()

	// format all args at once
	result, err := stmt.ExecContext(ctx, binds...)

	if err != nil {
		logx.Errorf("MySQL-Update-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

		return -1, err
	}

	return result.RowsAffected()
}

func Delete(ctx context.Context, dbname string, tplName string, params map[string]any) (int64, error) {
	return DeleteWithTx(ctx, nil, dbname, tplName, params)
}

func DeleteWithTx(ctx context.Context, tx *sql.Tx, dbname string, tplName string, params map[string]any) (int64, error) {
	_client, err := clientOf(dbname)

	if err != nil {
		return -1, err
	}

	sqlStr, binds, err := _client.RenderSQL(tplName, params)

	if err != nil {
		return 0, err
	}

	// prepare the statement
	stmt, err := func(_tx *sql.Tx) (*sql.Stmt, error) {
		if _tx != nil {
			return _tx.PrepareContext(ctx, sqlStr)
		}

		return _client.Prepare(sqlStr)
	}(tx)

	if err != nil {
		logx.Errorf("MySQL-Delete-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

		return -1, err
	}

	defer stmt.Close()

	// format all args at once
	result, err := stmt.ExecContext(ctx, binds...)

	if err != nil {
		logx.Errorf("MySQL-Delete-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

		return -1, err
	}

	return result.RowsAffected()
}

func SelectRow[T any](dbname string, tplName string, params map[string]any) (*T, error) {
	_client, err := clientOf(dbname)

	if err != nil {
		return nil, err
	}

	// 1️⃣ 渲染 SQL + 获取绑定值
	sqlStr, binds, err := _client.RenderSQL(tplName, params)

	if err != nil {
		return nil, err
	}

	// 4️⃣ 获取列名
	rows, err := _client.Query(sqlStr, binds...)

	if err != nil {
		logx.Errorf("MySQL-SelectRow-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

		return nil, err
	}

	defer rows.Close()

	if !rows.Next() {
		return nil, nil
	}

	cols, err := rows.Columns()

	if err != nil {
		logx.Errorf("MySQL-SelectRow-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

		return nil, err
	}

	decoder, err := NewRowDecoder[T](cols)

	if err != nil {
		return nil, err
	}

	// 创建 T 实例
	result, err := decoder.Decode(rows, cols)

	if err != nil {
		return nil, err
	}

	return &result, nil
}

func SelectRows[T any](dbname string, tplName string, params map[string]any) ([]T, error) {
	_client, err := clientOf(dbname)

	if err != nil {
		return nil, err
	}

	// 1️⃣ 渲染 SQL + 获取绑定值
	sqlStr, binds, err := _client.RenderSQL(tplName, params)

	if err != nil {
		logx.Errorf("MySQL-SelectRows-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

		return nil, err
	}

	// 2️⃣ 执行查询
	rows, err := _client.Query(sqlStr, binds...)

	if err != nil {
		logx.Errorf("MySQL-SelectRows-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

		return nil, err
	}

	defer rows.Close()

	// 3️⃣ 获取列名
	cols, err := rows.Columns()

	if err != nil {
		logx.Errorf("MySQL-SelectRows-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

		return nil, err
	}

	decoder, err := NewRowDecoder[T](cols)

	if err != nil {
		logx.Errorf("MySQL-SelectRows-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

		return nil, err
	}

	var results = make([]T, 0)

	for rows.Next() {
		v, err := decoder.Decode(rows, cols)

		if err != nil {
			logx.Errorf("MySQL-SelectRows-Error: DataSource=%s, tplName=%s, sqlStr=%s, Error=%s", _client.conf.Name, tplName, sqlStr, err.Error())

			return nil, err
		}

		results = append(results, v)
	}

	return results, nil
}
