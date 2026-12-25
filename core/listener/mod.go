package listener

import (
	"runtime"
	"strings"

	"google.golang.org/protobuf/types/known/wrapperspb"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	listenerpb "github.com/envoyproxy/go-control-plane/envoy/config/listener/v3"
	tlsinspectorv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/listener/tls_inspector/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	tlsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/tls/v3"
	"github.com/envoyproxy/go-control-plane/pkg/wellknown"

	"xds-envoy-plane/core/filters"
	"xds-envoy-plane/core/hcm"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/tlsutil"
	"xds-envoy-plane/pkg/utils"

	"google.golang.org/protobuf/proto"
)

func hcmOpts(spec types.ListenerSpec) hcm.HcmOptions {
	return hcm.HcmOptions{
		StreamIdleTimeout:             spec.StreamIdleTimeout,
		IdleTimeout:                   spec.IdleTimeout,
		MaxConcurrentStreams:          spec.MaxConcurrentStreams,
		PerConnectionBufferLimitBytes: spec.PerConnectionBufferLimitBytes,
		HTTPFilters:                   spec.Filters,
	}
}

func isPlaintext(p types.Protocol) bool {
	return p == types.ProtoHTTP || p == types.ProtoGRPC || p == ""
}

func newRdsHcm(spec types.ListenerSpec) *hcmpb.HttpConnectionManager {
	return hcm.NewRdsHcm(spec.Name, spec.RouteName, spec.HTTPRbacBlockUserIP, spec.HTTPRbacAllow, hcmOpts(spec))
}

func hcmFilter(mgr proto.Message) *listenerpb.Filter {
	return &listenerpb.Filter{
		Name: "envoy.filters.network.http_connection_manager",
		ConfigType: &listenerpb.Filter_TypedConfig{
			TypedConfig: utils.MustAny(mgr),
		},
	}
}

func hcmFilters(spec types.ListenerSpec, mgr proto.Message, withNetworkRBAC bool) []*listenerpb.Filter {
	out := make([]*listenerpb.Filter, 0, 2)
	if withNetworkRBAC {
		out = append(out, filters.RbacNetworkFilter(spec.NetworkRbacAllow))
	}
	out = append(out, hcmFilter(mgr))

	return out
}

func enableReusePort() bool {
	return runtime.GOOS == "linux"
}

func socketAddress(port uint32) *corev3.Address {
	return &corev3.Address{
		Address: &corev3.Address_SocketAddress{
			SocketAddress: &corev3.SocketAddress{
				Address: "0.0.0.0",
				PortSpecifier: &corev3.SocketAddress_PortValue{
					PortValue: port,
				},
			},
		},
	}
}

func downstreamTLS(certPEM, keyPEM []byte) *tlsv3.DownstreamTlsContext {
	return &tlsv3.DownstreamTlsContext{
		CommonTlsContext: &tlsv3.CommonTlsContext{
			AlpnProtocols: []string{"h2", "http/1.1"},
			TlsCertificates: []*tlsv3.TlsCertificate{
				{
					CertificateChain: &corev3.DataSource{
						Specifier: &corev3.DataSource_InlineBytes{InlineBytes: certPEM},
					},
					PrivateKey: &corev3.DataSource{
						Specifier: &corev3.DataSource_InlineBytes{InlineBytes: keyPEM},
					},
				},
			},
		},
	}
}

func tlsChain(sni string, certPEM, keyPEM []byte, chainFilters []*listenerpb.Filter) *listenerpb.FilterChain {
	match := &listenerpb.FilterChainMatch{TransportProtocol: "tls"}
	if sni != "" {
		match.ServerNames = []string{sni}
	}

	return &listenerpb.FilterChain{
		FilterChainMatch: match,
		Filters:          chainFilters,
		TransportSocket: &corev3.TransportSocket{
			Name: "envoy.transport_sockets.tls",
			ConfigType: &corev3.TransportSocket_TypedConfig{
				TypedConfig: utils.MustAny(downstreamTLS(certPEM, keyPEM)),
			},
		},
	}
}

func plaintextChain(spec types.ListenerSpec, mgr *hcmpb.HttpConnectionManager) *listenerpb.FilterChain {
	return &listenerpb.FilterChain{
		Filters: hcmFilters(spec, mgr, true),
	}
}

