package xds_server

import (
	"context"
	"strings"
	"time"

	etcdv3 "go.etcd.io/etcd/client/v3"

	"xds-envoy/core/types"
	"xds-envoy/pkg/conf"
	"xds-envoy/pkg/logx"
)

var etcdCli *etcdv3.Client

const keyPrefix = "/__envoy_v1"

func init() {
	if conf.Conf == nil {
		return
	}

	var err error

	etcdCli, err = etcdv3.New(etcdv3.Config{
		Endpoints:   strings.Split(conf.Conf.EtcdConf.Server, ","),
		DialTimeout: 5 * time.Second,
	})

	if err != nil {
		panic(err)
	}

	logx.Infof("etcd: server=%s", conf.Conf.EtcdConf.Server)
}

func PublishConfig[T any](tenantName string, key string, payload ...T) {

}

func WatchChange(nodeID string) {
	go func(tenantName string) {
		key := keyPrefix + "/xds/" + tenantName + "/version"

		rch := etcdCli.Watch(context.Background(), key)

		for range rch {
			logx.Infof("publish version changed, rebuilding snapshot")
		}
	}(nodeID)
}

func Bootstrap(nodeID string, x *XdsServer) {
	x.Builder.AddCluster(
		types.ClusterSpec{
			ClusterName:  "access_log_cluster",
			Host:         "127.0.0.1",
			Port:         18100,
			Protocol:     types.ProtoGRPC,
			DiscoverType: "dns",
		},
	)

	x.Builder.AddCluster(
		types.ClusterSpec{
			ClusterName:  "ext-authz-cluster",
			Host:         "127.0.0.1",
			Port:         18100,
			Protocol:     types.ProtoGRPC,
			DiscoverType: "dns",
		},
	)

	x.Builder.AddCluster(
		types.ClusterSpec{
			ClusterName:  "rls-cluster",
			Host:         "127.0.0.1",
			Port:         18100,
			Protocol:     types.ProtoGRPC,
			DiscoverType: "dns",
		},
	)

	x.Builder.AddCluster(
		types.ClusterSpec{
			ClusterName:  "ext-proc-cluster",
			Host:         "127.0.0.1",
			Port:         18100,
			Protocol:     types.ProtoGRPC,
			DiscoverType: "dns",
		},
	)

	x.Builder.AddCluster(
		types.ClusterSpec{
			ClusterName:  "shadow-service",
			Host:         "127.0.0.1",
			Port:         16374,
			Protocol:     types.ProtoHTTP,
			DiscoverType: "dns",
		},
	)

	x.Builder.AddDirectListener(
		types.ListenerSpec{
			Name: "direct_listener", RouteName: "direct_route", Port: 10090,
		},
		map[string]string{
			"/direct1": "Hello from Envoy Direct Response xDS!1",
		},
	)

	x.Builder.AddRDsListener(
		types.ListenerSpec{
			Name: "httporg_listener", RouteName: "httporg_route", Port: 10092,
		},
	)

	x.Builder.AddCluster(
		types.ClusterSpec{
			ClusterName:  "httporg_cluster",
			Host:         "httpbin.org",
			Port:         443,
			Protocol:     types.ProtoHTTPs,
			DiscoverType: "dns",
		},
	)

	x.Builder.AddRoute(
		"httporg_route",
		types.RouteSpec{
			Cluster:  "httporg_cluster",
			Protocol: types.ProtoHTTPs,
			RouteMapping: map[string]string{
				"/get1": "/get",
			},
		},
	)

	x.Builder.PushSnapshot(nodeID)
}
