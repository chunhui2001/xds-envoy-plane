package snapshot

import (
	"xds-envoy-plane/pkg/logx"

	cachev3 "github.com/envoyproxy/go-control-plane/pkg/cache/v3"
)

type DeltaSnapshotManager struct {
	cache cachev3.Cache
}

func NewDeltaSnapshotManager(cache cachev3.Cache) *DeltaSnapshotManager {
	return &DeltaSnapshotManager{
		cache: cache,
	}
}

func (m *DeltaSnapshotManager) OnStreamRequest(nodeID string) error {
	logx.Infof("📥 OnStreamRequest: nodeID=%s", nodeID)

	return nil
}
