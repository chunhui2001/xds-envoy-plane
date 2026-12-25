package service

import (
	"strings"

	"xds-envoy-plane/core"
	"xds-envoy-plane/core/types"
	"xds-envoy-plane/pkg/conf"
	"xds-envoy-plane/pkg/logx"
	"xds-envoy-plane/pkg/tlsutil"
	"xds-envoy-plane/records"
)

type UpsertListenerInput struct {
	TenantID   string
	ExistsName string
	Exists     *conf.ListenerConf
	Spec       types.ListenerSpec
	NewCerts   []tlsutil.DomainCert
	DeletedIDs []uint64
}

func UpsertListener(x core.ADSServer, in UpsertListenerInput) (*types.ListenerSpec, uint64, error) {
	domains := splitDomainNames(in.Spec.DomainNames)

	if in.Spec.Protocol == "HTTPs" && len(domains) > 0 && len(in.NewCerts) == 0 {
		if !hasRemainingServerCerts(in.TenantID, in.ExistsName, in.Spec.RouteName, in.DeletedIDs) {
			return nil, 0, statusErr(400, "请上传tls证书")
		}
	}

	if in.Spec.Protocol == "HTTPs" && len(domains) > 0 {
		uncovered := remainingUncovered(in.TenantID, in.ExistsName, in.Spec.RouteName, domains, in.NewCerts, in.DeletedIDs)

		if len(uncovered) > 0 {
			return nil, 0, statusErr(400, "以下域名未被任何服务端证书覆盖: %s", strings.Join(uncovered, ", "))
		}
	}

	for _, cert := range in.NewCerts {
		logx.Infof("domainCerts: ListenerName=%s, RouteName=%s, DomainName=%s, NotBefore=%s, NotAfter=%s, Serial=%s", in.Spec.Name, in.Spec.RouteName, cert.Domain, cert.CertInfo.NotBefore, cert.CertInfo.NotAfter, cert.CertInfo.Serial)
	}

	if err := SaveTlsFilesTx(in.TenantID, in.Spec.Name, in.Spec.RouteName, in.DeletedIDs, in.NewCerts); err != nil {
		return nil, 0, statusErr(500, "保存证书失败: %v", err)
	}

	out, rev, err := PushAddListener(x, in.TenantID, in.Exists, in.Spec)

	if err != nil {
		return nil, 0, err
	}

	return out, rev, nil
}

func DomainCertsFromSpecs(specs []types.DomainSpec) ([]tlsutil.DomainCert, error) {
	if len(specs) == 0 {
		return nil, nil
	}

	out := make([]tlsutil.DomainCert, 0, len(specs))

	for _, spec := range specs {
		if len(spec.TLsCertBytes) == 0 {
			continue
		}

		cert, err := tlsutil.DomainCertFromPEM(spec.DomainName, spec.TLsCertBytes, spec.TLsKeyBytes)
		if err != nil {
			return nil, statusErr(400, "%v", err)
		}

		out = append(out, cert)
	}

	return out, nil
}

func splitDomainNames(domainNames string) []string {
	parts := strings.Split(domainNames, ",")
	out := make([]string, 0, len(parts))

	for _, d := range parts {
		if d = strings.TrimSpace(d); d != "" {
			out = append(out, d)
		}
	}

	return out
}

func deletedIDSet(ids []uint64) map[uint64]bool {
	set := make(map[uint64]bool, len(ids))

	for _, id := range ids {
		set[id] = true
	}

	return set
}

func hasRemainingServerCerts(tenantID, listenerName, routeName string, deletedIDs []uint64) bool {
	if listenerName == "" {
		return false
	}

	rows, err := SelectTlsFiles(tenantID, listenerName, routeName)
	if err != nil {
		return false
	}

	return serverCertsRemain(rows, deletedIDs)
}

func serverCertsRemain(rows []records.TlsFileRecord, deletedIDs []uint64) bool {
	deleted := deletedIDSet(deletedIDs)

	for _, row := range rows {
		if row.ClassifyRole == "server" && !deleted[row.ID] {
			return true
		}
	}

	return false
}

func remainingUncovered(tenantID, listenerName, routeName string, domains []string, newCerts []tlsutil.DomainCert, deletedIDs []uint64) []string {
	var rows []records.TlsFileRecord

	if listenerName != "" {
		if dbRows, err := SelectTlsFiles(tenantID, listenerName, routeName); err == nil {
			rows = dbRows
		}
	}

	return subtractCoveredDomains(domains, newCerts, rows, deletedIDs)
}

func subtractCoveredDomains(domains []string, newCerts []tlsutil.DomainCert, rows []records.TlsFileRecord, deletedIDs []uint64) []string {
	uncovered := append([]string(nil), domains...)

	for _, dc := range newCerts {
		if len(uncovered) == 0 {
			break
		}

		if dc.CertInfo.Role != "server" || len(dc.CrtData) == 0 {
			continue
		}

		if cert, err := tlsutil.ParseCertFromPEM(dc.CrtData); err == nil {
			uncovered = tlsutil.CertCoversAllDomains(cert, uncovered)
		}
	}

	if len(uncovered) == 0 {
		return uncovered
	}

	deleted := deletedIDSet(deletedIDs)

	for _, row := range rows {
		if len(uncovered) == 0 {
			break
		}

		if row.ClassifyRole != "server" || row.CrtPlain == "" || deleted[row.ID] {
			continue
		}

		if cert, err := tlsutil.ParseCertFromPEM([]byte(row.CrtPlain)); err == nil {
			uncovered = tlsutil.CertCoversAllDomains(cert, uncovered)
		}
	}

	return uncovered
}
