package nodereg

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc/peer"

	"xds-envoy-plane/core"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/redix"
)

const (
	publicPlanePortEnv = "XDS_PUBLIC_PLANE_PORT"
	publicGRPCPortEnv  = "XDS_PUBLIC_GRPC_PORT"
)

const (
	keyPrefix      = "xds:nodes:"
	StaleAfter     = 45 * time.Second
	HeartbeatEvery = 10 * time.Second
	touchEvery     = 2 * time.Second
)

type record struct {
	PlaneID          string `json:"plane_id"`
	TenantID         string `json:"tenant_id"`
	NodeID           string `json:"node_id"`
	BuildVersion     string `json:"build_version"`
	Region           string `json:"region"`
	Zone             string `json:"zone"`
	SubZone          string `json:"sub_zone"`
	ListenersOutside string `json:"listeners_outside"`
	ListenersInside  string `json:"listeners_inside"`
	LastSeen         int64  `json:"last_seen"`
}

var lastTouch sync.Map // nodeID -> time.Time

func Key(tenantID string) string {
	return keyPrefix + "{" + tenantID + "}"
}

func Touch(n *core.NodeInfo) {
	if n == nil || n.TenantID == "" || n.NodeID == "" {
		return
	}

	now := time.Now()
	if prev, ok := lastTouch.Load(n.NodeID); ok {
		if now.Sub(prev.(time.Time)) < touchEvery {
			return
		}
	}
	lastTouch.Store(n.NodeID, now)

	redix.Ensure()
	if redix.Client == nil {
		return
	}

	n.LastSeen = now
	if n.PlaneID == "" && conf.Conf != nil {
		n.PlaneID = conf.Conf.Server.EffectivePlaneID()
	}
	AttachPlaneURLs(n)

	body, err := json.Marshal(toRecord(n))
	if err != nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := redix.Client.HSet(ctx, Key(n.TenantID), n.NodeID, body).Err(); err != nil {
		logx.Errorf("nodereg touch: tenant=%s node=%s: %v", n.TenantID, n.NodeID, err)
	}
}

func Remove(tenantID, nodeID string) {
	if tenantID == "" || nodeID == "" {
		return
	}

	lastTouch.Delete(nodeID)
	redix.Ensure()
	if redix.Client == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := redix.Client.HDel(ctx, Key(tenantID), nodeID).Err(); err != nil {
		logx.Errorf("nodereg remove: tenant=%s node=%s: %v", tenantID, nodeID, err)
	}
}

func List() []core.NodeInfo {
	redix.Ensure()
	if redix.Client == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var cursor uint64
	out := make([]core.NodeInfo, 0)
	cutoff := time.Now().Add(-StaleAfter)

	for {
		keys, next, err := redix.Client.Scan(ctx, cursor, keyPrefix+"*", 32).Result()
		if err != nil {
			logx.Errorf("nodereg scan: %v", err)

			return out
		}

		for _, key := range keys {
			fields, err := redix.Client.HGetAll(ctx, key).Result()
			if err != nil {
				continue
			}

			for _, raw := range fields {
				n, ok := fromJSON(raw)
				if !ok || n.LastSeen.Before(cutoff) {
					continue
				}

				n.Connected = true
				out = append(out, n)
			}
		}

		cursor = next
		if cursor == 0 {
			break
		}
	}

	return out
}

func Merge(local []core.NodeInfo) []core.NodeInfo {
	return mergeByID(List(), local)
}

// mergeByID：本机仍连着的 node 覆盖 Redis；本机已断开的不能盖掉 Redis 里还活着的登记
// （Envoy 已 failover 到另一副本时，断连那台 UI 仍应能看到数据面）。
func mergeByID(remote, local []core.NodeInfo) []core.NodeInfo {
	byID := make(map[string]core.NodeInfo, len(remote)+len(local))
	for _, n := range remote {
		if n.NodeID == "" {
			continue
		}

		byID[n.NodeID] = n
	}

	for _, n := range local {
		if n.NodeID == "" {
			continue
		}

		if !n.Connected {
			if existing, ok := byID[n.NodeID]; ok && existing.Connected {
				continue
			}
		}

		byID[n.NodeID] = n
	}

	out := make([]core.NodeInfo, 0, len(byID))
	for _, n := range byID {
		out = append(out, n)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].TenantID != out[j].TenantID {
			return out[i].TenantID < out[j].TenantID
		}

		return out[i].NodeID < out[j].NodeID
	})

	return out
}

