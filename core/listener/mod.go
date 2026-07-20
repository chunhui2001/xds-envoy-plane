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
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/tlsutil"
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
								hcm.NewRdsHcm(spec.Name, spec.RouteName, spec.HTTPRbacBlockUserIP, spec.HTTPRbacAllow, hcm.HcmOptions{
									StreamIdleTimeout:             spec.StreamIdleTimeout,
									IdleTimeout:                   spec.IdleTimeout,
									MaxConcurrentStreams:          spec.MaxConcurrentStreams,
									PerConnectionBufferLimitBytes: spec.PerConnectionBufferLimitBytes,
								}),
							),
						},
					},
				},
			},
		}
	}

	_hcmHttps := hcm.NewRdsHcm(spec.Name, spec.RouteName, spec.HTTPRbacBlockUserIP, spec.HTTPRbacAllow, hcm.HcmOptions{
		StreamIdleTimeout:             spec.StreamIdleTimeout,
		IdleTimeout:                   spec.IdleTimeout,
		MaxConcurrentStreams:          spec.MaxConcurrentStreams,
		PerConnectionBufferLimitBytes: spec.PerConnectionBufferLimitBytes,
	})

	_hcmHttp := hcm.NewRdsHcm(spec.Name, spec.RouteName, spec.HTTPRbacBlockUserIP, spec.HTTPRbacAllow, hcm.HcmOptions{
		StreamIdleTimeout:             spec.StreamIdleTimeout,
		IdleTimeout:                   spec.IdleTimeout,
		MaxConcurrentStreams:          spec.MaxConcurrentStreams,
		PerConnectionBufferLimitBytes: spec.PerConnectionBufferLimitBytes,
	})

	if spec.Protocol == "HTTP301HTTPs" {
		_hcmHttp.RouteSpecifier = hcm.Apply301Redirect()
	}

	_filterChain := make([]*listenerpb.FilterChain, 0)

	// 记录是否原本有 per-domain 证书(DB 加载的), 区别于下方 fallback 全局证书。
	hasPerDomainCerts := len(spec.Domains) > 0

	if len(spec.Domains) == 0 {
		certPEM, keyPEM, err := tlsutil.GenerateSelfSignedCert()

		if err != nil {
			logx.Errorf("failed to generate self-signed cert: %v", err)
		} else {
			spec.Domains = []types.DomainSpec{
				{
					DomainName:   "",
					TLsCertBytes: certPEM,
					TLsKeyBytes:  keyPEM,
				},
			}
		}
	}

	for _, domain := range spec.Domains {
		downstreamTLS := &tlsv3.DownstreamTlsContext{
			CommonTlsContext: &tlsv3.CommonTlsContext{
				AlpnProtocols: []string{"h2", "http/1.1"}, // ALPN: 同时支持 h2 (HTTP/2 / gRPC) 和 http/1.1，由客户端协商
				TlsCertificates: []*tlsv3.TlsCertificate{
					{
						CertificateChain: &corev3.DataSource{
							Specifier: &corev3.DataSource_InlineBytes{
								InlineBytes: domain.TLsCertBytes,
							},
						},
						PrivateKey: &corev3.DataSource{
							Specifier: &corev3.DataSource_InlineBytes{
								InlineBytes: domain.TLsKeyBytes,
							},
						},
					},
				},
			},
		}

		_filterChain = append(
			_filterChain,
			&listenerpb.FilterChain{
				FilterChainMatch: &listenerpb.FilterChainMatch{
					TransportProtocol: "tls",
					ServerNames: func(_domain string) []string {
						if len(_domain) == 0 {
							return nil
						}

						return []string{_domain}
					}(domain.DomainName),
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
	}

	// 兜底 TLS chain: SNI 未匹配任何已配置域名时, 用临时自签证书完成 TLS handshake,
	// HCM 返回 421 Misdirected Request, 给客户端明确提示而非连接失败。
	// 仅在有 per-domain 证书(DB 加载) 时添加, 否则会与空 domain fallback(chain_match 无 server_names) 重复。
	if hasPerDomainCerts {
		if certPEM, keyPEM, err := tlsutil.GenerateSelfSignedCert(); err == nil {
			unknownTLS := &tlsv3.DownstreamTlsContext{
				CommonTlsContext: &tlsv3.CommonTlsContext{
					AlpnProtocols: []string{"h2", "http/1.1"},
					TlsCertificates: []*tlsv3.TlsCertificate{
						{
							CertificateChain: &corev3.DataSource{
								Specifier: &corev3.DataSource_InlineBytes{
									InlineBytes: certPEM,
								},
							},
							PrivateKey: &corev3.DataSource{
								Specifier: &corev3.DataSource_InlineBytes{
									InlineBytes: keyPEM,
								},
							},
						},
					},
				},
			}

			_filterChain = append(
				_filterChain,
				&listenerpb.FilterChain{
					FilterChainMatch: &listenerpb.FilterChainMatch{
						TransportProtocol: "tls",
					},
					Filters: []*listenerpb.Filter{
						{
							Name: "envoy.filters.network.http_connection_manager",
							ConfigType: &listenerpb.Filter_TypedConfig{
								TypedConfig: utils.MustAny(hcm.NewUnknownHostHcm(spec.Name)),
							},
						},
					},
					TransportSocket: &corev3.TransportSocket{
						Name: "envoy.transport_sockets.tls",
						ConfigType: &corev3.TransportSocket_TypedConfig{
							TypedConfig: utils.MustAny(unknownTLS),
						},
					},
				},
			)
		}
	}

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
		PerConnectionBufferLimitBytes: func() *wrapperspb.UInt32Value {
			if spec.PerConnectionBufferLimitBytes > 0 {
				return wrapperspb.UInt32(spec.PerConnectionBufferLimitBytes)
			}
			return wrapperspb.UInt32(4 * 1024 * 1024) // 默认 4MB
		}(),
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
	}

	listener.FilterChains = applyFilterChains(spec)

	logx.Infof("🔌 Added Listener: name=%s, Port=%d, RouteName=%s, Protocol=%s", spec.Name, spec.Port, spec.RouteName, spec.Protocol)

	return listener
}
