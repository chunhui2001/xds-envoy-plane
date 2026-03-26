package cluster

import (
	"time"

	clusterpb "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	tlsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/tls/v3"
	httpv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/upstreams/http/v3"

	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"

	"xds-envoy/core/endpoint"
	"xds-envoy/core/types"
	"xds-envoy/pkg/logx"
	"xds-envoy/pkg/utils"
)

func NewCluster(spec types.ClusterSpec) *clusterpb.Cluster {
	cl := &clusterpb.Cluster{
		Name:           spec.ClusterName,
		ConnectTimeout: durationpb.New(5 * time.Second),
		LbPolicy:       clusterpb.Cluster_ROUND_ROBIN,
		TypedExtensionProtocolOptions: map[string]*anypb.Any{
			"envoy.extensions.upstreams.http.v3.HttpProtocolOptions": buildHttpProtocolOptions(spec.Protocol),
		},
	}

	if spec.DiscoverType == "dns" {
		cl.ClusterDiscoveryType = &clusterpb.Cluster_Type{
			Type: clusterpb.Cluster_LOGICAL_DNS,
		}

		cl.DnsLookupFamily = clusterpb.Cluster_AUTO
		cl.LoadAssignment = endpoint.NewEndpoint(spec.ClusterName, types.EndpointSpec{Address: spec.Host, PortValue: spec.Port})
	}

	if spec.DiscoverType == "eds" {
		cl.ClusterDiscoveryType = &clusterpb.Cluster_Type{
			Type: clusterpb.Cluster_EDS,
		}

		cl.EdsClusterConfig = &clusterpb.Cluster_EdsClusterConfig{
			ServiceName: spec.ClusterName,
			EdsConfig: &corev3.ConfigSource{
				ConfigSourceSpecifier: &corev3.ConfigSource_Ads{},
			},
		}
	}

	if spec.Protocol == types.ProtoHTTPs {
		cl.TransportSocket = &corev3.TransportSocket{
			Name: "envoy.transport_sockets.tls",
			ConfigType: &corev3.TransportSocket_TypedConfig{
				TypedConfig: utils.MustAny(
					&tlsv3.UpstreamTlsContext{
						Sni: spec.Host,
					},
				), // 配置 TLS
			},
		}
	}

	logx.Infof("⚖️ Added Cluster: Name=%s, Host=%s, Port=%d", spec.ClusterName, spec.Host, spec.Port)

	return cl
}

func buildHttpProtocolOptions(proto types.Protocol) *anypb.Any {
	var opts *httpv3.HttpProtocolOptions

	switch proto {
	case types.ProtoGRPC:
		opts = &httpv3.HttpProtocolOptions{
			CommonHttpProtocolOptions: &corev3.HttpProtocolOptions{
				IdleTimeout: durationpb.New(0 * time.Second),
			},
			UpstreamProtocolOptions: &httpv3.HttpProtocolOptions_ExplicitHttpConfig_{
				ExplicitHttpConfig: &httpv3.HttpProtocolOptions_ExplicitHttpConfig{
					ProtocolConfig: &httpv3.HttpProtocolOptions_ExplicitHttpConfig_Http2ProtocolOptions{
						Http2ProtocolOptions: &corev3.Http2ProtocolOptions{},
					},
				},
			},
		}
	default:
		opts = &httpv3.HttpProtocolOptions{
			CommonHttpProtocolOptions: &corev3.HttpProtocolOptions{
				IdleTimeout: durationpb.New(0 * time.Second),
			},
			UpstreamProtocolOptions: &httpv3.HttpProtocolOptions_ExplicitHttpConfig_{
				ExplicitHttpConfig: &httpv3.HttpProtocolOptions_ExplicitHttpConfig{
					ProtocolConfig: &httpv3.HttpProtocolOptions_ExplicitHttpConfig_HttpProtocolOptions{
						HttpProtocolOptions: &corev3.Http1ProtocolOptions{},
					},
				},
			},
		}
	}

	return utils.MustAny(opts)
}