// ConnectedLocalIP 返回 ADS 连接的本端 IP，也就是 Envoy 实际连上的控制面地址。
func ConnectedLocalIP(ctx context.Context) string {
	if ctx == nil {
		return ""
	}

	p, ok := peer.FromContext(ctx)
	if !ok || p == nil {
		return ""
	}

	return ipFromAddr(p.LocalAddr)
}

func ipFromAddr(addr net.Addr) string {
	if addr == nil {
		return ""
	}

	host := addr.String()
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}

	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
		return ""
	}

	if v4 := ip.To4(); v4 != nil {
		return v4.String()
	}

	return ip.String()
}

// AttachPlaneURLs 丢掉 Envoy metadata 里可能残留的 plane://、grpc://，
// 再按当前承接 ADS 的进程补上。server://、admin:// 仍用数据面自己的地址。
// 有连接本端 IP 时用该 IP，否则回退到 hostname。
func AttachPlaneURLs(n *core.NodeInfo) {
	if n == nil {
		return
	}

	host := strings.TrimSpace(n.ConnectedLocalIP)
	if host == "" {
		var err error
		host, err = os.Hostname()
		if err != nil || strings.TrimSpace(host) == "" {
			host = n.PlaneID
		}
	}

	planePort, grpcPort := 8000, 18100
	if conf.Conf != nil {
		if p := conf.Conf.Server.XdsPlanePort; p > 0 {
			planePort = p
		}
		if p := conf.Conf.Server.XdsServerPort; p > 0 {
			grpcPort = p
		}
	}

	n.ListenersInside = dropSchemes(n.ListenersInside, "plane", "grpc")
	n.ListenersOutside = dropSchemes(n.ListenersOutside, "plane", "grpc")

	if host != "" && planePort > 0 {
		n.ListenersInside = appendURI(n.ListenersInside, fmt.Sprintf("plane://%s:%d", host, planePort))
		n.ListenersInside = appendURI(n.ListenersInside, fmt.Sprintf("grpc://%s:%d", host, grpcPort))
	}

	if p := envPort(publicPlanePortEnv); p > 0 {
		n.ListenersOutside = appendURI(n.ListenersOutside, fmt.Sprintf("plane://127.0.0.1:%d", p))
	}
	if p := envPort(publicGRPCPortEnv); p > 0 {
		n.ListenersOutside = appendURI(n.ListenersOutside, fmt.Sprintf("grpc://127.0.0.1:%d", p))
	}
}

func dropSchemes(list string, schemes ...string) string {
	if strings.TrimSpace(list) == "" {
		return ""
	}

	parts := strings.Split(list, ",")
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}

		skip := false
		for _, scheme := range schemes {
			if strings.HasPrefix(trimmed, scheme+"://") {
				skip = true

				break
			}
		}
		if !skip {
			kept = append(kept, trimmed)
		}
	}

	return strings.Join(kept, ", ")
}

func appendURI(list, item string) string {
	if strings.TrimSpace(list) == "" {
		return item
	}

	return list + ", " + item
}

func envPort(name string) int {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(name)))
	if err != nil || n <= 0 {
		return 0
	}

	return n
}

func toRecord(n *core.NodeInfo) record {
	return record{
		PlaneID:          n.PlaneID,
		TenantID:         n.TenantID,
		NodeID:           n.NodeID,
		BuildVersion:     n.BuildVersion,
		Region:           n.Region,
		Zone:             n.Zone,
		SubZone:          n.SubZone,
		ListenersOutside: n.ListenersOutside,
		ListenersInside:  n.ListenersInside,
		LastSeen:         n.LastSeen.Unix(),
	}
}

func fromJSON(raw string) (core.NodeInfo, bool) {
	var rec record
	if err := json.Unmarshal([]byte(raw), &rec); err != nil || rec.NodeID == "" {
		return core.NodeInfo{}, false
	}

	seen := time.Unix(rec.LastSeen, 0)
	if rec.LastSeen <= 0 {
		seen = time.Time{}
	}

	return core.NodeInfo{
		TenantID:         rec.TenantID,
		NodeID:           rec.NodeID,
		PlaneID:          rec.PlaneID,
		BuildVersion:     rec.BuildVersion,
		Region:           rec.Region,
		Zone:             rec.Zone,
		SubZone:          rec.SubZone,
		Connected:        true,
		LastSeen:         seen,
		ListenersOutside: rec.ListenersOutside,
		ListenersInside:  rec.ListenersInside,
	}, true
}