func rawBufferChain(spec types.ListenerSpec, mgr *hcmpb.HttpConnectionManager) *listenerpb.FilterChain {
	return &listenerpb.FilterChain{
		FilterChainMatch: &listenerpb.FilterChainMatch{TransportProtocol: "raw_buffer"},
		Filters:          hcmFilters(spec, mgr, true),
	}
}

func ensureTLSDomains(spec types.ListenerSpec) (domains []types.DomainSpec, hasPerDomainCerts bool) {
	hasPerDomainCerts = len(spec.Domains) > 0
	if hasPerDomainCerts {
		return spec.Domains, true
	}

	certPEM, keyPEM, err := tlsutil.GenerateSelfSignedCert()
	if err != nil {
		logx.Errorf("failed to generate self-signed cert: %v", err)

		return nil, false
	}

	return []types.DomainSpec{{
		DomainName:   "",
		TLsCertBytes: certPEM,
		TLsKeyBytes:  keyPEM,
	}}, false
}

// applyFilterChains 根据协议类型构建 filter_chains。
// HTTPs/gRPCs: 同时支持 h2 和 http/1.1 的 TLS filter chain，并保留 raw_buffer 明文 chain。
// HTTP/gRPC:   普通明文 filter chain。
func applyFilterChains(spec types.ListenerSpec) []*listenerpb.FilterChain {
	if isPlaintext(spec.Protocol) {
		return []*listenerpb.FilterChain{plaintextChain(spec, newRdsHcm(spec))}
	}

	return tlsAndCleartextChains(spec)
}

func tlsAndCleartextChains(spec types.ListenerSpec) []*listenerpb.FilterChain {
	hcmTLS := newRdsHcm(spec)
	hcmClear := newRdsHcm(spec)
	if spec.Protocol == "HTTP301HTTPs" {
		hcmClear.RouteSpecifier = hcm.Apply301Redirect()
	}

	domains, hasPerDomainCerts := ensureTLSDomains(spec)
	chains := make([]*listenerpb.FilterChain, 0, len(domains)+2)

	for _, domain := range domains {
		chains = append(chains, tlsChain(
			domain.DomainName,
			domain.TLsCertBytes,
			domain.TLsKeyBytes,
			hcmFilters(spec, hcmTLS, true),
		))
	}

	// 兜底 TLS chain: SNI 未匹配已配置域名时完成握手，HCM 返回 421。
	// 仅在有 per-domain 证书时添加，否则会与空 SNI fallback 重复。
	if hasPerDomainCerts {
		if certPEM, keyPEM, err := tlsutil.GenerateSelfSignedCert(); err == nil {
			chains = append(chains, tlsChain(
				"",
				certPEM,
				keyPEM,
				hcmFilters(spec, hcm.NewUnknownHostHcm(spec.Name), false),
			))
		}
	}

	return append(chains, rawBufferChain(spec, hcmClear))
}

func NewDirectListener(
	spec types.ListenerSpec,
	routes map[string]string,
) *listenerpb.Listener {
	_hcm := hcm.NewDirectHcm(spec.Name, spec.RouteName, routes)

	listener := &listenerpb.Listener{
		Name:            spec.Name,
		EnableReusePort: wrapperspb.Bool(enableReusePort()),
		Address:         socketAddress(spec.Port),
		FilterChains: []*listenerpb.FilterChain{
			{Filters: []*listenerpb.Filter{hcmFilter(_hcm)}},
		},
	}

	logx.Debugf("🔌 Added Listener: name=%s, Port=%d, RouteName=%s", spec.Name, spec.Port, spec.RouteName)

	return listener
}

func NewRDsListener(
	spec types.ListenerSpec,
) *listenerpb.Listener {
	bufLimit := uint32(4 * 1024 * 1024)

	if spec.PerConnectionBufferLimitBytes > 0 {
		bufLimit = spec.PerConnectionBufferLimitBytes
	}

	listener := &listenerpb.Listener{
		Name:            spec.Name,
		EnableReusePort: wrapperspb.Bool(enableReusePort()),
		// PerConnectionBufferLimitBytes 不直接限制上传大小，只限制单连接内部缓冲。
		PerConnectionBufferLimitBytes: wrapperspb.UInt32(bufLimit),
		Address:                       socketAddress(spec.Port),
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

	logx.Debugf("🔌 Added Listener: name=%s, Port=%d, RouteName=%s, Protocol=%s, Filters=%s", spec.Name, spec.Port, spec.RouteName, spec.Protocol, strings.Join(spec.Filters, ","))

	return listener
}
