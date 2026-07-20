package xds_builder

import (
	"strings"

	clusterpb "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	endpointpb "github.com/envoyproxy/go-control-plane/envoy/config/endpoint/v3"
	listenerpb "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	routepb "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"

	"xds-envoy-plane/core/cluster"
	"xds-envoy-plane/core/endpoint"
	"xds-envoy-plane/core/listener"
	"xds-envoy-plane/core/resource"
	"xds-envoy-plane/core/route"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/service"
)

// LDS
// CDS
// EDS
// RDS
// SDS
// ECDS
// VHDS
// RTDS
func ReBuild(tenantID string) *resource.Resources {
	return buildFromConf(tenantID).Merge(buildFromDB(tenantID))
}

func buildFromDB(tenantID string) *resource.Resources {
	_resources := resource.NewResources(tenantID)

	// 从数据库加载 listeners
	if listeners, _ := service.SelectListeners(tenantID, nil); listeners != nil {
		_resources = _resources.Merge(getListener(tenantID, listeners))
	}

	// 从数据库加载 clusters
	if clusters, _ := service.SelectClusters(tenantID, nil); clusters != nil {
		_resources = _resources.Merge(getClusters(tenantID, clusters))
	}

	_routes := make(map[string]*routepb.RouteConfiguration, 0)

	// 从数据库加载 routes
	if routes, _ := service.SelectRoutesByClusterName(tenantID, "", ""); routes != nil {
		for routeName, r := range routes {
			_r := route.NewRoute1(routeName, r...)

			_routes[routeName] = _r
		}
	}

	if routeNames, err := service.SelectListenersEmptyRoutes(tenantID); err == nil {
		for _, name := range routeNames {
			_routes[name] = route.NewRoute0(name)
		}
	}

	_resources.Routes = _routes

	return _resources
}

func buildFromConf(tenantID string) *resource.Resources {
	listeners := conf.Conf.Listeners
	clusters := conf.Conf.Clusters

	r1 := getListener(tenantID, listeners)
	r2 := getClusters(tenantID, clusters)

	r := r1.Merge(r2)

	return r
}

func getClusters(tenantID string, clusters []conf.ClusterConf) *resource.Resources {
	_clusters := make(map[string]*clusterpb.Cluster, 0)
	_edpts := make(map[string]*endpointpb.ClusterLoadAssignment, 0)

	for _, cls := range clusters {
		if cls.Disabled {
			continue
		}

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

		cl := cluster.NewCluster(
			types.ClusterSpec{
				TenantID:      cls.TenantID,
				ClusterName:   cls.ClusterName,
				ServiceName:   cls.ServiceName,
				Host:          cls.HostName,
				Port:          uint32(cls.Port),
				DiscoverType:  cls.DiscoverType,
				Protocol:      types.Protocol(cls.Protocol),
				SNI:           cls.HostWriteLiteral,
				HealthCheck:   healthCheck,
				HttpAuthUname: cls.HttpAuthUname,
				HttpAuthPassd: cls.HttpAuthPassd,
			}, endpoints...,
		)

		if strings.ToLower(cls.DiscoverType) == "eds" {
			edpt := endpoint.NewEndpoint(cls.ClusterName, cls.DiscoverType, string(cls.Protocol), endpoints...)

			_edpts[cls.ClusterName] = edpt
		}

		_clusters[cls.ClusterName] = cl
	}

	// return _clusters, _edpts

	return &resource.Resources{
		NodeID:    tenantID,
		Listeners: nil,
		Clusters:  _clusters,
		Endpoints: _edpts,
		Routes:    nil,
	}
}

