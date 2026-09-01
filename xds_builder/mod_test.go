package xds_builder

import (
	"testing"

	routepb "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"

	"xds-envoy-plane/core/resource"
	"xds-envoy-plane/pkg/conf"
)

func TestRouteHasEntries(t *testing.T) {
	if routeHasEntries(nil) {
		t.Fatal("nil should be empty")
	}

	if routeHasEntries(&routepb.RouteConfiguration{
		VirtualHosts: []*routepb.VirtualHost{{Name: "vh"}},
	}) {
		t.Fatal("vhost with no routes should be empty")
	}

	if !routeHasEntries(&routepb.RouteConfiguration{
		VirtualHosts: []*routepb.VirtualHost{{
			Routes: []*routepb.Route{{Name: "r"}},
		}},
	}) {
		t.Fatal("vhost with routes should count")
	}
}

func TestEnsureListenerDefaultRoutes(t *testing.T) {
	res := resource.NewResources("t1")
	ensureListenerDefaultRoutes([]conf.ListenerConf{
		{Enable: true, RouteName: "keesh_testnet_route"},
		{Enable: true, RouteName: ""},
		{Enable: false, RouteName: "disabled"},
	}, res)

	if !routeHasEntries(res.Routes["keesh_testnet_route"]) {
		t.Fatal("missing listener route should get NewRoute0")
	}

	if _, ok := res.Routes["disabled"]; ok {
		t.Fatal("disabled listener should not get a route")
	}

	existing := &routepb.RouteConfiguration{
		Name: "kept",
		VirtualHosts: []*routepb.VirtualHost{{
			Routes: []*routepb.Route{{Name: "biz"}},
		}},
	}
	res.Routes["kept"] = existing
	ensureListenerDefaultRoutes([]conf.ListenerConf{
		{Enable: true, RouteName: "kept"},
	}, res)

	if res.Routes["kept"] != existing {
		t.Fatal("non-empty route must not be replaced")
	}
}
