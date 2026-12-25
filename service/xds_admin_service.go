package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/samber/lo"
	"google.golang.org/protobuf/encoding/protojson"

	adminv3 "github.com/envoyproxy/go-control-plane/envoy/admin/v3"
	clusterv3 "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	endpointv3 "github.com/envoyproxy/go-control-plane/envoy/config/endpoint/v3"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/nodereg"
	"xds-envoy-plane/entities"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/httpx"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/utils"
)

func QueryMetadata(server string) (*core.NodeInfo, error) {
	aprUrl := fmt.Sprintf("http://%s", strings.TrimPrefix(server, "http://"))
	resp, err := http.Get(aprUrl + "/server_info")

	if err != nil {

		return nil, err
	}

	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)

	if err != nil {
		return nil, err
	}

	_info := &entities.ServerInfo{}

	if err := json.Unmarshal(body, _info); err != nil {
		return nil, err
	}

	_version := _info.Node.UserAgentBuildVersion.Version

	extractMetadata := func(node entities.NodeInfo, field string) string {
		meta := node.Metadata

		if meta == nil {
			return ""
		}

		if val, ok := meta[field]; ok {
			return val.(string)
		}

		return ""
	}

	info := &core.NodeInfo{
		TenantID:         extractMetadata(_info.Node, "tenant_id"),
		NodeID:           _info.Node.ID,
		BuildVersion:     fmt.Sprintf("%d.%d.%d", _version.MajorNumber, _version.MinorNumber, _version.Patch),
		Region:           _info.Node.Locality.Region,
		Zone:             _info.Node.Locality.Zone,
		SubZone:          _info.Node.Locality.SubZone,
		ListenersInside:  extractMetadata(_info.Node, "listeners_inside"),
		ListenersOutside: extractMetadata(_info.Node, "listeners_outside"),
	}
	if conf.Conf != nil {
		info.PlaneID = conf.Conf.Server.EffectivePlaneID()
	}
	nodereg.AttachPlaneURLs(info)

	return info, nil
}

// QueryHealthyEndpoints 通过 Envoy admin /clusters 查询某个 cluster 当前健康的 host（运行时状态，非数据库配置）。
// 只请求 /clusters，不拉 config_dump，开销远小于 QueryClusters。
func QueryHealthyEndpoints(server string, clusterName string) ([]entities.HostStatus, error) {
	aprUrl := fmt.Sprintf("http://%s/clusters?format=json", strings.TrimPrefix(server, "http://"))

	body, err := httpx.HttpGet(aprUrl)

	if err != nil {
		return nil, err
	}

	var resp entities.ClusterStatsResponse

	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}

	out := make([]entities.HostStatus, 0)

	for _, cs := range resp.ClusterStatuses {
		if cs.Name != clusterName {
			continue
		}

		for _, h := range cs.HostStatuses {
			if h.HealthStatus.Healthy() {
				out = append(out, h)
			}
		}
	}

	return out, nil
}

