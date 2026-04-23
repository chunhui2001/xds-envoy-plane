package xds_server

import (
	"encoding/json"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/dgraph-io/ristretto/v2"
	"golang.org/x/sync/singleflight"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	extprocv3 "github.com/envoyproxy/go-control-plane/envoy/service/ext_proc/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"

	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/utils"
)

var rpcGroup singleflight.Group
var rpcCache *ristretto.Cache[string, CacheEntry]

func init() {
	rpcCache, _ = ristretto.NewCache(
		&ristretto.Config[string, CacheEntry]{
			NumCounters: 1e7,
			MaxCost:     1 << 30, // 1GB
			BufferItems: 1024,
		},
	)
}

func NewExtProcServer(port int) *ExtProcServer {
	log.Printf("ExtProcServer listening on %d", port)

	return &ExtProcServer{}
}

type CacheEntry struct {
	Status  int
	Headers []*corev3.HeaderValueOption
	Body    []byte
	Expire  int64
}

type ProcSpec struct {
	RequestPath     string
	JsonMode        bool
	RespBuffer      []byte
	ResponseHeaders []*corev3.HeaderValueOption
	CacheKeyStr     string
	CacheParams     map[string]any
}

type ExtProcServer struct {
	extprocv3.UnimplementedExternalProcessorServer
}

