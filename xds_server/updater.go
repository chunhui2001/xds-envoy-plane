package xds_server

import (
	"context"
	"strings"
	"time"

	etcdv3 "go.etcd.io/etcd/client/v3"

	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/service"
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
	loadClusters(conf.Conf.Clusters, x)
	loadListener(conf.Conf.Listeners, x)

	// 从数据库加载
	if clusters, _ := service.SelectClusters(); clusters != nil {
		loadClusters(clusters, x)
	}

	// 从数据库加载
	if routes, _ := service.SelectRoutes(); routes != nil {
		for lisName, route := range routes {
			x.Builder.AddRoute(
				lisName,
				route...,
			)
		}
	}

	x.Builder.PushSnapshot(nodeID)
}

func loadClusters(clusters []conf.ClusterConf, x *XdsServer) {
	for _, cls := range clusters {
		endpoints := make([]types.EndpointSpec, 0)

		for _, edpt := range cls.Endpoints {
			endpoints = append(
				endpoints,
				types.EndpointSpec{
					Address:   edpt.Host,
					PortValue: uint32(edpt.Port),
					LbRole:    edpt.LbRole,
					Weight:    uint32(edpt.Weight),
				},
			)
		}

		var healthCheck *types.HealthCheckSpec

		if cls.HealthCheck != nil {
			healthCheck = &types.HealthCheckSpec{
				URi:    cls.HealthCheck.Path,
				Enable: cls.HealthCheck.Enable,
				Log:    "/tmp/logs/health.log",
			}
		}

		x.Builder.AddCluster(
			types.ClusterSpec{
				ClusterName:  cls.ClusterName,
				ServiceName:  cls.ServiceName,
				Host:         cls.HostName,
				Port:         uint32(cls.Port),
				DiscoverType: cls.DiscoverType,
				Protocol:     types.Protocol(cls.Protocol),
				SNI:          cls.HostWriteLiteral,
				HealthCheck:  healthCheck,
			},
			endpoints...,
		)
	}
}

func loadListener(listeners []conf.ListenerConf, x *XdsServer) {
	// x.Builder.AddDirectListener(
	// 	types.ListenerSpec{
	// 		Name: "direct_listener", RouteName: "direct_route", Port: 10090,
	// 	},
	// 	map[string]string{
	// 		"/direct1": "Hello from Envoy Direct Response xDS!1",
	// 	},
	// )

	for _, lis := range listeners {
		if !lis.Enable {
			continue
		}

		x.Builder.AddRDsListener(
			types.ListenerSpec{
				Name: lis.ListenerName, RouteName: lis.RouteName, Port: uint32(lis.ListenerPort),
			},
		)

		routes := make([]types.RouteSpec, 0)

		for _, cls := range lis.Clusters {
			endpoints := make([]types.EndpointSpec, 0)

			for _, edpt := range cls.Endpoints {
				endpoints = append(
					endpoints,
					types.EndpointSpec{
						Address:   edpt.Host,
						PortValue: uint32(edpt.Port),
						Weight:    uint32(edpt.Weight),
					},
				)
			}

			var healthCheck *types.HealthCheckSpec = nil

			if cls.HealthCheck != nil {
				healthCheck = &types.HealthCheckSpec{
					URi:    cls.HealthCheck.Path,
					Log:    "/tmp/logs/health.log",
					Enable: cls.HealthCheck.Enable,
				}
			}

			x.Builder.AddCluster(
				types.ClusterSpec{
					ClusterName:  cls.ClusterName,
					ServiceName:  cls.ServiceName,
					DiscoverType: cls.DiscoverType,
					Protocol:     types.Protocol(cls.Protocol),
					SNI:          cls.HostWriteLiteral,
					Host:         cls.HostName,
					Port:         uint32(cls.Port),
					HealthCheck:  healthCheck,
				},
				endpoints...,
			)

			mapping := make(map[string]string, 0)

			for _, route := range cls.Routers {
				mapping[route.Prefix] = route.PrefixRewrite
			}

			routes = append(
				routes,
				types.RouteSpec{
					Cluster:       cls.ClusterName,
					ServiceName:   cls.ServiceName,
					Protocol:      types.Protocol(cls.Protocol),
					HostRewrite:   cls.HostWriteLiteral,
					RetryPolicy:   cls.RetryPolicy,
					MirrorCluster: cls.MirrorCluster,
					MirrorPercent: float64(cls.MirrorPercent),
					RouteMapping:  mapping,
				},
			)
		}

		x.Builder.AddRoute(
			lis.RouteName,
			routes...,
		)
	}
}
