package service

import (
	"context"
	"fmt"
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

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if n <= 0 || len(s) <= n {
		return s
	}

	return s[:n]
}
