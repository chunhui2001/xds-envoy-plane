package xds_server

import (
	"log"
	"strings"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	fextprocv3 "github.com/envoyproxy/go-control-plane/envoy/extensions/filters/http/ext_proc/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"

	"xds-envoy-plane/pkg/logx"
)

func NewExtProcRewrite(port int) *ExtProcRewrite {
	log.Printf("🖥️  sidecar ExtProcRewrite gRPC server listening on: %d", port)

	return &ExtProcRewrite{}
}

type ExtProcRewrite struct {
	extprocv3.UnimplementedExternalProcessorServer
}

func getHeaderValue(hs *corev3.HeaderMap, keys ...string) string {
	if hs == nil {
		return ""
	}

	for _, k := range keys {
		for _, h := range hs.GetHeaders() {
			if strings.EqualFold(h.GetKey(), k) {
				return string(h.GetRawValue())
			}
		}
	}

	return ""
}

func (s *ExtProcRewrite) Process(stream extprocv3.ExternalProcessor_ProcessServer) error {
	var method string

	for {
		req, err := stream.Recv()

		if err != nil {
			return err
		}

		var resp *extprocv3.ProcessingResponse

		switch r := req.Request.(type) {

		// 1) 请求头：仅 PUT 时加 x-extproc-rewrite
		case *extprocv3.ProcessingRequest_RequestHeaders:
			hm := r.RequestHeaders.GetHeaders()

			method = getHeaderValue(hm, ":method")
			host := getHeaderValue(hm, ":authority")
			scheme := getHeaderValue(hm, ":scheme")
			path := getHeaderValue(hm, ":path")

			logx.Infof("ExtProcRewrite: current request FullPath=%s: %s://%s%s", method, scheme, host, path)

			if strings.EqualFold(method, "PUT") {
				resp = &extprocv3.ProcessingResponse{
					Response: &extprocv3.ProcessingResponse_RequestHeaders{
						RequestHeaders: &extprocv3.HeadersResponse{
							Response: &extprocv3.CommonResponse{
								HeaderMutation: &extprocv3.HeaderMutation{
									SetHeaders: []*corev3.HeaderValueOption{
										{Header: &corev3.HeaderValue{Key: "x-extproc-rewrite", Value: "1"}},
									},
								},
							},
						},
					},
				}
			} else {
				resp = &extprocv3.ProcessingResponse{
					Response: &extprocv3.ProcessingResponse_RequestHeaders{
						RequestHeaders: &extprocv3.HeadersResponse{
							Response: &extprocv3.CommonResponse{},
						},
					},
				}
			}

		// 2) 请求体
		case *extprocv3.ProcessingRequest_RequestBody:
			resp = &extprocv3.ProcessingResponse{
				Response: &extprocv3.ProcessingResponse_RequestBody{
					RequestBody: &extprocv3.BodyResponse{
						Response: &extprocv3.CommonResponse{},
					},
				},
			}

		// 3) 响应头：PUT 200 时用 ImmediateResponse 替换整个响应
		case *extprocv3.ProcessingRequest_ResponseHeaders:
			hm := r.ResponseHeaders.GetHeaders()
			statuscode := getHeaderValue(hm, ":status")

			if statuscode == "200" && strings.EqualFold(method, "PUT") {
				customBody := []byte(`{"code":200,"msg":"upload ok"}`)

				resp = &extprocv3.ProcessingResponse{
					Response: &extprocv3.ProcessingResponse_ImmediateResponse{
						ImmediateResponse: &extprocv3.ImmediateResponse{
							Status: &typev3.HttpStatus{Code: typev3.StatusCode_OK},
							Headers: &extprocv3.HeaderMutation{
								SetHeaders: []*corev3.HeaderValueOption{
									{Header: &corev3.HeaderValue{Key: "content-type", Value: "application/json"}},
								},
							},
							Body: customBody,
						},
					},
				}
			} else {
				resp = &extprocv3.ProcessingResponse{
					ModeOverride: &fextprocv3.ProcessingMode{
						ResponseBodyMode: fextprocv3.ProcessingMode_NONE,
					},
					Response: &extprocv3.ProcessingResponse_ResponseHeaders{
						ResponseHeaders: &extprocv3.HeadersResponse{
							Response: &extprocv3.CommonResponse{},
						},
					},
				}
			}

		// 4) 响应体（非 PUT 且有 body 时透传）
		case *extprocv3.ProcessingRequest_ResponseBody:
			resp = &extprocv3.ProcessingResponse{
				Response: &extprocv3.ProcessingResponse_ResponseBody{
					ResponseBody: &extprocv3.BodyResponse{
						Response: &extprocv3.CommonResponse{},
					},
				},
			}

		default:
			logx.Infof("Unknown request type: %T", r)
			continue
		}

		if err := stream.Send(resp); err != nil {
			logx.Errorf("failed to send response: %v", err)
			return err
		}
	}
}
