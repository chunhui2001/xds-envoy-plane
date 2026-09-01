package service

import (
	"testing"

	"xds-envoy-plane/pkg/tlsutil"
	"xds-envoy-plane/records"
)

func TestIsDuplicateKey(t *testing.T) {
	if !isDuplicateKey(assertError("Error 1062 (23000): Duplicate entry 'tenant-0-listener_keesh_testnet' for key 't_listeners.uniq_listener_name'")) {
		t.Fatal("1062 should be detected")
	}

	if isDuplicateKey(assertError("other")) {
		t.Fatal("plain error is not duplicate")
	}
}

func TestSplitDomainNames(t *testing.T) {
	got := splitDomainNames(" a.com, b.com,, c.com ")
	if len(got) != 3 || got[0] != "a.com" || got[2] != "c.com" {
		t.Fatalf("splitDomainNames = %#v", got)
	}
}

func TestServerCertsRemain(t *testing.T) {
	rows := []records.TlsFileRecord{
		{ID: 1, ClassifyRole: "server"},
		{ID: 2, ClassifyRole: "ca"},
	}

	if !serverCertsRemain(rows, nil) {
		t.Fatal("expected remaining server cert")
	}

	if serverCertsRemain(rows, []uint64{1}) {
		t.Fatal("deleted server cert should not count")
	}
}

func TestSubtractCoveredDomains_noCerts(t *testing.T) {
	got := subtractCoveredDomains([]string{"a.com", "b.com"}, nil, nil, nil)
	if len(got) != 2 {
		t.Fatalf("uncovered = %#v", got)
	}
}

func TestSubtractCoveredDomains_skipsDeletedAndInvalidPEM(t *testing.T) {
	rows := []records.TlsFileRecord{
		{ID: 1, ClassifyRole: "server", CrtPlain: "not-a-cert"},
	}

	got := subtractCoveredDomains([]string{"a.com"}, nil, rows, nil)
	if len(got) != 1 {
		t.Fatalf("invalid PEM should not cover: %#v", got)
	}

	got = subtractCoveredDomains([]string{"a.com"}, []tlsutil.DomainCert{{
		CertInfo: tlsutil.CertInfo{Role: "ca"},
		CrtData:  []byte("x"),
	}}, rows, []uint64{1})
	if len(got) != 1 {
		t.Fatalf("ca + deleted server should leave uncovered: %#v", got)
	}
}

func TestStatusCode(t *testing.T) {
	if StatusCode(statusErr(400, "bad")) != 400 {
		t.Fatal("StatusError should keep code")
	}

	if StatusCode(assertError("x")) != 500 {
		t.Fatal("plain error should be 500")
	}
}

type assertError string

func (e assertError) Error() string { return string(e) }
