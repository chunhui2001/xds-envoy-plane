package service

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"xds-envoy-plane/core/notify"
	"xds-envoy-plane/pkg/gsql"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/utils"
)

func ListTenantRevisions() []notify.TenantRev {
	var rows []notify.TenantRev
	var err error
	gsql.DoMaster(func() {
		rows, err = gsql.SelectRows[notify.TenantRev](dbName, "tenant_revision_select_all.txt", gin.H{})
	})
	if err != nil {
		logx.Errorf("ListTenantRevisions: %v", err)

		return nil
	}

	return rows
}

func CurrentRevision(tenantID string) uint64 {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return 0
	}

	var rows []notify.TenantRev
	var err error
	gsql.DoMaster(func() {
		rows, err = gsql.SelectRows[notify.TenantRev](
			dbName,
			"tenant_revision_select_by_tenant.txt",
			gin.H{"tenant_id": tenantID},
		)
	})
	if err != nil {
		logx.Errorf("CurrentRevision: tenant=%s: %v", tenantID, err)

		return 0
	}
	if len(rows) == 0 {
		return 0
	}

	return rows[0].Revision
}

func BumpRevision(tenantID, op, name, origin string) (uint64, error) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return 0, fmt.Errorf("BumpRevision: tenantID required")
	}

	ctx := context.Background()
	params := gin.H{
		"tenant_id":  tenantID,
		"last_op":    truncate(op, 64),
		"last_name":  truncate(name, 128),
		"origin":     truncate(origin, 64),
		"updated_at": uint64(utils.Now()),
	}

	tx, err := gsql.BeginTx(ctx, dbName)
	if err != nil {
		return 0, err
	}

	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	id, err := gsql.Insert(ctx, tx, dbName, "tenant_revision_bump.txt", params)
	if err != nil {
		return 0, err
	}
	if id <= 0 {
		return 0, fmt.Errorf("BumpRevision: tenant=%s last insert id=%d", tenantID, id)
	}

	params["revision"] = uint64(id)
	if _, err := gsql.Insert(ctx, tx, dbName, "tenant_revision_log_add.txt", params); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	committed = true

	return uint64(id), nil
}

func MergeExpectedRevision(ifMatch string, body *uint64) (*uint64, error) {
	header, err := parseIfMatch(ifMatch)
	if err != nil {
		return nil, statusErr(413, "invalid If-Match: %s", ifMatch)
	}
	if header == nil {
		return body, nil
	}
	if body == nil {
		return header, nil
	}
	if *header != *body {
		return nil, statusErr(413, "If-Match %d != base_revision %d", *header, *body)
	}

	return header, nil
}

func parseIfMatch(s string) (*uint64, error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "*" {
		return nil, nil
	}
	s = strings.Trim(s, `"'`)
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return nil, err
	}

	return &n, nil
}

func revisionLockName(tenantID string) string {
	return "xds-rev:" + tenantID
}

// withExpectedRevision 在带 base_revision 时用 MySQL GET_LOCK 串行化该租户写入，
// 使并发相同 base 只有一方能 bump；冲突在写资源之前返回 409，不发 Stream。
func withExpectedRevision(tenantID string, expected *uint64, write func() error) error {
	if expected == nil {
		return write()
	}

	client := gsql.Client(dbName)
	if client == nil || client.DB == nil {
		return fmt.Errorf("mysql client missing")
	}

	ctx := context.Background()
	conn, err := client.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	lock := revisionLockName(tenantID)
	var got sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, 8)", lock).Scan(&got); err != nil {
		return err
	}
	if !got.Valid || got.Int64 != 1 {
		return statusErr(503, "revision lock timeout tenant=%s", tenantID)
	}
	defer func() {
		_, _ = conn.ExecContext(ctx, "SELECT RELEASE_LOCK(?)", lock)
	}()

	cur := CurrentRevision(tenantID)
	if cur != *expected {
		return statusErr(409, "revision conflict: base=%d current=%d", *expected, cur)
	}

	return write()
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if n <= 0 || len(s) <= n {
		return s
	}

	return s[:n]
}
