package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/gsql"
	_ "xds-envoy-plane/pkg/gsql"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/utils"
	"xds-envoy-plane/records"
	"xds-envoy-plane/requester"
)

const dbName = "xds_envoy_db"

func QueryListener() []map[string]any {
	rows, err := gsql.SelectRows[map[string]any](dbName, "listeners_select.txt", gin.H{})

	if err != nil {
		logx.Errorf("AddListener: Error=%+v", err)

		return nil
	}

	return rows
}

func AddListener(data types.ListenerSpec) error {
	ctx, cancelFunc := context.WithTimeout(context.Background(), time.Second*10)

	defer cancelFunc()

	if _, err := gsql.Insert(
		ctx,
		nil,
		dbName,
		"listeners_add.txt",
		gin.H{
			"listener_name":   data.Name,
			"listener_port":   data.Port,
			"route_name":      data.RouteName,
			"description":     "--",
			"created_at":      utils.Now(),
			"last_updated_at": utils.Now(),
		},
	); err != nil {
		logx.Errorf("AddListener: Error=%+v", err)

		return err
	}

	return nil
}

func AddCluster(req requester.AddClusterRequest) (*types.ClusterSpec, []types.EndpointSpec, error) {
	var payload = &types.ClusterSpec{
		ClusterName:  req.ClusterName,
		ServiceName:  req.ServiceName,
		DiscoverType: strings.ToLower(req.DiscoverType),
		Protocol:     types.Protocol(req.Protocol),
		SNI:          req.HostWriteLiteral,
		HealthCheck: &types.HealthCheckSpec{
			URi:    req.HealthCheckUri,
			Log:    "/tmp/logs/health.log",
			Enable: req.HealthCheckEnable,
		},
	}

	var spec = make([]types.EndpointSpec, 0)

	for _, item := range req.IpConfigs {
		spec = append(
			spec,
			types.EndpointSpec{
				LbRole:    item.LbRole,
				Address:   item.IpAddress,
				PortValue: uint32(item.PortValue),
				Weight: func() uint32 {
					if item.Weight == 0 {
						return 100
					}

					return uint32(item.Weight)
				}(),
			},
		)
	}

	ctx, cancelFunc := context.WithTimeout(context.Background(), time.Second*10)

	defer cancelFunc()

	tx, err := gsql.BeginTx(ctx, dbName)

	if err != nil {
		return nil, nil, err
	}

	// 确保事务回滚或提交
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		} else {
			err = tx.Commit()
		}
	}()

	if _, err := gsql.Insert(
		ctx,
		tx,
		dbName,
		"cluster_add.txt",
		gin.H{
			"cluster_name":        req.ClusterName,
			"service_name":        req.ServiceName,
			"protocol":            req.Protocol,
			"discover_type":       req.DiscoverType,
			"host_write_literal":  req.HostWriteLiteral,
			"health_check_uri":    req.HealthCheckUri,
			"health_check_enable": req.HealthCheckEnable,
			"description":         req.Description,
			"created_at":          utils.Now(),
			"last_updated_at":     utils.Now(),
		},
	); err != nil {
		logx.Errorf("AddCluster: Error=%+v", err)
		tx.Rollback()

		return nil, nil, err
	}

	if err := SaveEndpoints(ctx, tx, req.ClusterName, req.IpConfigs...); err != nil {
		tx.Rollback()

		return nil, nil, err
	}

	return payload, spec, nil
}

func SaveEndpoints(ctx context.Context, tx *sql.Tx, clusterName string, ipConfigs ...requester.IpConfig) error {
	endpoints := make([]map[string]any, 0)

	for _, item := range ipConfigs {
		endpoints = append(
			endpoints,
			gin.H{
				"cluster_name":      clusterName,
				"socket_address":    item.IpAddress,
				"socket_port_value": item.PortValue,
				"lb_role":           item.LbRole,
				"weight": func() int {
					if item.Weight == 0 {
						return 100
					} else {
						return item.Weight
					}
				}(),
				"created_at":      utils.Now(),
				"last_updated_at": utils.Now(),
			},
		)
	}

	if len(endpoints) > 0 {
		_, err2 := gsql.Insert(
			ctx,
			tx,
			dbName,
			"endpoint_add.txt",
			gin.H{
				"endpoints": endpoints,
			},
		)

		if err2 != nil {
			logx.Errorf("AddEndpoint: Error=%+v", err2)

			return err2
		}
	}

	return nil
}

