package service

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	serverv3 "github.com/envoyproxy/go-control-plane/pkg/server/v3"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/notify"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/gsql"
	"xds-envoy-plane/requester"
)

type nopADS struct{}

func (nopADS) GetServer() serverv3.Server { return nil }
func (nopADS) PushSnapshot(string) error  { return nil }
func (nopADS) ListNodes() []core.NodeInfo { return nil }
func (nopADS) AddRDsListener(string, *conf.ListenerConf, *types.ListenerSpec, map[string][]types.RouteSpec) {
}
func (nopADS) DelRDsListener(string, string) {}
func (nopADS) AddCluster(string, string, *types.ClusterSpec, map[string][]types.RouteSpec, ...types.EndpointSpec) {
}
func (nopADS) DelCluster(string, string) {}
func (nopADS) AddEndpoint(string, string, string, string, ...types.EndpointSpec) {
}
func (nopADS) AddRoute(string, string, ...types.RouteSpec) {}
func (nopADS) DelRoute(string, string)                     {}

type recordingADS struct {
	nopADS
	pushed      []string
	incremental int
}

func (r *recordingADS) PushSnapshot(tenantID string) error {
	r.pushed = append(r.pushed, tenantID)
	return nil
}

func (r *recordingADS) AddRDsListener(string, *conf.ListenerConf, *types.ListenerSpec, map[string][]types.RouteSpec) {
	r.incremental++
}
func (r *recordingADS) DelRDsListener(string, string) { r.incremental++ }
func (r *recordingADS) AddCluster(string, string, *types.ClusterSpec, map[string][]types.RouteSpec, ...types.EndpointSpec) {
	r.incremental++
}
func (r *recordingADS) DelCluster(string, string) { r.incremental++ }
func (r *recordingADS) AddEndpoint(string, string, string, string, ...types.EndpointSpec) {
	r.incremental++
}
func (r *recordingADS) AddRoute(string, string, ...types.RouteSpec) { r.incremental++ }
func (r *recordingADS) DelRoute(string, string)                     { r.incremental++ }

func TestPushAddRoute_BumpsRevision(t *testing.T) {
	setupRevisionDB(t)

	tenant := "tenant-0"
	before := currentRevision(t, tenant)
	routeName := fmt.Sprintf("i3_probe_%d", time.Now().UnixNano())
	ads := &recordingADS{}
	var published []notify.Event
	t.Cleanup(func() {
		notify.PublishFn = nil
		if client := gsql.Client(dbName); client != nil && client.DB != nil {
			_, _ = client.DB.Exec(
				"DELETE FROM t_routes WHERE f_tenant_id = ? AND f_route_name = ?",
				tenant, routeName,
			)
		}
	})
	notify.PublishFn = func(ev notify.Event) bool {
		published = append(published, ev)
		return true
	}

	_, rev, err := PushAddRoute(ads, tenant, "", mustRouteReq(t, routeName, "flask_cluster", "/i3-plane-rev-probe"))
	if err != nil {
		t.Fatalf("PushAddRoute: %v", err)
	}
	if rev != before+1 {
		t.Fatalf("revision = %d, want %d", rev, before+1)
	}
	if got := currentRevision(t, tenant); got != rev {
		t.Fatalf("db revision = %d, want %d", got, rev)
	}
	if len(published) != 1 || published[0].TenantID != tenant || published[0].Revision != rev || published[0].Op != "route.upsert" {
		t.Fatalf("notify publish = %+v", published)
	}
	if len(ads.pushed) != 0 {
		t.Fatalf("write path PushSnapshot = %v, want none (consume path)", ads.pushed)
	}
	if ads.incremental != 0 {
		t.Fatalf("incremental xDS calls = %d, want 0", ads.incremental)
	}

	delRev, err := PushDelRoute(ads, tenant, routeName)
	if err != nil {
		t.Fatalf("PushDelRoute: %v", err)
	}
	if delRev != rev+1 {
		t.Fatalf("delete revision = %d, want %d", delRev, rev+1)
	}
	if len(published) != 2 || published[1].Op != "route.delete" || published[1].Revision != delRev {
		t.Fatalf("notify publish after delete = %+v", published)
	}
	if len(ads.pushed) != 0 {
		t.Fatalf("write path PushSnapshot after delete = %v, want none", ads.pushed)
	}
	if ads.incremental != 0 {
		t.Fatalf("incremental xDS calls after delete = %d, want 0", ads.incremental)
	}
}

