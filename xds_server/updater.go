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

func Bootstrap(nodeID string, srv ServerInterface) {
	loadClusters(conf.Conf.Clusters, srv)
	loadListener(conf.Conf.Listeners, srv)

	// 从数据库加载
	if clusters, _ := service.SelectClusters(nodeID, nil); clusters != nil {
		loadClusters(clusters, srv)
	}

	// 从数据库加载
	if routes, _ := service.SelectRoutes(); routes != nil {
		for routeName, route := range routes {
			srv.AddRoute(
				routeName,
				nodeID,
				route...,
			)
		}
	}

	srv.PushSnapshot(nodeID)
}

func loadClusters(clusters []conf.ClusterConf, srv ServerInterface) {
	for _, cls := range clusters {
		endpoints := make([]types.EndpointSpec, 0)

		for _, edpt := range cls.Endpoints {
			endpoints = append(
				endpoints,
				types.EndpointSpec{
					TenantID:  edpt.TenantID,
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

		srv.AddCluster(
			types.ClusterSpec{
				TenantID:     cls.TenantID,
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

func loadListener(listeners []conf.ListenerConf, srv ServerInterface) {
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

		srv.AddRDsListener(
			types.ListenerSpec{
				TenantID: lis.TenantID,
				Name:     lis.ListenerName, RouteName: lis.RouteName, Port: uint32(lis.ListenerPort),
			},
		)

		routes := make([]types.RouteSpec, 0)

		for _, cls := range lis.Clusters {
			endpoints := make([]types.EndpointSpec, 0)

			for _, edpt := range cls.Endpoints {
				endpoints = append(
					endpoints,
					types.EndpointSpec{
						TenantID:  edpt.TenantID,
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

			srv.AddCluster(
				types.ClusterSpec{
					TenantID:     cls.TenantID,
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
					TenantID:      cls.TenantID,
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

		srv.AddRoute(
			lis.RouteName,
			lis.TenantID,
			routes...,
		)
	}
}
