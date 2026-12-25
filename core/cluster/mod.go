package cluster

import (
	"strings"
	"time"

	clusterpb "github.com/envoyproxy/go-control-plane/envoy/config/cluster/v3"
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	hcfile "github.com/envoyproxy/go-control-plane/envoy/extensions/health_check/event_sinks/file/v3"

	// caresdnspb "github.com/envoyproxy/go-control-plane/envoy/extensions/network/dns_resolver/cares/v3"
	tlsv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/transport_sockets/tls/v3"
	httpv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/upstreams/http/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"

	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"xds-envoy-plane/core/endpoint"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/utils"
)

func NewCluster(spec types.ClusterSpec, endpoints ...types.EndpointSpec) *clusterpb.Cluster {
	cl := &clusterpb.Cluster{
		Name:           spec.ClusterName,
		ConnectTimeout: durationpb.New(5 * time.Second),
		LbPolicy:       clusterpb.Cluster_ROUND_ROBIN,
		TypedExtensionProtocolOptions: map[string]*anypb.Any{
			"envoy.extensions.upstreams.http.v3.HttpProtocolOptions": buildHttpProtocolOptions(spec.Protocol),
		},
	}

	if spec.ServiceName != "" {
		cl.Metadata = &corev3.Metadata{
			FilterMetadata: map[string]*structpb.Struct{
				"als.access_log.cl": {
					Fields: map[string]*structpb.Value{
						"ServiceName": structpb.NewStringValue(spec.ServiceName),
					},
				},
			},
		}
	}

	// dns 为什么返回这么多 IP？
	// stream.binance.com = Anycast + GeoDNS + ELB
	// | 原因          | 说明
	// | ------------ | -------------
	// | GeoDNS       | 按客户端位置返回不同 IP
	// | ELB          | 每个 region 多节点
	// | HA           | 高可用
	// | Load balance | 分散连接压力
	// | Failover     | 故障自动切换
	if strings.ToLower(spec.DiscoverType) == "dns" {
		// | STRICT_DNS | LOGICAL_DNS |
		// | ---------- | ----------- |
		// | 缓存全部 IP   | 只用一个    |
		// | 频繁 refresh | 稳定        |
		// | 适合 HTTP    | 适合 WS     |
		// | 可能连接抖动  | 长连接友好   |
		cl.ClusterDiscoveryType = &clusterpb.Cluster_Type{
			Type: clusterpb.Cluster_STRICT_DNS, // 定期重新解析 DNS, 支持多个 IP, 自动负载均衡
			// Type: clusterpb.Cluster_LOGICAL_DNS, // 只取一个 IP, 每次连接时解析, 不适合多实例 upstream
		}

		cl.DnsLookupFamily = clusterpb.Cluster_AUTO

		// caresConfig := &caresdnspb.CaresDnsResolverConfig{
		// 	UdpMaxQueries: wrapperspb.UInt32(64),
		// }

		// typedConfig, _ := anypb.New(caresConfig)

		// cl.TypedDnsResolverConfig = &corev3.TypedExtensionConfig{
		// 	Name:        "envoy.network.dns_resolver.cares",
		// 	TypedConfig: typedConfig,
		// }

		// `IgnoreHealthOnHostRemoval` 改成 `true`,
		// 服务发现里已经没了这台机器时，还要不要等它探活失败才删。`true` 表示不等，立刻删。
		// 这是 Envoy 官方对「有 health check 的 STRICT_DNS」的建议。
		// host set 会回到当前 DNS 子集（大约 6–8 个），
		// 多条 WS 仍能打到不同边缘，而不会钉死一个 IP（单 IP 更容易撞 Binance 连接上限）。
		cl.IgnoreHealthOnHostRemoval = true
		cl.CloseConnectionsOnHostHealthFailure = true

		// // 是否尊重权威DNS TTL
		// cl.RespectDnsTtl = true

		// // // DNS刷新周期
		// cl.DnsRefreshRate = durationpb.New(3 * time.Second)

		// // DNS失败刷新策略
		// cl.DnsFailureRefreshRate = &clusterpb.Cluster_RefreshRate{
		// 	BaseInterval: durationpb.New(1 * time.Second),
		// 	MaxInterval:  durationpb.New(5 * time.Second),
		// }

		if len(endpoints) > 0 {
			cl.LoadAssignment = endpoint.NewEndpoint(
				spec.ClusterName,
				spec.DiscoverType,
				string(spec.Protocol),
				endpoints...,
			)
		} else {
			cl.LoadAssignment = endpoint.NewEndpoint(
				spec.ClusterName,
				string(spec.Protocol),
				spec.DiscoverType,
				types.EndpointSpec{
					Address:   spec.Host,
					PortValue: spec.Port,
					Weight:    100,
				},
			)
		}
	}

	if strings.ToLower(spec.DiscoverType) == "eds" {
		cl.ClusterDiscoveryType = &clusterpb.Cluster_Type{
			Type: clusterpb.Cluster_EDS,
		}

		cl.EdsClusterConfig = &clusterpb.Cluster_EdsClusterConfig{
			ServiceName: spec.ClusterName,
			EdsConfig: &corev3.ConfigSource{
				ConfigSourceSpecifier: &corev3.ConfigSource_Ads{},
			},
		}

		// 开了 active health check (主动健康检查) 时，Envoy 默认等 host 探活失败才从 cluster 摘掉。
		// config_dump?include_eds 读的是 Cluster Manager 现活 host，不是刚推的 CLA，
		// 如果开了 health check（日志里的 `healthLogPath=/tmp/rls-cluster_health.log`）。
		// 这种情况下 Envoy 的默认行为是：EDS 把节点拿掉后，只要探活还过，host 就不摘
		// 所以 EDS 从 3 个缩成 1 个后 dump 仍会显示原来的 3 个。
		// 控制面是成员关系的权威来源，摘节点应立即生效。
		cl.IgnoreHealthOnHostRemoval = true
	}

	// subset LB 什么时候才生效, 必须同时满足：
	// 1. cluster 开启 subset
	// 2. endpoint 有 metadata
	// 3. route 有 metadata_match
	// 少了第 3 个：Envoy 不会做 subset 筛选, 即: 对整个 cluster 做普通 RR (Round Robin)

	// 处理对内集群或对外集群
	cl.LbSubsetConfig = &clusterpb.Cluster_LbSubsetConfig{
		// 找不到 subset 时直接失败
		// FallbackPolicy: clusterpb.Cluster_LbSubsetConfig_NO_FALLBACK,
		// 找不到 subset 时走默认外部节点
		FallbackPolicy: clusterpb.Cluster_LbSubsetConfig_DEFAULT_SUBSET,
		DefaultSubset: &structpb.Struct{
			Fields: map[string]*structpb.Value{
				"role": structpb.NewStringValue("normal"),
			},
		},
		SubsetSelectors: []*clusterpb.Cluster_LbSubsetConfig_LbSubsetSelector{
			{
				Keys: []string{
					"role",
				},
			},
		},
	}

	if ctx := buildUpstreamTlsContext(spec); ctx != nil {
		cl.TransportSocket = &corev3.TransportSocket{
			Name: "envoy.transport_sockets.tls",
			ConfigType: &corev3.TransportSocket_TypedConfig{
				TypedConfig: utils.MustAny(ctx), // 配置 TLS
			},
		}
	}

	healthLogPath := ""

	// Envoy active health check
	if spec.HealthCheck != nil && spec.HealthCheck.Enable {
		healthLogPath = utils.EnvoyLogFile(spec.ClusterName + "_health.log")

		fileSink := &hcfile.HealthCheckEventFileSink{
			EventLogPath: healthLogPath,
		}

		anySink, _ := anypb.New(fileSink)

		healchCheck := &corev3.HealthCheck{
			Timeout:            durationpb.New(2 * time.Second),
			Interval:           durationpb.New(5 * time.Second),
			NoTrafficInterval:  durationpb.New(5 * time.Second),
			IntervalJitter:     durationpb.New(1 * time.Second),
			UnhealthyThreshold: wrapperspb.UInt32(3),
			HealthyThreshold:   wrapperspb.UInt32(2),
			EventLogger: []*corev3.TypedExtensionConfig{
				{
					Name:        "envoy.health_check.event_sinks.file",
					TypedConfig: anySink,
				},
			},
		}

		if spec.HealthCheck.Enable {
			if spec.HealthCheck.URi != "" {
				check := &corev3.HealthCheck_HttpHealthCheck{
					// Host:            host,
					Path:            spec.HealthCheck.URi,
					CodecClientType: typev3.CodecClientType_HTTP1,
					// CodecClientType: typev3.CodecClientType_HTTP2,
					ExpectedStatuses: []*typev3.Int64Range{
						{
							Start: 200,
							End:   300,
						},
					},
				}

				// healchCheck.HealthChecker = &corev3.HealthCheck_CustomHealthCheck_{}

				// if spec.HealthCheck.Host != "" {
				// 	// 调用外部服务
				// 	// http://localhost:13689/health_check
				// 	// check.Host = spec.HealthCheck.Host
				// 	check.Path = "/health_check"
				// 	check.Host = "health-check-service"
				// 	check.RequestHeadersToAdd = []*corev3.HeaderValueOption{
				// 		{
				// 			Header: &corev3.HeaderValue{
				// 				Key:   "x-target-endpoint",
				// 				Value: "%UPSTREAM_REMOTE_ADDRESS%",
				// 			},
				// 		},
				// 		{
				// 			Header: &corev3.HeaderValue{
				// 				Key:   "x-target-cluster",
				// 				Value: "%UPSTREAM_CLUSTER%",
				// 			},
				// 		},
				// 	}
				// }

				// http
				healchCheck.HealthChecker = &corev3.HealthCheck_HttpHealthCheck_{
					HttpHealthCheck: check,
				}
			} else {
				// if spec.Protocol == types.ProtoGRPC {
				// 	// grpc
				// 	healchCheck.HealthChecker = &corev3.HealthCheck_GrpcHealthCheck_{}
				// } else {
				// 	// tcp
				// 	healchCheck.HealthChecker = &corev3.HealthCheck_TcpHealthCheck_{}
				// }
				// tcp
				healchCheck.HealthChecker = &corev3.HealthCheck_TcpHealthCheck_{}
			}

			cl.HealthChecks = []*corev3.HealthCheck{
				healchCheck,
			}
		}

		// 如果 cluster 只有 1 个 host：当 healthy = 0
		// Envoy 会进入 panic 模式：忽略健康状态, 继续路由流量
		// 这是为了防止整个集群断流。
		cl.CommonLbConfig = &clusterpb.Cluster_CommonLbConfig{
			HealthyPanicThreshold: &typev3.Percent{
				Value: 0,
			},
		}
	}

	logx.Debugf("⚖️ Added Cluster: Name=%s, ServiceName=%s, DiscoverType=%s, Host=%s, Port=%d, healthLogPath=%s", spec.ClusterName, spec.ServiceName, spec.DiscoverType, spec.Host, spec.Port, healthLogPath)

	return cl
}

