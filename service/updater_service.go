package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"xds-envoy-plane/core/filters"
	"xds-envoy-plane/core/rlsconfig"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/gsql"
	_ "xds-envoy-plane/pkg/gsql"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/tlsutil"
	"xds-envoy-plane/pkg/utils"
	"xds-envoy-plane/records"
	"xds-envoy-plane/requester"
)

const dbName = "xds_envoy_db"

func listenerRowParams(tenantID string, spec types.ListenerSpec) gin.H {
	return gin.H{
		"tenant_id":                         tenantID,
		"listener_name":                     spec.Name,
		"listener_port":                     spec.Port,
		"domain_names":                      spec.DomainNames,
		"protocol":                          spec.Protocol,
		"route_name":                        spec.RouteName,
		"network_rbac_allow":                spec.NetworkRbacAllow,
		"http_rbac_allow":                   spec.HTTPRbacAllow,
		"http_rbac_block_user_ip":           spec.HTTPRbacBlockUserIP,
		"stream_idle_timeout":               spec.StreamIdleTimeout,
		"idle_timeout":                      spec.IdleTimeout,
		"max_concurrent_streams":            spec.MaxConcurrentStreams,
		"per_connection_buffer_limit_bytes": spec.PerConnectionBufferLimitBytes,
		"filters":                           strings.Join(filters.CanonicalHTTPFilterNames(spec.Filters), ","),
		"rls_algorithm":                     spec.BuildRlsAlgorithm().JSON(),
		"favicon_action":                    spec.FaviconAction,
		"favicon_mime_type":                 spec.FaviconMimeType,
		"favicon":                           spec.Favicon,
		"description":                       spec.Description,
		"created_at":                        utils.Now(),
		"last_updated_at":                   utils.Now(),
	}
}

func loadListenerRoutes(tenantID string, listener *conf.ListenerConf, spec types.ListenerSpec) map[string][]types.RouteSpec {
	var updateRoutes map[string][]types.RouteSpec

	if listener != nil && listener.RouteName != spec.RouteName {
		if updates, err := UpdateRouteListener(tenantID, spec.RouteName, listener.RouteName); err == nil {
			updateRoutes = updates
		}
	}

	if rts, rerr := SelectRoutesByClusterName(tenantID, "", spec.RouteName); rerr == nil && len(rts) > 0 {
		if updateRoutes == nil {
			updateRoutes = rts
		} else {
			for k, v := range rts {
				updateRoutes[k] = v
			}
		}
	}

	applyShadowToRouteMap(spec.Filters, updateRoutes)

	return updateRoutes
}

func applyRouteShadow(names []string, spec *types.RouteSpec) {
	if filters.HasShadow(names) {
		spec.MirrorCluster = filters.ShadowCluster

		return
	}

	spec.MirrorCluster = ""
}

func applyShadowToRouteMap(names []string, routes map[string][]types.RouteSpec) {
	for routeName, specs := range routes {
		for i := range specs {
			applyRouteShadow(names, &specs[i])
		}

		routes[routeName] = specs
	}
}

func listenerFiltersForRoute(tenantID, routeName string) []string {
	listeners, err := SelectListeners(tenantID, nil)
	if err != nil {
		return nil
	}

	for _, lis := range listeners {
		if lis.RouteName == routeName {
			return lis.Filters
		}
	}

	return nil
}

func AddListener(tenantID string, listener *conf.ListenerConf, spec types.ListenerSpec) (*types.ListenerSpec, map[string][]types.RouteSpec, error) {
	ctx, cancelFunc := context.WithTimeout(context.Background(), time.Second*10)

	defer cancelFunc()

	params := listenerRowParams(tenantID, spec)
	if spec.FaviconAction == "" || spec.FaviconAction == "keep" {
		if listener != nil {
			favicon, err := SelectListenerFavicon(tenantID, listener.ListenerName)
			if err != nil {
				return nil, nil, err
			}
			if favicon != nil {
				spec.FaviconMimeType = favicon.MimeType
				spec.Favicon = favicon.Data
			}
		}
	} else if spec.FaviconAction == "remove" {
		spec.FaviconMimeType = ""
		spec.Favicon = nil
	}

	if listener != nil && (listener.ListenerName != spec.Name || listener.RouteName != spec.RouteName) {
		if listener.ListenerName != spec.Name {
			if taken := LookupListener(tenantID, spec.Name); taken != nil {
				return nil, nil, statusErr(400, "listener 名已存在: %s", spec.Name)
			}
		}

		params["listenerName"] = listener.ListenerName

		if _, err := gsql.Update(ctx, dbName, "listeners_update.txt", params); err != nil {
			logx.Errorf("AddListener: Error=%+v", err)

			if isDuplicateKey(err) {
				return nil, nil, statusErr(400, "listener 名已存在: %s", spec.Name)
			}

			return nil, nil, err
		}

		if listener.ListenerName != spec.Name {
			rlsconfig.Delete(listener.ListenerName)
		}

		rlsconfig.Save(spec.Name, spec.BuildRlsAlgorithm())

		return &spec, loadListenerRoutes(tenantID, listener, spec), nil
	}

	if _, err := gsql.Insert(ctx, nil, dbName, "listeners_add.txt", params); err != nil {
		logx.Errorf("AddListener: Error=%+v", err)

		if isDuplicateKey(err) {
			return nil, nil, statusErr(400, "listener 名已存在: %s", spec.Name)
		}

		return nil, nil, err
	}

	rlsconfig.Save(spec.Name, spec.BuildRlsAlgorithm())

	return &spec, loadListenerRoutes(tenantID, listener, spec), nil
}

