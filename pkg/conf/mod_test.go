package conf

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/goccy/go-yaml"
)

func TestEffectivePlaneID_Explicit(t *testing.T) {
	t.Setenv(PlaneIDEnv, "")
	s := ServerConf{PlaneID: "plane-a"}
	if got := s.EffectivePlaneID(); got != "plane-a" {
		t.Fatalf("EffectivePlaneID() = %q, want plane-a", got)
	}
}

func TestEffectivePlaneID_TrimsWhitespace(t *testing.T) {
	t.Setenv(PlaneIDEnv, "")
	s := ServerConf{PlaneID: "  plane-a  "}
	if got := s.EffectivePlaneID(); got != "plane-a" {
		t.Fatalf("EffectivePlaneID() = %q, want plane-a", got)
	}
}

func TestEffectivePlaneID_EmptyUsesHostname(t *testing.T) {
	t.Setenv(PlaneIDEnv, "")
	hostname, err := os.Hostname()
	if err != nil || strings.TrimSpace(hostname) == "" {
		t.Skipf("hostname unavailable: %v", err)
	}

	for _, planeID := range []string{"", "   "} {
		s := ServerConf{PlaneID: planeID}
		if got := s.EffectivePlaneID(); got != hostname {
			t.Fatalf("EffectivePlaneID(%q) = %q, want hostname %q", planeID, got, hostname)
		}
	}
}

func TestEffectivePlaneID_EnvOverridesYAML(t *testing.T) {
	t.Setenv(PlaneIDEnv, "plane-b")
	s := ServerConf{PlaneID: "plane-a"}
	if got := s.EffectivePlaneID(); got != "plane-b" {
		t.Fatalf("EffectivePlaneID() = %q, want plane-b from %s", got, PlaneIDEnv)
	}
}

func TestEffectivePlaneID_FromYAML(t *testing.T) {
	t.Setenv(PlaneIDEnv, "")
	hostname, err := os.Hostname()
	if err != nil || strings.TrimSpace(hostname) == "" {
		t.Skipf("hostname unavailable: %v", err)
	}

	var empty ServerConf
	if err := yaml.Unmarshal([]byte("role: all\nplane_id:\n"), &empty); err != nil {
		t.Fatalf("unmarshal empty plane_id: %v", err)
	}
	if got := empty.EffectivePlaneID(); got != hostname {
		t.Fatalf("empty yaml plane_id: EffectivePlaneID() = %q, want %q", got, hostname)
	}

	var explicit ServerConf
	if err := yaml.Unmarshal([]byte("role: all\nplane_id: plane-a\n"), &explicit); err != nil {
		t.Fatalf("unmarshal explicit plane_id: %v", err)
	}
	if got := explicit.EffectivePlaneID(); got != "plane-a" {
		t.Fatalf("explicit yaml plane_id: EffectivePlaneID() = %q, want plane-a", got)
	}
}

func TestBootstrapPlaneYAML_EmptyPlaneID(t *testing.T) {
	t.Setenv(PlaneIDEnv, "")
	hostname, err := os.Hostname()
	if err != nil || strings.TrimSpace(hostname) == "" {
		t.Skipf("hostname unavailable: %v", err)
	}

	for _, name := range []string{
		"../../config/bootstrap-plane.yaml",
		"../../config/bootstrap-plane-docker.yaml",
	} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}

		var cfg Config
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			t.Fatalf("unmarshal %s: %v", name, err)
		}
		if strings.TrimSpace(cfg.Server.PlaneID) != "" {
			t.Fatalf("%s plane_id = %q, want empty (hostname fallback)", name, cfg.Server.PlaneID)
		}
		if got := cfg.Server.EffectivePlaneID(); got != hostname {
			t.Fatalf("%s EffectivePlaneID() = %q, want %q", name, got, hostname)
		}
		if got := cfg.Server.EffectiveReconcileInterval(); got != 20*time.Second {
			t.Fatalf("%s reconcile_interval = %s, want 20s", name, got)
		}
	}
}

func TestEffectiveReconcileInterval(t *testing.T) {
	if got := (ServerConf{}).EffectiveReconcileInterval(); got != DefaultReconcileInterval {
		t.Fatalf("zero = %s, want %s", got, DefaultReconcileInterval)
	}

	s := ServerConf{ReconcileInterval: 15 * time.Second}
	if got := s.EffectiveReconcileInterval(); got != 15*time.Second {
		t.Fatalf("explicit = %s, want 15s", got)
	}

	off := ServerConf{ReconcileInterval: -time.Second}
	if got := off.EffectiveReconcileInterval(); got != 0 {
		t.Fatalf("negative = %s, want 0", got)
	}

	var cfg ServerConf
	if err := yaml.Unmarshal([]byte("reconcile_interval: 20s\n"), &cfg); err != nil {
		t.Fatalf("unmarshal duration: %v", err)
	}
	if cfg.ReconcileInterval != 20*time.Second {
		t.Fatalf("yaml 20s = %s", cfg.ReconcileInterval)
	}
}

func TestEffectiveRole(t *testing.T) {
	cases := []struct {
		role string
		want string
	}{
		{"", "all"},
		{"all", "all"},
		{"xds", "xds"},
		{"sidecar", "sidecar"},
		{" XDS ", "xds"},
		{"other", "all"},
	}
	for _, tc := range cases {
		s := ServerConf{Role: tc.role}
		if got := s.EffectiveRole(); got != tc.want {
			t.Fatalf("EffectiveRole(%q) = %q, want %q", tc.role, got, tc.want)
		}
	}
}
