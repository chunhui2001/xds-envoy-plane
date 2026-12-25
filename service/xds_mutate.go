package service

import (
	"context"
	"fmt"
	"time"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/notify"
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

func afterWrite(x core.ADSServer, tenantID, op, name string, rev uint64) {
	origin := ""
	if conf.Conf != nil {
		origin = conf.Conf.Server.EffectivePlaneID()
	}

	if rev == 0 {
		pushAfterWrite(x, tenantID)

		return
	}

	ok := notify.Publish(notify.Event{
		Revision: rev,
		TenantID: tenantID,
		Op:       op,
		Name:     name,
		Origin:   origin,
		TS:       time.Now().Unix(),
	})
	if !ok {
		pushAfterWrite(x, tenantID)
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
	afterWrite(x, tenantID, "listener.upsert", out.Name, rev)

	return out, rev, nil
}

func PushDelListener(x core.ADSServer, tenantID, listenerName string) (uint64, error) {
	if err := DelListener(tenantID, listenerName); err != nil {
		return 0, err
	}

	rev := bumpAfterWrite(tenantID, "listener.delete", listenerName)
	afterWrite(x, tenantID, "listener.delete", listenerName, rev)

	return rev, nil
}

func PushAddCluster(x core.ADSServer, tenantID string, exists *conf.ClusterConf, existsName string, req requester.AddClusterRequest) (*types.ClusterSpec, uint64, error) {
	cls, edpts, _, err := AddCluster(tenantID, exists, req)

	if err != nil {
		return nil, 0, err
	}

	logx.Infof("PushAddCluster: clusterName=%s, Endpoints=%d", cls.ClusterName, len(edpts))

	rev := bumpAfterWrite(tenantID, "cluster.upsert", cls.ClusterName)
	afterWrite(x, tenantID, "cluster.upsert", cls.ClusterName, rev)

	return cls, rev, nil
}

func PushDelCluster(x core.ADSServer, tenantID, clusterName string) (uint64, error) {
	if err := DelCluster(tenantID, clusterName); err != nil {
		return 0, err
	}

	rev := bumpAfterWrite(tenantID, "cluster.delete", clusterName)
	afterWrite(x, tenantID, "cluster.delete", clusterName, rev)

	return rev, nil
}

func PushAddRoute(x core.ADSServer, tenantID, existsRoute string, req requester.AddRouteRequest) (string, uint64, error) {
	var (
		routeName string
		rev       uint64
	)

	err := withExpectedRevision(tenantID, req.BaseRevision, func() error {
		var err error
		routeName, _, err = AddRoute(tenantID, existsRoute, req)
		if err != nil {
			return err
		}
		rev = bumpAfterWrite(tenantID, "route.upsert", routeName)

		return nil
	})
	if err != nil {
		return routeName, 0, err
	}

	afterWrite(x, tenantID, "route.upsert", routeName, rev)

	return routeName, rev, nil
}

func PushDelRoute(x core.ADSServer, tenantID, routeName string) (uint64, error) {
	if err := DelRoute(tenantID, routeName); err != nil {
		return 0, err
	}

	rev := bumpAfterWrite(tenantID, "route.delete", routeName)
	afterWrite(x, tenantID, "route.delete", routeName, rev)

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
	afterWrite(x, tenantID, "endpoint.upsert", clusterName, rev)

	return rev, nil
}
