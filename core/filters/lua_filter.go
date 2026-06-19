package filters

import (
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	luapb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/lua/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	"google.golang.org/protobuf/types/known/anypb"
)

func BuildLuaRpcFilter() *hcmpb.HttpFilter {
	luaCode := `
function envoy_on_request(request_handle)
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
  -- response_handle:logInfo("hello response 11")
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

  -- response_handle:logInfo("hello response 22")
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
