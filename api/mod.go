package api

import (
	"os/exec"
	"runtime"
	"xds-envoy-plane/core"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/requester"
	"xds-envoy-plane/service"

	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"

	"syscall"
)

func failService(c *request.Context, err error) {
	c.Failc(service.StatusCode(err), "%+v", err)
}

func GetRevision(c *request.Context) {
	tenantID, ok := requireTenant(c)
	if !ok {
		return
	}

	c.OKRev(true, service.CurrentRevision(tenantID))
}

func applyRouteExpectedRevision(c *request.Context, req *requester.AddRouteRequest) bool {
	expected, err := service.MergeExpectedRevision(c.GetHeader("If-Match"), req.BaseRevision)
	if err != nil {
		failService(c, err)

		return false
	}
	req.BaseRevision = expected

	return true
}

func requireTenant(c *request.Context) (string, bool) {
	tenantID := c.Param("tenantID")
	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return "", false
	}

	return tenantID, true
}

// HealthyEndpoints GET /api/endpoints/:tenantID/:clusterName/healthy
// 找到该租户已连接的 Envoy，经其 admin 端口返回 cluster 当前健康的 endpoint。
func HealthyEndpoints(c *request.Context, x core.ADSServer) {
	tenantID, ok := requireTenant(c)
	if !ok {
		return
	}

	clusterName := c.Param("clusterName")

	envoy := service.FindNodeByTenant(x.ListNodes(), tenantID)

	if envoy == nil {
		c.Failc(404, "no connected envoy for tenant %s", tenantID)

		return
	}

	hosts, err := service.QueryHealthyEndpoints(service.AdminAddr(envoy, ""), clusterName)

	if err != nil {
		c.Failc(502, "%+v", err)

		return
	}

	c.OK(hosts)
}

func PushChanged(c *request.Context, x core.ADSServer) {
	tenantID, ok := requireTenant(c)
	if !ok {
		return
	}

	x.PushSnapshot(tenantID)
	c.OK(true)
}

func AddListener(c *request.Context, x core.ADSServer) {
	tenantID, ok := requireTenant(c)

	if !ok {
		return
	}

	listenerName := c.Query("listenerName")

	var payload types.ListenerSpec

	if err := c.BindJSON(&payload); err != nil {
		c.Failc(413, "Error=%+v", err)

		return
	}

	exists := service.LookupListener(tenantID, listenerName)

	if listenerName != "" && exists == nil {
		c.Failc(413, "无效的 listenerName: %s", listenerName)

		return
	}

	certs, err := service.DomainCertsFromSpecs(payload.Domains)

	if err != nil {
		failService(c, err)

		return
	}

	_, rev, err := service.UpsertListener(x, service.UpsertListenerInput{
		TenantID:   tenantID,
		ExistsName: listenerName,
		Exists:     exists,
		Spec:       payload,
		NewCerts:   certs,
	})
	if err != nil {
		failService(c, err)

		return
	}

	c.OKRev(true, rev)
}

func ListListeners(c *request.Context) {
	tenantID, ok := requireTenant(c)
	if !ok {
		return
	}

	rows, err := service.SelectListeners(tenantID, nil)
	if err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	c.OK(rows)
}

func parsePortFromSocketAddress(socketAddress string) (uint32, bool) {
	// socketAddress expected format: "<ip>:<port>", but <ip> might be IPv6.
	// Use the last ':' as separator.
	idx := strings.LastIndex(socketAddress, ":")
	if idx < 0 || idx == len(socketAddress)-1 {
		return 0, false
	}

	portStr := socketAddress[idx+1:]
	p, err := strconv.ParseUint(portStr, 10, 32)
	if err != nil {
		return 0, false
	}

	return uint32(p), true
}

func isLocalTCPPortInUse(port uint32) bool {
	// Probe local TCP port availability by trying to bind on 0.0.0.0.
	// If port is already used, net.Listen should return EADDRINUSE.
	addr := fmt.Sprintf("0.0.0.0:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return errors.Is(err, syscall.EADDRINUSE)
	}

	_ = ln.Close()
	return false
}

