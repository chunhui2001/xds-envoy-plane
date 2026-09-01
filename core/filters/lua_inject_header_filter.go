package filters

import (
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	luapb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/lua/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"google.golang.org/protobuf/types/known/anypb"
)

// LuaGetHeadersFilterName 用独立 filter name，避免和 LuaRpcFilter / LuaHeaderFilter
// （同 typed_config、同名 envoy.filters.http.lua）冲突。
//
// 分两层，且需在 listener 的 HTTP Filters 里勾选 LuaInjectHeaderFilter 才会进 HCM：
//  1. 勾选后本 filter 进入该 RDS listener（HTTPFilterByName → BuildLuaGetHeadersFilter）。
//     默认脚本是空的 envoy_on_request / envoy_on_response，普通流量只多跑一次空 Lua，
//     不会把 header 打出来。未勾选时不进 HCM，也没有这份 Lua 开销。
//  2. 真正回显 header 的 /get 只出现在 NewRoute0 占位 RDS（和 /info、/benchmark 一起）。
//     该 route 用 LuaPerRoute 覆盖默认脚本；未勾选本 filter 时 /get 退回静态 DirectResponse。
//     NewRoute1 / NewRoute2 没有 /get，生产 listener 访问 /get 一般是 404。
const LuaGetHeadersFilterName = "envoy.filters.http.lua.get_headers"

// BuildLuaGetHeadersFilter 返回挂在 HCM 上的 no-op Lua；/get 的回显脚本见 route.directGetHeadersRoute。
func BuildLuaGetHeadersFilter() *hcmpb.HttpFilter {
	luaConfig := &luapb.Lua{
		DefaultSourceCode: &corev3.DataSource{
			Specifier: &corev3.DataSource_InlineString{
				InlineString: `
function envoy_on_request(request_handle)
end

function envoy_on_response(response_handle)
end
`,
			},
		},
	}

	anyLuaConfig, _ := anypb.New(luaConfig)

	return &hcmpb.HttpFilter{
		Name: LuaGetHeadersFilterName,
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: anyLuaConfig,
		},
	}
}