func DelListener(tenantID string, listenerName string) error {
	_, err := gsql.Delete(
		context.Background(),
		dbName,
		"listeners_delete.txt",
		gin.H{
			"tenant_id":    tenantID,
			"listenerName": listenerName,
		})

	if err != nil {
		return err
	}

	rlsconfig.Delete(listenerName)

	return nil
}

func SaveTlsFiles(tenantID, listenerName, routeName string, certs []tlsutil.DomainCert) error {
	if len(certs) == 0 {
		return nil
	}

	now := utils.Now()
	rows := make([]gin.H, 0, len(certs))

	for _, cert := range certs {
		rows = append(
			rows,
			gin.H{
				"tenant_id":       tenantID,
				"listener_name":   listenerName,
				"route_name":      routeName,
				"domain_name":     cert.Domain,
				"classify_role":   cert.CertInfo.Role,
				"eku":             strings.Join(cert.CertInfo.EKU, ","),
				"spiffe_ids":      strings.Join(cert.CertInfo.SpiffeIDs, ","),
				"subject":         cert.CertInfo.Subject,
				"issuer":          cert.CertInfo.Issuer,
				"not_before":      uint64(cert.CertInfo.NotBefore.Unix()),
				"not_after":       uint64(cert.CertInfo.NotAfter.Unix()),
				"algorithm":       cert.CertInfo.Algorithm,
				"serial":          cert.CertInfo.Serial,
				"sans":            strings.Join(cert.CertInfo.SANs, ","),
				"crt_filename":    cert.CrtFilename,
				"key_filename":    cert.KeyFilename,
				"ca_filename":     cert.CaFilename,
				"crt_plain":       string(cert.CrtData),
				"key_plain":       string(cert.KeyData),
				"ca_plain":        string(cert.CaData),
				"created_at":      now,
				"last_updated_at": now,
			},
		)
	}

	ctx, cancelFunc := context.WithTimeout(context.Background(), time.Second*10)
	defer cancelFunc()

	if _, err := gsql.Insert(
		ctx,
		nil,
		dbName,
		"tls_files_add.txt",
		gin.H{"tls_files": rows},
	); err != nil {
		logx.Errorf("SaveTlsFiles: Error=%+v", err)

		return err
	}

	return nil
}

// SaveTlsFilesTx 在单个事务内先删除用户移除的回显项, 再写入新上传的证书。
// 任一步骤失败则整体回滚。
func SaveTlsFilesTx(tenantID, listenerName, routeName string, deletedIDs []uint64, certs []tlsutil.DomainCert) error {
	ctx, cancelFunc := context.WithTimeout(context.Background(), time.Second*10)
	defer cancelFunc()

	tx, err := gsql.BeginTx(ctx, dbName)

	if err != nil {
		logx.Errorf("SaveTlsFilesTx: BeginTx Error=%+v", err)

		return err
	}

	committed := false

	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if len(deletedIDs) > 0 {
		idArgs := make([]any, 0, len(deletedIDs))

		for _, id := range deletedIDs {
			idArgs = append(idArgs, id)
		}

		if _, err := gsql.DeleteWithTx(
			ctx,
			tx,
			dbName,
			"tls_files_delete.txt",
			gin.H{
				"tenant_id":     tenantID,
				"listener_name": listenerName,
				"ids":           idArgs,
			},
		); err != nil {
			logx.Errorf("SaveTlsFilesTx: Delete Error=%+v", err)

			return err
		}
	}

	if len(certs) > 0 {
		now := utils.Now()
		rows := make([]gin.H, 0, len(certs))

		for _, cert := range certs {
			rows = append(
				rows,
				gin.H{
					"tenant_id":       tenantID,
					"listener_name":   listenerName,
					"route_name":      routeName,
					"domain_name":     cert.Domain,
					"classify_role":   cert.CertInfo.Role,
					"eku":             strings.Join(cert.CertInfo.EKU, ","),
					"spiffe_ids":      strings.Join(cert.CertInfo.SpiffeIDs, ","),
					"subject":         cert.CertInfo.Subject,
					"issuer":          cert.CertInfo.Issuer,
					"not_before":      uint64(cert.CertInfo.NotBefore.Unix()),
					"not_after":       uint64(cert.CertInfo.NotAfter.Unix()),
					"algorithm":       cert.CertInfo.Algorithm,
					"serial":          cert.CertInfo.Serial,
					"sans":            strings.Join(cert.CertInfo.SANs, ","),
					"crt_filename":    cert.CrtFilename,
					"key_filename":    cert.KeyFilename,
					"ca_filename":     cert.CaFilename,
					"crt_plain":       string(cert.CrtData),
					"key_plain":       string(cert.KeyData),
					"ca_plain":        string(cert.CaData),
					"created_at":      now,
					"last_updated_at": now,
				},
			)
		}

		if _, err := gsql.Insert(
			ctx,
			tx,
			dbName,
			"tls_files_add.txt",
			gin.H{"tls_files": rows},
		); err != nil {
			logx.Errorf("SaveTlsFilesTx: Insert Error=%+v", err)

			return err
		}
	}

	if err := tx.Commit(); err != nil {
		logx.Errorf("SaveTlsFilesTx: Commit Error=%+v", err)

		return err
	}

	committed = true

	return nil
}

