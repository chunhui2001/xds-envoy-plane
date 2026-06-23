package filters

import (
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	luapb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/lua/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"google.golang.org/protobuf/types/known/anypb"
)

// 严格匹配两级路径（/v1/<segment1>/<segment2>），query string 可选：
// ^/v1/[^/?]+/[^/?]+(\?.*)?$

// 说明：
// - ^/v1/ — 固定前缀
// - [^/?]+ — 匹配一级路径段（不含 / 和 ?）
// - / — 路径分隔符
// - [^/?]+ — 匹配二级路径段
// - (\?.*)? — query string 可选
// - $ — 结尾

// 验证：
// ┌──────────────────────────────────────────────────────────────┬─────────────────┐
// │                             patch                            │      match      │
// ├──────────────────────────────────────────────────────────────┼─────────────────┤
// │ /v1/eth-mainnet-full/fFjZG7huUTCvfaKHr7qtFbQXKpvOlZht0kX?a=b │ ✓               │
// ├──────────────────────────────────────────────────────────────┼─────────────────┤
// │ /v1/eth-mainnet-full/fFjZG7huUTCvfaKHr7qtFbQXKpvOlZht0kX     │ ✓               │
// ├──────────────────────────────────────────────────────────────┼─────────────────┤
// │ /v1/eth-mainnet-full/                                        │ ✗（二级段为空）   │
// ├──────────────────────────────────────────────────────────────┼─────────────────┤
// │ /v1/eth-mainnet-full/a/b                                     │ ✗（三级路径）     │
// └──────────────────────────────────────────────────────────────┴─────────────────┘
// ^/v1/[^/]+/[^/]+(/.*)?$
// $1
func BuildLuaTargetClusterFilter() *hcmpb.HttpFilter {
	luaCode := `
-- Pattern: /v1/(<network>)/(<api_key>)[?query]
-- local PATH_PATTERN = "^/v1/([^/]+)/([^/?]+)"

-- Pattern: /v2/(<network>)/(<api_key>)[?query]
-- local PATH_PATTERN = "^/v2/([^/]+)/([^/?]+)"

-- Pattern: /(<network>)/(<api_key>)[?query]
local PATH_PATTERN = "^/([^/]+)/([^/?]+)"

function envoy_on_request(request_handle)
  local path = request_handle:headers():get(":path")

  if path == nil then
    return
  end

  -- strip query string
  local path_only = string.match(path, "^([^?]+)")

  if path_only == nil then
    path_only = path
  end

  local network, api_key = string.match(path_only, PATH_PATTERN)

  if network == nil or api_key == nil then

    return
  end

  -- request_handle:headers():replace("x-target-cluster", network)
  -- request_handle:headers():replace("authorization", "bearer " .. api_key)
  request_handle:logInfo("BuildLuaTargetClusterFilter: x-target-cluster=" .. network .. ", api_key=" .. api_key)
end

function envoy_on_response(response_handle)

	response_handle:logInfo("BuildLuaTargetClusterFilter response")
end
`
	luaConfig := &luapb.Lua{
		DefaultSourceCode: &corev3.DataSource{
			Specifier: &corev3.DataSource_InlineString{
				InlineString: luaCode,
			},
		},
	}

	anyLuaConfig, _ := anypb.New(luaConfig)

	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.lua",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: anyLuaConfig,
		},
	}
}

func BuildLuaRpcFilter() *hcmpb.HttpFilter {
	luaCode := `
function envoy_on_request(request_handle)
  request_handle:logInfo("BuildLuaRpcFilter request")

  local headers = request_handle:headers()

  -- websocket upgrade 直接放行
  local upgrade = headers:get("upgrade")

  if upgrade ~= nil and string.lower(upgrade) == "websocket" then
    return
  end

  -- local content_type = headers:get("content-type")
  -- -- gRPC 请求直接跳过
  -- if content_type ~= nil and string.find(content_type, "application/grpc") then
  --   return
  -- end

  -- 只处理 POST
  local method = headers:get(":method")

  if method ~= "POST" then

    return
  end

  local body = request_handle:body()

  if body == nil then

    return
  end

  local size = math.min(body:length(), 512)
  local data = body:getBytes(0, size)
  local method = string.match(data, '"method"%s*:%s*"([^"]+)"')

  if method ~= nil then
    -- 给 ratelimit 用
    request_handle:headers():replace("x-rpc-method", method)
    -- 给 als 用
    request_handle:streamInfo():dynamicMetadata():set("rpc", "method", method)
  end
end

function envoy_on_response(response_handle)
	response_handle:logInfo("BuildLuaRpcFilter response")
end
`
	luaConfig := &luapb.Lua{
		DefaultSourceCode: &corev3.DataSource{
			Specifier: &corev3.DataSource_InlineString{
				InlineString: luaCode,
			},
		},
	}

	anyLuaConfig, _ := anypb.New(luaConfig)

	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.lua",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: anyLuaConfig,
		},
	}
}

func BuildLuaHeaderFilter() *hcmpb.HttpFilter {
	luaCode := `
function envoy_on_request(request_handle)
  request_handle:logInfo("BuildLuaHeaderFilter request")

  local lb_role = request_handle:headers():get("x-lb-role")

  if not lb_role or lb_role == "" then
    return
  end

  request_handle:streamInfo():dynamicMetadata():set(
    "envoy.lb",
    "role",
    lb_role
  )
end

function envoy_on_response(response_handle)
  local headers = response_handle:headers()
  headers:remove("x-envoy-upstream-service-time")
  headers:remove("x-envoy-expected-rq-timeout-ms")
  headers:remove("x-envoy-external-address")
  headers:add("x-testing", "ok1")

  response_handle:logInfo("BuildLuaHeaderFilter response")
end
`
	luaConfig := &luapb.Lua{
		DefaultSourceCode: &corev3.DataSource{
			Specifier: &corev3.DataSource_InlineString{
				InlineString: luaCode,
			},
		},
	}

	anyLuaConfig, _ := anypb.New(luaConfig)

	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.lua",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: anyLuaConfig,
		},
	}
}
