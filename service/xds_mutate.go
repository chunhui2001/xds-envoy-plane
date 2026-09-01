package service

import (
	"context"
	"fmt"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/requester"
)

func PushAddListener(x core.ADSServer, tenantID string, curr *conf.ListenerConf, spec types.ListenerSpec) (*types.ListenerSpec, error) {
	out, updateRoutes, err := AddListener(tenantID, curr, spec)

	if err != nil {
		return nil, err
	}

	if out.Protocol == "HTTPs" || out.Protocol == "gRPCs" {
		if ds, qerr := BuildDomainSpecs(tenantID, out.Name, out.RouteName); qerr == nil {
			out.Domains = ds
		}
	}

	x.AddRDsListener(tenantID, curr, out, updateRoutes)

	return out, nil
}

func PushDelListener(x core.ADSServer, tenantID, listenerName string) error {
	if err := DelListener(tenantID, listenerName); err != nil {
		return err
	}

	x.DelRDsListener(tenantID, listenerName)

	return nil
}

func PushAddCluster(x core.ADSServer, tenantID string, exists *conf.ClusterConf, existsName string, req requester.AddClusterRequest) (*types.ClusterSpec, error) {
	cls, edpts, updateRoute, err := AddCluster(tenantID, exists, req)

	if err != nil {
		return nil, err
	}

	logx.Infof("PushAddCluster: clusterName=%s, Endpoints=%d", cls.ClusterName, len(edpts))

	x.AddCluster(tenantID, existsName, cls, updateRoute, edpts...)

	return cls, nil
}

func PushDelCluster(x core.ADSServer, tenantID, clusterName string) error {
	if err := DelCluster(tenantID, clusterName); err != nil {
		return err
	}

	x.DelCluster(tenantID, clusterName)

	return nil
}

func PushAddRoute(x core.ADSServer, tenantID, existsRoute string, req requester.AddRouteRequest) (string, error) {
	routeName, spec, err := AddRoute(tenantID, existsRoute, req)

	if err != nil {
		return routeName, err
	}

	x.AddRoute(tenantID, routeName, spec...)

	return routeName, nil
}

func PushDelRoute(x core.ADSServer, tenantID, routeName string) error {
	if err := DelRoute(tenantID, routeName); err != nil {
		return err
	}

	x.DelRoute(tenantID, routeName)

	return nil
}

func PushAddEndpoint(x core.ADSServer, tenantID, clusterName string, payload types.EndpointSpec) error {
	clss, err := SelectClusterByName(tenantID, clusterName)

	if err != nil {
		return err
	}

	if clss == nil {
		return fmt.Errorf("clusterName not exists: %s", clusterName)
	}

	endpoints, err := SaveEndpoints(
		context.Background(),
		nil,
		tenantID,
		clusterName,
		requester.IpConfig{
			IpAddress: payload.Address,
			PortValue: int(payload.PortValue),
			Weight:    int(payload.Weight),
			LbRole:    payload.LbRole,
		},
	)

	if err != nil {
		return err
	}

	if delErr := DeleteEndpoints(clusterName, endpoints); delErr != nil {
		logx.Errorf("DeleteEndpoints: %v", delErr)
	}

	x.AddEndpoint(tenantID, clss.DiscoverType, clusterName, clss.Protocol, payload)

	return nil
}