func SelectClusterByName(clusterName string) (*records.ClusterRecord, error) {
	row, err := gsql.SelectRow[records.ClusterRecord](
		dbName,
		"cluster_select_byname.txt",
		gin.H{
			"cluster_name": clusterName,
		},
	)

	return row, err
}

func AddRoute(req requester.AddRouteRequest) (string, []types.RouteSpec, error) {
	payloads := make([]types.RouteSpec, 0)
	maps := make(map[string]*types.RouteSpec, 0)

	for _, item := range req.RouteConfigs {
		if cl, err := SelectClusterByName(item.ClusterName); err == nil {
			if cl == nil {

				return "", nil, fmt.Errorf("cluster not exists '%s'", item.ClusterName)
			}

			if m, ok := maps[item.ClusterName]; !ok {
				maps[item.ClusterName] = &types.RouteSpec{
					Cluster:     item.ClusterName,
					ServiceName: cl.ServiceName,
					Protocol:    types.Protocol(cl.Protocol),
					// Envoy 转发时 upstream 收到的请求头不符合 WebSocket policy
					HostRewrite:   cl.HostWriteLiteral,
					RetryPolicy:   "5xx,connect-failure,refused-stream",
					MirrorCluster: "shadow-service",
					MirrorPercent: 100.0,
					RouteMapping: map[string]string{
						item.MatchPrefix: item.RewriteTO,
					},
				}
			} else {
				m.RouteMapping[item.MatchPrefix] = item.RewriteTO
			}
		} else {

			return "", nil, err
		}
	}

	for _, v := range maps {
		payloads = append(payloads, *v)
	}

	if len(maps) > 0 {
		_, err := SaveRoute(req.RouteName, maps)

		if err != nil {
			return "", nil, err
		}

		new1 := make([]types.RouteSpec, 0)
		new2 := make([]types.RouteSpec, 0)

		for _, ff := range payloads {
			if ff.Protocol == types.ProtoGRPC {
				new1 = append(new1, ff)
			} else {
				new2 = append(new2, ff)
			}
		}

		return req.RouteName, append(new1, new2...), nil
	} else {
		logx.Infof("req.RouteConfigs=%s", utils.ToJsonString(req))
	}

	return "", nil, nil
}

func SaveRoute(routeName string, data map[string]*types.RouteSpec) (int64, error) {
	ctx, cancelFunc := context.WithTimeout(context.Background(), time.Second*10)

	defer cancelFunc()

	routes := make([]map[string]any, 0)

	for _, v := range data {
		routes = append(
			routes,
			gin.H{
				"route_name":         routeName,
				"cluster_name":       v.Cluster,
				"service_name":       v.ServiceName,
				"protocol":           v.Protocol,
				"host_write_literal": v.HostRewrite,
				"route_config":       utils.ToJsonString(v.RouteMapping),
				"created_at":         utils.Now(),
				"last_updated_at":    utils.Now(),
			},
		)
	}

	newId, err := gsql.Insert(
		ctx,
		nil,
		dbName,
		"route_add.txt",
		gin.H{
			"routes": routes,
		},
	)

	if err != nil {
		logx.Errorf("SaveRoute: Error=%+v", err)

		return 0, err
	}

	return newId, nil
}

