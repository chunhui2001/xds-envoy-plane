package listener

import (
	"runtime"

	"google.golang.org/protobuf/types/known/wrapperspb"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	listenerpb "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	tlsinspectorv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/listener/tls_inspector/v3"
	tlsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/tls/v3"
	"github.com/envoyproxy/go-control-plane/pkg/wellknown"

	"xds-envoy-plane/core/filters"
	"xds-envoy-plane/core/hcm"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/utils"
)

// buildFilterChains 根据协议类型构建 filter_chains。
// HTTPs/gRPCs: 同时支持 h2 和 http/1.1 的 TLS filter chain。
// HTTP/gRPC:   普通明文 filter chain。
func applyFilterChains(spec types.ListenerSpec) []*listenerpb.FilterChain {
	if spec.Protocol == types.ProtoHTTP || spec.Protocol == types.ProtoGRPC || string(spec.Protocol) == "" {
		return []*listenerpb.FilterChain{
			{
				Filters: []*listenerpb.Filter{
					filters.RbacNetworkFilter(spec.NetworkRbacAllow),
					{
						Name: "envoy.filters.network.http_connection_manager",
						ConfigType: &listenerpb.Filter_TypedConfig{
							TypedConfig: utils.MustAny(
								hcm.NewRdsHcm(spec.Name, spec.RouteName),
							),
						},
					},
				},
			},
		}
	}

	// TLS: HTTPs 或 gRPCs
	// ALPN: 同时支持 h2 (HTTP/2 / gRPC) 和 http/1.1，由客户端协商
	alpnProtocols := []string{"h2", "http/1.1"}

	if spec.Protocol == types.ProtoGRPCs || spec.Protocol == types.ProtoGRPC {
		// gRPCs 只走 h2
		alpnProtocols = []string{"h2"}
	}

	downstreamTLS := &tlsv3.DownstreamTlsContext{
		CommonTlsContext: &tlsv3.CommonTlsContext{
			AlpnProtocols: alpnProtocols,
			TlsCertificates: []*tlsv3.TlsCertificate{
				{
					CertificateChain: &corev3.DataSource{
						Specifier: &corev3.DataSource_Filename{
							Filename: conf.Conf.Server.TLsCertFile,
						},
						// Specifier: &corev3.DataSource_InlineBytes{
						// 	InlineBytes: spec.TLSCertBytes,
						// },
					},
					PrivateKey: &corev3.DataSource{
						Specifier: &corev3.DataSource_Filename{
							Filename: conf.Conf.Server.TLsKeyFile,
						},
						// Specifier: &corev3.DataSource_InlineBytes{
						// 	InlineBytes: spec.TLSKeyBytes,
						// },
					},
				},
			},
		},
	}

	_hcmHttps := hcm.NewRdsHcm(spec.Name, spec.RouteName)
	_hcmHttp := hcm.NewRdsHcm(spec.Name, spec.RouteName)

	if spec.Protocol == "HTTP301HTTPs" {
		_hcmHttp.RouteSpecifier = hcm.Apply301Redirect()
	}

	_filterChain := make([]*listenerpb.FilterChain, 0)

	_filterChain = append(
		_filterChain,
		&listenerpb.FilterChain{
			FilterChainMatch: &listenerpb.FilterChainMatch{
				TransportProtocol: "tls",
				// ServerNames: []string{
				// 	spec.Host, // 👈 加这个
				// },
			},
			Filters: []*listenerpb.Filter{
				filters.RbacNetworkFilter(spec.NetworkRbacAllow),
				{
					Name: "envoy.filters.network.http_connection_manager",
					ConfigType: &listenerpb.Filter_TypedConfig{
						TypedConfig: utils.MustAny(_hcmHttps),
					},
				},
			},
			TransportSocket: &corev3.TransportSocket{
				Name: "envoy.transport_sockets.tls",
				ConfigType: &corev3.TransportSocket_TypedConfig{
					TypedConfig: utils.MustAny(downstreamTLS),
				},
			},
		},
	)

	_filterChain = append(
		_filterChain,
		&listenerpb.FilterChain{
			FilterChainMatch: &listenerpb.FilterChainMatch{
				TransportProtocol: "raw_buffer",
			},
			Filters: []*listenerpb.Filter{
				filters.RbacNetworkFilter(spec.NetworkRbacAllow),
				{
					Name: "envoy.filters.network.http_connection_manager",
					ConfigType: &listenerpb.Filter_TypedConfig{
						TypedConfig: utils.MustAny(_hcmHttp),
					},
				},
			},
		},
	)

	return _filterChain
}

