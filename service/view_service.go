package service

import (
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	"xds-envoy-plane/core"
	"xds-envoy-plane/entities"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/records"
)

type TlsFileDTO struct {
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

type ListenerFormData struct {
	TenantID     string
	Listeners    []conf.ListenerConf
	CurrListener *conf.ListenerConf
	TlsFiles     []TlsFileDTO
	InvalidName  string
}

type ClusterFormData struct {
	TenantID    string
	Clusters    []conf.ClusterConf
	CurrCluster *conf.ClusterConf
}

type RouteFormData struct {
	TenantID      string
	AllRoutes     []string
	ClusterNames  []string
	CurrRoutes    []records.RouteRecord
	CurrRouteName string
}

type UpstreamsData struct {
	TenantID string
	Clusters []entities.ClusterStatus
}

type PlaneView struct {
	AdminAddr     string
	FaviconHost   string
	Envoys        []core.NodeInfo
	NodeID        string
	TenantID      string
	Clusters      []entities.ClusterStatus
	Listeners     []entities.ListenerSpec
	Routers       []entities.RouteConfiguration
	ShowClusters  bool
	ShowListeners bool
	ShowRouters   bool
}

func (v PlaneView) Vars() gin.H {
	h := gin.H{
		"adminAddr":   v.AdminAddr,
		"faviconHost": v.FaviconHost,
		"envoys":      v.Envoys,
		"nodeId":      v.NodeID,
		"tenantID":    v.TenantID,
	}

	if v.ShowClusters {
		h["clusters"] = v.Clusters
	}

	if v.ShowListeners {
		h["listeners"] = v.Listeners
	}

	if v.ShowRouters {
		h["routers"] = v.Routers
	}

	return h
}

func AdminAddr(envoy *core.NodeInfo, override string) string {
	if envoy == nil {
		return override
	}

	addr := envoy.AdminListener(envoy.ListenersOutside)

	if conf.Conf.Server.ServerDocker {
		addr = envoy.AdminListener(envoy.ListenersInside)
	}

	if override != "" {
		return override
	}

	return addr
}

// outsideHost is the host a browser outside the container can open.
// AdminAddr follows the in-cluster name when the control plane runs in Docker.
func outsideHost(envoy *core.NodeInfo) string {
	if envoy == nil {
		return ""
	}

	for _, raw := range []string{
		envoy.ServerListener(envoy.ListenersOutside),
		// envoy.AdminListener(envoy.ListenersOutside),
	} {
		host := entities.URLHostname(raw)
		if host == "" || host == "0.0.0.0" || host == "::" {
			continue
		}

		return host
	}

	return ""
}

func FindNodeByTenant(nodes []core.NodeInfo, tenantID string) *core.NodeInfo {
	for i := range nodes {
		if nodes[i].TenantID == tenantID {
			return &nodes[i]
		}
	}

	return nil
}

func LoadListenerForm(tenantID, listenerName string) ListenerFormData {
	listeners, _ := SelectListeners(tenantID, nil)

	out := ListenerFormData{
		TenantID:  tenantID,
		Listeners: listeners,
	}

	if listenerName == "" {
		return out
	}

	curr := LookupListener(tenantID, listenerName)

	if curr == nil {
		out.InvalidName = listenerName

		return out
	}

	out.CurrListener = curr

	if rows, err := SelectTlsFiles(tenantID, curr.ListenerName, curr.RouteName); err == nil {
		out.TlsFiles = make([]TlsFileDTO, 0, len(rows))

		for _, r := range rows {
			out.TlsFiles = append(
				out.TlsFiles,
				TlsFileDTO{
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

	return out
}

func LoadClusterForm(tenantID, clusterName string) ClusterFormData {
	clusters, _ := SelectClusters(tenantID, nil)
	out := ClusterFormData{
		TenantID: tenantID,
		Clusters: clusters,
	}

	if clusterName != "" {
		out.CurrCluster = LookupCluster(tenantID, clusterName)
	}

	return out
}

func LoadUpstreams(nodes []core.NodeInfo, tenantID string) (*UpstreamsData, error) {
	envoy := FindNodeByTenant(nodes, tenantID)
	if envoy == nil {
		return nil, statusErr(413, "invalid tenantID")
	}

	clusters := make([]entities.ClusterStatus, 0)

	if cl, err := QueryClusters(AdminAddr(envoy, "")); err == nil {
		clusters = cl
	}

	sort.Slice(clusters, func(i, j int) bool {
		return clusters[i].Name < clusters[j].Name
	})

	return &UpstreamsData{TenantID: tenantID, Clusters: clusters}, nil
}

func LoadPlaneView(x core.ADSServer, adminAddr string) PlaneView {
	view := PlaneView{
		AdminAddr: strings.TrimSpace(adminAddr),
		Envoys:    make([]core.NodeInfo, 0),
		Clusters:  make([]entities.ClusterStatus, 0),
	}

	if x != nil {
		view.Envoys = x.ListNodes()
	}

	var envoy *core.NodeInfo

	if adminAddr != "" {
		meta, err := QueryMetadata(adminAddr)
		if err != nil {
			logx.Errorf("Error: %+v", err)
		} else {
			view.Envoys = []core.NodeInfo{*meta}
			view.NodeID = meta.NodeID
			view.TenantID = meta.TenantID
			envoy = meta
		}
	} else {
		if len(view.Envoys) == 0 || !view.Envoys[0].Connected {
			return view
		}

		view.NodeID = view.Envoys[0].NodeID
		view.TenantID = view.Envoys[0].TenantID

		for i := range view.Envoys {
			if view.Envoys[i].NodeID == view.NodeID {
				envoy = &view.Envoys[i]

				break
			}
		}
	}

	if envoy == nil {
		return view
	}

	addr := AdminAddr(envoy, adminAddr)
	view.FaviconHost = outsideHost(envoy)

	cl, err := QueryClusters(addr)
	if err != nil {
		logx.Infof("Error: %+v", err)

		return view
	}

	listeners, routers, err := QueryConfig(addr)
	if err != nil {
		logx.Infof("Error: %+v", err)
		view.ShowClusters = true

		return view
	}

	view.Clusters = cl
	view.Listeners = listeners
	view.Routers = routers
	view.ShowClusters = true
	view.ShowListeners = true
	view.ShowRouters = true

	sort.Slice(view.Clusters, func(i, j int) bool {
		return view.Clusters[i].Name < view.Clusters[j].Name
	})
	sort.Slice(view.Listeners, func(i, j int) bool {
		return view.Listeners[i].ListenerName < view.Listeners[j].ListenerName
	})
	sort.Slice(view.Routers, func(i, j int) bool {
		return view.Routers[i].Name < view.Routers[j].Name
	})

	return view
}