func getListener(
	tenantID string,
	listeners []conf.ListenerConf,
) *resource.Resources {
	_lis := make(map[string]*listenerpb.Listener, 0)
	_clusters := make(map[string]*clusterpb.Cluster, 0)
	_edpts := make(map[string]*endpointpb.ClusterLoadAssignment, 0)
	_routes := make(map[string]*routepb.RouteConfiguration, 0)

	applyMappings := func(mapping map[string]string) [][]string {
		var result [][]string

		for key, value := range mapping {
			result = append(result, []string{key, value})

			break
		}

		return result
	}

	for _, lis := range listeners {
		if !lis.Enable {
			continue
		}

		var domains []types.DomainSpec

		if lis.Protocol == "HTTPs" || lis.Protocol == "gRPCs" {
			if ds, err := service.BuildDomainSpecs(lis.TenantID, lis.ListenerName, lis.RouteName); err == nil {
				domains = ds
			}
		}

		l := listener.NewRDsListener(
			types.ListenerSpec{
				TenantID:                      lis.TenantID,
				Name:                          lis.ListenerName,
				RouteName:                     lis.RouteName,
				Port:                          uint32(lis.ListenerPort),
				NetworkRbacAllow:              lis.NetworkRbacAllow,
				HTTPRbacAllow:                 lis.HTTPRbacAllow,
				HTTPRbacBlockUserIP:           lis.HTTPRbacBlockUserIP,
				Protocol:                      types.Protocol(lis.Protocol),
				Domains:                       domains,
				StreamIdleTimeout:             lis.StreamIdleTimeout,
				IdleTimeout:                   lis.IdleTimeout,
				MaxConcurrentStreams:          lis.MaxConcurrentStreams,
				PerConnectionBufferLimitBytes: lis.PerConnectionBufferLimitBytes,
			},
		)

		_lis[l.Name] = l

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

			cl := cluster.NewCluster(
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
				}, endpoints...,
			)

			if strings.ToLower(cls.DiscoverType) == "eds" {
				edpt := endpoint.NewEndpoint(cls.ClusterName, cls.DiscoverType, string(cls.Protocol), endpoints...)

				_edpts[cls.ClusterName] = edpt
			}

			_clusters[cl.Name] = cl

			mapping := make(map[string]string, 0)

			for _, route := range cls.Routers {
				mapping[route.Prefix] = route.PrefixRewrite
			}

			routes = append(
				routes,
				types.RouteSpec{
					TenantID:      cls.TenantID,
					ClusterName:   cls.ClusterName,
					ServiceName:   cls.ServiceName,
					HttpAuthUname: cls.HttpAuthUname,
					HttpAuthPassd: cls.HttpAuthPassd,
					Protocol:      types.Protocol(cls.Protocol),
					HostRewrite:   cls.HostWriteLiteral,
					RetryPolicy:   cls.RetryPolicy,
					MirrorCluster: cls.MirrorCluster,
					MirrorPercent: float64(cls.MirrorPercent),
					RouteMapping:  applyMappings(mapping),
				},
			)
		}

		r := route.NewRoute1(lis.RouteName, routes...)

		_routes[r.Name] = r
	}

	// // _routes["http_multi_domain_route"] = route.NewRoute0(
	// // 	"http_multi_domain_route",
	// // 	"api.example.com", "www.example.com", "blog.example.com",
	// // )

	// _routes["http_multi_domain_route"] = route.NewRoute2(
	// 	"http_multi_domain_route",
	// 	map[string][]types.RouteSpec{
	// 		"api.example.com": {
	// 			{
	// 				TenantID: "tenant-0",
	// 				// Name          string            `json:"route_name"`
	// 				ClusterName:   "flask_cluster",
	// 				ServiceName:   "flask_service2",
	// 				ClusterWeight: 100,
	// 				HttpAuthUname: "admin",
	// 				HttpAuthPassd: "1111",
	// 				// RouteMapping  map[string]string `json:"route_mapping"`
	// 				RouteMapping: [][]string{
	// 					{
	// 						"/info2", "/info",
	// 					},
	// 					{
	// 						"/info3", "",
	// 					},
	// 				},
	// 				Protocol:   "HTTP",
	// 				TimeoutSec: 0,
	// 				// RetryPolicy   string            `json:"retry_policy"`   // 5xx,connect-failure,refused-stream
	// 				// MirrorCluster string            `json:"mirror_cluster"` // 流量镜像, 目标 cluster
	// 				// MirrorPercent float64           `json:"mirror_percent"` // 流量镜像, 百分比: 0-100, 0=不镜像, 100=全量, 例如: 50%
	// 				// HostRewrite   string            `json:"host_rewrite"`
	// 				// Headers       map[string]string `json:"headers"`
	// 				// Weight        uint32            `json:"weight"`
	// 				RouteIndex: 0,
	// 			},
	// 		},
	// 		"www.example.com": {
	// 			{
	// 				TenantID: "tenant-0",
	// 				// Name          string            `json:"route_name"`
	// 				ClusterName:   "zero4rs_cluster",
	// 				ServiceName:   "zero4rs_service",
	// 				ClusterWeight: 100,
	// 				// HttpAuthUname: "",
	// 				// HttpAuthPassd: "",
	// 				// RouteMapping  map[string]string `json:"route_mapping"`
	// 				RouteMapping: [][]string{
	// 					{
	// 						"/", "",
	// 					},
	// 				},
	// 				Protocol:   "HTTP",
	// 				TimeoutSec: 0,
	// 				// RetryPolicy   string            `json:"retry_policy"`   // 5xx,connect-failure,refused-stream
	// 				// MirrorCluster string            `json:"mirror_cluster"` // 流量镜像, 目标 cluster
	// 				// MirrorPercent float64           `json:"mirror_percent"` // 流量镜像, 百分比: 0-100, 0=不镜像, 100=全量, 例如: 50%
	// 				// HostRewrite   string            `json:"host_rewrite"`
	// 				// Headers       map[string]string `json:"headers"`
	// 				// Weight        uint32            `json:"weight"`
	// 				RouteIndex: 0,
	// 			},
	// 		},
	// 		"blog.example.com": {
	// 			{
	// 				TenantID: "tenant-0",
	// 				// Name          string            `json:"route_name"`
	// 				ClusterName:   "zero4go_cluster",
	// 				ServiceName:   "zero4go_service",
	// 				ClusterWeight: 100,
	// 				// HttpAuthUname: "",
	// 				// HttpAuthPassd: "",
	// 				// RouteMapping  map[string]string `json:"route_mapping"`
	// 				RouteMapping: [][]string{
	// 					{
	// 						"/", "",
	// 					},
	// 				},
	// 				Protocol:   "HTTP",
	// 				TimeoutSec: 0,
	// 				// RetryPolicy   string            `json:"retry_policy"`   // 5xx,connect-failure,refused-stream
	// 				// MirrorCluster string            `json:"mirror_cluster"` // 流量镜像, 目标 cluster
	// 				// MirrorPercent float64           `json:"mirror_percent"` // 流量镜像, 百分比: 0-100, 0=不镜像, 100=全量, 例如: 50%
	// 				// HostRewrite   string            `json:"host_rewrite"`
	// 				// Headers       map[string]string `json:"headers"`
	// 				// Weight        uint32            `json:"weight"`
	// 				RouteIndex: 0,
	// 			},
	// 		},
	// 	},
	// )

	return &resource.Resources{
		NodeID:    tenantID,
		Listeners: _lis,
		Clusters:  _clusters,
		Endpoints: _edpts,
		Routes:    _routes,
	}
}
