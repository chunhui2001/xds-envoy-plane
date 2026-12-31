package nodereg

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/peer"

	"xds-envoy-plane/core"
)

func TestFromJSON_RoundTrip(t *testing.T) {
	raw := `{"plane_id":"plane-a","tenant_id":"tenant-0","node_id":"tenant-0::node-1","build_version":"1.40.2","listeners_inside":"admin://envoy-1.40.2:9901","last_seen":1798216800}`
	n, ok := fromJSON(raw)
	if !ok {
		t.Fatal("parse failed")
	}
	if n.PlaneID != "plane-a" || n.NodeID != "tenant-0::node-1" || n.TenantID != "tenant-0" {
		t.Fatalf("got %+v", n)
	}
	if n.AdminListener(n.ListenersInside) != "http://envoy-1.40.2:9901" {
		t.Fatalf("admin = %q", n.AdminListener(n.ListenersInside))
	}
}

func TestFromJSON_Bad(t *testing.T) {
	if _, ok := fromJSON("{"); ok {
		t.Fatal("want reject")
	}
	if _, ok := fromJSON(`{"tenant_id":"tenant-0"}`); ok {
		t.Fatal("want reject missing node_id")
	}
}

func TestMerge_LocalWins(t *testing.T) {
	remote := core.NodeInfo{
		TenantID:  "tenant-0",
		NodeID:    "tenant-0::node-1",
		PlaneID:   "plane-a",
		Connected: true,
		LastSeen:  time.Now(),
	}
	local := core.NodeInfo{
		TenantID:  "tenant-0",
		NodeID:    "tenant-0::node-1",
		PlaneID:   "plane-b",
		Connected: true,
		LastSeen:  time.Now(),
	}

	got := mergeByID([]core.NodeInfo{remote}, []core.NodeInfo{local})
	if len(got) != 1 || got[0].PlaneID != "plane-b" {
		t.Fatalf("connected local should win, got %+v", got)
	}
}

func TestMerge_DisconnectedLocalDoesNotHideRedis(t *testing.T) {
	remote := core.NodeInfo{
		TenantID:  "tenant-0",
		NodeID:    "tenant-0::node-1",
		PlaneID:   "plane-a",
		Connected: true,
		LastSeen:  time.Now(),
	}
	local := core.NodeInfo{
		TenantID:  "tenant-0",
		NodeID:    "tenant-0::node-1",
		PlaneID:   "plane-b",
		Connected: false,
		LastSeen:  time.Now().Add(-time.Minute),
	}

	got := mergeByID([]core.NodeInfo{remote}, []core.NodeInfo{local})
	if len(got) != 1 || !got[0].Connected || got[0].PlaneID != "plane-a" {
		t.Fatalf("redis live should remain, got %+v", got)
	}
}

func TestKey(t *testing.T) {
	if got := Key("tenant-0"); got != "xds:nodes:{tenant-0}" {
		t.Fatalf("Key = %q", got)
	}
}

func TestDropSchemes_RemovesStalePlaneAndGRPC(t *testing.T) {
	inside := "server://envoy-1.40.2:10000, admin://envoy-1.40.2:9901,  plane://xds-envoy-plane-a:8000, grpc://xds-envoy-plane-a:18100"
	got := dropSchemes(inside, "plane", "grpc")
	if strings.Contains(got, "plane://") || strings.Contains(got, "grpc://") || strings.Contains(got, "xds-envoy-plane-a") {
		t.Fatalf("stale leftover: %s", got)
	}
	if !strings.Contains(got, "admin://envoy-1.40.2:9901") {
		t.Fatalf("admin lost: %s", got)
	}

	got = appendURI(got, "plane://xds-envoy-plane-b:8000")
	got = appendURI(got, "grpc://xds-envoy-plane-b:18100")
	if !strings.Contains(got, "plane://xds-envoy-plane-b:8000") {
		t.Fatalf("append: %s", got)
	}
}