func QueryClusters(server string) ([]entities.ClusterStatus, error) {
	aprUrl1 := fmt.Sprintf("http://%s/clusters?format=json", strings.TrimPrefix(server, "http://"))

	bytes1, err2 := httpx.HttpGet(aprUrl1)

	if err2 != nil {

		return nil, err2
	}

	var result1 map[string]any

	if err := json.Unmarshal(bytes1, &result1); err != nil {

		return nil, err
	}

	var clusterStatsResponse *entities.ClusterStatsResponse

	if err := json.Unmarshal(bytes1, &clusterStatsResponse); err != nil {
		logx.Errorf("Error=%+v", err)

		return nil, err
	}

	aprUr2 := fmt.Sprintf("http://%s/config_dump?include_eds", strings.TrimPrefix(server, "http://"))

	bytes2, err2 := httpx.HttpGet(aprUr2)

	if err2 != nil {

		return nil, err2
	}

	var result2 map[string]any

	if err := json.Unmarshal(bytes2, &result2); err != nil {

		return nil, err
	}

	raw, ok := result2["configs"].([]any)

	if !ok {
		return nil, fmt.Errorf("config_dump missing configs array")
	}

	// healthStatusMap := make(map[string]bool, 0)

	for _, c := range raw {
		configsMap, ok := c.(map[string]any)

		if !ok {
			continue
		}

		if configsMap["@type"] == "type.googleapis.com/envoy.admin.v3.ClustersConfigDump" {
			clusterJsonString := utils.ToJsonString(configsMap)

			var clusterDump adminv3.ClustersConfigDump

			err := protojson.UnmarshalOptions{DiscardUnknown: true}.Unmarshal([]byte(clusterJsonString), &clusterDump)

			if err != nil {
				return nil, fmt.Errorf("unmarshal ClustersConfigDump: %w", err)
			}

			for _, item := range clusterDump.StaticClusters {
				cluster := new(clusterv3.Cluster)
				err := item.Cluster.UnmarshalTo(cluster)

				if err != nil {
					logx.Errorf("skip static cluster: %+v", err)

					continue
				}

				for i := range clusterStatsResponse.ClusterStatuses {
					if clusterStatsResponse.ClusterStatuses[i].Name == cluster.Name {
						clusterStatsResponse.ClusterStatuses[i].ClusterType = cluster.GetType().String()
					}
				}
			}

			for _, item := range clusterDump.DynamicActiveClusters {
				cluster := new(clusterv3.Cluster)
				err := item.Cluster.UnmarshalTo(cluster)

				if err != nil {
					logx.Errorf("skip dynamic cluster: %+v", err)

					continue
				}

				for i := range clusterStatsResponse.ClusterStatuses {
					if clusterStatsResponse.ClusterStatuses[i].Name == cluster.Name {
						clusterStatsResponse.ClusterStatuses[i].ClusterType = cluster.GetType().String()
					}
				}

				if cluster.GetMetadata() != nil && cluster.GetMetadata().FilterMetadata != nil {
					for k, v := range cluster.GetMetadata().FilterMetadata {
						if k == "als.access_log.cl" {
							for fk, fv := range v.GetFields() {
								if fk == "ServiceName" {
									for i := range clusterStatsResponse.ClusterStatuses {
										if clusterStatsResponse.ClusterStatuses[i].Name == cluster.Name {
											clusterStatsResponse.ClusterStatuses[i].ServiceName = fv.GetStringValue()
											clusterStatsResponse.ClusterStatuses[i].ClusterType = cluster.GetType().String()
										}
									}
								}
							}
						}
					}
				}

				for i := range clusterStatsResponse.ClusterStatuses {
					clusterName := clusterStatsResponse.ClusterStatuses[i].Name

					if clusterName != cluster.Name {
						continue
					}

					hostStatuses := clusterStatsResponse.ClusterStatuses[i].HostStatuses

					if len(hostStatuses) == 0 && cluster.LoadAssignment != nil && len(cluster.LoadAssignment.Endpoints) > 0 {
						first_edpt := cluster.LoadAssignment.Endpoints[0]

						hs := make([]entities.HostStatus, 0)

						for _, lb_edpt := range first_edpt.LbEndpoints {
							if lb_edpt.GetEndpoint() != nil && lb_edpt.GetEndpoint().Address != nil && lb_edpt.GetEndpoint().Address.GetSocketAddress() != nil {
								address := lb_edpt.GetEndpoint().Address.GetSocketAddress().GetAddress()
								port_value := lb_edpt.GetEndpoint().Address.GetSocketAddress().GetPortValue()

								hs = append(
									hs, entities.HostStatus{
										Hostname: address,
										Address: entities.Address{
											SocketAddress: entities.SocketAddress{
												Address:   address,
												PortValue: int(port_value),
											},
										},
									},
								)
							}
						}

						clusterStatsResponse.ClusterStatuses[i].HostStatuses = hs
					}
				}
			}
		}

		if configsMap["@type"] == "type.googleapis.com/envoy.admin.v3.EndpointsConfigDump" {
			clusterJsonString := utils.ToJsonString(configsMap)

			var endpointDump adminv3.EndpointsConfigDump

			err := protojson.UnmarshalOptions{DiscardUnknown: true}.Unmarshal([]byte(clusterJsonString), &endpointDump)

			if err != nil {
				return nil, fmt.Errorf("unmarshal EndpointsConfigDump: %w", err)
			}

			for _, item := range endpointDump.StaticEndpointConfigs {
				edpt := new(endpointv3.ClusterLoadAssignment)
				err := item.EndpointConfig.UnmarshalTo(edpt)
				clusterName := edpt.ClusterName

				if err != nil {
					continue
				}

				for _, locality := range edpt.Endpoints {
					for _, lbEndpoint := range locality.LbEndpoints {
						address := lbEndpoint.GetEndpoint().GetAddress().GetSocketAddress().GetAddress()
						port := lbEndpoint.GetEndpoint().GetAddress().GetSocketAddress().GetPortValue()

						if lbEndpoint.Metadata != nil {
							if md, ok := lbEndpoint.Metadata.FilterMetadata["edpt.envoy.lb"]; ok {
								if v, ok := md.Fields["protocol"]; ok {
									for _, item := range clusterStatsResponse.ClusterStatuses {
										if item.Name == clusterName {
											for _index := range item.HostStatuses {
												address2 := item.HostStatuses[_index].Address.SocketAddress.Address
												port2 := item.HostStatuses[_index].Address.SocketAddress.PortValue

												if address == address2 && port == uint32(port2) {
													protocol := v.GetStringValue()
													item.HostStatuses[_index].Protocal = protocol
												}
											}
										}
									}
								}
							}
							if md, ok := lbEndpoint.Metadata.FilterMetadata["envoy.lb"]; ok {
								if v, ok := md.Fields["role"]; ok {
									for _, item := range clusterStatsResponse.ClusterStatuses {
										if item.Name == clusterName {
											for _index := range item.HostStatuses {
												address2 := item.HostStatuses[_index].Address.SocketAddress.Address
												port2 := item.HostStatuses[_index].Address.SocketAddress.PortValue

												if address == address2 && port == uint32(port2) {
													item.HostStatuses[_index].LbRole = v.GetStringValue()
												}
											}
										}
									}
								}
							}
						}
					}
				}
			}

			for _, item := range endpointDump.DynamicEndpointConfigs {
				edpt := new(endpointv3.ClusterLoadAssignment)
				err := item.EndpointConfig.UnmarshalTo(edpt)
				clusterName := edpt.ClusterName

				if err != nil {
					continue
				}

				for _, locality := range edpt.Endpoints {
					for _, lbEndpoint := range locality.LbEndpoints {
						address := lbEndpoint.GetEndpoint().GetAddress().GetSocketAddress().GetAddress()
						port := lbEndpoint.GetEndpoint().GetAddress().GetSocketAddress().GetPortValue()

						if lbEndpoint.Metadata != nil {
							if md, ok := lbEndpoint.Metadata.FilterMetadata["edpt.envoy.lb"]; ok {
								if v, ok := md.Fields["protocol"]; ok {
									for _, item := range clusterStatsResponse.ClusterStatuses {
										if item.Name == clusterName {
											for _index := range item.HostStatuses {
												address2 := item.HostStatuses[_index].Address.SocketAddress.Address
												port2 := item.HostStatuses[_index].Address.SocketAddress.PortValue

												if address == address2 && port == uint32(port2) {
													protocol := v.GetStringValue()
													item.HostStatuses[_index].Protocal = protocol
												}
											}
										}
									}
								}
							}
							if md, ok := lbEndpoint.Metadata.FilterMetadata["envoy.lb"]; ok {
								if v, ok := md.Fields["role"]; ok {
									for _, item := range clusterStatsResponse.ClusterStatuses {
										if item.Name == clusterName {
											for _index := range item.HostStatuses {
												address2 := item.HostStatuses[_index].Address.SocketAddress.Address
												port2 := item.HostStatuses[_index].Address.SocketAddress.PortValue

												if address == address2 && port == uint32(port2) {
													item.HostStatuses[_index].LbRole = v.GetStringValue()
												}
											}
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}

	return clusterStatsResponse.ClusterStatuses, nil
}

func QueryConfig(server string) ([]entities.ListenerSpec, []entities.RouteConfiguration, error) {
	aprUrl := fmt.Sprintf("http://%s/config_dump?include_eds", strings.TrimPrefix(server, "http://"))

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

	ff := func(listenersMap map[string]any, listenerType string) *entities.ListenerSpec {
		if l, ok := listenersMap["listener"].(map[string]any); ok {
			protocol, domains := getListenerProtocols(l["name"].(string), l)

			e := entities.ListenerSpec{
				ListenerType:  listenerType,
				ListenerName:  l["name"].(string),
				SocketAddress: getListenerAddress(l),
				RouteNames:    getListenerRouteConfig(l),
				Protocol:      protocol,
				DomainNames:   domains,
			}

			return &e
		}

		return nil
	}

	for _, c := range raw {
		configsMap, ok := c.(map[string]any)

		if !ok {
			continue
		}

		if configsMap["@type"] == "type.googleapis.com/envoy.admin.v3.ListenersConfigDump" {
			if raw, ok := configsMap["static_listeners"].([]any); ok {
				for _, c := range raw {
					if listenersMap, ok := c.(map[string]any); ok {
						if e := ff(listenersMap, "static"); e != nil {
							listeners = append(listeners, *e)
						}
					}
				}
			}

			if raw, ok := configsMap["dynamic_listeners"].([]any); ok {
				for _, c := range raw {
					if listenersMap, ok := c.(map[string]any); ok {
						if as, ok := listenersMap["active_state"].(map[string]any); ok {
							if e := ff(as, "dynamic"); e != nil {
								listeners = append(listeners, *e)
							}
						}
					}
				}
			}
		}

		if configsMap["@type"] == "type.googleapis.com/envoy.admin.v3.RoutesConfigDump" {
			routeJsonString := utils.ToJsonString(configsMap)

			var result entities.RoutesConfigDump

			if err := json.Unmarshal([]byte(routeJsonString), &result); err != nil {

				return nil, nil, err
			}

			for _, item := range result.StaticRouteConfigs {
				for i := range item.RouteConfig.VirtualHosts {
					for j := range item.RouteConfig.VirtualHosts[i].Routes {
						if item.RouteConfig.VirtualHosts[i].Routes[j].Match.Path == "/favicon.ico" {
							// ...
						}
					}
				}

				routes = append(routes, item.RouteConfig)
			}

			for _, item := range result.DynamicRouteConfigs {
				for i := range item.RouteConfig.VirtualHosts {
					for j := range item.RouteConfig.VirtualHosts[i].Routes {
						if item.RouteConfig.VirtualHosts[i].Routes[j].Match != nil && item.RouteConfig.VirtualHosts[i].Routes[j].Match.Headers != nil {
							if item.RouteConfig.VirtualHosts[i].Routes[j].Match.Prefix == "/" || item.RouteConfig.VirtualHosts[i].Routes[j].Match.Prefix == "" {
								_headers := item.RouteConfig.VirtualHosts[i].Routes[j].Match.Headers.([]any)

								for k := range _headers {
									matcher := _headers[k].(map[string]any)
									_name := ""
									_match := ""

									if name, ok := matcher["name"]; ok {
										_name = name.(string)
									}

									if string_match, ok := matcher["string_match"]; ok {
										if string_match.(map[string]any)["safe_regex"] != nil {
											_sstring := string_match.(map[string]any)["safe_regex"].(map[string]any)
											_match = _sstring["regex"].(string)
										}
									}

									if _name != "" && _match != "" && _name == "network" {
										if strings.Contains(_match, "|") && strings.Contains(_match, ")") {
											_i := strings.Index(_match, "|") + 1
											_j := strings.LastIndex(_match, ")")

											item.RouteConfig.VirtualHosts[i].Routes[j].Match.Prefix = _match[_i:_j]
										} else {
											item.RouteConfig.VirtualHosts[i].Routes[j].Match.Prefix = _match
										}

										item.RouteConfig.VirtualHosts[i].Routes[j].Route.PrefixRewrite = "/"
									}
								}
							}
						}
					}
				}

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

func getListenerProtocols(listenerName string, l map[string]any) (string, string) {
	filterChainsAny := l["filter_chains"].([]any)

	var protocols = make([]string, 0)
	var domains = make([]string, 0)

	for _, c := range filterChainsAny {
		filterChainsMap, ok := c.(map[string]any)

		if !ok {

			continue
		}

		filter_chain_match, ok := filterChainsMap["filter_chain_match"].(map[string]any)

		if !ok {

			continue
		}

		transport_protocol, ok := filter_chain_match["transport_protocol"].(string)

		if !ok {

			continue
		}

		if server_names, ok := filter_chain_match["server_names"].([]any); ok {
			for _, domain := range server_names {
				domains = append(domains, domain.(string))
			}
		} else {
			// logx.Infof("getListenerProtocols: name=%s, transport_protocol=%s, server_names=%v", listenerName, transport_protocol, filter_chain_match["server_names"])
		}

		if transport_protocol == "tls" {
			protocols = append(protocols, "HTTPs")
		}

		if transport_protocol == "raw_buffer" {
			protocols = append(protocols, "HTTP")
		}
	}

	if len(protocols) > 0 {
		_protocols := make([]string, 0)

		if slices.Contains(protocols, "HTTP") {
			_protocols = append(_protocols, "HTTP")
		}

		if slices.Contains(protocols, "HTTPs") {
			_protocols = append(_protocols, "HTTPs")
		}

		return strings.Join(_protocols, "+"), strings.Join(domains, ",")
	}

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
				return "HTTP", strings.Join(domains, ",")
			}
		}
	}

	return "", strings.Join(domains, ",")
}
