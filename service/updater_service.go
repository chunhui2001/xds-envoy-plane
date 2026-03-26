package service

import (
	"context"
	"time"
	"xds-envoy/core/types"
	"xds-envoy/pkg/gsql"
	_ "xds-envoy/pkg/gsql"
	"xds-envoy/pkg/logx"
	"xds-envoy/pkg/utils"
	"xds-envoy/records"
	"xds-envoy/requester"

	"github.com/gin-gonic/gin"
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

	newId, err := gsql.Insert(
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
	)

	if err != nil {
		logx.Errorf("AddListener: Error=%+v", err)

		return err
	}

	logx.Infof("AddListener: newId=%d", newId)

	return nil
}

func AddCluster(data requester.AddClusterRequest) error {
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
			"cluster_name":        data.ClusterName,
			"service_name":        data.ServiceName,
			"protocol":            data.Protocol,
			"discover_type":       data.DiscoverType,
			"host_write_literal":  data.HostWriteLiteral,
			"health_check_uri":    data.HealthCheckUri,
			"health_check_enable": data.HealthCheckEnable,
			"description":         data.Description,
			"created_at":          utils.Now(),
			"last_updated_at":     utils.Now(),
		},
	); err != nil {
		logx.Errorf("AddCluster: Error=%+v", err)
		tx.Rollback()

		return err
	}

	if err := SaveEndpoints(ctx, data.ClusterName, data.IpConfigs...); err != nil {
		tx.Rollback()

		return err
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

func SaveRoute(routeName string, data map[string]*types.RouteSpec) (int64, error) {
	ctx, cancelFunc := context.WithTimeout(context.Background(), time.Second*10)

	defer cancelFunc()

	routes := make([]map[string]any, 0)

	for _, v := range data {
		routes = append(routes, gin.H{
			"route_name":         routeName,
			"cluster_name":       v.Cluster,
			"service_name":       v.ServiceName,
			"protocol":           v.Protocol,
			"host_write_literal": v.HostRewrite,
			"route_config":       utils.ToJsonString(v.RouteMapping),
			"created_at":         utils.Now(),
			"last_updated_at":    utils.Now(),
		})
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
