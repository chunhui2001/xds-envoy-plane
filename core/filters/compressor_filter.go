package filters

import (
	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	gzip "github.com/envoyproxy/go-control-plane/envoy/extensions/compression/gzip/compressor/v3"
	compressor "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/compressor/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"

	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// Content-Encoding: gzip
// Vary: Accept-Encoding
func CompressorFilter() *hcmpb.HttpFilter {
	g, _ := anypb.New(&gzip.Gzip{})

	compressorConfig, _ := anypb.New(&compressor.Compressor{
		ResponseDirectionConfig: &compressor.Compressor_ResponseDirectionConfig{
			CommonConfig: &compressor.Compressor_CommonDirectionConfig{
				MinContentLength: wrapperspb.UInt32(100),
				ContentType: []string{
					"text/*",
					"application/json",
				},
			},
		},
		CompressorLibrary: &corev3.TypedExtensionConfig{
			Name:        "envoy.compression.gzip.compressor",
			TypedConfig: g,
		},
	})

	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.compressor",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: compressorConfig,
		},
	}
}
