package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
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

func AddListener(tenantID string, listenerName string, data types.ListenerSpec) (*types.ListenerSpec, error) {
	ctx, cancelFunc := context.WithTimeout(context.Background(), time.Second*10)

	defer cancelFunc()

	if listenerName != "" && listenerName != data.Name {
		// 更新
		if _, err := gsql.Update(
			ctx,
			dbName,
			"listeners_update.txt",
			gin.H{
				"tenant_id":               tenantID,
				"listenerName":            listenerName,
				"listener_name":           data.Name,
				"listener_port":           data.Port,
				"protocol":                data.Protocol,
				"route_name":              data.RouteName,
				"network_rbac_allow":      data.NetworkRbacAllow,
				"http_rbac_allow":         data.HTTPRbacAllow,
				"http_rbac_block_user_ip": data.HTTPRbacBlockUserIP,
				"description":             data.Description,
				"created_at":              utils.Now(),
				"last_updated_at":         utils.Now(),
			},
		); err != nil {
			logx.Errorf("AddListener: Error=%+v", err)

			return nil, err
		}
	} else {
		// 新增或更新
		if _, err := gsql.Insert(
			ctx,
			nil,
			dbName,
			"listeners_add.txt",
			gin.H{
				"tenant_id":               tenantID,
				"listener_name":           data.Name,
				"listener_port":           data.Port,
				"protocol":                data.Protocol,
				"route_name":              data.RouteName,
				"network_rbac_allow":      data.NetworkRbacAllow,
				"http_rbac_allow":         data.HTTPRbacAllow,
				"http_rbac_block_user_ip": data.HTTPRbacBlockUserIP,
				"description":             data.Description,
				"created_at":              utils.Now(),
				"last_updated_at":         utils.Now(),
			},
		); err != nil {
			logx.Errorf("AddListener: Error=%+v", err)

			return nil, err
		}
	}

	return &data, nil
}

func DelListener(tenantID string, listenerName string) error {
	_, err := gsql.Delete(
		context.Background(),
		dbName,
		"listeners_delete.txt",
		gin.H{
			"tenant_id":    tenantID,
			"listenerName": listenerName,
		})

	if err != nil {
		return err
	}

	return nil
}

