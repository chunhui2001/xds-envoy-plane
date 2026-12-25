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
	region := node.Locality.Region
	zone := node.Locality.Zone
	subzone := node.Locality.SubZone

	if version == "" && node.GetUserAgentBuildVersion() != nil {
		v := node.GetUserAgentBuildVersion().Version

		version = fmt.Sprintf("%d.%d.%d", v.GetMajorNumber(), v.GetMinorNumber(), v.GetPatch())
	}

	info := &core.NodeInfo{
		TenantID:         extractMetaString(node, "tenant_id"),
		StreamID:         streamID,
		NodeID:           node.GetId(),
		Connected:        true,
		LastSeen:         time.Now(),
		BuildVersion:     version,
		Region:           region,
		Zone:             zone,
		SubZone:          subzone,
		ListenersInside:  extractMetaString(node, "listeners_inside"),
		ListenersOutside: extractMetaString(node, "listeners_outside"),
	}

	return info
}

func extractMetaString(node *corev3.Node, key string) string {
	meta := node.GetMetadata()
	if meta == nil {
		return ""
	}

	val, ok := meta.GetFields()[key]
	if !ok {
		return ""
	}

	return val.GetStringValue()
}