func TestPushAddRoute_NotifyFailFallsBackToPush(t *testing.T) {
	setupRevisionDB(t)

	tenant := "tenant-0"
	routeName := fmt.Sprintf("i5_fallback_%d", time.Now().UnixNano())
	ads := &recordingADS{}
	t.Cleanup(func() {
		notify.PublishFn = nil
		if client := gsql.Client(dbName); client != nil && client.DB != nil {
			_, _ = client.DB.Exec(
				"DELETE FROM t_routes WHERE f_tenant_id = ? AND f_route_name = ?",
				tenant, routeName,
			)
		}
	})
	notify.PublishFn = func(notify.Event) bool { return false }

	_, _, err := PushAddRoute(ads, tenant, "", mustRouteReq(t, routeName, "flask_cluster", "/i5-fallback"))
	if err != nil {
		t.Fatalf("PushAddRoute: %v", err)
	}
	if len(ads.pushed) != 1 || ads.pushed[0] != tenant {
		t.Fatalf("fallback PushSnapshot = %v, want [%s]", ads.pushed, tenant)
	}

	if _, err := PushDelRoute(ads, tenant, routeName); err != nil {
		t.Fatalf("PushDelRoute: %v", err)
	}
}

func TestPushAddRoute_DBFailureDoesNotBump(t *testing.T) {
	setupRevisionDB(t)

	tenant := "tenant-0"
	before := currentRevision(t, tenant)
	ads := &recordingADS{}
	var published int
	t.Cleanup(func() { notify.PublishFn = nil })
	notify.PublishFn = func(notify.Event) bool {
		published++
		return true
	}

	_, rev, err := PushAddRoute(ads, tenant, "", mustRouteReq(t, "i3_bad_probe", "no-such-cluster-i3", "/i3-bad"))
	if err == nil {
		t.Fatal("expected error for missing cluster")
	}
	if rev != 0 {
		t.Fatalf("failed write returned revision %d", rev)
	}
	if got := currentRevision(t, tenant); got != before {
		t.Fatalf("revision changed on failed write: before=%d after=%d", before, got)
	}
	if len(ads.pushed) != 0 {
		t.Fatalf("PushSnapshot on failed write = %v, want none", ads.pushed)
	}
	if ads.incremental != 0 {
		t.Fatalf("incremental xDS on failed write = %d, want 0", ads.incremental)
	}
	if published != 0 {
		t.Fatalf("notify publish on failed write = %d, want 0", published)
	}
}

func mustRouteReq(t *testing.T, routeName, cluster, prefix string) requester.AddRouteRequest {
	t.Helper()

	raw := fmt.Sprintf(
		`{"route_name":%q,"route_configs":[{"cluster_name":%q,"cluster_weight":1,"match_prefix":%q,"rewrite_to":"/"}]}`,
		routeName, cluster, prefix,
	)

	var req requester.AddRouteRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatal(err)
	}

	return req
}

func currentRevision(t *testing.T, tenantID string) uint64 {
	t.Helper()

	client := gsql.Client(dbName)
	if client == nil || client.DB == nil {
		t.Fatal("mysql client missing")
	}

	var rev uint64
	err := client.DB.QueryRow(
		"SELECT f_revision FROM t_tenant_revision WHERE f_tenant_id = ?", tenantID,
	).Scan(&rev)
	if err != nil {
		return 0
	}

	return rev
}
