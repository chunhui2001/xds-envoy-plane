package xds_server

import (
	"fmt"
	"net/http"

	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/server"
)

func RunShadowServer(port int) *http.Server {
	if port == 0 {
		return nil
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		method := r.Method
		path := r.URL.Path
		headers := r.Header

		logx.Infof("[SHADOW] %s %s headers=%v", method, path, headers)

		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, "shadow-received")
	})

	addr := fmt.Sprintf(":%d", port)
	logx.Infof("🖥️  Shadow Service listening on %s", addr)

	return server.ListenAndServe(addr, mux)
}
