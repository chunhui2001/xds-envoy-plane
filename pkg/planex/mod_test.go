package planex

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"xds-envoy-plane/pkg/conf"
)

func resetPlanex(t *testing.T) {
	t.Helper()
	prev := conf.Conf
	t.Cleanup(func() {
		conf.Conf = prev
		lookupIP = net.LookupIP
		httpClient = &http.Client{Timeout: time.Second}
	})
	healthyEndpointsMu.Lock()
	healthyEndpointsCache = map[string]cachedEndpoints{}
	healthyEndpointsMu.Unlock()
	lookupIP = net.LookupIP
	httpClient = &http.Client{Timeout: time.Second}
}

func TestHTTPAddrs_EmptyDefaultsLocalhost(t *testing.T) {
	resetPlanex(t)
	conf.Conf = &conf.Config{Server: conf.ServerConf{XdsPlanePort: 8120}}
	got := HTTPAddrs()
	if len(got) != 1 || got[0] != "127.0.0.1:8120" {
		t.Fatalf("HTTPAddrs() = %v, want [127.0.0.1:8120]", got)
	}
	if Addr() != "127.0.0.1:8120" {
		t.Fatalf("Addr() = %q", Addr())
	}
}

func TestHTTPAddrs_CommaSeparated(t *testing.T) {
	resetPlanex(t)
	conf.Conf = &conf.Config{Server: conf.ServerConf{
		XdsPlaneAddr: "xds-envoy-plane-a, xds-envoy-plane-b",
		XdsPlanePort: 8000,
	}}
	got := HTTPAddrs()
	want := []string{"xds-envoy-plane-a:8000", "xds-envoy-plane-b:8000"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("HTTPAddrs() = %v, want %v", got, want)
	}
}

func TestHTTPAddrs_HostPortInList(t *testing.T) {
	resetPlanex(t)
	conf.Conf = &conf.Config{Server: conf.ServerConf{
		XdsPlaneAddr: "127.0.0.1:9001,127.0.0.1:9002",
		XdsPlanePort: 8000,
	}}
	got := HTTPAddrs()
	if len(got) != 2 || got[0] != "127.0.0.1:9001" || got[1] != "127.0.0.1:9002" {
		t.Fatalf("HTTPAddrs() = %v", got)
	}
}

func TestExpandAddr_LookupIPs(t *testing.T) {
	lookupIP = func(host string) ([]net.IP, error) {
		if host != "xds-envoy-plane" {
			t.Fatalf("lookup host = %q", host)
		}
		return []net.IP{net.ParseIP("172.16.197.2"), net.ParseIP("172.16.197.3")}, nil
	}
	t.Cleanup(func() { lookupIP = net.LookupIP })

	got := expandAddr("xds-envoy-plane:8000")
	if len(got) != 2 || got[0] != "172.16.197.2:8000" || got[1] != "172.16.197.3:8000" {
		t.Fatalf("expandAddr = %v", got)
	}
}

func TestFetchHealthyEndpoints_RetriesNextAddr(t *testing.T) {
	resetPlanex(t)

	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/healthy") {
			t.Errorf("path = %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "data": []any{}})
	}))
	t.Cleanup(ok.Close)

	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, "down")
	}))
	deadURL := dead.URL
	dead.Close()

	deadHost := mustHostPort(t, deadURL)
	okHost := mustHostPort(t, ok.URL)

	conf.Conf = &conf.Config{Server: conf.ServerConf{
		XdsPlaneAddr: deadHost + "," + okHost,
		XdsPlanePort: 8000,
	}}

	planeURL, hosts, err := FetchHealthyEndpoints("tenant-0", "flask_cluster")
	if err != nil {
		t.Fatalf("FetchHealthyEndpoints: %v", err)
	}
	if hosts == nil {
		t.Fatal("hosts nil")
	}
	if !strings.Contains(planeURL, okHost) {
		t.Fatalf("planeURL = %s, want host %s", planeURL, okHost)
	}
}

func TestFetchHealthyEndpoints_CacheSkipHTTP(t *testing.T) {
	resetPlanex(t)

	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "data": []any{}})
	}))
	t.Cleanup(srv.Close)

	conf.Conf = &conf.Config{Server: conf.ServerConf{
		XdsPlaneAddr: mustHostPort(t, srv.URL),
		XdsPlanePort: 8000,
	}}

	if _, _, err := FetchHealthyEndpoints("tenant-0", "flask_cluster"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := FetchHealthyEndpoints("tenant-0", "flask_cluster"); err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Fatalf("http hits = %d, want 1 (second cached)", hits)
	}
}

func mustHostPort(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}

	return u.Host
}
