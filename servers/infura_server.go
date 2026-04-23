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

				if ok {
					// log.Printf("health check OK: %s", b.URL)
				} else {
					logx.Errorf("health check FAIL: %s", b.URL)
				}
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

func RunInfuraServer(port int) {
	urls := []string{
		"https://mainnet.infura.io/v3/8b5de70d6cdc460e911a3bb141dc1a79",
		"https://mainnet.infura.io/v3/4f26ec4a8ee24e2596112b826b3dba62",
		"https://mainnet.infura.io/v3/9835b7c856614fcc8c569d67fc8b1427",
		"https://mainnet.infura.io/v3/84d4fb302f824d55a53944f40fa8ef18",
		"https://mainnet.infura.io/v3/4199f800bd5e47cd985499cf50ef4dde",
		"https://mainnet.infura.io/v3/6d76e84d4722424c906c26b3c78a4a65",
		"https://mainnet.infura.io/v3/031e253140e6401794fc3db9048e9e77",
		"https://mainnet.infura.io/v3/fedf665469c044ffa50606459bfd8c54",
		"https://mainnet.infura.io/v3/d794d2820c2a49f4a1ffa1871ce35318",
		"https://mainnet.infura.io/v3/95d3e329fed74a1fbf3ef9b56a0b4bdd",
		"https://mainnet.infura.io/v3/a7d50d8999914e5cba1055f83161bd4c",
		"https://mainnet.infura.io/v3/8b5de70d6cdc460e911a3bb141dc1a79",
		"https://mainnet.infura.io/v3/4f26ec4a8ee24e2596112b826b3dba62",
	}

	lb := NewLoadBalancer(urls)

	go lb.HealthCheck()

	mux := http.NewServeMux()
	mux.HandleFunc("/", lb.Proxy)

	mux.HandleFunc("/info", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	addr := fmt.Sprintf(":%d", port)

	log.Printf("🖥️  Infura Load balancer listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
