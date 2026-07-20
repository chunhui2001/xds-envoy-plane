package controllers

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/samber/lo"

	"strings"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/entities"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/pkg/tlsutil"
	"xds-envoy-plane/records"

	"xds-envoy-plane/requester"
	"xds-envoy-plane/service"
)

type tlsFileDTO struct {
	ID           uint64 `json:"id"`
	Domain       string `json:"domain"`
	ClassifyRole string `json:"classifyRole"`
	EKU          string `json:"eku"`
	SpiffeIDs    string `json:"spiffeIds"`
	SANs         string `json:"sans"`
	CrtFilename  string `json:"crtFilename"`
	KeyFilename  string `json:"keyFilename"`
	CaFilename   string `json:"caFilename"`
	CrtPlain     string `json:"crtPlain"`
	KeyPlain     string `json:"keyPlain"`
	CaPlain      string `json:"caPlain"`
}

func AddListenerForm(c *request.Context) {
	tenantID := c.Param("tenantID")
	listenerName := c.Query("listenerName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	listeners, _ := service.SelectListeners(tenantID, nil)

	var currListener *conf.ListenerConf = nil
	var tlsFiles []tlsFileDTO

	if listenerName != "" {
		if list_listener, _ := service.SelectListeners(tenantID, &listenerName); len(list_listener) > 0 {
			currListener = &list_listener[0]

			if rows, err := service.SelectTlsFiles(tenantID, currListener.ListenerName, currListener.RouteName); err == nil {
				tlsFiles = make([]tlsFileDTO, 0, len(rows))

				for _, r := range rows {
					tlsFiles = append(
						tlsFiles,
						tlsFileDTO{
							ID:           r.ID,
							Domain:       r.DomainName,
							ClassifyRole: r.ClassifyRole,
							EKU:          r.EKU,
							SpiffeIDs:    r.SpiffeIDs,
							SANs:         r.SANs,
							CrtFilename:  r.CrtFilename,
							KeyFilename:  r.KeyFilename,
							CaFilename:   r.CaFilename,
							CrtPlain:     r.CrtPlain,
							KeyPlain:     r.KeyPlain,
							CaPlain:      r.CaPlain,
						},
					)
				}
			}
		} else {
			c.FlashMessage("无效的 listenerName: '" + listenerName + "'")
		}
	}

	c.Jet(
		200,
		"add_listener.html",
		gin.H{
			"tenantID":     tenantID,
			"listeners":    listeners,
			"currListener": currListener,
			"tlsFiles":     tlsFiles,
		},
	)
}

func AddListenerPost(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")
	listenerName := c.Query("listenerName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	var payload = &types.ListenerSpec{}

	if err := c.ShouldBind(&payload); err != nil {
		c.Failc(413, "Error=%+v", err)

		return
	}

	form, _ := c.MultipartForm()

	crtFiles := form.File["tls_crt[]"]
	keyFiles := form.File["tls_key[]"]

	domainNames := payload.DomainNames
	domains := strings.Split(domainNames, ",")

	// 用户在回显中删除的 tls 文件 f_id 列表
	var deletedIDs []uint64

	if deletedStr := strings.Join(form.Value["tls_deleted_ids"], ","); deletedStr != "" {
		for s := range strings.SplitSeq(deletedStr, ",") {
			s = strings.TrimSpace(s)

			if s == "" {
				continue
			}

			if id, err := strconv.ParseUint(s, 10, 64); err == nil {
				deletedIDs = append(deletedIDs, id)
			}
		}
	}

	// HTTPs + 有域名时必须要有证书: 新上传或 DB 已存(且未被本次删除)的均可。
	if payload.Protocol == "HTTPs" && len(domains) > 0 && len(crtFiles) == 0 {
		hasExisting := false

		if listenerName != "" {
			// 改名场景证书仍关联旧 listener_name, 用 query param 的 listenerName 查而非 payload.Name
			if dbRows, qerr := service.SelectTlsFiles(tenantID, listenerName, payload.RouteName); qerr == nil {
				deletedSet := make(map[uint64]bool, len(deletedIDs))

				for _, id := range deletedIDs {
					deletedSet[id] = true
				}

				for _, row := range dbRows {
					if row.ClassifyRole == "server" && !deletedSet[row.ID] {
						hasExisting = true
						break
					}
				}
			}
		}

		if !hasExisting {
			c.Failc(400, "请上传tls证书")

			return
		}
	}

	var domainCerts []tlsutil.DomainCert

	if len(crtFiles) > 0 {
		certs, _, err := tlsutil.ValidateTLSForDomains(crtFiles, keyFiles, domains)

		if err != nil {
			c.Failc(400, "%v", err)

			return
		}

		domainCerts = certs
	}

	// HTTPs + 有域名时, 校验 (新上传证书 ∪ DB 存留且未被本次删除的 server 证书) 是否覆盖所有域名。
	// 覆盖删除场景: 删除某回显证书后, 剩余证书可能无法覆盖全部域名, 此处拦截。
	if payload.Protocol == "HTTPs" && len(domains) > 0 {
		uncovered := make([]string, 0, len(domains))

		for _, d := range domains {
			if d = strings.TrimSpace(d); d != "" {
				uncovered = append(uncovered, d)
			}
		}

		// 新上传的 server 证书先扣一遍。
		for _, dc := range domainCerts {
			if len(uncovered) == 0 {

				break
			}

			if dc.CertInfo.Role != "server" || len(dc.CrtData) == 0 {

				continue
			}

			if cert, perr := tlsutil.ParseCertFromPEM(dc.CrtData); perr == nil {
				uncovered = tlsutil.CertCoversAllDomains(cert, uncovered)
			}
		}

		// DB 存留的 server 证书(排除本次删除) 扣剩余。
		if len(uncovered) > 0 && listenerName != "" {
			deletedSet := make(map[uint64]bool, len(deletedIDs))

			for _, id := range deletedIDs {
				deletedSet[id] = true
			}

			// 改名场景证书仍关联旧 listener_name, 用 query param 的 listenerName 查而非 payload.Name
			if dbRows, qerr := service.SelectTlsFiles(tenantID, listenerName, payload.RouteName); qerr == nil {
				for _, row := range dbRows {
					if len(uncovered) == 0 {

						break
					}

					if row.ClassifyRole != "server" || row.CrtPlain == "" || deletedSet[row.ID] {

						continue
					}

					if cert, perr := tlsutil.ParseCertFromPEM([]byte(row.CrtPlain)); perr == nil {
						uncovered = tlsutil.CertCoversAllDomains(cert, uncovered)
					}
				}
			}
		}

		if len(uncovered) > 0 {
			c.Failc(400, "以下域名未被任何服务端证书覆盖: %s", strings.Join(uncovered, ", "))

			return
		}
	}

	for _, cert := range domainCerts {
		logx.Infof("domainCerts: ListenerName=%s, RouteName=%s, DomainName=%s, NotBefore=%s, NotAfter=%s, Serial=%s", payload.Name, payload.RouteName, cert.Domain, cert.CertInfo.NotBefore, cert.CertInfo.NotAfter, cert.CertInfo.Serial)
	}

	// 删除回显移除项 + 保存新上传证书, 在同一事务内执行。
	if err := service.SaveTlsFilesTx(tenantID, payload.Name, payload.RouteName, deletedIDs, domainCerts); err != nil {
		c.Failc(500, "保存证书失败: %v", err)

		return
	}

	var currListener *conf.ListenerConf = nil

	if listenerName != "" {
		if listenerName != "" {
			if list_listener, _ := service.SelectListeners(tenantID, &listenerName); len(list_listener) > 0 {
				currListener = &list_listener[0]
			} else {
				c.FlashMessage("无效的 listenerName: '" + listenerName + "'")
			}
		}
	}

	if spec, updateRoutes, err := service.AddListener(tenantID, currListener, *payload); err == nil {
		logx.Infof("AddListener: RouteName=%s, updateRoutes: size=%d", spec.RouteName, len(updateRoutes))

		if spec.Protocol == "HTTPs" || spec.Protocol == "gRPCs" {
			if ds, qerr := service.BuildDomainSpecs(tenantID, spec.Name, spec.RouteName); qerr == nil {
				spec.Domains = ds
			}
		}

		x.AddRDsListener(tenantID, currListener, spec, updateRoutes)

		if listenerName != "" {
			c.FlashMessage("Listener 更新成功: '" + payload.Name + "'")
		} else {
			c.FlashMessage("Listener 创建成功: '" + payload.Name + "'")
		}

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func DelListener(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")
	listenerName := c.Query("listenerName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	if err := service.DelListener(tenantID, listenerName); err == nil {
		x.DelRDsListener(tenantID, listenerName)

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func AddClusterForm(c *request.Context) {
	tenantID := c.Param("tenantID")
	clusterName := c.Query("clusterName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	cls, _ := service.SelectClusters(tenantID, nil)
	var currCluster *conf.ClusterConf = nil

	if clusterName != "" {
		if list, _ := service.SelectClusters(tenantID, &clusterName); len(list) > 0 {
			currCluster = &list[0]
		}
	}

	c.Jet(
		200,
		"add_cluster.html",
		gin.H{
			"tenantID":    tenantID,
			"clusters":    cls,
			"currCluster": currCluster,
		},
	)
}

func AddClusterPost(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")
	clusterName := c.Query("clusterName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	var req requester.AddClusterRequest

	if err := c.ShouldBind(&req); err != nil {
		c.Failc(413, "%+v", err.Error())

		return
	}

	var exists *conf.ClusterConf

	if clusterName != "" {
		if list, _ := service.SelectClusters(tenantID, &clusterName); len(list) > 0 {
			clusterName = list[0].ClusterName
			exists = &list[0]
		} else {
			c.FlashMessage("无效的 cluster 名字: '" + clusterName + "'")

			c.OK(true)
		}
	}

	if cls, edpts, updateRoute, err := service.AddCluster(tenantID, exists, req); err == nil {
		x.AddCluster(tenantID, clusterName, cls, updateRoute, edpts...)

		if clusterName != "" {
			c.FlashMessage("Cluster 更新成功: '" + req.ClusterName + "'")
		} else {
			c.FlashMessage("Cluster 创建成功: '" + req.ClusterName + "'")
		}

		c.OK(true)
	} else {
		c.FlashMessage(fmt.Sprintf("Cluster 创建失败: '%s', Error=%+v", req.ClusterName, err))

		c.Failc(500, "%+v", err)
	}
}

func DelCluster(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")
	clusterName := c.Query("clusterName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	if err := service.DelCluster(tenantID, clusterName); err == nil {
		x.DelCluster(tenantID, clusterName)

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func DelRoute(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")
	routeName := c.Query("routeName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	if err := service.DelRoute(tenantID, routeName); err == nil {
		x.DelRoute(tenantID, routeName)

		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func AddRouteForm(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")
	currRouteName := c.Query("routeName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	var currRoutes []records.RouteRecord = nil

	if currRouteName != "" {
		if rows, err := service.SelectRoutesByRouteName(tenantID, currRouteName); err == nil {
			currRoutes = rows
		}
	}

	envoys := x.ListNodes()

	if len(envoys) == 0 {
		c.Failc(400, "%s", "稍后在试试..")

		return
	}

	var envoy *core.NodeInfo = nil

	for _, item := range envoys {
		if item.TenantID == tenantID {
			envoy = &item
		}
	}

	if envoy == nil {
		c.Failc(413, "%s", "invalid tenantID")

		return
	}

	_admir_addr := envoy.AdminListener(envoy.ListenersOutside)

	if conf.Conf.Server.ServerDocker {
		_admir_addr = envoy.AdminListener(envoy.ListenersInside)
	}

	_, routers, err := service.QueryConfig(_admir_addr)

	if err != nil {
		c.Failc(500, "%s", "稍后在试试..")

		return
	}

	var allRoutes = make([]string, 0)

	for _, route := range routers {
		allRoutes = append(allRoutes, route.Name)
	}

	clusterNames := make([]string, 0)

	if cl, err := service.QueryClusters(_admir_addr); err == nil {
		clusterNames = lo.Uniq(lo.Map(cl, func(v entities.ClusterStatus, _ int) string {
			return v.Name
		}))
	}

	routeNames, _ := service.SelectUnRefrencedRouteNames(tenantID, allRoutes)

	if routeNames != nil {
		allRoutes = append(allRoutes, routeNames...)
	}

	c.Jet(
		200,
		"add_route.html",
		gin.H{
			"tenantID":      tenantID,
			"allRoutes":     allRoutes,
			"clusterNames":  clusterNames,
			"currRoutes":    currRoutes,
			"currRouteName": currRouteName,
		},
	)
}

func AddRoutePost(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")
	routeName := c.Query("routeName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	var req requester.AddRouteRequest

	if err := c.ShouldBind(&req); err != nil {
		c.Failc(413, "%+v", err.Error())

		return
	}

	existsRoute := ""

	if routeName != "" {
		if list, _ := service.SelectRoutesByRouteName(tenantID, routeName); len(list) == 0 {
			// c.FlashMessage("无效的 routeName 名字: '" + routeName + "'")

			routeName = ""
		} else {
			existsRoute = routeName
		}
	}

	if _routeName, spec, err := service.AddRoute(tenantID, existsRoute, req); err != nil {
		c.FlashMessage(fmt.Sprintf("Route 更新失败: '"+_routeName+"', Error=%+v", err))

		c.OK(false)
		return
	} else {

		x.AddRoute(tenantID, _routeName, spec...)

		if existsRoute != "" {
			c.FlashMessage("Route 更新成功: '" + _routeName + "'")
		} else {

			c.FlashMessage("Route 创建成功: '" + _routeName + "'")
		}
	}

	c.OK(true)
}

func Upstreams(c *request.Context, envoys []core.NodeInfo) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	clusters := make([]entities.ClusterStatus, 0)

	var envoy *core.NodeInfo = nil

	for _, node := range envoys {
		if node.TenantID == tenantID {
			envoy = &node

			break
		}
	}

	if envoy == nil {
		c.Failc(413, "%s", "invalid tenantID")

		return
	}

	_admir_addr := envoy.AdminListener(envoy.ListenersOutside)

	if conf.Conf.Server.ServerDocker {
		_admir_addr = envoy.AdminListener(envoy.ListenersInside)
	}

	if cl, err := service.QueryClusters(_admir_addr); err == nil {
		clusters = cl
	}

	sort.Slice(
		clusters,
		func(i, j int) bool {
			vi := clusters[i].Name
			vj := clusters[j].Name

			return vi < vj
		},
	)

	c.Jet(
		200,
		"up_streams.html",
		gin.H{
			"tenantID": tenantID,
			"clusters": clusters,
		},
	)
}
