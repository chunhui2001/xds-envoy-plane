package xds_server

import (
	"fmt"
	"log"
	"net/http"

	"xds-envoy-plane/pkg/logx"
	// "xds-envoy-plane/pkg/utils"
)

func RunShadowServer(port int) {
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// start := time.Now()

		// 读取请求信息
		method := r.Method
		path := r.URL.Path
		headers := r.Header

		// 1%
		// if utils.SampleLog(100) {
		logx.Infof("[SHADOW] %s %s headers=%v", method, path, headers)
		// }

		// 模拟处理延迟
		// time.Sleep(10 * time.Millisecond)

		// Shadow 服务不返回给客户端原始响应，返回空 200
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, "shadow-received")

		// log.Infof("[SHADOW] processed in %v\n", time.Since(start))
	})

	log.Printf("🖥️  Shadow Service listening on :%d", port)

	if err := http.ListenAndServe(fmt.Sprintf(":%d", port), mux); err != nil {
		logx.Fatalf("Shadow service failed: %v", err)
	}
}
