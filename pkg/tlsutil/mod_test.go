package tlsutil

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func ekuHas(eku []string, want string) bool  { return slices.Contains(eku, want) }
func sanHas(sans []string, want string) bool { return slices.Contains(sans, want) }

func mtlsCert(t *testing.T, name string) *x509.Certificate {
	t.Helper()

	dir := os.Getenv("MTLS_CERT_DIR")
	if dir == "" {
		dir = "/Users/keesh/workspace/docker-image/debian13/debian13.envoy-1.39.0/mtls"
	}

	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Skipf("skip: cert not found %s: %v", name, err)
	}

	block, _ := pem.Decode(data)
	if block == nil {
		t.Fatalf("decode PEM %s failed", name)
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}

	return cert
}

func TestClassifyRole(t *testing.T) {
	tests := []struct {
		cert string
		role string
		ca   bool
	}{
		{"ca.crt", "ca", true},
		{"server1.crt", "server", false},
		{"client1.crt", "client", false},
	}

	for _, tt := range tests {
		cert := mtlsCert(t, tt.cert)
		if got := classifyRole(cert); got != tt.role {
			t.Errorf("%s: role = %q, want %q", tt.cert, got, tt.role)
		}
		if got := isSelfSignedCA(cert); got != tt.ca {
			t.Errorf("%s: isCA = %v, want %v", tt.cert, got, tt.ca)
		}
	}
}

// TestClassifyRole_noEKU 覆盖 ../tls/Makefile 签发的单向 TLS 证书(无 EKU 扩展, 有 DNS SAN),
// classifyRole 应回退为 server 而非 unknown。
func TestClassifyRole_noEKU(t *testing.T) {
	dir := os.Getenv("TLS_CERT_DIR")
	if dir == "" {
		dir = "/Users/keesh/workspace/docker-image/debian13/debian13.envoy-1.39.0/tls"
	}

	data, err := os.ReadFile(filepath.Join(dir, "blog.snnmo.com.crt"))
	if err != nil {
		t.Skipf("skip: cert not found: %v", err)
	}

	block, _ := pem.Decode(data)
	if block == nil {
		t.Fatal("decode PEM failed")
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if len(cert.ExtKeyUsage) != 0 {
		t.Errorf("expected no EKU on blog cert, got %v", cert.ExtKeyUsage)
	}

	if got := classifyRole(cert); got != "server" {
		t.Errorf("blog.snnmo.com.crt: role = %q, want server", got)
	}
}

func TestExtractCertInfo_mtls(t *testing.T) {
	server := mtlsCert(t, "server1.crt")
	info := extractCertInfo(server)

	if info.Role != "server" {
		t.Errorf("server role = %q", info.Role)
	}
	if !ekuHas(info.EKU, "serverAuth") {
		t.Errorf("server eku missing serverAuth: %v", info.EKU)
	}
	if !sanHas(info.SANs, "DNS:server1.com") {
		t.Errorf("server sans missing DNS:server1.com: %v", info.SANs)
	}
	if len(info.SpiffeIDs) != 0 {
		t.Errorf("server should have no spiffe ids: %v", info.SpiffeIDs)
	}

	client := mtlsCert(t, "client1.crt")
	cinfo := extractCertInfo(client)
	if cinfo.Role != "client" {
		t.Errorf("client role = %q", cinfo.Role)
	}
	if !ekuHas(cinfo.EKU, "clientAuth") {
		t.Errorf("client eku missing clientAuth: %v", cinfo.EKU)
	}
	if len(cinfo.SpiffeIDs) != 1 || !strings.HasPrefix(cinfo.SpiffeIDs[0], "spiffe://") {
		t.Errorf("client spiffe ids wrong: %v", cinfo.SpiffeIDs)
	}

	ca := mtlsCert(t, "ca.crt")
	ainfo := extractCertInfo(ca)
	if ainfo.Role != "ca" {
		t.Errorf("ca role=%q, want ca", ainfo.Role)
	}
}
