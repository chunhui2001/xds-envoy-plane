package controllers

import (
	"fmt"
	"mime/multipart"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/logx"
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

	faviconURL := ""
	if data.CurrListener != nil {
		favicon, err := service.SelectListenerFavicon(tenantID, data.CurrListener.ListenerName)
		if err != nil {
			c.Failc(500, "读取 Listener 图标失败: %v", err)
			return
		}
		if favicon != nil && len(favicon.Data) > 0 {
			faviconURL = "/listener-favicon/" + url.PathEscape(tenantID) +
				"?listenerName=" + url.QueryEscape(data.CurrListener.ListenerName)
		}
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
			"faviconURL":     faviconURL,
		},
	)
}

func AddListenerFavicon(c *request.Context) {
	tenantID := c.Param("tenantID")
	listenerName := c.Query("listenerName")
	if tenantID == "" || listenerName == "" {
		c.Status(400)
		return
	}

	favicon, err := service.SelectListenerFavicon(tenantID, listenerName)
	if err != nil {
		logx.Errorf("AddListenerFavicon: tenantID=%s, listenerName=%s, error=%v", tenantID, listenerName, err)
		c.String(500, "读取 Listener 图标失败")
		return
	}
	if favicon == nil || len(favicon.Data) == 0 {
		c.String(404, "Listener 图标不存在")
		return
	}
	if favicon.MimeType != "image/png" && favicon.MimeType != "image/svg+xml" && favicon.MimeType != "image/x-icon" {
		logx.Errorf("AddListenerFavicon: unsupported content type %q for tenantID=%s listenerName=%s", favicon.MimeType, tenantID, listenerName)
		c.String(500, "Listener 图标类型无效")
		return
	}

	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	if favicon.MimeType == "image/svg+xml" {
		c.Header("Content-Security-Policy", "sandbox; default-src 'none'; img-src data:; style-src 'unsafe-inline'")
	}
	c.Data(200, favicon.MimeType, favicon.Data)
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

	form, err := c.MultipartForm()
	if err != nil {
		c.Failc(400, "读取表单失败: %v", err)
		return
	}
	deletedIDs := parseDeletedIDs(form)

	payload.FaviconAction = "keep"
	faviconFiles := form.File["favicon_file"]
	removeFavicon := form.Value["favicon_remove"]
	if len(faviconFiles) > 1 {
		c.Failc(400, "一次只能上传一个图标文件")
		return
	}
	if len(faviconFiles) == 1 {
		if len(removeFavicon) > 0 && strings.EqualFold(removeFavicon[0], "true") {
			c.Failc(400, "不能同时上传和移除图标")
			return
		}
		data, mimeType, err := readFaviconUpload(faviconFiles[0])
		if err != nil {
			c.Failc(400, "%v", err)
			return
		}
		payload.FaviconAction = "replace"
		payload.FaviconMimeType = mimeType
		payload.Favicon = data
	} else if len(removeFavicon) > 0 && strings.EqualFold(removeFavicon[0], "true") {
		payload.FaviconAction = "remove"
	}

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

	_, rev, err := service.UpsertListener(
		x,
		service.UpsertListenerInput{
			TenantID:   tenantID,
			ExistsName: listenerName,
			Exists:     exists,
			Spec:       payload,
			NewCerts:   newCerts,
			DeletedIDs: deletedIDs,
		},
	)
	if err != nil {
		failService(c, err)

		return
	}

	if listenerName != "" {
		c.FlashMessage("Listener 更新成功: '" + payload.Name + "'")
	} else {
		c.FlashMessage("Listener 创建成功: '" + payload.Name + "'")
	}

	c.OKRev(true, rev)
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

	if rev, err := service.PushDelListener(x, tenantID, listenerName); err == nil {
		c.OKRev(true, rev)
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

	if _, rev, err := service.PushAddCluster(x, tenantID, exists, clusterName, req); err == nil {
		if clusterName != "" {
			c.FlashMessage("Cluster 更新成功: '" + req.ClusterName + "'")
		} else {
			c.FlashMessage("Cluster 创建成功: '" + req.ClusterName + "'")
		}

		c.OKRev(true, rev)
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

	if rev, err := service.PushDelCluster(x, tenantID, clusterName); err == nil {
		c.OKRev(true, rev)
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

	if rev, err := service.PushDelRoute(x, tenantID, routeName); err == nil {
		c.OKRev(true, rev)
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

	if expected, err := service.MergeExpectedRevision(c.GetHeader("If-Match"), req.BaseRevision); err != nil {
		c.Failc(service.StatusCode(err), "%s", err.Error())

		return
	} else {
		req.BaseRevision = expected
	}

	existsRoute := ""
	if routeName != "" {
		if rows := service.LookupRoutes(tenantID, routeName); len(rows) > 0 {
			existsRoute = routeName
		}
	}

	routeNameOut, rev, err := service.PushAddRoute(x, tenantID, existsRoute, req)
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

	c.OKRev(true, rev)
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
