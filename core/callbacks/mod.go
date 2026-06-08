package callbacks

import (
	"fmt"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"

	"xds-envoy-plane/core"
)

func CreateConnector(streamID int64, node *corev3.Node) *core.NodeInfo {
	if node == nil {
		return nil
	}

	version := node.GetUserAgentVersion()
	// name := node.GetUserAgentName()
	region := node.Locality.Region
	zone := node.Locality.Zone
	subzone := node.Locality.SubZone

	if version == "" && node.GetUserAgentBuildVersion() != nil {
		v := node.GetUserAgentBuildVersion().Version

		version = fmt.Sprintf("%d.%d.%d", v.GetMajorNumber(), v.GetMinorNumber(), v.GetPatch())
	}

	nodeID := node.GetId()

	info := &core.NodeInfo{
		TenantID: extractTenantID(node),
		StreamID: streamID,
		NodeID:   nodeID,
	}

	// info.ServerAddr = extractServerPort(node)
	// info.AdminAddr = extractAdminAddr(node)
	info.Connected = true
	info.LastSeen = time.Now()
	info.BuildVersion = version
	info.Region = region
	info.Zone = zone
	info.SubZone = subzone

	info.ListenersInside = extractListenersInside(node)
	info.ListenersOutside = extractListenersOutside(node)

	return info
}

func extractTenantID(node *corev3.Node) string {
	meta := node.GetMetadata()

	if meta == nil {
		return ""
	}

	fields := meta.GetFields()

	tenantID, ok1 := fields["tenant_id"]

	if !ok1 {
		return ""
	}

	return tenantID.GetStringValue()
}

func extractAdminAddr(node *corev3.Node) string {
	meta := node.GetMetadata()

	if meta == nil {
		return ""
	}

	fields := meta.GetFields()

	hostVal, ok1 := fields["admin_host"]
	portVal, ok2 := fields["admin_port"]

	if !ok1 || !ok2 {
		return ""
	}

	host := hostVal.GetStringValue()
	port := portVal.GetNumberValue()

	if host == "" || port == 0 {
		return ""
	}

	return fmt.Sprintf("%s:%d", host, int(port))
}

func extractServerPort(node *corev3.Node) string {
	meta := node.GetMetadata()

	if meta == nil {
		return ""
	}

	fields := meta.GetFields()

	hostVal, ok1 := fields["server_host"]
	portVal, ok2 := fields["server_port"]

	if !ok1 || !ok2 {
		return ""
	}

	host := hostVal.GetStringValue()
	port := portVal.GetNumberValue()

	if host == "" || port == 0 {
		return ""
	}

	return fmt.Sprintf("%s:%d", host, int(port))
}

func extractListenersOutside(node *corev3.Node) string {
	meta := node.GetMetadata()

	if meta == nil {
		return ""
	}

	fields := meta.GetFields()

	hostVal, ok1 := fields["listeners_outside"]

	if !ok1 {
		return ""
	}

	return hostVal.GetStringValue()
}

func extractListenersInside(node *corev3.Node) string {
	meta := node.GetMetadata()

	if meta == nil {
		return ""
	}

	fields := meta.GetFields()

	hostVal, ok1 := fields["listeners_inside"]

	if !ok1 {
		return ""
	}

	return hostVal.GetStringValue()
}