func SelectTlsFileByID(tenantID string, id uint64) (*records.TlsFileRecord, error) {
	return gsql.SelectRow[records.TlsFileRecord](
		dbName,
		"tls_files_select_by_id.txt",
		gin.H{
			"tenant_id": tenantID,
			"id":        id,
		},
	)
}

type TlsFileDownload struct {
	Filename string
	Body     string
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}

func LoadTlsFileDownload(tenantID string, id uint64, kind string) (*TlsFileDownload, error) {
	row, err := SelectTlsFileByID(tenantID, id)
	if err != nil {
		return nil, err
	}

	if row == nil {
		return nil, nil
	}

	kind = strings.ToLower(strings.TrimSpace(kind))
	isCA := row.ClassifyRole == "ca" || row.ClassifyRole == "mtls-ca"

	switch kind {
	case "key":
		if row.KeyPlain == "" {
			return nil, nil
		}

		return &TlsFileDownload{
			Filename: firstNonEmpty(row.KeyFilename, "private.key"),
			Body:     row.KeyPlain,
		}, nil
	case "ca":
		body := firstNonEmpty(row.CaPlain, row.CrtPlain)
		if body == "" {
			return nil, nil
		}

		return &TlsFileDownload{
			Filename: firstNonEmpty(row.CaFilename, row.CrtFilename, "ca.crt"),
			Body:     body,
		}, nil
	case "crt", "":
		if isCA {
			body := firstNonEmpty(row.CaPlain, row.CrtPlain)
			if body == "" {
				return nil, nil
			}

			return &TlsFileDownload{
				Filename: firstNonEmpty(row.CaFilename, row.CrtFilename, "ca.crt"),
				Body:     body,
			}, nil
		}

		if row.CrtPlain == "" {
			return nil, nil
		}

		return &TlsFileDownload{
			Filename: firstNonEmpty(row.CrtFilename, "cert.crt"),
			Body:     row.CrtPlain,
		}, nil
	default:
		return nil, fmt.Errorf("invalid tls file kind: %s", kind)
	}
}

