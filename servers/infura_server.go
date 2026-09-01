package servers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/server"
)

type Backend struct {
	URL       string
	Alive     bool
	FailCount int
	mu        sync.RWMutex
}

func (b *Backend) SetAlive(alive bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.Alive = alive

	if alive {
		b.FailCount = 0
	}
}

func (b *Backend) IsAlive() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()

	return b.Alive
}

func (b *Backend) MarkFailure() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.FailCount++

	if b.FailCount >= 3 {
		b.Alive = false
	}
}

type LoadBalancer struct {
	backends []*Backend
	counter  uint64
	client   *http.Client
}

func NewLoadBalancer(urls []string) *LoadBalancer {
	backends := make([]*Backend, 0, len(urls))

	for _, u := range urls {
		backends = append(backends, &Backend{
			URL:   u,
			Alive: true,
		})
	}

	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   20,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	return &LoadBalancer{
		backends: backends,
		client: &http.Client{
			Timeout:   15 * time.Second,
			Transport: transport,
		},
	}
}

// 轮询选择一个可用节点
func (lb *LoadBalancer) NextBackend() *Backend {
	n := len(lb.backends)

	if n == 0 {
		return nil
	}

	start := int(atomic.AddUint64(&lb.counter, 1) % uint64(n))

	for i := range n {
		idx := (start + i) % n

		if lb.backends[idx].IsAlive() {
			return lb.backends[idx]
		}
	}

	// 如果没有 alive 的，就返回轮询到的一个，避免完全不可用
	return lb.backends[start]
}

// 转发请求，失败自动重试其他节点
func (lb *LoadBalancer) Proxy(w http.ResponseWriter, r *http.Request) {
	bodyBytes, err := io.ReadAll(r.Body)

	if err != nil {
		http.Error(w, "failed to read request body", http.StatusBadRequest)
		return
	}

	defer r.Body.Close()

	var lastErr error
	tried := make(map[string]bool)

	for i := 0; i < len(lb.backends); i++ {
		backend := lb.NextBackend()

		if backend == nil {
			http.Error(w, "no backend available", http.StatusServiceUnavailable)

			return
		}

		if tried[backend.URL] {
			continue
		}

		tried[backend.URL] = true

		err = lb.forwardRequest(w, r, bodyBytes, backend)

		if err == nil {

			return
		}

		log.Printf("backend failed: %s, err=%v", backend.URL, err)
		backend.MarkFailure()

		lastErr = err
	}

	http.Error(w, "all backends failed: "+lastErr.Error(), http.StatusBadGateway)
}

func (lb *LoadBalancer) forwardRequest(w http.ResponseWriter, r *http.Request, body []byte, backend *Backend) error {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	targetURL := backend.URL

	// if r.URL.Path != "/" {
	// 	targetURL = backend.URL + r.URL.Path
	// }

	if r.URL.RawQuery != "" {
		targetURL += "?" + r.URL.RawQuery
	}

	logx.Infof("ForwardRequest: targetURL=%s", targetURL)

	req, err := http.NewRequestWithContext(ctx, r.Method, targetURL, bytes.NewReader(body))

	if err != nil {
		return err
	}

	// 复制请求头
	for k, vv := range r.Header {
		for _, v := range vv {
			req.Header.Add(k, v)
		}
	}

	// 确保 JSON-RPC 请求格式
	if req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := lb.client.Do(req)

	if err != nil {
		return err
	}

	defer resp.Body.Close()

	// 如果上游返回 5xx，也认为失败，可切换节点
	if resp.StatusCode >= 500 {
		return errors.New("upstream returned " + resp.Status)
	}

	backend.SetAlive(true)

	// 回写响应头
	for k, vv := range resp.Header {
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}

	w.WriteHeader(resp.StatusCode)

	_, err = io.Copy(w, resp.Body)

	return err
}

// 定时健康检查
func (lb *LoadBalancer) HealthCheck() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		for _, backend := range lb.backends {
			go func(b *Backend) {
				ok := lb.checkBackend(b)
				b.SetAlive(ok)

				// if ok {
				// 	// log.Printf("health check OK: %s", b.URL)
				// } else {
				// 	logx.Errorf("health check FAIL: %s", b.URL)
				// }
			}(backend)
		}
	}
}

func (lb *LoadBalancer) checkBackend(b *Backend) bool {
	payload := []byte(`{"jsonrpc":"2.0","method":"eth_blockNumber","params":[],"id":1}`)

	req, err := http.NewRequest("POST", b.URL, bytes.NewReader(payload))

	if err != nil {
		return false
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := lb.client.Do(req)

	if err != nil {
		return false
	}

	defer resp.Body.Close()

	return resp.StatusCode >= 200 && resp.StatusCode < 500
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	size   int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	n, err := r.ResponseWriter.Write(b)
	r.size += n
	return n, err
}

func accessLogMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		if r.RequestURI == "/info" {
			return
		}

		peerIP := r.RemoteAddr                    // TCP 直连对端地址（ip:port）
		realIP := r.Header.Get("X-Forwarded-For") // 优先取 X-Forwarded-For（经过 LB/Envoy 转发后的真实客户端 IP），没有则从 RemoteAddr 拆出纯 IP

		if realIP == "" {
			realIP, _, _ = net.SplitHostPort(r.RemoteAddr)
		}

		logx.Infof("Access %s peer='%s' rid='%s' \"%s %s %s\" %d %dB %s",
			realIP, peerIP,
			r.Header.Get("x-request-id"),
			r.Method, r.RequestURI, r.Proto,
			rec.status, rec.size,
			time.Since(start),
		)
	})
}

func RunInfuraServer(port int, upstreams []string) *http.Server {
	lb := NewLoadBalancer(upstreams)

	go lb.HealthCheck()

	mux := http.NewServeMux()
	mux.HandleFunc("/", lb.Proxy)

	mux.HandleFunc("/info", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	addr := fmt.Sprintf(":%d", port)

	// https://getemoji.com/
	log.Printf("⚾️ Infura Load balancer listening on %s", addr)

	return server.ListenAndServe(addr, accessLogMiddleware(mux))
}
