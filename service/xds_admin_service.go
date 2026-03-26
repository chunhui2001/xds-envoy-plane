package service

import (
	"encoding/json"
	"fmt"
	"github.com/samber/lo"

	"xds-envoy/entities"
	"xds-envoy/pkg/httpx"
	"xds-envoy/pkg/logx"
	"xds-envoy/pkg/utils"
)

func QueryClusters(server string) ([]entities.ClusterStatus, error) {
	aprUrl := fmt.Sprintf("http://%s/clusters?format=json", server)

	bytes, err := httpx.HttpGet(aprUrl)

	if err != nil {

		return nil, err
	}

	var result map[string]any

	if err := json.Unmarshal(bytes, &result); err != nil {

		return nil, err
	}

	var clusterStatsResponse entities.ClusterStatsResponse

	if err := json.Unmarshal(bytes, &clusterStatsResponse); err != nil {
		logx.Errorf("Error=%+v", err)

		return nil, err
	}

	return clusterStatsResponse.ClusterStatuses, nil
}

func QueryConfig(server string) ([]entities.ListenerSpec, []entities.RouteConfiguration, error) {
	aprUrl := fmt.Sprintf("http://%s/config_dump", server)

	bytes, err := httpx.HttpGet(aprUrl)

	if err != nil {

		return nil, nil, err
	}

	var result map[string]any

	if err := json.Unmarshal(bytes, &result); err != nil {

		return nil, nil, err
	}

	raw, ok := result["configs"].([]any)

	if !ok {
		panic("type error")
	}

	listeners := make([]entities.ListenerSpec, 0)
	routes := make([]entities.RouteConfiguration, 0)

	for _, c := range raw {
		clusterMap, ok := c.(map[string]any)

		if !ok {
			continue
		}

		if clusterMap["@type"] == "type.googleapis.com/envoy.admin.v3.ListenersConfigDump" {
			if raw, ok := clusterMap["static_listeners"].([]any); ok {
				for _, c := range raw {
					if listenersMap, ok := c.(map[string]any); ok {
						if l, ok := listenersMap["listener"].(map[string]any); ok {
							e := entities.ListenerSpec{
								ListererType:  "static",
								ListenerName:  l["name"].(string),
								SocketAddress: getListenerAddress(l),
								RouteNames:    getListenerRouteConfig(l),
							}

							listeners = append(listeners, e)
						}
					}
				}
			}

			if raw, ok := clusterMap["dynamic_listeners"].([]any); ok {
				for _, c := range raw {
					if listenersMap, ok := c.(map[string]any); ok {
						if as, ok := listenersMap["active_state"].(map[string]any); ok {
							if l, ok := as["listener"].(map[string]any); ok {
								e := entities.ListenerSpec{
									ListererType:  "dynamic",
									ListenerName:  l["name"].(string),
									SocketAddress: getListenerAddress(l),
									RouteNames:    getListenerRouteConfig(l),
								}

								listeners = append(listeners, e)
							}
						}
					}
				}
			}
		}

		if clusterMap["@type"] == "type.googleapis.com/envoy.admin.v3.RoutesConfigDump" {
			routeJsonString := utils.ToJsonString(clusterMap)

			var result entities.RoutesConfigDump

			if err := json.Unmarshal([]byte(routeJsonString), &result); err != nil {

				return nil, nil, err
			}

			for _, item := range result.StaticRouteConfigs {
				routes = append(routes, item.RouteConfig)
			}

			for _, item := range result.DynamicRouteConfigs {
				routes = append(routes, item.RouteConfig)
			}
		}
	}

	for i, route := range routes {
		for _, lis := range listeners {
			if route.Name == lis.RouteNames {
				routes[i].ListenerName = lis.ListenerName
				routes[i].ListenerAddress = lis.SocketAddress
			}
		}
	}

	routes = lo.Filter(routes, func(n entities.RouteConfiguration, _ int) bool {
		return n.ListenerAddress != "" && n.ListenerName != ""
	})

	return listeners, routes, nil
}

func getListenerAddress(l map[string]any) string {
	addressAny := l["address"].(map[string]any)["socket_address"].(map[string]any)

	return fmt.Sprintf("%s:%.0f", addressAny["address"], addressAny["port_value"])
}

func getListenerRouteConfig(l map[string]any) string {
	filterChainsAny := l["filter_chains"].([]any)
	routeName := ""
	var filterMap map[string]any = nil

	for _, c := range filterChainsAny {
		filterChainsMap, ok := c.(map[string]any)

		if !ok {

			continue
		}

		filters, ok := filterChainsMap["filters"].([]any)

		if !ok {

			continue
		}

		for _, c := range filters {
			_map, ok := c.(map[string]any)

			if !ok {

				continue
			}

			_name, ok := _map["name"].(string)

			if !ok {

				continue
			}

			if _name == "envoy.filters.network.http_connection_manager" {
				filterMap = _map

				break
			}
		}

		if filterMap != nil {
			break
		}

	}

	if filterMap != nil {
		typedConfig, ok := filterMap["typed_config"].(map[string]any)

		if !ok {

			return routeName
		}

		routeConfig, ok := typedConfig["route_config"].(map[string]any)

		if ok {
			routeName = routeConfig["name"].(string)
		}

		rdsConfig, ok := typedConfig["rds"].(map[string]any)

		if ok {
			routeName = rdsConfig["route_config_name"].(string)
		}
	}

	return routeName
}
