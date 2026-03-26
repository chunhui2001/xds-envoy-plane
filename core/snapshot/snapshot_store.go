package snapshot

import (
	"maps"

	"github.com/envoyproxy/go-control-plane/pkg/cache/types"
)

type TypeURL string

type ResourceStore struct {
	resources map[TypeURL]map[string]types.Resource
}

func NewResourceStore() *ResourceStore {
	return &ResourceStore{
		resources: make(map[TypeURL]map[string]types.Resource),
	}
}

func (s *ResourceStore) AddResource(typeURL string, resourceName string, r types.Resource) {
	if _, ok := s.resources[TypeURL(typeURL)]; !ok {
		s.resources[TypeURL(typeURL)] = make(map[string]types.Resource)
	}

	s.resources[TypeURL(typeURL)][resourceName] = r
}

func (s *ResourceStore) RemoveResource(
	typeURL string,
	resourceName string,
) {
	if _, ok := s.resources[TypeURL(typeURL)]; !ok {
		return
	}

	delete(s.resources[TypeURL(typeURL)], resourceName)
}

func (s *ResourceStore) SnapshotResources() map[TypeURL]map[string]types.Resource {
	copy := make(map[TypeURL]map[string]types.Resource)

	for k, v := range s.resources {
		m := make(map[string]types.Resource)
		maps.Copy(m, v)
		copy[k] = m
	}

	return copy
}