type HostProcessInfo struct {
	PID  uint32 `json:"pid"`
	Name string `json:"name"`
}

func findLocalTCPPortProcesses(port uint32) []HostProcessInfo {
	// This endpoint currently focuses on macOS (your original use-case).
	// If lsof is unavailable, we simply return an empty list.
	if runtime.GOOS != "darwin" {
		return nil
	}

	portStr := strconv.FormatUint(uint64(port), 10)
	cmd := exec.Command(
		"lsof",
		"-nP",
		"-iTCP:"+portStr,
		"-sTCP:LISTEN",
	)

	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil
	}

	lines := strings.Split(string(out), "\n")
	byPID := make(map[uint32]HostProcessInfo, 4)

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// Skip header line (usually starts with "COMMAND").
		if strings.HasPrefix(line, "COMMAND") {
			continue
		}

		// Example line (table format):
		// COMMAND   PID ... NAME
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}

		cmdName := fields[0]
		pid, err := strconv.ParseUint(fields[1], 10, 32)
		if err != nil {
			continue
		}

		byPID[uint32(pid)] = HostProcessInfo{PID: uint32(pid), Name: cmdName}
	}

	procs := make([]HostProcessInfo, 0, len(byPID))
	for _, p := range byPID {
		procs = append(procs, p)
	}

	sort.Slice(procs, func(i, j int) bool { return procs[i].PID < procs[j].PID })
	return procs
}

// SelectListenerPortUsed checks whether the given port is already occupied by Envoy listeners
// on the tenant's connected envoy host (via /config_dump listeners).
//
// excludeListenerName is useful when updating an existing listener: it prevents "self" conflict.
func SelectListenerPortUsed(c *request.Context, x core.ADSServer) {
	tenantID, ok := requireTenant(c)

	if !ok {
		return
	}

	if x == nil {
		c.OK(map[string]any{"inUse": false, "listenerNames": []string{}})
		return
	}

	portStr := strings.TrimSpace(c.Query("port"))

	if portStr == "" {
		c.Failc(413, "%s", "port required")
		return
	}

	port64, err := strconv.ParseUint(portStr, 10, 32)

	if err != nil || port64 == 0 {
		c.Failc(413, "%s", "invalid port")
		return
	}

	excludeListenerName := strings.TrimSpace(c.Query("excludeListenerName"))

	envoy := service.FindNodeByTenant(x.ListNodes(), tenantID)

	if envoy == nil {
		// No connected envoy for this tenant: treat as "not in use".
		c.OK(map[string]any{"inUse": false, "listenerNames": []string{}})
		return
	}

	adminAddr := service.AdminAddr(envoy, "")

	listeners, _, err := service.QueryConfig(adminAddr)

	if err != nil {
		c.Failc(500, "%+v", err)
		return
	}

	usedNames := make([]string, 0, 1)

	for _, lis := range listeners {
		if excludeListenerName != "" && lis.ListenerName == excludeListenerName {
			continue
		}

		p, ok := parsePortFromSocketAddress(lis.SocketAddress)

		if !ok {
			continue
		}

		if p == uint32(port64) {
			usedNames = append(usedNames, lis.ListenerName)
		}
	}

	inUseEnvoy := len(usedNames) > 0

	// Extra detection chain: check whether this host OS already has the TCP port occupied.
	// For update scenario, skip host check if excluded listener itself is the one owning this port.
	var inUseOS bool
	if excludeListenerName != "" {
		if curr := service.LookupListener(tenantID, excludeListenerName); curr != nil && curr.ListenerPort == int(port64) {
			inUseOS = false
		} else {
			inUseOS = isLocalTCPPortInUse(uint32(port64))
		}
	} else {
		inUseOS = isLocalTCPPortInUse(uint32(port64))
	}

	hostProcessInfos := make([]HostProcessInfo, 0, 4)
	if inUseOS {
		hostProcessInfos = findLocalTCPPortProcesses(uint32(port64))
	}

	c.OK(map[string]any{
		"inUse":            inUseEnvoy || inUseOS,
		"inUseEnvoy":       inUseEnvoy,
		"inUseOS":          inUseOS,
		"listenerNames":    usedNames,
		"hostProcessInfos": hostProcessInfos,
	})
}