func (s *ExtProcServer) Process(stream extprocv3.ExternalProcessor_ProcessServer) error {
	procSpec := &ProcSpec{
		RespBuffer: make([]byte, 0, 64*1024),
	}

	for {
		req, err := stream.Recv()

		if err != nil {

			return err
		}

		var resp *extprocv3.ProcessingResponse

		switch r := req.Request.(type) {
		case *extprocv3.ProcessingRequest_RequestHeaders:
			procSpec.lookupRequestHeaders(r.RequestHeaders.Headers.Headers)

			resp = &extprocv3.ProcessingResponse{
				Response: &extprocv3.ProcessingResponse_RequestHeaders{
					RequestHeaders: &extprocv3.HeadersResponse{},
				},
			}
		case *extprocv3.ProcessingRequest_RequestBody:
			body := r.RequestBody.Body
			endOfStream := r.RequestBody.EndOfStream

			if procSpec.JsonMode && endOfStream {
				// 解析 jsonrpc method
				procSpec.lookupRpcMethods(body)

				if resp := procSpec.ReadCache(); resp != nil {
					if err := stream.Send(resp); err != nil {
						logx.Errorf("failed to send response: %v", err)

						return err
					}

					return nil
				}
			}

			resp = &extprocv3.ProcessingResponse{
				Response: &extprocv3.ProcessingResponse_RequestBody{
					RequestBody: &extprocv3.BodyResponse{},
				},
			}
		case *extprocv3.ProcessingRequest_ResponseHeaders:
			headers := r.ResponseHeaders.Headers.Headers

			if key := procSpec.CacheKey(); key != "" {
				procSpec.applyResponseHeader(r.ResponseHeaders.Headers.Headers)
			}

			var etag string
			var lastModified string

			for _, h := range headers {
				switch h.Key {

				case "etag":
					etag = string(h.GetRawValue())

				case "last-modified":
					lastModified = string(h.GetRawValue())
				}
			}

			if etag == "" && lastModified != "" {
				resp = &extprocv3.ProcessingResponse{
					Response: getResponseHeaders("etag", utils.GenerateETag(procSpec.RequestPath, lastModified)),
				}
			} else {
				resp = &extprocv3.ProcessingResponse{
					Response: &extprocv3.ProcessingResponse_ResponseHeaders{
						ResponseHeaders: &extprocv3.HeadersResponse{},
					},
				}
			}
		case *extprocv3.ProcessingRequest_ResponseBody:
			if key := procSpec.CacheKey(); key != "" {
				// 应用缓存
				body := r.ResponseBody.Body

				if len(procSpec.RespBuffer)+len(body) <= 5*1024*1024 {
					endOfStream := r.ResponseBody.EndOfStream

					procSpec.RespBuffer = append(procSpec.RespBuffer, body...)

					if endOfStream {
						procSpec.applyCache(procSpec.ResponseHeaders)
					}
				} else {
					logx.Warnf("[EXT] cache skip (too large): key=%s, size=%s", key, utils.HumanBytes(uint64(len(procSpec.RespBuffer))))

					procSpec.RespBuffer = nil
					procSpec.CacheKeyStr = "" // 禁止缓存
				}
			}

			resp = &extprocv3.ProcessingResponse{
				Response: &extprocv3.ProcessingResponse_ResponseBody{
					ResponseBody: &extprocv3.BodyResponse{},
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

func (p *ProcSpec) applyResponseHeader(headers []*corev3.HeaderValue) {
	p.ResponseHeaders = []*corev3.HeaderValueOption{}

	hasStatus := false

	for _, v := range headers {
		// if strings.HasPrefix(v.GetKey(), ":") {

		// 	continue
		// }

		switch strings.ToLower(v.GetKey()) {
		case
			"transfer-encoding",
			"connection",
			"keep-alive",
			"proxy-authenticate",
			"proxy-authorization",
			"te",
			"trailer",
			"upgrade":

			continue
		case ":status":
			hasStatus = true
		default:
			// apply headers
		}

		p.ResponseHeaders = append(
			p.ResponseHeaders,
			&corev3.HeaderValueOption{
				Header: &corev3.HeaderValue{
					Key:      v.GetKey(),
					Value:    v.GetValue(),
					RawValue: v.GetRawValue(),
				},
			},
		)
	}

	// 只加一次
	if !hasStatus {
		p.ResponseHeaders = append(
			p.ResponseHeaders,
			&corev3.HeaderValueOption{
				Header: &corev3.HeaderValue{
					Key:   ":status",
					Value: "200",
				},
			},
		)
	}
}

func (p *ProcSpec) lookupRequestHeaders(headers []*corev3.HeaderValue) {
	for _, h := range headers {
		if h.Key == ":path" {
			p.RequestPath = string(h.GetRawValue())
		}

		if h.Key == "content-type" && strings.Contains(string(h.GetRawValue()), "application/json") {
			p.JsonMode = true
		}
	}
}

func (p *ProcSpec) lookupRpcMethods(body []byte) {
	var jsonrpc map[string]any

	if err := json.Unmarshal(body, &jsonrpc); err != nil {
		logx.Warnf("failed to parse JSON-RPC: %v", err)

		return
	}

	if _method, ok := jsonrpc["method"]; ok {
		// id := jsonrpc["id"]
		params, ok := jsonrpc["params"].([]any)

		if !ok {
			return
		}

		if network := p.GetNetwork(); network != "" {
			switch network {
			case "eth-mainnet-full":
				switch _method {
				case
					"eth_blockNumber",
					"eth_getBlockByNumber",
					"eth_getTransactionByHash":
					if network != "" {
						b, _ := json.Marshal(params)

						p.CacheKeyStr = network + "::" + _method.(string) + ":" + string(b)

						cacheParams := make(map[string]any, 0)
						cacheParams["id"] = jsonrpc["id"]
						cacheParams["jsonrpc"] = jsonrpc["jsonrpc"]

						p.CacheParams = cacheParams
					}
				default:

				}
			default:
				// nothind to do
			}
		}
	}
}

func (p *ProcSpec) GetNetwork() string {
	parts := strings.SplitN(p.RequestPath, "/", 3)

	if len(parts) > 2 {
		network := parts[1]

		return network
	}

	return ""
}

func (p *ProcSpec) CacheKey() string {
	return p.CacheKeyStr
}

func (p *ProcSpec) applyCache(responseHeaders []*corev3.HeaderValueOption) {
	if key := p.CacheKey(); key != "" {
		// 获取 status
		var status int
		foundStatus := false

		for _, h := range p.ResponseHeaders {
			if h.Header.Key == ":status" {
				if s, err := strconv.Atoi(string(h.Header.GetRawValue())); err == nil {
					status = s
					foundStatus = true
				}

				break
			}
		}

		if !foundStatus {
			logx.Warnf("[EXT] skip cache: upstream error or no :status, key=%s", key)
			p.CacheKeyStr = ""

			return
		}

		if status >= 400 {
			logx.Warnf("[EXT] skip cache for error response: status=%d, key=%s", status, key)
			p.CacheKeyStr = ""

			return
		}

		if len(p.RespBuffer) > 5*1024*1024 { // 5MB 大小限制
			logx.Warnf("[EXT] cache skip (too large): key=%s, size=%s", key, utils.HumanBytes(uint64(len(p.RespBuffer))))
			p.CacheKeyStr = "" // 禁止缓存

			return
		}

		expire := time.Duration(8_000_000) * time.Microsecond

		logx.Infof("[EXT] cache save: Status=%d, TTl=%s, Key=%s, Size=%s", status, expire, key, utils.HumanBytes(uint64(len(p.RespBuffer))))

		entry := CacheEntry{
			Status:  status,
			Body:    append([]byte(nil), p.RespBuffer...),
			Headers: responseHeaders,
			Expire:  time.Now().UnixMicro() + expire.Microseconds(), // 8秒过期时间
		}

		rpcCache.Set(key, entry, int64(len(entry.Body)+512))
		rpcGroup.Forget(key) // Forget() 可以避免 key 长时间占用。
	}
}

func (p *ProcSpec) ReadCache() *extprocv3.ProcessingResponse {
	key := p.CacheKey()

	if key == "" {
		return nil
	}

	// local cache hit
	if data, ok := rpcCache.Get(key); ok {
		if data.Expire < time.Now().UnixMicro() {
			return nil
		}

		ttl := time.Duration(data.Expire-time.Now().UnixMicro()) * time.Microsecond

		logx.Infof("[EXT] cache hit TTl=%s, Key=%s", ttl, key)

		return p.buildResponse(data)
	}

	// singleflight 防止击穿
	v, _, _ := rpcGroup.Do(key, func() (any, error) {
		// 再查一次缓存（可能别人已经写了）
		if data, ok := rpcCache.Get(key); ok {
			return data, nil
		}

		// 没缓存就让请求继续走 upstream
		return nil, nil
	})

	if v == nil {
		return nil
	}

	if data, ok := v.(CacheEntry); ok {
		if data.Expire < time.Now().UnixMicro() {
			return nil
		}

		return p.buildResponse(data)
	}

	return nil
}

func (p *ProcSpec) buildResponse(data CacheEntry) *extprocv3.ProcessingResponse {
	return &extprocv3.ProcessingResponse{
		Response: &extprocv3.ProcessingResponse_ImmediateResponse{
			ImmediateResponse: &extprocv3.ImmediateResponse{
				Status: &typev3.HttpStatus{
					Code: typev3.StatusCode(data.Status),
				},
				Headers: &extprocv3.HeaderMutation{
					SetHeaders: data.Headers,
				},
				Body: p.buildResponseData(data),
			},
		},
	}
}

func (p *ProcSpec) buildResponseData(data CacheEntry) []byte {
	if p.CacheParams == nil {

		return data.Body
	}

	body := data.Body
	isGzip := utils.IsGzip(data.Body)

	if isGzip {
		unzipped, err := utils.GzipUnZip(body)

		if err != nil {
			logx.Warnf("failed to GzipUnZip ResponseBody: Error=%v", err)

			return data.Body
		}

		body = unzipped
	}

	var jsonrpc = make(map[string]any)

	if err := json.Unmarshal(body, &jsonrpc); err != nil {
		logx.Warnf("failed to parse JSON-RPC: Error=%v", err)

		return data.Body
	}

	jsonrpc["id"] = p.CacheParams["id"]
	jsonrpc["jsonrpc"] = p.CacheParams["jsonrpc"]

	newBody, err := json.Marshal(jsonrpc)

	if err != nil {
		logx.Warnf("failed to Marshal ResponseBody: Error=%v", err)

		return data.Body
	}

	if !isGzip {
		return newBody
	}

	zipped, err := utils.GZipCompress(newBody)

	if err != nil {
		logx.Warnf("gzip compress failed: %v", err)

		return newBody
	}

	return zipped
}

func getResponseHeaders(key string, value string) *extprocv3.ProcessingResponse_ResponseHeaders {
	return &extprocv3.ProcessingResponse_ResponseHeaders{
		ResponseHeaders: &extprocv3.HeadersResponse{
			Response: &extprocv3.CommonResponse{
				Status: extprocv3.CommonResponse_CONTINUE,
				HeaderMutation: &extprocv3.HeaderMutation{
					RemoveHeaders: []string{
						key,
					},
					SetHeaders: []*corev3.HeaderValueOption{
						{
							Header: &corev3.HeaderValue{
								Key:      key,
								RawValue: []byte(value),
							},
							AppendAction: corev3.HeaderValueOption_OVERWRITE_IF_EXISTS_OR_ADD,
						},
					},
				},
			},
		},
	}
}
