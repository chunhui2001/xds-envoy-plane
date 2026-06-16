package listener

import (
	"runtime"

	"google.golang.org/protobuf/types/known/wrapperspb"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	listenerpb "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	routerpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/router/v3"
	tlsinspectorv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/listener/tls_inspector/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	tlsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/tls/v3"
	"github.com/envoyproxy/go-control-plane/pkg/wellknown"

	"xds-envoy-plane/core/filters"
	"xds-envoy-plane/core/hcm"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/utils"
)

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
	_filters := make([]*hcmpb.HttpFilter, 0)

	// _filters = append(_filters, filters.MaxRequestBytesFilter())
	_filters = append(_filters, filters.BuildLuaRpcFilter())
	_filters = append(_filters, filters.ExtAuthzFilter())
	_filters = append(_filters, filters.BuildLuaHeaderFilter())
	// _filters = append(_filters, filters.BuildWasmHTTPFilter("xds_log_filter", utils.Join(utils.RootDir(), "./META-INF", "xds_log_wasm.wasm")))
	_filters = append(_filters, filters.RlsFilter())
	// _filters = append(_filters, filters.RbacHTTPFilter())
	_filters = append(_filters, filters.ExtProcFilter())
	// _filters = append(_filters, filters.CompressorFilter())

	_filters = append(
		_filters,
		&hcmpb.HttpFilter{
			Name: "envoy.filters.http.router",
			ConfigType: &hcmpb.HttpFilter_TypedConfig{
				TypedConfig: utils.MustAny(&routerpb.Router{}),
			},
		},
	)

	_hcm := hcm.NewRdsHcm(spec.Name, spec.RouteName)

	_hcm.HttpFilters = _filters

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
		PerConnectionBufferLimitBytes: wrapperspb.UInt32(1024 * 1024 * 1024), // 1GiB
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
		FilterChains: buildFilterChains(spec, _hcm),
	}

	if spec.Protocol.IsTLS() {
		listener.ListenerFilters = []*listenerpb.ListenerFilter{
			{
				Name: wellknown.TLSInspector,
				ConfigType: &listenerpb.ListenerFilter_TypedConfig{
					TypedConfig: utils.MustAny(&tlsinspectorv3.TlsInspector{}),
				},
			},
		}
	}

	logx.Infof("🔌 Added Listener: name=%s, Port=%d, RouteName=%s, Protocol=%s", spec.Name, spec.Port, spec.RouteName, spec.Protocol)

	return listener
}

// buildFilterChains 根据协议类型构建 filter_chains。
// HTTPs/gRPCs: 同时支持 h2 和 http/1.1 的 TLS filter chain。
// HTTP/gRPC:   普通明文 filter chain。
func buildFilterChains(spec types.ListenerSpec, _hcm *hcmpb.HttpConnectionManager) []*listenerpb.FilterChain {
	hcmFilter := &listenerpb.Filter{
		Name: "envoy.filters.network.http_connection_manager",
		ConfigType: &listenerpb.Filter_TypedConfig{
			TypedConfig: utils.MustAny(_hcm),
		},
	}

	if !spec.Protocol.IsTLS() {
		return []*listenerpb.FilterChain{
			{Filters: []*listenerpb.Filter{hcmFilter}},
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

	return []*listenerpb.FilterChain{
		{
			FilterChainMatch: &listenerpb.FilterChainMatch{
				TransportProtocol: "tls",
			},
			Filters: []*listenerpb.Filter{hcmFilter},
			TransportSocket: &corev3.TransportSocket{
				Name: "envoy.transport_sockets.tls",
				ConfigType: &corev3.TransportSocket_TypedConfig{
					TypedConfig: utils.MustAny(downstreamTLS),
				},
			},
		},
		{
			FilterChainMatch: &listenerpb.FilterChainMatch{
				TransportProtocol: "raw_buffer",
			},
			Filters: []*listenerpb.Filter{hcmFilter},
		},
	}
}