func SelectTlsFiles(tenantID, listenerName, routeName string) ([]records.TlsFileRecord, error) {
	rows, err := gsql.SelectRows[records.TlsFileRecord](
		dbName,
		"tls_files_select.txt",
		gin.H{
			"tenantID":     tenantID,
			"listenerName": listenerName,
			"routeName":    routeName,
		},
	)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

// BuildDomainSpecs 从数据库查询指定 listener 的 server 证书，构建 []types.DomainSpec 供 xDS 构建使用。
func BuildDomainSpecs(tenantID, listenerName, routeName string) ([]types.DomainSpec, error) {
	rows, err := SelectTlsFiles(tenantID, listenerName, routeName)

	if err != nil {
		return nil, err
	}

	specs := make([]types.DomainSpec, 0, len(rows))

	for _, r := range rows {
		if r.ClassifyRole != "server" || r.CrtPlain == "" || r.KeyPlain == "" {
			continue
		}
		specs = append(specs, types.DomainSpec{
			DomainName:   r.DomainName,
			TLsCertBytes: []byte(r.CrtPlain),
			TLsKeyBytes:  []byte(r.KeyPlain),
		})
	}

	return specs, nil
}

func DeleteTlsFiles(tenantID string, ids []uint64) error {
	if len(ids) == 0 {
		return nil
	}

	idArgs := make([]any, 0, len(ids))
	for _, id := range ids {
		idArgs = append(idArgs, id)
	}

	ctx, cancelFunc := context.WithTimeout(context.Background(), time.Second*10)
	defer cancelFunc()

	if _, err := gsql.Delete(
		ctx,
		dbName,
		"tls_files_delete.txt",
		gin.H{
			"tenant_id": tenantID,
			"ids":       idArgs,
		},
	); err != nil {
		logx.Errorf("DeleteTlsFiles: Error=%+v", err)

		return err
	}

	return nil
}

func DelCluster(tenantID string, clusterName string) error {
	_, err := gsql.Delete(
		context.Background(),
		dbName,
		"cluster_delete.txt",
		gin.H{
			"tenant_id":   tenantID,
			"clusterName": clusterName,
		})

	if err != nil {
		return err
	}

	return nil
}

func DelRoute(tenantID string, routeName string) error {
	_, err := gsql.Delete(
		context.Background(),
		dbName,
		"route_delete_byname.txt",
		gin.H{
			"tenant_id": tenantID,
			"routeName": routeName,
		})

	if err != nil {
		return err
	}

	return nil
}

func AddCluster(tenantID string, existsCluster *conf.ClusterConf, req requester.AddClusterRequest) (*types.ClusterSpec, []types.EndpointSpec, map[string][]types.RouteSpec, error) {
	ctx, cancelFunc := context.WithTimeout(context.Background(), time.Second*10)
	defer cancelFunc()

	tx, err := gsql.BeginTx(ctx, dbName)

	if err != nil {
		return nil, nil, nil, err
	}

	// 确保事务回滚或提交
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		} else {
			err = tx.Commit()
		}
	}()

	var updateRoutes map[string][]types.RouteSpec

	if existsCluster != nil && (existsCluster.ClusterName != req.ClusterName ||
		existsCluster.ServiceName != req.ServiceName ||
		existsCluster.HttpAuthUname != req.HttpAuthUname ||
		existsCluster.HttpAuthPassd != req.HttpAuthPassd ||
		existsCluster.HostWriteLiteral != req.HostWriteLiteral) {

		if _, err := gsql.Update(
			ctx,
			dbName,
			"cluster_update.txt",
			gin.H{
				"tenant_id":           tenantID,
				"clusterName":         existsCluster.ClusterName,
				"cluster_name":        req.ClusterName,
				"service_name":        req.ServiceName,
				"protocol":            req.Protocol,
				"discover_type":       req.DiscoverType,
				"host_write_literal":  req.HostWriteLiteral,
				"health_check_uri":    req.HealthCheckUri,
				"health_check_enable": req.HealthCheckEnable,
				"http_auth_uname":     req.HttpAuthUname,
				"http_auth_passd":     req.HttpAuthPassd,
				"description":         req.Description,
				"last_updated_at":     utils.Now(),
			},
		); err != nil {
			logx.Errorf("AddCluster: Error=%+v", err)
			tx.Rollback()

			return nil, nil, nil, err
		}

		// 更新 Route ServiceName
		if updates, err := UpdateRouteCluster(tenantID, req.ClusterName, req.ServiceName, existsCluster.ClusterName, req.HostWriteLiteral); err == nil {
			updateRoutes = updates
		}
	} else {
		if _, err := gsql.Insert(
			ctx,
			tx,
			dbName,
			"cluster_add.txt",
			gin.H{
				"tenant_id":           tenantID,
				"cluster_name":        req.ClusterName,
				"service_name":        req.ServiceName,
				"protocol":            req.Protocol,
				"discover_type":       req.DiscoverType,
				"host_write_literal":  req.HostWriteLiteral,
				"health_check_uri":    req.HealthCheckUri,
				"health_check_enable": req.HealthCheckEnable,
				"http_auth_uname":     req.HttpAuthUname,
				"http_auth_passd":     req.HttpAuthPassd,
				"description":         req.Description,
				"created_at":          utils.Now(),
				"last_updated_at":     utils.Now(),
			},
		); err != nil {
			logx.Errorf("AddCluster: Error=%+v", err)
			tx.Rollback()

			return nil, nil, nil, err
		}
	}

	endpoints, err := SaveEndpoints(ctx, tx, tenantID, req.ClusterName, req.IpConfigs...)

	if err != nil {
		tx.Rollback()

		return nil, nil, nil, err
	} else {
		tx.Commit()
	}

	DeleteEndpoints(req.ClusterName, endpoints)

	cls := &types.ClusterSpec{
		TenantID:    tenantID,
		ClusterName: req.ClusterName,
		ServiceName: req.ServiceName,
		EnableAuthz: false,
		// Host: req.ho,
		DiscoverType: req.DiscoverType,
		Protocol:     types.Protocol(req.Protocol),
		SNI:          req.HostWriteLiteral,
		HealthCheck: &types.HealthCheckSpec{
			URi:    req.HealthCheckUri,
			Enable: req.HealthCheckEnable,
		},
		HttpAuthUname: req.HttpAuthUname,
		HttpAuthPassd: req.HttpAuthPassd,
	}

	edpts := make([]types.EndpointSpec, 0)

	lb_roles := make([]string, 0)

	for _, item := range req.IpConfigs {
		edpts = append(
			edpts,
			types.EndpointSpec{
				TenantID:  tenantID,
				Address:   item.IpAddress,
				PortValue: uint32(item.PortValue),
				Weight:    uint32(item.Weight),
				LbRole:    item.LbRole,
			},
		)

		if item.LbRole != "" {
			lb_roles = append(lb_roles, item.LbRole)
		} else {
			lb_roles = append(lb_roles, "normal")
		}
	}

	return cls, edpts, updateRoutes, nil
}

func DeleteEndpoints(clusterName string, endpoints []map[string]any) error {
	if len(endpoints) > 0 {
		_, err3 := gsql.Delete(
			context.Background(),
			dbName,
			"endpoint_delete.txt",
			gin.H{
				"cluster_name": clusterName,
				"endpoints":    endpoints,
			},
		)

		if err3 != nil {

			return err3
		}
	}

	return nil
}