func SelectClusters() ([]conf.ClusterConf, error) {
	clusters, err := gsql.SelectRows[records.ClusterRecord](
		dbName,
		"cluster_select_all.txt",
		gin.H{},
	)

	if err != nil {
		return nil, err
	}

	specs := make([]conf.ClusterConf, 0)
	// routes := make([]types.RouteSpec, 0)

	for _, cls := range clusters {
		endpointSpecs := make([]conf.EndpointConf, 0)

		if endpoints, err := gsql.SelectRows[records.EndpointRecord](
			dbName,
			"endpoint_select_by_cluter_name.txt",
			gin.H{
				"cluster_name": cls.ClusterName,
			},
		); err == nil {
			for _, edpt := range endpoints {
				endpointSpecs = append(
					endpointSpecs,
					conf.EndpointConf{
						Host:   edpt.SocketAddress,
						Port:   int(edpt.SocketPortValue),
						LbRole: edpt.LbRole,
						Weight: int(edpt.Weight),
					},
				)
			}
		}

		specs = append(
			specs,
			conf.ClusterConf{
				ClusterName:      cls.ClusterName,
				ServiceName:      cls.ServiceName,
				HostWriteLiteral: cls.HostWriteLiteral,
				DiscoverType:     cls.DiscoverType,
				Protocol:         cls.Protocol,
				Endpoints:        endpointSpecs,
				HealthCheck: &conf.HealthCheckConf{
					Path:   cls.HealthCheckURI,
					Enable: Int8ToBool(cls.HealthCheckEnable),
				},
			},
		)

		// routes = append(
		// 	routes,
		// 	types.RouteSpec{
		// 		Cluster:       cls.ClusterName,
		// 		ServiceName:   cls.ServiceName,
		// 		Protocol:      types.Protocol(cls.Protocol),
		// 		HostRewrite:   cls.HostWriteLiteral,
		// 		RetryPolicy:   "5xx,connect-failure,refused-stream",
		// 		MirrorCluster: "shadow-service",
		// 		MirrorPercent: 100.0,
		// 		// RouteMapping:  mapping,
		// 	},
		// )
	}

	return specs, nil
}

func SelectRoutes() (map[string][]types.RouteSpec, error) {
	_routesRow, err := gsql.SelectRows[records.RouteRecord](
		dbName,
		"route_select_all.txt",
		gin.H{},
	)

	if err != nil {
		return nil, err
	}

	routes := make(map[string][]types.RouteSpec, 0)

	for _, r := range _routesRow {
		var mapping map[string]string

		if err := json.Unmarshal([]byte(r.RouteConfig), &mapping); err != nil {
			continue
		}

		if _, ok := routes[r.RouteName]; !ok {
			routes[r.RouteName] = make([]types.RouteSpec, 0)
		}

		routes[r.RouteName] = append(
			routes[r.RouteName],
			types.RouteSpec{
				Cluster:       r.ClusterName,
				ServiceName:   r.ServiceName,
				Protocol:      types.Protocol(r.Protocol),
				HostRewrite:   r.HostWriteLiteral,
				RetryPolicy:   "5xx,connect-failure,refused-stream",
				MirrorCluster: "shadow-service",
				MirrorPercent: 100.0,
				RouteMapping:  mapping,
			},
		)

	}

	for key, _ := range routes {
		new1 := make([]types.RouteSpec, 0)
		new2 := make([]types.RouteSpec, 0)

		for _, ff := range routes[key] {
			if ff.Protocol == types.ProtoGRPC {
				new1 = append(new1, ff)
			} else {
				new2 = append(new2, ff)
			}
		}

		routes[key] = append(new1, new2...)
	}

	return routes, nil
}

func SelectRoutesByRouteName(tenantID string, routeName string) ([]records.RouteRecord, error) {
	_routesRow, err := gsql.SelectRows[records.RouteRecord](
		dbName,
		"route_select_by_route_name.txt",
		gin.H{
			"tenant_id":  tenantID,
			"route_name": routeName,
		},
	)

	if err != nil {
		return nil, err
	}

	return _routesRow, nil
}

func Int8ToBool(i int8) bool {
	return i != 0
}