func TestAttachPlaneURLs_UsesConnectedLocalIP(t *testing.T) {
	for _, ip := range []string{"192.168.56.10", "192.168.56.11"} {
		n := &core.NodeInfo{
			ConnectedLocalIP: ip,
			ListenersInside:  "server://192.168.56.10:10000, admin://192.168.56.10:9901",
			ListenersOutside: "server://192.168.56.10:10000, admin://192.168.56.10:19901",
		}
		AttachPlaneURLs(n)

		if !strings.Contains(n.ListenersInside, "plane://"+ip+":8000") {
			t.Fatalf("plane inside for %s: %s", ip, n.ListenersInside)
		}
		if !strings.Contains(n.ListenersInside, "grpc://"+ip+":18100") {
			t.Fatalf("grpc inside for %s: %s", ip, n.ListenersInside)
		}
		if strings.Contains(n.ListenersInside, "ubuntu-x2404") {
			t.Fatalf("hostname leaked for %s: %s", ip, n.ListenersInside)
		}
	}
}

func TestConnectedLocalIP_FromPeer(t *testing.T) {
	ctx := peer.NewContext(context.Background(), &peer.Peer{
		Addr:      &net.TCPAddr{IP: net.ParseIP("192.168.56.20"), Port: 40000},
		LocalAddr: &net.TCPAddr{IP: net.ParseIP("192.168.56.10"), Port: 18100},
	})
	if got := ConnectedLocalIP(ctx); got != "192.168.56.10" {
		t.Fatalf("ConnectedLocalIP = %q", got)
	}

	mapped := peer.NewContext(context.Background(), &peer.Peer{
		LocalAddr: &net.TCPAddr{IP: net.ParseIP("::ffff:192.168.56.11"), Port: 18100},
	})
	if got := ConnectedLocalIP(mapped); got != "192.168.56.11" {
		t.Fatalf("mapped ConnectedLocalIP = %q", got)
	}

	loopback := peer.NewContext(context.Background(), &peer.Peer{
		LocalAddr: &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 18100},
	})
	if got := ConnectedLocalIP(loopback); got != "" {
		t.Fatalf("loopback ConnectedLocalIP = %q", got)
	}

	if got := ipFromAddr(mappedAddr("[::ffff:192.168.56.10]:18100")); got != "192.168.56.10" {
		t.Fatalf("bracket mapped = %q", got)
	}
}

type mappedAddr string

func (a mappedAddr) Network() string { return "tcp" }
func (a mappedAddr) String() string  { return string(a) }

func TestAttachPlaneURLs_DropsStaleAndAppends(t *testing.T) {
	t.Setenv("XDS_PUBLIC_PLANE_PORT", "18231")
	t.Setenv("XDS_PUBLIC_GRPC_PORT", "18110")

	n := &core.NodeInfo{
		PlaneID:          "plane-b",
		ListenersInside:  "server://envoy-1.40.2:10000, admin://envoy-1.40.2:9901, plane://xds-envoy-plane-a:8000, grpc://xds-envoy-plane-a:18100",
		ListenersOutside: "server://127.0.0.1:10000, admin://127.0.0.1:19901, plane://127.0.0.1:18230, grpc://127.0.0.1:18100",
	}
	AttachPlaneURLs(n)

	if strings.Contains(n.ListenersInside, "xds-envoy-plane-a") {
		t.Fatalf("stale inside: %s", n.ListenersInside)
	}
	if strings.Contains(n.ListenersOutside, "18230") || strings.Contains(n.ListenersOutside, ":18100") {
		t.Fatalf("stale outside: %s", n.ListenersOutside)
	}
	if !strings.Contains(n.ListenersInside, "admin://envoy-1.40.2:9901") {
		t.Fatalf("admin lost: %s", n.ListenersInside)
	}
	if !strings.Contains(n.ListenersOutside, "plane://127.0.0.1:18231") || !strings.Contains(n.ListenersOutside, "grpc://127.0.0.1:18110") {
		t.Fatalf("outside overlay: %s", n.ListenersOutside)
	}
}

func TestMerge_WithoutRedisKeepsLocal(t *testing.T) {
	local := []core.NodeInfo{{
		TenantID:  "tenant-0",
		NodeID:    "tenant-0::node-1",
		Connected: true,
	}}
	got := Merge(local)
	if len(got) != 1 || got[0].NodeID != "tenant-0::node-1" {
		t.Fatalf("got %+v", got)
	}
}
