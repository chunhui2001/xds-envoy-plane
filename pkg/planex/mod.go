// Package planex 是 sidecar（ext_authz / RLS 等）访问控制面 HTTP 接口的客户端。
// sidecar 可与控制面分进程部署（role: sidecar），因此只走 HTTP，不依赖控制面内存。
package planex

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"xds-envoy-plane/entities"
	"xds-envoy-plane/pkg/conf"
)

const healthyEndpointsTTL = 5 * time.Second

type cachedEndpoints struct {
	hosts    []entities.HostStatus
	expireAt time.Time
}

var (
	healthyEndpointsMu    sync.Mutex
	healthyEndpointsCache = map[string]cachedEndpoints{}

	// 在请求路径上调用，超时必须远小于 Envoy ext_authz / RLS 的超时
	httpClient = &http.Client{Timeout: time.Second}
)

// Addr 返回控制面 HTTP 地址 host:port：优先 xds_plane_addr，否则 127.0.0.1:xds_plane_port；都未配置时为空。
func Addr() string {
	if conf.Conf == nil {
		return ""
	}

	return fmt.Sprintf("%s:%d", conf.Conf.Server.XdsPlaneAddr, conf.Conf.Server.XdsPlanePort)
}

// FetchHealthyEndpoints 经控制面 HTTP 接口 /api/endpoints/:tenantID/:clusterName/healthy
// 查询 cluster 当前健康的 endpoint（数据来自 Envoy admin，不查数据库）。
// 结果按 (tenant, cluster) 缓存 healthyEndpointsTTL；失败不缓存。
// 第一个返回值为请求的控制面 URL（命中缓存或出错时也返回），未配置地址时为空。
func FetchHealthyEndpoints(tenantID, clusterName string) (string, []entities.HostStatus, error) {
	if tenantID == "" || clusterName == "" {
		return "", nil, nil
	}

	addr := Addr()

	if addr == "" {
		return "", nil, fmt.Errorf("control plane address not configured (xds_plane_addr / xds_plane_port)")
	}

	planeURL := fmt.Sprintf("http://%s/api/endpoints/%s/%s/healthy", addr, url.PathEscape(tenantID), url.PathEscape(clusterName))

	key := tenantID + "/" + clusterName
	now := time.Now()

	healthyEndpointsMu.Lock()

	if hit, ok := healthyEndpointsCache[key]; ok && hit.expireAt.After(now) {
		healthyEndpointsMu.Unlock()

		return planeURL, hit.hosts, nil
	}

	healthyEndpointsMu.Unlock()

	req, err := http.NewRequest(http.MethodGet, planeURL, nil)

	if err != nil {
		return planeURL, nil, err
	}

	if user := conf.Conf.Server.AdminUser; user != "" {
		req.SetBasicAuth(user, conf.Conf.Server.AdminPassword)
	}

	resp, err := httpClient.Do(req)

	if err != nil {
		return planeURL, nil, err
	}

	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)

	if err != nil {
		return planeURL, nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return planeURL, nil, fmt.Errorf("control plane %s: http %d", planeURL, resp.StatusCode)
	}

	var envelope struct {
		Code int                   `json:"code"`
		Msg  string                `json:"msg"`
		Data []entities.HostStatus `json:"data"`
	}

	if err := json.Unmarshal(body, &envelope); err != nil {
		return planeURL, nil, err
	}

	if envelope.Code != 200 {
		return planeURL, nil, fmt.Errorf("control plane %s: code=%d msg=%s", planeURL, envelope.Code, envelope.Msg)
	}

	healthyEndpointsMu.Lock()
	healthyEndpointsCache[key] = cachedEndpoints{hosts: envelope.Data, expireAt: now.Add(healthyEndpointsTTL)}
	healthyEndpointsMu.Unlock()

	return planeURL, envelope.Data, nil
}