func NewDirectListener(
	spec types.ListenerSpec,
	routes map[string]string,
) *listenerpb.Listener {
	_hcm := hcm.NewDirectHcm(spec.Name, spec.RouteName, routes)

	reusePort := false

	if runtime.GOOS == "linux" {
		reusePort = true
	}

	listener := &listenerpb.Listener{
		Name:            spec.Name,
		EnableReusePort: wrapperspb.Bool(reusePort),
		Address: &corev3.Address{
			Address: &corev3.Address_SocketAddress{
				SocketAddress: &corev3.SocketAddress{
					Address: "0.0.0.0",
					PortSpecifier: &corev3.SocketAddress_PortValue{
						PortValue: spec.Port,
					},
				},
			},
		},
		FilterChains: []*listenerpb.FilterChain{
			{
				Filters: []*listenerpb.Filter{
					{
						Name: "envoy.filters.network.http_connection_manager",
						ConfigType: &listenerpb.Filter_TypedConfig{
							TypedConfig: utils.MustAny(_hcm),
						},
					},
				},
			},
		},
	}

	logx.Infof("🔌 Added Listener: name=%s, Port=%d, RouteName=%s", spec.Name, spec.Port, spec.RouteName)

	return listener
}

func NewRDsListener(
	spec types.ListenerSpec,
) *listenerpb.Listener {
	reusePort := false

	if runtime.GOOS == "linux" {
		reusePort = true
	}

	listener := &listenerpb.Listener{
		Name:            spec.Name,
		EnableReusePort: wrapperspb.Bool(reusePort),
		// 配合: ulimit -n 200000
		// 每个下游 TCP 连接的读写缓冲区最大字节数
		// 防止客户端发送超大 header / body
		// 防止慢读攻击
		// 防止内存被单连接吃爆
		// PerConnectionBufferLimitBytes: 不直接限制上传大小
		// 但会影响：连接在 Envoy 内部缓存 request/response 的能力 → 从而影响大文件上传是否顺畅
		// PerConnectionBufferLimitBytes: wrapperspb.UInt32(4 * 1024 * 1024), // 4MB, 推荐: 64KB ~ 4MB
		PerConnectionBufferLimitBytes: wrapperspb.UInt32(1024 * 1024 * 1024), // 1024MB, 推荐: 64KB ~ 4MB
		Address: &corev3.Address{
			Address: &corev3.Address_SocketAddress{
				SocketAddress: &corev3.SocketAddress{
					Address: "0.0.0.0",
					PortSpecifier: &corev3.SocketAddress_PortValue{
						PortValue: spec.Port,
					},
				},
			},
		},
		ListenerFilters: []*listenerpb.ListenerFilter{
			{
				Name: wellknown.TLSInspector,
				ConfigType: &listenerpb.ListenerFilter_TypedConfig{
					TypedConfig: utils.MustAny(&tlsinspectorv3.TlsInspector{}),
				},
			},
		},
		FilterChains: applyFilterChains(spec),
	}

	logx.Infof("🔌 Added Listener: name=%s, Port=%d, RouteName=%s, Protocol=%s", spec.Name, spec.Port, spec.RouteName, spec.Protocol)

	return listener
}
