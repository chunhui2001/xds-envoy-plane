package xds_server

import (
	"context"
	"strings"
	"time"

	etcdv3 "go.etcd.io/etcd/client/v3"

	"xds-envoy/core/snapshot"
	"xds-envoy/core/types"
	"xds-envoy/pkg/conf"
	"xds-envoy/pkg/logx"
)

var etcdCli *etcdv3.Client

const tenant0Name = "tenant-0"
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

func WatchChange() {
	go func(tenantName string) {
		Bootstrap(tenantName)

		key := keyPrefix + "/xds/" + tenantName + "/version"

		rch := etcdCli.Watch(context.Background(), key)

		for range rch {
			logx.Infof("publish version changed, rebuilding snapshot")
		}
	}(tenant0Name)
}

func Bootstrap(nodeID string) {
	builder := snapshot.NewSnapshotBuilder(xds.Cache)

	builder.AddDirectListener(
		types.ListenerSpec{
			Name: "direct_listener", RouteName: "direct_route", Port: 10090,
		},
		map[string]string{
			"/direct1": "Hello from Envoy Direct Response xDS!1",
		},
	)

	builder.AddADsListener(
		types.ListenerSpec{
			Name: "httporg_listener", RouteName: "httporg_route", Port: 10092,
		},
	)

	builder.AddCluster(
		types.ClusterSpec{
			ClusterName:  "httporg_cluster",
			Host:         "httpbin.org",
			Port:         443,
			Protocol:     types.ProtoHTTPs,
			DiscoverType: "dns",
		},
	)

	builder.AddRoute(
		types.RouteSpec{
			Name:     "httporg_route",
			Cluster:  "httporg_cluster",
			Protocol: types.ProtoHTTPs,
			RouteMapping: map[string]string{
				"/get1": "/get",
				"/get2": "/get",
				"/get3": "/get",
				"/get4": "/get4",
				"/get5": "/get",
			},
		},
	)

	builder.PushSnapshot(nodeID)
}
