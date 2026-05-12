package xds_server

import (
	"context"

	cachev3 "github.com/envoyproxy/go-control-plane/pkg/cache/v3"
	serverv3 "github.com/envoyproxy/go-control-plane/pkg/server/v3"

	"xds-envoy-plane/core/callbacks"
	"xds-envoy-plane/core/snapshot"
	"xds-envoy-plane/entities"
	// "xds-envoy-plane/xds_builder"
)

type SotwServer struct {
	Type         string
	Server       serverv3.Server
	Callback     *callbacks.XdsCallbacks
	Snapshot     *snapshot.SotwSnapshotManager
	nextStreamID int64
}

const nodeID = "tenant-0"

func NewSotwServer() *SotwServer {
	cache := cachev3.NewSnapshotCache(true, cachev3.IDHash{}, nil)
	snap := snapshot.NewSotwSnapshotManager(cache)

	cb := callbacks.NewXdsCallbacks(snap)
	srv := serverv3.NewServer(context.Background(), cache, cb)

	x := &SotwServer{
		Type:     "SotW",
		Server:   srv,
		Callback: cb,
		Snapshot: snap,
	}

	return x
}

func (x *SotwServer) ListEnvoys() []entities.EnvoyInfo {
	return x.Callback.ListEnvoys()
}