func SaveEndpoints(ctx context.Context, tx *sql.Tx, tenantID string, clusterName string, ipConfigs ...requester.IpConfig) ([]map[string]any, error) {
	endpoints := make([]map[string]any, 0)

	for _, item := range ipConfigs {
		_lb_role := item.LbRole

		if _lb_role == "" {
			_lb_role = "normal"
		}

		endpoints = append(
			endpoints,
			gin.H{
				"tenant_id":         tenantID,
				"cluster_name":      clusterName,
				"socket_address":    item.IpAddress,
				"socket_port_value": item.PortValue,
				"lb_role":           _lb_role,
				"weight": func() int {
					if item.Weight == 0 {
						return 100
					} else {
						return item.Weight
					}
				}(),
				"created_at":      utils.Now(),
				"last_updated_at": utils.Now(),
			},
		)
	}

	if len(endpoints) > 0 {
		_, err2 := gsql.Insert(
			ctx,
			tx,
			dbName,
			"endpoint_add.txt",
			gin.H{
				"endpoints": endpoints,
			},
		)

		if err2 != nil {
			logx.Errorf("AddEndpoint: Error=%+v", err2)

			return nil, err2
		}
	}

	return endpoints, nil
}

func SelectClusterByName(tenantID string, clusterName string) (*records.ClusterRecord, error) {
	row, err := gsql.SelectRow[records.ClusterRecord](
		dbName,
		"cluster_select_byname.txt",
		gin.H{
			"tenant_id":    tenantID,
			"cluster_name": clusterName,
		},
	)

	return row, err
}

func SelectUnRefrencedRouteNames(tenantID string, routeNames []string) ([]string, error) {
	params := gin.H{
		"tenant_id": tenantID,
	}

	if len(routeNames) > 0 {
		params["routeNames"] = routeNames
	}

	row, err := gsql.SelectRows[string](
		dbName,
		"route_select_unrefrenced_route_names.txt",
		params,
	)

	return row, err
}

func AddRoute(tenantID string, existsRoute string, req requester.AddRouteRequest) (string, []types.RouteSpec, error) {
	payloads := make([]types.RouteSpec, 0)
	_maps := make(map[string]*types.RouteSpec, 0)
	_ordered := make([]string, 0) // map 无序，用切片保持 RouteConfigs 首次出现顺序

	for routeIndex, item := range req.RouteConfigs {
		if cl, err := SelectClusterByName(tenantID, item.ClusterName); err == nil {
			if cl == nil {

				return "", nil, fmt.Errorf("cluster not exists '%s'", item.ClusterName)
			}

			if m, ok := _maps[item.ClusterName]; !ok {
				_maps[item.ClusterName] = &types.RouteSpec{
					TenantID:      tenantID,
					ClusterName:   item.ClusterName,
					ClusterWeight: item.ClusterWeight,
					ServiceName:   cl.ServiceName,
					HttpAuthUname: cl.HttpAuthUname,
					HttpAuthPassd: cl.HttpAuthPassd,
					Protocol:      types.Protocol(cl.Protocol),
					// Envoy 转发时 upstream 收到的请求头不符合 WebSocket policy
					HostRewrite: cl.HostWriteLiteral,
					RetryPolicy: "5xx,409,connect-failure,refused-stream",
					RouteIndex:  routeIndex,
					RouteMapping: [][]string{
						{item.MatchPrefix, item.RewriteTO},
					},
					// RouteMapping: map[string]string{
					// 	item.MatchPrefix: item.RewriteTO,
					// },
				}

				_ordered = append(_ordered, item.ClusterName)
			} else {
				// m.RouteMapping[item.MatchPrefix] = item.RewriteTO
				m.RouteMapping = append(m.RouteMapping, []string{item.MatchPrefix, item.RewriteTO})
			}
		} else {

			return "", nil, err
		}
	}

	listenerFilters := listenerFiltersForRoute(tenantID, req.RouteName)

	for _, key := range _ordered {
		spec := *_maps[key]
		applyRouteShadow(listenerFilters, &spec)
		payloads = append(payloads, spec)
	}

	favicon, err := SelectListenerFaviconForRoute(tenantID, req.RouteName)
	if err != nil {
		logx.Errorf("AddRoute: failed to load listener favicon for route=%s: %v", req.RouteName, err)
	} else if favicon != nil {
		for i := range payloads {
			payloads[i].FaviconMimeType = favicon.MimeType
			payloads[i].Favicon = favicon.Data
		}
	}

	if len(_maps) == 0 {

		return "", nil, nil
	}

	_, err = SaveOrUpdateRoute(tenantID, existsRoute, req.RouteName, _maps)

	if err != nil {
		return "", nil, err
	}

	return req.RouteName, payloads, nil
}

func UpdateRouteCluster(
	tenantID string,
	clusterName string,
	serviceName string,
	oldClusterName string,
	hostWriteLiteral string,
) (map[string][]types.RouteSpec, error) {
	newId, err := gsql.Update(
		context.Background(),
		dbName,
		"route_update_cluster_name.txt",
		gin.H{
			"tenant_id":          tenantID,
			"clusterName":        oldClusterName,
			"cluster_name":       clusterName,
			"service_name":       serviceName,
			"host_write_literal": hostWriteLiteral,
		},
	)

	if newId > 0 || err == nil {
		return SelectRoutesByClusterName(tenantID, clusterName, "")
	}

	return nil, err
}

func UpdateRouteListener(
	tenantID string,
	routeName string,
	oldListenerName string,
) (map[string][]types.RouteSpec, error) {
	affectRowCount, err := gsql.Update(
		context.Background(),
		dbName,
		"route_update_listener_by_route_name.txt",
		gin.H{
			"tenant_id":  tenantID,
			"routeName":  oldListenerName,
			"route_name": routeName,
		},
	)

	if affectRowCount > 0 || err == nil {
		return SelectRoutesByClusterName(tenantID, "", routeName)
	}

	return nil, nil
}

