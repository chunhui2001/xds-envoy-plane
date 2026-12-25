package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"

	"xds-envoy-plane/pkg/gsql"
	"xds-envoy-plane/pkg/utils"
)

func BumpRevision(tenantID, op, name, origin string) (uint64, error) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return 0, fmt.Errorf("BumpRevision: tenantID required")
	}

	id, err := gsql.Insert(context.Background(), nil, dbName, "tenant_revision_bump.txt", gin.H{
		"tenant_id":  tenantID,
		"last_op":    truncate(op, 64),
		"last_name":  truncate(name, 128),
		"origin":     truncate(origin, 64),
		"updated_at": uint64(utils.Now()),
	})
	if err != nil {
		return 0, err
	}

	if id <= 0 {
		return 0, fmt.Errorf("BumpRevision: tenant=%s last insert id=%d", tenantID, id)
	}

	return uint64(id), nil
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if n <= 0 || len(s) <= n {
		return s
	}

	return s[:n]
}
