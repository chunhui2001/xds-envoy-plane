package xds_builder

import (
	"strings"

	clusterpb "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	endpointpb "github.com/envoyproxy/go-control-plane/envoy/config/endpoint/v3"
	listenerpb "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	routepb "github.com/envoyproxy/go-control-plane/envoy/config/route/v3"

	"xds-envoy-plane/core/cluster"
	"xds-envoy-plane/core/endpoint"
	"xds-envoy-plane/core/filters"
	"xds-envoy-plane/core/listener"
	"xds-envoy-plane/core/resource"
	"xds-envoy-plane/core/route"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/gsql"
	"xds-envoy-plane/pkg/logx"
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
	var res *resource.Resources
	gsql.DoMaster(func() {
		res = buildFromConf(tenantID).Merge(buildFromDB(tenantID))
		ensureYAMLSidecarClusters(res)
		ensureHealthProbeCluster(res)
	})

	return res
}

// yaml 里的 sidecar cluster（尤其 rls-cluster）覆盖数据库同名项，避免 UI/DB 旧地址把流量打回本机。
func ensureYAMLSidecarClusters(res *resource.Resources) {
	if res == nil {
		return
	}

	if res.Clusters == nil {
		res.Clusters = make(map[string]*clusterpb.Cluster)
	}

	for _, name := range []string{"rls-cluster", "ext-authz-cluster", "access_log_cluster"} {
		if cl := ClusterFromYAML(name); cl != nil {
			res.Clusters[name] = cl
		}
	}
}

func ensureHealthProbeCluster(res *resource.Resources) {
	if res == nil {
		return
	}

	if res.Clusters == nil {
		res.Clusters = make(map[string]*clusterpb.Cluster)
	}

	if res.Clusters[route.HealthProbeCluster] != nil {
		return
	}

	if cl := ClusterFromYAML(route.HealthProbeCluster); cl != nil {
		res.Clusters[route.HealthProbeCluster] = cl

		return
	}

	port := uint32(13689)
	if conf.Conf != nil && conf.Conf.Server.HealthServerPort > 0 {
		port = uint32(conf.Conf.Server.HealthServerPort)
	}

	res.Clusters[route.HealthProbeCluster] = cluster.NewCluster(
		types.ClusterSpec{
			ClusterName:  route.HealthProbeCluster,
			DiscoverType: "dns",
			Protocol:     types.ProtoHTTP,
		},
		types.EndpointSpec{Address: "127.0.0.1", PortValue: port, Weight: 100},
	)
}

func buildFromDB(tenantID string) *resource.Resources {
	_resources := resource.NewResources(tenantID)

	var listeners []conf.ListenerConf

	// 从数据库加载 listeners
	if list, _ := service.SelectListeners(tenantID, nil); list != nil {
		listeners = list
		_resources = _resources.Merge(getListener(tenantID, listeners))
	}

	// 从数据库加载 clusters
	if clusters, _ := service.SelectClusters(tenantID, nil); clusters != nil {
		_resources = _resources.Merge(getClusters(tenantID, clusters))
	}

	if _resources.Routes == nil {
		_resources.Routes = make(map[string]*routepb.RouteConfiguration)
	}

	// 从数据库加载 routes（覆盖同名的默认 NewRoute0）
	if routes, _ := service.SelectRoutesByClusterName(tenantID, "", ""); routes != nil {
		for routeName, r := range routes {
			_resources.Routes[routeName] = route.NewRoute1(routeName, r...)
		}
	}

	if routeNames, err := service.SelectListenersEmptyRoutes(tenantID); err == nil {
		for _, name := range routeNames {
			favicon, ferr := service.SelectListenerFaviconForRoute(tenantID, name)
			if ferr != nil {
				logx.Errorf("SelectListenerFaviconForRoute: route=%s error=%v", name, ferr)
			}
			if favicon != nil {
				_resources.Routes[name] = route.NewRoute0WithFavicon(name, favicon.MimeType, favicon.Data)
			} else {
				_resources.Routes[name] = route.NewRoute0(name)
			}
		}
	}

	ensureListenerDefaultRoutes(listeners, _resources)

	return _resources
}

func routeHasEntries(rc *routepb.RouteConfiguration) bool {
	if rc == nil {
		return false
	}

	for _, vh := range rc.VirtualHosts {
		if len(vh.Routes) > 0 {
			return true
		}
	}

	return false
}

func ensureListenerDefaultRoutes(listeners []conf.ListenerConf, res *resource.Resources) {
	if res.Routes == nil {
		res.Routes = make(map[string]*routepb.RouteConfiguration)
	}

	for _, lis := range listeners {
		if !lis.Enable || lis.RouteName == "" {
			continue
		}

		if !routeHasEntries(res.Routes[lis.RouteName]) {
			favicon, err := service.SelectListenerFaviconForRoute(lis.TenantID, lis.RouteName)
			if err != nil {
				logx.Errorf("SelectListenerFaviconForRoute: route=%s error=%v", lis.RouteName, err)
			}
			if favicon != nil {
				res.Routes[lis.RouteName] = route.NewRoute0WithFavicon(lis.RouteName, favicon.MimeType, favicon.Data)
			} else {
				res.Routes[lis.RouteName] = route.NewRoute0(lis.RouteName)
			}
		}
	}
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

// ClusterFromYAML returns a cluster defined in bootstrap yaml (e.g. shadow-service).
func ClusterFromYAML(name string) *clusterpb.Cluster {
	if conf.Conf == nil || name == "" {
		return nil
	}

	return getClusters("", conf.Conf.Clusters).Clusters[name]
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
				Filters:                       lis.Filters,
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

			rs := types.RouteSpec{
				TenantID:      cls.TenantID,
				ClusterName:   cls.ClusterName,
				ServiceName:   cls.ServiceName,
				EnableAuthz:   false,
				HttpAuthUname: cls.HttpAuthUname,
				HttpAuthPassd: cls.HttpAuthPassd,
				Protocol:      types.Protocol(cls.Protocol),
				HostRewrite:   cls.HostWriteLiteral,
				RetryPolicy:   cls.RetryPolicy,
				RouteMapping:  applyMappings(mapping),
			}

			if filters.HasShadow(lis.Filters) {
				rs.MirrorCluster = filters.ShadowCluster
			}

			routes = append(routes, rs)
		}

		if len(routes) == 0 {
			_routes[lis.RouteName] = route.NewRoute0(lis.RouteName)
		} else {
			r := route.NewRoute1(lis.RouteName, routes...)
			_routes[r.Name] = r
		}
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
