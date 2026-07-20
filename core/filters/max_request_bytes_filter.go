package filters

import (
	"xds-envoy-plane/pkg/utils"

	bufferpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/buffer/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

// buffer filter 会把整个请求体缓存在内存或磁盘中，再发给上游, 对大文件不友好
// 如果上游支持流式上传，可以 移除 buffer filter，这样 Envoy 直接转发请求流，不会触发 413。
func MaxRequestBytesFilter() *hcmpb.HttpFilter {
	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.buffer",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: utils.MustAny(&bufferpb.Buffer{
				// MaxRequestBytes: wrapperspb.UInt32(3 * 1024 * 1024 * 1024), // 3GiB
				// MaxRequestBytes: wrapperspb.UInt32(4 * 1024), // 4KiB
				// MaxRequestBytes: wrapperspb.UInt32(0), // disable limit
				MaxRequestBytes: wrapperspb.UInt32(10 * 1024 * 1024), // 10MiB
			}),
		},
	}
}