func SaveOrUpdateRoute(tenantID string, existsRoute string, routeName string, data map[string]*types.RouteSpec) (bool, error) {
	ctx, cancelFunc := context.WithTimeout(context.Background(), time.Second*10)

	defer cancelFunc()

	routes := make([]map[string]any, 0)

	ordered := make([]*types.RouteSpec, 0, len(data))

	for _, v := range data {
		ordered = append(ordered, v)
	}

	slices.SortFunc(ordered, func(a, b *types.RouteSpec) int {
		return a.RouteIndex - b.RouteIndex
	})

	for _, v := range ordered {
		logx.Infof("SaveOrUpdateRoute: cluster_name=%s, routeName=%s, route_config=%s", v.ClusterName, routeName, utils.ToJsonString(v.RouteMapping))

		routes = append(
			routes,
			gin.H{
				"tenant_id":          v.TenantID,
				"route_name":         routeName,
				"cluster_name":       v.ClusterName,
				"cluster_weight":     v.ClusterWeight,
				"service_name":       v.ServiceName,
				"protocol":           string(v.Protocol),
				"host_write_literal": v.HostRewrite,
				"route_index":        v.RouteIndex,
				"route_config":       encodeRouteConfig(v.RouteMapping),
				"created_at":         utils.Now(),
				"last_updated_at":    utils.Now(),
			},
		)
	}

	result := false
	var _error error

	if existsRoute == "" || existsRoute == routeName {
		newId, err := gsql.Insert(
			ctx,
			nil,
			dbName,
			"route_add.txt",
			gin.H{
				"routes": routes,
			},
		)

		if err != nil {
			logx.Errorf("SaveRoute: Error=%+v", err)

			return false, err
		}

		result = newId > 0
		_error = err
	} else {
		tx, err := gsql.BeginTx(ctx, dbName)

		// 确保事务回滚或提交
		defer func() {
			if p := recover(); p != nil {
				tx.Rollback()
				panic(p)
			} else {
				err = tx.Commit()
			}
		}()

		for _, item := range routes {
			affectRowCount, err := gsql.UpdateWithTx(
				ctx,
				tx,
				dbName,
				"route_update.txt",
				gin.H{
					"tenantID":    tenantID,
					"routeName":   existsRoute,
					"clusterName": item["cluster_name"],
					"route":       item,
				},
			)

			if err != nil {
				tx.Rollback()
				break
			}

			if affectRowCount == 0 {
				routeAdd := make([]map[string]any, 0)
				routeAdd = append(routeAdd, item)

				_, err := gsql.Insert(
					ctx,
					nil,
					dbName,
					"route_add.txt",
					gin.H{
						"routes": routeAdd,
					},
				)

				if err != nil {
					logx.Errorf("AddRoute: Error=%+v", err)

					return false, err
				}
			}
		}

		tx.Commit()

		result = true
		_error = err
	}

	clusterNames := maps.Keys(data)

	// 删除当前 route 下没用的 cluster
	if _, err := gsql.Delete(
		ctx,
		dbName,
		"route_delete.txt",
		gin.H{
			"tenant_id":    tenantID,
			"clusterNames": clusterNames,
			"routeName":    routeName,
		},
	); err != nil {
		logx.Errorf("ClearRoute: Error=%+v", err)
	}

	return result, _error
}

func SelectListeners(tenantID string, listererName *string) ([]conf.ListenerConf, error) {
	listeners, err := gsql.SelectRows[records.ListenerRecord](
		dbName,
		"listeners_select.txt",
		gin.H{
			"tenantID":     tenantID,
			"listererName": listererName,
		},
	)

	if err != nil {
		return nil, err
	}

	specs := make([]conf.ListenerConf, 0)

	for _, listener := range listeners {
		specs = append(
			specs,
			conf.ListenerConf{
				TenantID:                      listener.TenantID,
				ListenerName:                  listener.ListenerName,
				ListenerPort:                  int(listener.ListenerPort),
				Protocol:                      listener.Protocol,
				RouteName:                     listener.RouteName,
				DomainNames:                   listener.DomainNames,
				NetworkRbacAllow:              listener.NetworkRbacAllow,
				HTTPRbacAllow:                 listener.HTTPRbacAllow,
				HTTPRbacBlockUserIP:           listener.HTTPRbacBlockUserIP,
				StreamIdleTimeout:             listener.StreamIdleTimeout,
				IdleTimeout:                   listener.IdleTimeout,
				MaxConcurrentStreams:          listener.MaxConcurrentStreams,
				PerConnectionBufferLimitBytes: listener.PerConnectionBufferLimitBytes,
				Filters:                       splitDomainNames(listener.Filters),
				RlsAlgorithm:                  types.ParseRlsAlgorithm(listener.RlsAlgorithm),
				Enable:                        true,
				Description:                   listener.Description,
			},
		)

		rlsconfig.Save(listener.ListenerName, specs[len(specs)-1].RlsAlgorithm)
	}

	return specs, nil
}