func AddCluster(tenantID string, clusterName *conf.ClusterConf, req requester.AddClusterRequest) (*types.ClusterSpec, []types.EndpointSpec, map[string][]types.RouteSpec, error) {
	ctx, cancelFunc := context.WithTimeout(context.Background(), time.Second*10)
	defer cancelFunc()

	tx, err := gsql.BeginTx(ctx, dbName)

	if err != nil {
		return nil, nil, nil, err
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

	var updateRoutes map[string][]types.RouteSpec

	if clusterName != nil && (clusterName.ClusterName != req.ClusterName ||
		clusterName.HttpAuthUname != req.HttpAuthUname ||
		clusterName.HttpAuthPassd != req.HttpAuthPassd) {

		if _, err := gsql.Update(
			ctx,
			dbName,
			"cluster_update.txt",
			gin.H{
				"tenant_id":           tenantID,
				"clusterName":         clusterName.ClusterName,
				"cluster_name":        req.ClusterName,
				"service_name":        req.ServiceName,
				"protocol":            req.Protocol,
				"discover_type":       req.DiscoverType,
				"host_write_literal":  req.HostWriteLiteral,
				"health_check_uri":    req.HealthCheckUri,
				"health_check_enable": req.HealthCheckEnable,
				"http_auth_uname":     req.HttpAuthUname,
				"http_auth_passd":     req.HttpAuthPassd,
				"description":         req.Description,
				"last_updated_at":     utils.Now(),
			},
		); err != nil {
			logx.Errorf("AddCluster: Error=%+v", err)
			tx.Rollback()

			return nil, nil, nil, err
		}

		// 更新 Route ServiceName
		if updates, err := UpdateRouteCluster(tenantID, req.ClusterName, req.ServiceName, clusterName.ClusterName); err == nil {
			updateRoutes = updates
		}
	} else {
		if _, err := gsql.Insert(
			ctx,
			tx,
			dbName,
			"cluster_add.txt",
			gin.H{
				"tenant_id":           tenantID,
				"cluster_name":        req.ClusterName,
				"service_name":        req.ServiceName,
				"protocol":            req.Protocol,
				"discover_type":       req.DiscoverType,
				"host_write_literal":  req.HostWriteLiteral,
				"health_check_uri":    req.HealthCheckUri,
				"health_check_enable": req.HealthCheckEnable,
				"http_auth_uname":     req.HttpAuthUname,
				"http_auth_passd":     req.HttpAuthPassd,
				"description":         req.Description,
				"created_at":          utils.Now(),
				"last_updated_at":     utils.Now(),
			},
		); err != nil {
			logx.Errorf("AddCluster: Error=%+v", err)
			tx.Rollback()

			return nil, nil, nil, err
		}
	}

	endpoints, err := SaveEndpoints(ctx, tx, tenantID, req.ClusterName, req.IpConfigs...)

	if err != nil {
		tx.Rollback()

		return nil, nil, nil, err
	} else {
		tx.Commit()
	}

	DeleteEndpoints(req.ClusterName, endpoints)

	cls := &types.ClusterSpec{
		TenantID:    tenantID,
		ClusterName: req.ClusterName,
		ServiceName: req.ServiceName,
		// Host: req.ho,
		DiscoverType: req.DiscoverType,
		Protocol:     types.Protocol(req.Protocol),
		SNI:          req.HostWriteLiteral,
		HealthCheck: &types.HealthCheckSpec{
			URi:    req.HealthCheckUri,
			Log:    "/tmp/logs/health.log",
			Enable: req.HealthCheckEnable,
		},
		HttpAuthUname: req.HttpAuthUname,
		HttpAuthPassd: req.HttpAuthPassd,
	}

	edpts := make([]types.EndpointSpec, 0)

	lb_roles := make([]string, 0)

	for _, item := range req.IpConfigs {
		edpts = append(
			edpts,
			types.EndpointSpec{
				TenantID:  tenantID,
				Address:   item.IpAddress,
				PortValue: uint32(item.PortValue),
				Weight:    uint32(item.Weight),
				LbRole:    item.LbRole,
			},
		)

		if item.LbRole != "" {
			lb_roles = append(lb_roles, item.LbRole)
		} else {
			lb_roles = append(lb_roles, "normal")
		}
	}

	return cls, edpts, updateRoutes, nil
}

func DeleteEndpoints(clusterName string, endpoints []map[string]any) error {
	if len(endpoints) > 0 {
		_, err3 := gsql.Delete(
			context.Background(),
			dbName,
			"endpoint_delete.txt",
			gin.H{
				"cluster_name": clusterName,
				"endpoints":    endpoints,
			},
		)

		if err3 != nil {

			return err3
		}
	}

	return nil
}

func SaveEndpoints(ctx context.Context, tx *sql.Tx, tenantID string, clusterName string, ipConfigs ...requester.IpConfig) ([]map[string]any, error) {
	endpoints := make([]map[string]any, 0)

	for _, item := range ipConfigs {
		_lb_role := item.LbRole

		if _lb_role == "" {
			_lb_role = "normal"
		}

		endpoints = append(
			endpoints,
			gin.H{
				"tenant_id":         tenantID,
				"cluster_name":      clusterName,
				"socket_address":    item.IpAddress,
				"socket_port_value": item.PortValue,
				"lb_role":           _lb_role,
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

			return nil, err2
		}
	}

	return endpoints, nil
}

func SelectClusterByName(tenantID string, clusterName string) (*records.ClusterRecord, error) {
	row, err := gsql.SelectRow[records.ClusterRecord](
		dbName,
		"cluster_select_byname.txt",
		gin.H{
			"tenant_id":    tenantID,
			"cluster_name": clusterName,
		},
	)

	return row, err
}

func AddRoute(tenantID string, req requester.AddRouteRequest) (string, []types.RouteSpec, error) {
	payloads := make([]types.RouteSpec, 0)
	_maps := make(map[string]*types.RouteSpec, 0)

	for _, item := range req.RouteConfigs {
		if cl, err := SelectClusterByName(tenantID, item.ClusterName); err == nil {
			if cl == nil {

				return "", nil, fmt.Errorf("cluster not exists '%s'", item.ClusterName)
			}

			if m, ok := _maps[item.ClusterName]; !ok {
				_maps[item.ClusterName] = &types.RouteSpec{
					TenantID:      tenantID,
					Cluster:       item.ClusterName,
					ServiceName:   cl.ServiceName,
					HttpAuthUname: cl.HttpAuthUname,
					HttpAuthPassd: cl.HttpAuthUname,
					Protocol:      types.Protocol(cl.Protocol),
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

	for _, v := range _maps {
		payloads = append(payloads, *v)
	}

	if len(_maps) == 0 {

		return "", nil, nil
	}

	_, err := SaveRoute(tenantID, req.RouteName, _maps)

	if err != nil {
		return "", nil, err
	}

	return req.RouteName, payloads, nil
}

func UpdateRouteCluster(tenantID string, clusterName string, serviceName string, oldClusterName string) (map[string][]types.RouteSpec, error) {
	newId, err := gsql.Update(
		context.Background(),
		dbName,
		"route_update_cluster_name.txt",
		gin.H{
			"tenant_id":    tenantID,
			"clusterName":  oldClusterName,
			"cluster_name": clusterName,
			"service_name": serviceName,
		},
	)

	if newId > 0 || err == nil {
		return SelectRoutes(tenantID, clusterName)
	}

	return nil, err
}

func SaveRoute(tenantID string, routeName string, data map[string]*types.RouteSpec) (int64, error) {
	ctx, cancelFunc := context.WithTimeout(context.Background(), time.Second*10)

	defer cancelFunc()

	routes := make([]map[string]any, 0)

	for _, v := range data {
		routes = append(
			routes,
			gin.H{
				"tenant_id":          v.TenantID,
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

	clusterNames := maps.Keys(data)

	if _, err := gsql.Delete(
		ctx,
		dbName,
		"route_delete.txt",
		gin.H{
			"tenant_id":    tenantID,
			"clusterNames": clusterNames,
			"routeName":    routeName,
		},
	); err != nil {
		logx.Errorf("ClearRoute: Error=%+v", err)
	}

	return newId, nil
}

func SelectListeners(tenantID string, listererName *string) ([]conf.ListenerConf, error) {
	listeners, err := gsql.SelectRows[records.ListenerRecord](
		dbName,
		"listeners_select.txt",
		gin.H{
			"tenantID":     tenantID,
			"listererName": listererName,
		},
	)

	if err != nil {
		return nil, err
	}

	specs := make([]conf.ListenerConf, 0)

	for _, listener := range listeners {
		specs = append(
			specs,
			conf.ListenerConf{
				TenantID:            listener.TenantID,
				ListenerName:        listener.ListenerName,
				ListenerPort:        int(listener.ListenerPort),
				Protocol:            listener.Protocol,
				RouteName:           listener.RouteName,
				NetworkRbacAllow:    listener.NetworkRbacAllow,
				HTTPRbacAllow:       listener.HTTPRbacAllow,
				HTTPRbacBlockUserIP: listener.HTTPRbacBlockUserIP,
				Enable:              true,
				Description:         listener.Description,
			},
		)
	}

	return specs, nil
}

func SelectListenersEmptyRoutes(tenantID string) ([]string, error) {
	routeNames, err := gsql.SelectRows[string](
		dbName,
		"listener_select_empty_route.txt",
		gin.H{
			"tenantID": tenantID,
		},
	)

	if err != nil {
		return nil, err
	}

	return routeNames, nil
}

func SelectClusters(tenantID string, clusterName *string) ([]conf.ClusterConf, error) {
	clusters, err := gsql.SelectRows[records.ClusterRecord](
		dbName,
		"cluster_select_all.txt",
		gin.H{
			"tenant_id":   tenantID,
			"clusterName": clusterName,
		},
	)

	if err != nil {
		return nil, err
	}

	specs := make([]conf.ClusterConf, 0)

	for _, cls := range clusters {
		endpointSpecs := make([]conf.EndpointConf, 0)

		if endpoints, err := gsql.SelectRows[records.EndpointRecord](
			dbName,
			"endpoint_select_by_cluter_name.txt",
			gin.H{
				"tenant_id":    tenantID,
				"cluster_name": cls.ClusterName,
			},
		); err == nil {
			for _, edpt := range endpoints {
				endpointSpecs = append(
					endpointSpecs,
					conf.EndpointConf{
						TenantID: edpt.TenantID,
						Host:     edpt.SocketAddress,
						Port:     int(edpt.SocketPortValue),
						LbRole:   edpt.LbRole,
						Weight:   int(edpt.Weight),
					},
				)
			}
		}

		specs = append(
			specs,
			conf.ClusterConf{
				TenantID:         cls.TenantID,
				ClusterID:        cls.ID,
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
				HttpAuthUname: cls.HttpAuthUname,
				HttpAuthPassd: cls.HttpAuthPassd,
				Description:   cls.Description,
			},
		)
	}

	return specs, nil
}

func SelectRoutes(tenantID string, clusterName string) (map[string][]types.RouteSpec, error) {
	params := gin.H{
		"tenant_id":   tenantID,
		"clusterName": clusterName,
	}

	if clusterName != "" {
		params["clusterName"] = clusterName
	}

	_routesRow, err := gsql.SelectRows[records.RouteRecord](
		dbName,
		"route_select_all.txt",
		params,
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
				TenantID:      r.TenantID,
				Cluster:       r.ClusterName,
				ServiceName:   r.ServiceName,
				HttpAuthUname: r.HttpAuthUname,
				HttpAuthPassd: r.HttpAuthPassd,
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
		logx.Errorf("Error=%+v", err)

		return nil, err
	}

	return _routesRow, nil
}

func Int8ToBool(i int8) bool {
	return i != 0
}
