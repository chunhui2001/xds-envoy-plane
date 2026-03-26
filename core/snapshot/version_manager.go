package snapshot

// import (
// 	"fmt"
// 	"sync"
// 	"sync/atomic"
// 	"time"
// )

// type VersionManager struct {
// 	mu sync.Mutex
// 	// counter map[string]*int64

// 	counter map[string]map[string]*int64
// }

// func NewVersionManager() *VersionManager {
// 	return &VersionManager{

// 		counter: map[string]map[string]*int64{},
// 	}
// }

// // 获取单调递增版本

// func (v *VersionManager) Next(
// 	nodeID string,
// 	typeURL string,
// ) string {
// 	if v == nil {
// 		panic("VersionManager not initialized")
// 	}

// 	v.mu.Lock()

// 	// node bucket
// 	if _, ok := v.counter[nodeID]; !ok {
// 		v.counter[nodeID] = map[string]*int64{}
// 	}

// 	nodeBucket := v.counter[nodeID]

// 	// resource bucket
// 	if _, ok := nodeBucket[typeURL]; !ok {
// 		var c int64
// 		nodeBucket[typeURL] = &c
// 	}

// 	ptr := nodeBucket[typeURL]

// 	v.mu.Unlock()

// 	version := atomic.AddInt64(ptr, 1)

// 	return fmt.Sprintf(
// 		"%d-%s-%d",
// 		time.Now().UnixMilli(),
// 		shortType(typeURL),
// 		version,
// 	)
// }

// func shortType(typeURL string) string {
// 	switch typeURL {
// 	case "type.googleapis.com/envoy.config.listener.v3.Listener":
// 		return "lds"
// 	case "type.googleapis.com/envoy.config.cluster.v3.Cluster":
// 		return "cds"
// 	case "type.googleapis.com/envoy.config.route.v3.RouteConfiguration":
// 		return "rds"
// 	case "type.googleapis.com/envoy.config.endpoint.v3.ClusterLoadAssignment":
// 		return "eds"
// 	default:
// 		return "xds"
// 	}
// }