func SelectListenerFavicon(tenantID, listenerName string) (*records.ListenerFaviconRecord, error) {
	rows, err := gsql.SelectRows[records.ListenerFaviconRecord](
		dbName,
		"listener_favicon_select.txt",
		gin.H{
			"tenantID":     tenantID,
			"listenerName": listenerName,
		},
	)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func SelectListenersEmptyRoutes(tenantID string) ([]string, error) {
	routeNames, err := gsql.SelectRows[string](
		dbName,
		"listener_select_empty_route.txt",
		gin.H{
			"tenantID": tenantID,
		},
	)

	if err != nil {
		return nil, err
	}

	return routeNames, nil
}

func SelectClusters(tenantID string, clusterName *string) ([]conf.ClusterConf, error) {
	clusters, err := gsql.SelectRows[records.ClusterRecord](
		dbName,
		"cluster_select_all.txt",
		gin.H{
			"tenant_id":   tenantID,
			"clusterName": clusterName,
		},
	)

	if err != nil {
		return nil, err
	}

	specs := make([]conf.ClusterConf, 0)

	for _, cls := range clusters {
		endpointSpecs := make([]conf.EndpointConf, 0)

		if endpoints, err := gsql.SelectRows[records.EndpointRecord](
			dbName,
			"endpoint_select_by_cluter_name.txt",
			gin.H{
				"tenant_id":    tenantID,
				"cluster_name": cls.ClusterName,
			},
		); err == nil {
			for _, edpt := range endpoints {
				endpointSpecs = append(
					endpointSpecs,
					conf.EndpointConf{
						TenantID: edpt.TenantID,
						Host:     edpt.SocketAddress,
						Port:     int(edpt.SocketPortValue),
						LbRole:   edpt.LbRole,
						Weight:   int(edpt.Weight),
					},
				)
			}
		}

		specs = append(
			specs,
			conf.ClusterConf{
				TenantID:         cls.TenantID,
				ClusterID:        cls.ID,
				ClusterName:      cls.ClusterName,
				ServiceName:      cls.ServiceName,
				HostWriteLiteral: cls.HostWriteLiteral,
				DiscoverType:     cls.DiscoverType,
				Protocol:         cls.Protocol,
				Endpoints:        endpointSpecs,
				HealthCheck: &conf.HealthCheckConf{
					Path:   cls.HealthCheckURI,
					Enable: Int8ToBool(cls.HealthCheckEnable),
				},
				HttpAuthUname: cls.HttpAuthUname,
				HttpAuthPassd: cls.HttpAuthPassd,
				Description:   cls.Description,
			},
		)
	}

	return specs, nil
}

func SelectRoutesByClusterName(tenantID string, clusterName string, routeName string) (map[string][]types.RouteSpec, error) {
	params := gin.H{
		"tenant_id":   tenantID,
		"clusterName": clusterName,
	}

	if clusterName != "" {
		params["clusterName"] = clusterName
	}

	if routeName != "" {
		params["routeName"] = routeName
	}

	_routesRow, err := gsql.SelectRows[records.RouteRecord](
		dbName,
		"route_select_all.txt",
		params,
	)

	if err != nil {

		return nil, err
	}

	routeNames := make([]string, 0)

	for _, r := range _routesRow {
		routeNames = append(routeNames, r.RouteName)
	}

	routes := make(map[string][]types.RouteSpec, 0)

	if len(routeNames) == 0 {

		return routes, nil
	}

	_routesRow2, err := gsql.SelectRows[records.RouteRecord](
		dbName,
		"route_select_by_route_names.txt",
		gin.H{
			"tenant_id":  tenantID,
			"routeNames": routeNames,
		},
	)
	if err != nil {
		return nil, err
	}

	for _, r := range _routesRow2 {
		mapping, err := decodeRouteConfig(r.RouteConfig)
		if err != nil {
			logx.Errorf("SelectRoutes: route=%s cluster=%s route_config=%s err=%v", r.RouteName, r.ClusterName, r.RouteConfig, err)
			continue
		}

		if _, ok := routes[r.RouteName]; !ok {
			routes[r.RouteName] = make([]types.RouteSpec, 0)
		}

		routes[r.RouteName] = append(
			routes[r.RouteName],
			types.RouteSpec{
				TenantID:      r.TenantID,
				ClusterName:   r.ClusterName,
				EnableAuthz:   false,
				ServiceName:   r.ServiceName,
				ClusterWeight: r.ClusterWeight,
				HttpAuthUname: r.HttpAuthUname,
				HttpAuthPassd: r.HttpAuthPassd,
				Protocol:      types.Protocol(r.Protocol),
				HostRewrite:   r.HostWriteLiteral,
				RetryPolicy:   "5xx,409,connect-failure,refused-stream",
				RouteMapping:  mapping,
				RouteIndex:    r.RouteIndex,
			},
		)
	}

	for key := range routes {
		slices.SortStableFunc(routes[key], func(a, b types.RouteSpec) int {
			return a.RouteIndex - b.RouteIndex
		})

		grpcSpecs := make([]types.RouteSpec, 0)
		otherSpecs := make([]types.RouteSpec, 0)
		for _, spec := range routes[key] {
			if spec.Protocol == types.ProtoGRPC {
				grpcSpecs = append(grpcSpecs, spec)
			} else {
				otherSpecs = append(otherSpecs, spec)
			}
		}

		routes[key] = append(grpcSpecs, otherSpecs...)
	}

	applyShadowFromListeners(tenantID, routes)
	addListenerFaviconsToRoutes(tenantID, routes)

	return routes, nil
}

func SelectListenerFaviconForRoute(tenantID, routeName string) (*records.ListenerFaviconRecord, error) {
	listeners, err := SelectListeners(tenantID, nil)
	if err != nil {
		return nil, err
	}
	for _, listener := range listeners {
		if listener.RouteName == routeName {
			return SelectListenerFavicon(tenantID, listener.ListenerName)
		}
	}
	return nil, nil
}

func addListenerFaviconsToRoutes(tenantID string, routes map[string][]types.RouteSpec) {
	listeners, err := SelectListeners(tenantID, nil)
	if err != nil {
		logx.Errorf("addListenerFaviconsToRoutes: failed to load listeners for tenant=%s: %v", tenantID, err)
		return
	}
	listenerByRoute := make(map[string]string, len(listeners))
	for _, listener := range listeners {
		if listener.RouteName != "" {
			if _, exists := listenerByRoute[listener.RouteName]; !exists {
				listenerByRoute[listener.RouteName] = listener.ListenerName
			}
		}
	}

	for routeName, specs := range routes {
		listenerName := listenerByRoute[routeName]
		if listenerName == "" {
			continue
		}
		favicon, err := SelectListenerFavicon(tenantID, listenerName)
		if err != nil {
			logx.Errorf("addListenerFaviconsToRoutes: failed to load favicon for route=%s listener=%s: %v", routeName, listenerName, err)
			continue
		}
		if favicon == nil || len(favicon.Data) == 0 {
			continue
		}
		for i := range specs {
			specs[i].FaviconMimeType = favicon.MimeType
			specs[i].Favicon = favicon.Data
		}
		routes[routeName] = specs
	}
}

func applyShadowFromListeners(tenantID string, routes map[string][]types.RouteSpec) {
	listeners, err := SelectListeners(tenantID, nil)

	if err != nil {
		return
	}

	byRoute := make(map[string][]string, len(listeners))

	for _, lis := range listeners {
		byRoute[lis.RouteName] = lis.Filters
	}

	for routeName, specs := range routes {
		for i := range specs {
			applyRouteShadow(byRoute[routeName], &specs[i])
		}

		routes[routeName] = specs
	}
}

// routeMatchRewrite 按提交顺序保存 match/rewrite。
// JSON 对象的键在编码和 MySQL JSON 列里都会被排序，不能用来保存路由顺序。
type routeMatchRewrite struct {
	MatchPrefix string `json:"match_prefix"`
	RewriteTo   string `json:"rewrite_to"`
}

func encodeRouteConfig(mapping [][]string) string {
	items := make([]routeMatchRewrite, 0, len(mapping))

	for _, pair := range mapping {
		if len(pair) == 0 {
			continue
		}

		rewrite := ""
		if len(pair) > 1 {
			rewrite = pair[1]
		}

		items = append(items, routeMatchRewrite{
			MatchPrefix: pair[0],
			RewriteTo:   rewrite,
		})
	}

	return utils.ToJsonString(items)
}

func decodeRouteConfig(raw string) ([][]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil, nil
	}

	switch raw[0] {
	case '[':
		return decodeRouteConfigArray(raw)
	case '{':
		return decodeRouteConfigObject(raw)
	default:
		return nil, fmt.Errorf("route_config: unexpected json")
	}
}

