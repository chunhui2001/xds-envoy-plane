package controllers

import (
	"fmt"
	"mime/multipart"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/request"
	"xds-envoy-plane/pkg/tlsutil"
	"xds-envoy-plane/pkg/utils"
	"xds-envoy-plane/requester"
	"xds-envoy-plane/service"
)

func failService(c *request.Context, err error) {
	c.Failc(service.StatusCode(err), "%s", err.Error())
}

func AddListenerForm(c *request.Context) {
	tenantID := c.Param("tenantID")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	data := service.LoadListenerForm(tenantID, c.Query("listenerName"))

	if data.InvalidName != "" {
		c.FlashMessage("无效的 listenerName: '" + data.InvalidName + "'")
	}

	alsListenerName := "{listener}"
	if data.CurrListener != nil && data.CurrListener.ListenerName != "" {
		alsListenerName = data.CurrListener.ListenerName
	}

	rls := types.DefaultRlsAlgorithm()
	if data.CurrListener != nil {
		rls = data.CurrListener.RlsAlgorithm
	}

	c.Jet(
		200,
		"add_listener.html",
		gin.H{
			"tenantID":       data.TenantID,
			"listeners":      data.Listeners,
			"currListener":   data.CurrListener,
			"tlsFiles":       data.TlsFiles,
			"rootDir":        utils.RootDir(),
			"alsLogFilePath": utils.EnvoyLogFile("envoy_" + alsListenerName + "_access.log"),
			"rls":            rls,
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

	var payload types.ListenerSpec

	if err := c.ShouldBind(&payload); err != nil {
		c.Failc(413, "Error=%+v", err)

		return
	}

	form, _ := c.MultipartForm()
	deletedIDs := parseDeletedIDs(form)

	var newCerts []tlsutil.DomainCert

	if crtFiles := form.File["tls_crt[]"]; len(crtFiles) > 0 {
		certs, _, err := tlsutil.ValidateTLSForDomains(crtFiles, form.File["tls_key[]"], strings.Split(payload.DomainNames, ","))

		if err != nil {
			c.Failc(400, "%v", err)

			return
		}

		newCerts = certs
	}

	exists := service.LookupListener(tenantID, listenerName)

	if listenerName != "" && exists == nil {
		c.Failc(413, "无效的 listenerName: '%s'", listenerName)

		return
	}

	if _, err := service.UpsertListener(
		x,
		service.UpsertListenerInput{
			TenantID:   tenantID,
			ExistsName: listenerName,
			Exists:     exists,
			Spec:       payload,
			NewCerts:   newCerts,
			DeletedIDs: deletedIDs,
		},
	); err != nil {
		failService(c, err)

		return
	}

	if listenerName != "" {
		c.FlashMessage("Listener 更新成功: '" + payload.Name + "'")
	} else {
		c.FlashMessage("Listener 创建成功: '" + payload.Name + "'")
	}

	c.OK(true)
}

func DownloadTlsFile(c *request.Context) {
	tenantID := c.Param("tenantID")
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	kind := c.DefaultQuery("kind", "crt")

	if tenantID == "" || err != nil || id == 0 {
		c.Failc(413, "%s", "invalid tls file id")

		return
	}

	file, err := service.LoadTlsFileDownload(tenantID, id, kind)
	if err != nil {
		failService(c, err)

		return
	}

	if file == nil {
		c.Failc(404, "%s", "tls file not found")

		return
	}

	name := strings.NewReplacer(`"`, "_", "\n", "", "\r", "", "/", "_", "\\", "_").Replace(file.Filename)
	if name == "" {
		name = "download.pem"
	}

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	c.Data(200, "application/x-pem-file; charset=utf-8", []byte(file.Body))
}

func parseDeletedIDs(form *multipart.Form) []uint64 {
	if form == nil {
		return nil
	}

	deletedStr := strings.Join(form.Value["tls_deleted_ids"], ",")
	if deletedStr == "" {
		return nil
	}

	var deletedIDs []uint64

	for s := range strings.SplitSeq(deletedStr, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}

		if id, err := strconv.ParseUint(s, 10, 64); err == nil {
			deletedIDs = append(deletedIDs, id)
		}
	}

	return deletedIDs
}

func DelListener(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")
	listenerName := c.Query("listenerName")

	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	if err := service.PushDelListener(x, tenantID, listenerName); err == nil {
		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func AddClusterForm(c *request.Context) {
	tenantID := c.Param("tenantID")
	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	data := service.LoadClusterForm(tenantID, c.Query("clusterName"))

	c.Jet(200, "add_cluster.html", gin.H{
		"tenantID":    data.TenantID,
		"clusters":    data.Clusters,
		"currCluster": data.CurrCluster,
	})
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

	exists := service.LookupCluster(tenantID, clusterName)

	if clusterName != "" && exists == nil {
		c.FlashMessage("无效的 cluster 名字: '" + clusterName + "'")
		c.OK(true)
	} else if exists != nil {
		clusterName = exists.ClusterName
	}

	if _, err := service.PushAddCluster(x, tenantID, exists, clusterName, req); err == nil {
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

	if err := service.PushDelCluster(x, tenantID, clusterName); err == nil {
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

	if err := service.PushDelRoute(x, tenantID, routeName); err == nil {
		c.OK(true)
	} else {
		c.Failc(500, "%+v", err)
	}
}

func AddRouteForm(c *request.Context, x core.ADSServer) {
	tenantID := c.Param("tenantID")
	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	data, err := service.LoadRouteForm(x, tenantID, c.Query("routeName"))
	if err != nil {
		failService(c, err)

		return
	}

	c.Jet(200, "add_route.html", gin.H{
		"tenantID":      data.TenantID,
		"allRoutes":     data.AllRoutes,
		"clusterNames":  data.ClusterNames,
		"currRoutes":    data.CurrRoutes,
		"currRouteName": data.CurrRouteName,
	})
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
		if rows := service.LookupRoutes(tenantID, routeName); len(rows) > 0 {
			existsRoute = routeName
		}
	}

	routeNameOut, err := service.PushAddRoute(x, tenantID, existsRoute, req)
	if err != nil {
		c.FlashMessage(fmt.Sprintf("Route 更新失败: '"+routeNameOut+"', Error=%+v", err))
		c.OK(false)

		return
	}

	if existsRoute != "" {
		c.FlashMessage("Route 更新成功: '" + routeNameOut + "'")
	} else {
		c.FlashMessage("Route 创建成功: '" + routeNameOut + "'")
	}

	c.OK(true)
}

func Upstreams(c *request.Context, envoys []core.NodeInfo) {
	tenantID := c.Param("tenantID")
	if tenantID == "" {
		c.Failc(413, "%s", "tenantID required")

		return
	}

	data, err := service.LoadUpstreams(envoys, tenantID)
	if err != nil {
		failService(c, err)

		return
	}

	c.Jet(200, "up_streams.html", gin.H{
		"tenantID": data.TenantID,
		"clusters": data.Clusters,
	})
}
