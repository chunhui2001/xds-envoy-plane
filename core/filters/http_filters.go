package filters

import (
	"strings"

	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"

	"xds-envoy-plane/pkg/logx"
)

// DefaultHTTPFilterNames is the production HCM chain when listener.filters is empty.
func DefaultHTTPFilterNames() []string {
	return []string{"AuthzFilter", "RlsFilter", "ExtRewriteFilter"}
}

const (
	AlsSidecarName   = "AlsSidecar"
	AlsLogFileName   = "AlsLogFile"
	AlsLogStdoutName = "AlsLogStdout"
	AlsFilterLegacy  = "AlsFilter"
	ShadowFilterName = "ShadowFilter"
	ShadowCluster    = "shadow-service"
)

// AvailableHTTPFilterNames is the selectable HCM catalog (RBAC is driven by allow/block strings).
func AvailableHTTPFilterNames() []string {
	return []string{
		"AuthzFilter",
		"RlsFilter",
		"ExtRewriteFilter",
		"ExtProcFilter",
		"CompressorFilter",
		"MaxRequestBytesFilter",
		"LuaRpcFilter",
		"LuaHeaderFilter",
		"LuaTargetClusterFilter",
		"LuaInjectHeaderFilter",
	}
}

// AvailableListenerFilterNames is the listener form catalog: HTTP filters plus ALS / shadow switches.
func AvailableListenerFilterNames() []string {
	return append(AvailableHTTPFilterNames(), AlsSidecarName, AlsLogFileName, AlsLogStdoutName, ShadowFilterName)
}

func selectedFilterSet(names []string) map[string]struct{} {
	selected := make(map[string]struct{}, len(names))

	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}

		if name == AlsFilterLegacy {
			name = AlsSidecarName
		}

		selected[name] = struct{}{}
	}

	return selected
}

func pickCatalog(names []string, catalog []string) []string {
	selected := selectedFilterSet(names)
	out := make([]string, 0, len(selected))

	for _, name := range catalog {
		if _, ok := selected[name]; ok {
			out = append(out, name)
		}
	}

	return out
}

// CanonicalHTTPFilterNames keeps known listener option names in catalog order and drops unknowns.
func CanonicalHTTPFilterNames(names []string) []string {
	return pickCatalog(names, AvailableListenerFilterNames())
}

func IsEmptyFilters(names []string) bool {
	return len(selectedFilterSet(names)) == 0
}

func hasListenerExtra(names []string, extra string) bool {
	if IsEmptyFilters(names) {
		return false
	}

	_, ok := selectedFilterSet(names)[extra]

	return ok
}

// HasAlsSidecar is true when AlsSidecar (or legacy AlsFilter) is selected.
func HasAlsSidecar(names []string) bool {
	return hasListenerExtra(names, AlsSidecarName)
}

func HasAlsLogFile(names []string) bool {
	return hasListenerExtra(names, AlsLogFileName)
}

func HasAlsLogStdout(names []string) bool {
	return hasListenerExtra(names, AlsLogStdoutName)
}

// HasShadow is true when ShadowFilter is selected.
func HasShadow(names []string) bool {
	return hasListenerExtra(names, ShadowFilterName)
}

func normalizeFilterName(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	n = strings.ReplaceAll(n, "-", "_")
	n = strings.TrimPrefix(n, "envoy.filters.http.")

	return n
}

// HTTPFilterByName maps YAML / API filter names onto the exported constructors.
// RbacHTTPFilter is a no-op here: HTTP RBAC is driven by allow/block strings on the listener.
func HTTPFilterByName(name, listenerName string) *hcmpb.HttpFilter {
	switch normalizeFilterName(name) {
	case "authzfilter", "ext_authz", "extauthzfilter":
		return ExtAuthzFilter()
	case "rlsfilter", "ratelimit", "rls":
		return RlsFilter(listenerName)
	case "extrewritefilter", "ext_rewrite", "ext_proc_rewrite":
		return ExtRewriteFilter()
	case "extprocfilter", "ext_proc":
		return ExtProcFilter()
	case "luarpcfilter":
		return BuildLuaRpcFilter()
	case "luaheaderfilter":
		return BuildLuaHeaderFilter()
	case "luatargetclusterfilter":
		return BuildLuaTargetClusterFilter()
	case "luainjectheaderfilter", "luagetheadersfilter":
		return BuildLuaGetHeadersFilter()
	case "compressorfilter", "compressor":
		return CompressorFilter()
	case "maxrequestbytesfilter", "buffer":
		return MaxRequestBytesFilter()
	case "rbachttpfilter", "rbac":
		return nil
	case "alsfilter", "als", "alssidecar":
		return nil
	case "alslogfile":
		return nil
	case "alslogstdout":
		return nil
	case "shadowfilter", "shadow":
		return nil
	default:
		logx.Errorf("unknown http filter %q, skipped", name)

		return nil
	}
}