func decodeRouteConfigArray(raw string) ([][]string, error) {
	var probe []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &probe); err != nil {
		return nil, err
	}
	if len(probe) == 0 {
		return [][]string{}, nil
	}

	if strings.HasPrefix(strings.TrimSpace(string(probe[0])), "{") {
		var items []routeMatchRewrite
		if err := json.Unmarshal([]byte(raw), &items); err != nil {
			return nil, err
		}

		result := make([][]string, 0, len(items))
		for _, item := range items {
			result = append(result, []string{item.MatchPrefix, item.RewriteTo})
		}

		return result, nil
	}

	var pairs [][]string
	if err := json.Unmarshal([]byte(raw), &pairs); err != nil {
		return nil, err
	}

	return pairs, nil
}

func decodeRouteConfigObject(raw string) ([][]string, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, fmt.Errorf("route_config: expected object")
	}

	result := make([][]string, 0)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, fmt.Errorf("route_config: object key is not a string")
		}

		var value string
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}

		result = append(result, []string{key, value})
	}

	return result, nil
}

func SelectRoutesByRouteName(tenantID string, routeName string) ([]records.RouteRecord, error) {
	_routesRow, err := gsql.SelectRows[records.RouteRecord](
		dbName,
		"route_select_by_route_name.txt",
		gin.H{
			"tenant_id":  tenantID,
			"route_name": routeName,
		},
	)

	if err != nil {
		logx.Errorf("Error=%+v", err)

		return nil, err
	}

	return _routesRow, nil
}

func Int8ToBool(i int8) bool {
	return i != 0
}
