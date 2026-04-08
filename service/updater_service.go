package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"xds-envoy/core/types"
	"xds-envoy/core/xds_server"
	"xds-envoy/pkg/gsql"
	_ "xds-envoy/pkg/gsql"
	"xds-envoy/pkg/logx"
	"xds-envoy/pkg/utils"
	"xds-envoy/records"
	"xds-envoy/requester"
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

func AddCluster(req requester.AddClusterRequest, xds_server *xds_server.XdsServer) error {

	var payload = &types.ClusterSpec{
		ClusterName:  req.ClusterName,
		ServiceName:  req.ServiceName,
		DiscoverType: strings.ToLower(req.DiscoverType),
		Protocol:     types.Protocol(req.Protocol),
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
		return err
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

		return err
	}

	if err := SaveEndpoints(ctx, req.ClusterName, req.IpConfigs...); err != nil {
		tx.Rollback()

		return err
	}

	xds_server.Builder.AddCluster(*payload, spec...)

	if strings.ToLower(req.DiscoverType) == "eds" {
		xds_server.Builder.AddEndpoint(payload.ClusterName, spec...)
	}

	return nil
}

func SaveEndpoints(ctx context.Context, clusterName string, ipConfigs ...requester.IpConfig) error {
	endpoints := make([]map[string]any, 0)

	for _, item := range ipConfigs {
		endpoints = append(
			endpoints,
			gin.H{
				"cluster_name":      clusterName,
				"socket_address":    item.IpAddress,
				"socket_port_value": item.PortValue,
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

	if _, err := gsql.Delete(
		ctx,
		dbName,
		"endpoint_delete.txt",
		gin.H{},
	); err != nil {
		logx.Errorf("DeleteEndpoint: Error=%+v", err)

		return err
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

func AddRoute(req requester.AddRouteRequest, xdsserver *xds_server.XdsServer) error {
	payloads := make([]types.RouteSpec, 0)
	maps := make(map[string]*types.RouteSpec, 0)

	for _, item := range req.RouteConfigs {
		if cl, err := SelectClusterByName(item.ClusterName); err == nil {
			if cl == nil {

				return fmt.Errorf("cluster not exists '%s'", item.ClusterName)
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

			return err
		}
	}

	for _, v := range maps {
		payloads = append(payloads, *v)
	}

	if len(maps) > 0 {
		_, err := SaveRoute(req.RouteName, maps)

		if err != nil {
			return err
		}

		xdsserver.Builder.AddRoute(req.RouteName, payloads...)
	} else {
		logx.Infof("req.RouteConfigs=%s", utils.ToJsonString(req))
	}

	return nil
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
