package filters

import (
	"time"
	"xds-envoy-plane/pkg/utils"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	ratelimitcfg "github.com/envoyproxy/go-control-plane/envoy/config/ratelimit/v3"
	ratelimitfilter "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ratelimit/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"google.golang.org/protobuf/types/known/durationpb"
)

func RlsFilter(domain string) *hcmpb.HttpFilter {
	if domain == "" {
		domain = "global_qps"
	}

	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.ratelimit",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: utils.MustAny(&ratelimitfilter.RateLimit{
				Domain: domain,
				// FailureModeDeny: false, // fail-open：RLS 不可达时放行
				FailureModeDeny: true, // fail-closed：RLS 不可达时拒绝，访问日志记 RLSE
				Timeout:         durationpb.New(200 * time.Millisecond),
				StatusOnError: &typev3.HttpStatus{
					Code: typev3.StatusCode_ServiceUnavailable,
				},
				RateLimitService: &ratelimitcfg.RateLimitServiceConfig{
					GrpcService: &corev3.GrpcService{
						TargetSpecifier: &corev3.GrpcService_EnvoyGrpc_{
							EnvoyGrpc: &corev3.GrpcService_EnvoyGrpc{
								ClusterName: "rls-cluster",
							},
						},
					},
					TransportApiVersion: corev3.ApiVersion_V3,
				},
			}),
		},
	}
}
