package service

import (
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/records"
)

func LookupListener(tenantID, name string) *conf.ListenerConf {
	if name == "" {
		return nil
	}

	list, _ := SelectListeners(tenantID, &name)

	if len(list) == 0 {
		return nil
	}

	return &list[0]
}

func LookupCluster(tenantID, name string) *conf.ClusterConf {
	if name == "" {
		return nil
	}

	list, _ := SelectClusters(tenantID, &name)
	if len(list) == 0 {
		return nil
	}

	return &list[0]
}

func LookupRoutes(tenantID, name string) []records.RouteRecord {
	if name == "" {
		return nil
	}

	rows, err := SelectRoutesByRouteName(tenantID, name)
	if err != nil || len(rows) == 0 {
		return nil
	}

	return rows
}
