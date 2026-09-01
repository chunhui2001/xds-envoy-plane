package lifecycle

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"google.golang.org/grpc"

	"xds-envoy-plane/pkg/logx"
)

type Registry struct {
	mu   sync.Mutex
	grpc []*grpc.Server
	http []*http.Server
}

func (r *Registry) AddGRPC(s *grpc.Server) {
	if s == nil {
		return
	}

	r.mu.Lock()
	r.grpc = append(r.grpc, s)
	r.mu.Unlock()
}

func (r *Registry) AddHTTP(s *http.Server) {
	if s == nil {
		return
	}

	r.mu.Lock()
	r.http = append(r.http, s)
	r.mu.Unlock()
}

func (r *Registry) Shutdown(ctx context.Context) {
	r.mu.Lock()
	grpcServers := append([]*grpc.Server{}, r.grpc...)
	httpServers := append([]*http.Server{}, r.http...)
	r.mu.Unlock()

	var wg sync.WaitGroup

	for _, s := range grpcServers {
		wg.Add(1)
		go func(s *grpc.Server) {
			defer wg.Done()
			s.GracefulStop()
		}(s)
	}

	for _, s := range httpServers {
		wg.Add(1)
		go func(s *http.Server) {
			defer wg.Done()
			if err := s.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
				logx.Errorf("http shutdown: %v", err)
			}
		}(s)
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		for _, s := range grpcServers {
			s.Stop()
		}
	}
}