// ✅ 只有 HTTPS / gRPC+TLS 才配置 TransportSocket
func buildUpstreamTlsContext(cl types.ClusterSpec) *tlsv3.UpstreamTlsContext {
	// if cl.UseSDS {
	// 	return cl.buildUpstreamTlsContextSDS()
	// }

	if cl.Protocol == types.ProtoHTTP || cl.Protocol == types.ProtoGRPC || string(cl.Protocol) == "" {

		return nil
	}

	ct := &tlsv3.CommonTlsContext{}

	// ✅ 只有 gRPC / HTTP2 backend 才需要 h2 ALPN
	if cl.Protocol == types.ProtoGRPC {
		// ct.AlpnProtocols = []string{"h2", "http/1.1"}
		ct.AlpnProtocols = []string{"h2"}
	}

	tlsContext := &tlsv3.UpstreamTlsContext{
		Sni:              cl.SNI,
		CommonTlsContext: ct,
	}

	// // 如果提供了证书和私钥，则设置双向 TLS
	// if cl.getTlsCert() != "" && cl.getTlsKey() != "" {
	// 	tlsContext.CommonTlsContext.TlsCertificates = []*tlsv3.TlsCertificate{
	// 		{
	// 			CertificateChain: &corev3.DataSource{
	// 				Specifier: &corev3.DataSource_Filename{Filename: cl.getTlsCert()},
	// 			},
	// 			PrivateKey: &corev3.DataSource{
	// 				Specifier: &corev3.DataSource_Filename{Filename: cl.getTlsKey()},
	// 			},
	// 		},
	// 	}
	// }

	// // 设置验证策略
	// if cl.InsecureSkipVerify {
	// 	tlsContext.CommonTlsContext.ValidationContextType = &tlsv3.CommonTlsContext_ValidationContext{
	// 		ValidationContext: &tlsv3.CertificateValidationContext{
	// 			TrustChainVerification: tlsv3.CertificateValidationContext_ACCEPT_UNTRUSTED,
	// 		},
	// 	}
	// } else if cl.getRootCA() != "" {
	// 	tlsContext.CommonTlsContext.ValidationContextType = &tlsv3.CommonTlsContext_ValidationContext{
	// 		ValidationContext: &tlsv3.CertificateValidationContext{
	// 			TrustedCa: &corev3.DataSource{
	// 				Specifier: &corev3.DataSource_Filename{Filename: cl.getRootCA()},
	// 			},
	// 		},
	// 	}
	// }

	return tlsContext
}

func buildHttpProtocolOptions(proto types.Protocol) *anypb.Any {
	var opts *httpv3.HttpProtocolOptions

	switch proto {
	case types.ProtoGRPC, types.ProtoGRPCs:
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
