package filters

import (
	"os"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	wasmv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/wasm/v3"
	hcmpb "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/network/http_connection_manager/v3"
	wasmext "github.com/envoyproxy/go-control-plane/envoy/extensions/wasm/v3"

	"google.golang.org/protobuf/types/known/anypb"
)

func BuildWasmHTTPFilter(name string, filePath string) *hcmpb.HttpFilter {
	wasmBytes, err := os.ReadFile(filePath)

	if err != nil {
		panic(err)
	}

	wasmConfig := &wasmv3.Wasm{
		Config: &wasmext.PluginConfig{
			Name:          name,
			RootId:        name,
			FailurePolicy: wasmext.FailurePolicy_FAIL_OPEN, // wasm crash ≠ 影响业务流量
			Vm: &wasmext.PluginConfig_VmConfig{
				VmConfig: &wasmext.VmConfig{
					VmId:    name + "_vm",
					Runtime: "envoy.wasm.runtime.v8", // 自定义编译版
					// Runtime: "envoy.wasm.runtime.wasmvm",
					// Code: &corev3.AsyncDataSource{
					// 	Specifier: &corev3.AsyncDataSource_Local{
					// 		Local: &corev3.DataSource{
					// 			Specifier: &corev3.DataSource_Filename{
					// 				Filename: filePath,
					// 			},
					// 		},
					// 	},
					// },
					Code: &corev3.AsyncDataSource{
						Specifier: &corev3.AsyncDataSource_Local{
							Local: &corev3.DataSource{
								Specifier: &corev3.DataSource_InlineBytes{
									InlineBytes: wasmBytes,
								},
							},
						},
					},
				},
			},
		},
	}

	typedConfig, _ := anypb.New(wasmConfig)

	return &hcmpb.HttpFilter{
		Name: "envoy.filters.http.wasm",
		ConfigType: &hcmpb.HttpFilter_TypedConfig{
			TypedConfig: typedConfig,
		},
	}
}
