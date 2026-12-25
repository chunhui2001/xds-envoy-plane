// Package planex 是 sidecar（ext_authz / RLS 等）访问控制面 HTTP 接口的客户端。
// sidecar 可与控制面分进程部署（role: sidecar），因此只走 HTTP，不依赖控制面内存。
package planex

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"xds-envoy-plane/entities"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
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

	lookupIP = net.LookupIP
)

// Addr 返回第一个控制面 HTTP 地址 host:port。多地址时见 HTTPAddrs。
func Addr() string {
	addrs := HTTPAddrs()
	if len(addrs) == 0 {
		return ""
	}

	return addrs[0]
}

// HTTPAddrs 控制面 HTTP 候选。xds_plane_addr 可逗号分隔多个 hostname；
// 空则 127.0.0.1:xds_plane_port。每项可以是 host 或 host:port。
func HTTPAddrs() []string {
	if conf.Conf == nil {
		return nil
	}

	port := conf.Conf.Server.XdsPlanePort
	raw := strings.TrimSpace(conf.Conf.Server.XdsPlaneAddr)
	if raw == "" {
		if port <= 0 {
			return nil
		}

		return []string{net.JoinHostPort("127.0.0.1", strconv.Itoa(port))}
	}

	var out []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if _, _, err := net.SplitHostPort(part); err == nil {
			out = append(out, part)
			continue
		}
		if port <= 0 {
			continue
		}
		out = append(out, net.JoinHostPort(part, strconv.Itoa(port)))
	}

	return out
}

func expandAddr(hostport string) []string {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		return []string{hostport}
	}
	if ip := net.ParseIP(host); ip != nil {
		return []string{hostport}
	}

	ips, err := lookupIP(host)
	if err != nil || len(ips) == 0 {
		return []string{hostport}
	}

	seen := make(map[string]struct{}, len(ips))
	out := make([]string, 0, len(ips))
	for _, ip := range ips {
		s := ip.String()
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, net.JoinHostPort(s, port))
	}
	if len(out) == 0 {
		return []string{hostport}
	}

	return out
}

func planeTargets() []string {
	var targets []string
	seen := make(map[string]struct{})
	for _, addr := range HTTPAddrs() {
		for _, t := range expandAddr(addr) {
			if _, ok := seen[t]; ok {
				continue
			}
			seen[t] = struct{}{}
			targets = append(targets, t)
		}
	}

	return targets
}

func healthyURL(addr, tenantID, clusterName string) string {
	return fmt.Sprintf("http://%s/api/endpoints/%s/%s/healthy", addr, url.PathEscape(tenantID), url.PathEscape(clusterName))
}

// FetchHealthyEndpoints 经控制面 HTTP 接口 /api/endpoints/:tenantID/:clusterName/healthy
// 查询 cluster 当前健康的 endpoint（数据来自 Envoy admin，不查数据库）。
// 结果按 (tenant, cluster) 缓存 healthyEndpointsTTL；失败不缓存。
// 多 A 记录 / 逗号地址：按解析结果依次尝试，失败换下一个。
// 第一个返回值为实际请求（或最后一次尝试）的控制面 URL。
func FetchHealthyEndpoints(tenantID, clusterName string) (string, []entities.HostStatus, error) {
	if tenantID == "" || clusterName == "" {
		return "", nil, nil
	}

	targets := planeTargets()
	if len(targets) == 0 {
		return "", nil, fmt.Errorf("control plane address not configured (xds_plane_addr / xds_plane_port)")
	}

	key := tenantID + "/" + clusterName
	now := time.Now()
	firstURL := healthyURL(targets[0], tenantID, clusterName)

	healthyEndpointsMu.Lock()
	if hit, ok := healthyEndpointsCache[key]; ok && hit.expireAt.After(now) {
		healthyEndpointsMu.Unlock()

		return firstURL, hit.hosts, nil
	}
	healthyEndpointsMu.Unlock()

	var lastURL string
	var lastErr error
	for i, addr := range targets {
		planeURL := healthyURL(addr, tenantID, clusterName)
		lastURL = planeURL
		hosts, err := fetchOnce(planeURL)
		if err == nil {
			if i > 0 {
				logx.Infof("planex GET %s ok after retry", planeURL)
			} else {
				logx.Infof("planex GET %s", planeURL)
			}
			healthyEndpointsMu.Lock()
			healthyEndpointsCache[key] = cachedEndpoints{hosts: hosts, expireAt: now.Add(healthyEndpointsTTL)}
			healthyEndpointsMu.Unlock()

			return planeURL, hosts, nil
		}
		lastErr = err
		logx.Warnf("planex GET %s: %v", planeURL, err)
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("control plane unreachable")
	}

	return lastURL, nil, lastErr
}

func fetchOnce(planeURL string) ([]entities.HostStatus, error) {
	req, err := http.NewRequest(http.MethodGet, planeURL, nil)
	if err != nil {
		return nil, err
	}

	if conf.Conf != nil {
		if user := conf.Conf.Server.AdminUser; user != "" {
			req.SetBasicAuth(user, conf.Conf.Server.AdminPassword)
		}
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}

	var envelope struct {
		Code int                   `json:"code"`
		Msg  string                `json:"msg"`
		Data []entities.HostStatus `json:"data"`
	}

	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}

	if envelope.Code != 200 {
		return nil, fmt.Errorf("code=%d msg=%s", envelope.Code, envelope.Msg)
	}

	return envelope.Data, nil
}
