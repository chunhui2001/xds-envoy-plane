package server

import (
	"errors"
	"net/http"

	"xds-envoy-plane/pkg/logx"
)

func ListenAndServe(addr string, handler http.Handler) *http.Server {
	srv := &http.Server{
		Addr:    addr,
		Handler: handler,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logx.Errorf("http server %s: %v", addr, err)
		}
	}()

	return srv
}
