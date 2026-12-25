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

func bumpAfterWrite(tenantID, op, name string) uint64 {
	origin := ""
	if conf.Conf != nil {
		origin = conf.Conf.Server.EffectivePlaneID()
	}

	rev, err := BumpRevision(tenantID, op, name, origin)
	if err != nil {
		logx.Errorf("BumpRevision: tenant=%s op=%s name=%s: %v", tenantID, op, name, err)

		return 0
	}

	return rev
}

func pushAfterWrite(x core.ADSServer, tenantID string) {
	if err := x.PushSnapshot(tenantID); err != nil {
		logx.Errorf("PushSnapshot: tenant=%s: %v", tenantID, err)
	}
}

func PushAddListener(x core.ADSServer, tenantID string, curr *conf.ListenerConf, spec types.ListenerSpec) (*types.ListenerSpec, uint64, error) {
	out, _, err := AddListener(tenantID, curr, spec)

	if err != nil {
		return nil, 0, err
	}

	if out.Protocol == "HTTPs" || out.Protocol == "gRPCs" {
		if ds, qerr := BuildDomainSpecs(tenantID, out.Name, out.RouteName); qerr == nil {
			out.Domains = ds
		}
	}

	rev := bumpAfterWrite(tenantID, "listener.upsert", out.Name)
	pushAfterWrite(x, tenantID)

	return out, rev, nil
}

func PushDelListener(x core.ADSServer, tenantID, listenerName string) (uint64, error) {
	if err := DelListener(tenantID, listenerName); err != nil {
		return 0, err
	}

	rev := bumpAfterWrite(tenantID, "listener.delete", listenerName)
	pushAfterWrite(x, tenantID)

	return rev, nil
}

func PushAddCluster(x core.ADSServer, tenantID string, exists *conf.ClusterConf, existsName string, req requester.AddClusterRequest) (*types.ClusterSpec, uint64, error) {
	cls, edpts, _, err := AddCluster(tenantID, exists, req)

	if err != nil {
		return nil, 0, err
	}

	logx.Infof("PushAddCluster: clusterName=%s, Endpoints=%d", cls.ClusterName, len(edpts))

	rev := bumpAfterWrite(tenantID, "cluster.upsert", cls.ClusterName)
	pushAfterWrite(x, tenantID)

	return cls, rev, nil
}

func PushDelCluster(x core.ADSServer, tenantID, clusterName string) (uint64, error) {
	if err := DelCluster(tenantID, clusterName); err != nil {
		return 0, err
	}

	rev := bumpAfterWrite(tenantID, "cluster.delete", clusterName)
	pushAfterWrite(x, tenantID)

	return rev, nil
}

func PushAddRoute(x core.ADSServer, tenantID, existsRoute string, req requester.AddRouteRequest) (string, uint64, error) {
	routeName, _, err := AddRoute(tenantID, existsRoute, req)

	if err != nil {
		return routeName, 0, err
	}

	rev := bumpAfterWrite(tenantID, "route.upsert", routeName)
	pushAfterWrite(x, tenantID)

	return routeName, rev, nil
}

func PushDelRoute(x core.ADSServer, tenantID, routeName string) (uint64, error) {
	if err := DelRoute(tenantID, routeName); err != nil {
		return 0, err
	}

	rev := bumpAfterWrite(tenantID, "route.delete", routeName)
	pushAfterWrite(x, tenantID)

	return rev, nil
}

func PushAddEndpoint(x core.ADSServer, tenantID, clusterName string, payload types.EndpointSpec) (uint64, error) {
	clss, err := SelectClusterByName(tenantID, clusterName)

	if err != nil {
		return 0, err
	}

	if clss == nil {
		return 0, fmt.Errorf("clusterName not exists: %s", clusterName)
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
		return 0, err
	}

	if delErr := DeleteEndpoints(clusterName, endpoints); delErr != nil {
		logx.Errorf("DeleteEndpoints: %v", delErr)
	}

	rev := bumpAfterWrite(tenantID, "endpoint.upsert", clusterName)
	pushAfterWrite(x, tenantID)

	return rev, nil
}
