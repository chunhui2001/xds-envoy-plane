package snapshot

import (
	"github.com/envoyproxy/go-control-plane/pkg/cache/types"
)

type ResourceStore struct {
	resources map[string][]types.Resource // typeURL -> Resource 列表
}

func NewResourceStore() *ResourceStore {
	return &ResourceStore{
		resources: make(map[string][]types.Resource),
	}
}

// AddResource 添加资源到 store
func (s *ResourceStore) AddResource(typeURL string, r types.Resource) {
	s.resources[typeURL] = append(s.resources[typeURL], r)
}

func (s *ResourceStore) SnapshotResources() map[string][]types.Resource {
	return s.resources
}
