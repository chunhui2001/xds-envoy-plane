package service

import (
	"github.com/samber/lo"

	"xds-envoy-plane/core"
	"xds-envoy-plane/entities"
)

func LoadRouteForm(x core.ADSServer, tenantID, currRouteName string) (*RouteFormData, error) {
	out := &RouteFormData{
		TenantID:      tenantID,
		CurrRouteName: currRouteName,
		AllRoutes:     make([]string, 0),
		ClusterNames:  make([]string, 0),
	}

	if currRouteName != "" {
		out.CurrRoutes = LookupRoutes(tenantID, currRouteName)
	}

	envoys := x.ListNodes()
	if len(envoys) == 0 {
		return nil, statusErr(400, "稍后在试试..")
	}

	envoy := FindNodeByTenant(envoys, tenantID)
	if envoy == nil {
		return nil, statusErr(413, "invalid tenantID")
	}

	addr := AdminAddr(envoy, "")

	_, routers, err := QueryConfig(addr)
	if err != nil {
		return nil, statusErr(500, "稍后在试试..")
	}

	for _, route := range routers {
		out.AllRoutes = append(out.AllRoutes, route.Name)
	}

	if cl, qerr := QueryClusters(addr); qerr == nil {
		out.ClusterNames = lo.Uniq(lo.Map(cl, func(v entities.ClusterStatus, _ int) string {
			return v.Name
		}))
	}

	if extra, _ := SelectUnRefrencedRouteNames(tenantID, out.AllRoutes); extra != nil {
		out.AllRoutes = append(out.AllRoutes, extra...)
	}

	return out, nil
}