func DelListener(c *request.Context, x core.ADSServer) {
	tenantID, ok := requireTenant(c)
	if !ok {
		return
	}

	if rev, err := service.PushDelListener(x, tenantID, c.Query("listenerName")); err != nil {
		c.Failc(500, "%+v", err)

		return
	} else {
		c.OKRev(true, rev)
	}
}

func AddCluster(c *request.Context, x core.ADSServer) {
	tenantID, ok := requireTenant(c)
	if !ok {
		return
	}

	clusterName := c.Query("clusterName")

	var req requester.AddClusterRequest

	if err := c.ShouldBind(&req); err != nil {
		c.Failc(413, "%+v", err.Error())

		return
	}

	exists := service.LookupCluster(tenantID, clusterName)

	if clusterName != "" && exists == nil {
		c.Failc(413, "无效的 cluster 名字: %s", clusterName)

		return
	}

	if exists != nil {
		clusterName = exists.ClusterName
	}

	if _, rev, err := service.PushAddCluster(x, tenantID, exists, clusterName, req); err != nil {
		c.Failc(500, "%+v", err)

		return
	} else {
		c.OKRev(true, rev)
	}
}

func ListClusters(c *request.Context) {
	tenantID, ok := requireTenant(c)
	if !ok {
		return
	}

	rows, err := service.SelectClusters(tenantID, nil)
	if err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	c.OK(rows)
}

func DelCluster(c *request.Context, x core.ADSServer) {
	tenantID, ok := requireTenant(c)
	if !ok {
		return
	}

	if rev, err := service.PushDelCluster(x, tenantID, c.Query("clusterName")); err != nil {
		c.Failc(500, "%+v", err)

		return
	} else {
		c.OKRev(true, rev)
	}
}

func AddEndpoint(c *request.Context, x core.ADSServer) {
	tenantID, ok := requireTenant(c)
	if !ok {
		return
	}

	clusterName := c.Param("clusterName")
	if clusterName == "" {
		c.Failc(413, "%s", "clusterName required")

		return
	}

	var payload types.EndpointSpec

	if err := c.BindJSON(&payload); err != nil {
		c.Failc(413, "Error=%+v", err)

		return
	}

	if rev, err := service.PushAddEndpoint(x, tenantID, clusterName, payload); err != nil {
		c.Failc(500, "%+v", err)

		return
	} else {
		c.OKRev(true, rev)
	}
}

func AddRoute(c *request.Context, x core.ADSServer) {
	tenantID, ok := requireTenant(c)
	if !ok {
		return
	}

	routeName := c.Query("routeName")

	var req requester.AddRouteRequest

	if err := c.ShouldBind(&req); err != nil {
		c.Failc(413, "%+v", err.Error())

		return
	}

	if !applyRouteExpectedRevision(c, &req) {
		return
	}

	existsRoute := ""
	if routeName != "" {
		if rows := service.LookupRoutes(tenantID, routeName); len(rows) == 0 {
			c.Failc(413, "无效的 routeName 名字: %s", routeName)

			return
		}

		existsRoute = routeName
	}

	if _, rev, err := service.PushAddRoute(x, tenantID, existsRoute, req); err != nil {
		failService(c, err)

		return
	} else {
		c.OKRev(true, rev)
	}
}

func SelectRoutesByRouteName(c *request.Context) {
	tenantID, ok := requireTenant(c)
	if !ok {
		return
	}

	routeName := c.Query("routeName")
	if routeName == "" {
		c.Failc(413, "%s", "routeName required")

		return
	}

	rows, err := service.SelectRoutesByRouteName(tenantID, routeName)
	if err != nil {
		c.Failc(500, "%+v", err)

		return
	}

	c.OK(rows)
}

func DelRoute(c *request.Context, x core.ADSServer) {
	tenantID, ok := requireTenant(c)
	if !ok {
		return
	}

	if rev, err := service.PushDelRoute(x, tenantID, c.Query("routeName")); err != nil {
		c.Failc(500, "%+v", err)

		return
	} else {
		c.OKRev(true, rev)
	}
}
