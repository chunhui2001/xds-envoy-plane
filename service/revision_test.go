package service

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/gsql"
)

var revisionDBOnce sync.Once

func setupRevisionDB(t *testing.T) {
	t.Helper()

	root := findRepoRoot(t)
	t.Setenv("WORK_ROOT", root)
	if err := os.Chdir(root); err != nil {
		t.Fatalf("chdir %s: %v", root, err)
	}

	revisionDBOnce.Do(func() {
		if conf.Conf == nil {
			conf.Init(filepath.Join(root, "config", "bootstrap-plane.yaml"))
		}
		gsql.SetupDataSource()
	})

	if gsql.Client(dbName) == nil {
		t.Skip("skip: mysql datasource xds_envoy_db not initialized")
	}
}

func findRepoRoot(t *testing.T) string {
	t.Helper()

	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func TestBumpRevision_InsertThenIncrement(t *testing.T) {
	setupRevisionDB(t)

	tenant := fmt.Sprintf("i2-bump-%d", time.Now().UnixNano())
	cleanupTenantRevision(t, tenant)
	t.Cleanup(func() { cleanupTenantRevision(t, tenant) })

	first, err := BumpRevision(tenant, "route.upsert", "demo-route", "plane-a")
	if err != nil {
		t.Fatalf("first BumpRevision: %v", err)
	}
	if first != 1 {
		t.Fatalf("first revision = %d, want 1 (insert)", first)
	}

	second, err := BumpRevision(tenant, "route.delete", "demo-route", "plane-a")
	if err != nil {
		t.Fatalf("second BumpRevision: %v", err)
	}
	if second != first+1 {
		t.Fatalf("second revision = %d, want %d", second, first+1)
	}

	if n := countRevisionLogs(t, tenant); n != 2 {
		t.Fatalf("log rows = %d, want 2", n)
	}
	op, name, rev := lastRevisionLog(t, tenant)
	if rev != second || op != "route.delete" || name != "demo-route" {
		t.Fatalf("last log = op=%s name=%s rev=%d, want route.delete demo-route %d", op, name, rev, second)
	}
}

func TestBumpRevision_TenantsIsolated(t *testing.T) {
	setupRevisionDB(t)

	ns := time.Now().UnixNano()
	a := fmt.Sprintf("i2-iso-a-%d", ns)
	b := fmt.Sprintf("i2-iso-b-%d", ns)
	cleanupTenantRevision(t, a, b)
	t.Cleanup(func() { cleanupTenantRevision(t, a, b) })

	if _, err := BumpRevision(a, "cluster.upsert", "c1", "plane-a"); err != nil {
		t.Fatal(err)
	}
	ra, err := BumpRevision(a, "cluster.upsert", "c1", "plane-a")
	if err != nil {
		t.Fatal(err)
	}
	rb, err := BumpRevision(b, "cluster.upsert", "c2", "plane-b")
	if err != nil {
		t.Fatal(err)
	}

	if ra != 2 {
		t.Fatalf("tenant a revision = %d, want 2", ra)
	}
	if rb != 1 {
		t.Fatalf("tenant b revision = %d, want 1", rb)
	}
}

func TestBumpRevision_EmptyTenant(t *testing.T) {
	if _, err := BumpRevision("  ", "op", "n", "o"); err == nil {
		t.Fatal("empty tenantID should error")
	}
}

func TestMergeExpectedRevision(t *testing.T) {
	body := uint64(7)

	got, err := MergeExpectedRevision("", nil)
	if err != nil || got != nil {
		t.Fatalf("empty = %v %v, want nil", got, err)
	}

	got, err = MergeExpectedRevision("7", nil)
	if err != nil || got == nil || *got != 7 {
		t.Fatalf("If-Match 7 = %v %v", got, err)
	}

	got, err = MergeExpectedRevision(`"7"`, nil)
	if err != nil || got == nil || *got != 7 {
		t.Fatalf("quoted If-Match = %v %v", got, err)
	}

	got, err = MergeExpectedRevision("", &body)
	if err != nil || got == nil || *got != 7 {
		t.Fatalf("body = %v %v", got, err)
	}

	got, err = MergeExpectedRevision("7", &body)
	if err != nil || got == nil || *got != 7 {
		t.Fatalf("matching both = %v %v", got, err)
	}

	if _, err := MergeExpectedRevision("8", &body); err == nil || StatusCode(err) != 413 {
		t.Fatalf("mismatch want 413, err=%v", err)
	}

	if _, err := MergeExpectedRevision("nope", nil); err == nil || StatusCode(err) != 413 {
		t.Fatalf("bad If-Match want 413, err=%v", err)
	}

	got, err = MergeExpectedRevision("*", nil)
	if err != nil || got != nil {
		t.Fatalf("* = %v %v, want nil", got, err)
	}
}

func TestBumpRevision_AcceptanceSteps(t *testing.T) {
	setupRevisionDB(t)

	const tenant0 = "tenant-0"
	const other = "tenant-other"
	cleanupTenantRevision(t, tenant0, other)
	t.Cleanup(func() { cleanupTenantRevision(t, tenant0, other) })

	first, err := BumpRevision(tenant0, "route.upsert", "demo-route", "plane-a")
	if err != nil {
		t.Fatal(err)
	}
	second, err := BumpRevision(tenant0, "route.upsert", "demo-route", "plane-a")
	if err != nil {
		t.Fatal(err)
	}
	if first != 1 || second != 2 {
		t.Fatalf("tenant-0 revisions = %d, %d; want 1 then 2", first, second)
	}
	if got := selectRevision(t, tenant0); got != 2 {
		t.Fatalf("SELECT tenant-0 = %d, want 2", got)
	}

	if _, err := BumpRevision(other, "route.upsert", "x", "plane-b"); err != nil {
		t.Fatal(err)
	}
	if got := selectRevision(t, tenant0); got != 2 {
		t.Fatalf("tenant-0 changed after bumping other: %d", got)
	}
	if got := selectRevision(t, other); got != 1 {
		t.Fatalf("tenant-other = %d, want 1", got)
	}
}

func selectRevision(t *testing.T, tenantID string) uint64 {
	t.Helper()

	var rev uint64
	if err := gsql.Client(dbName).DB.QueryRow(
		"SELECT f_revision FROM t_tenant_revision WHERE f_tenant_id = ?", tenantID,
	).Scan(&rev); err != nil {
		t.Fatalf("SELECT f_revision %s: %v", tenantID, err)
	}

	return rev
}

func countRevisionLogs(t *testing.T, tenantID string) int {
	t.Helper()

	var n int
	if err := gsql.Client(dbName).DB.QueryRow(
		"SELECT COUNT(*) FROM t_tenant_revision_log WHERE f_tenant_id = ?", tenantID,
	).Scan(&n); err != nil {
		t.Fatalf("COUNT log %s: %v", tenantID, err)
	}

	return n
}

func lastRevisionLog(t *testing.T, tenantID string) (op, name string, rev uint64) {
	t.Helper()

	if err := gsql.Client(dbName).DB.QueryRow(
		"SELECT f_op, f_name, f_revision FROM t_tenant_revision_log WHERE f_tenant_id = ? ORDER BY f_revision DESC LIMIT 1",
		tenantID,
	).Scan(&op, &name, &rev); err != nil {
		t.Fatalf("last log %s: %v", tenantID, err)
	}

	return op, name, rev
}

func cleanupTenantRevision(t *testing.T, tenants ...string) {
	t.Helper()

	client := gsql.Client(dbName)
	if client == nil || client.DB == nil {
		return
	}

	for _, tenant := range tenants {
		if _, err := client.DB.Exec("DELETE FROM t_tenant_revision_log WHERE f_tenant_id = ?", tenant); err != nil {
			t.Logf("cleanup log %s: %v", tenant, err)
		}
		if _, err := client.DB.Exec("DELETE FROM t_tenant_revision WHERE f_tenant_id = ?", tenant); err != nil {
			t.Logf("cleanup %s: %v", tenant, err)
		}
	}
}
