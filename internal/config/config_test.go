package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	hideEnv(t)
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/test")
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, used, err := Load(path, Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	if used != path {
		t.Fatalf("used path = %s", used)
	}
	if cfg.App.Name != "nethra" || cfg.App.LogLevel != "info" || cfg.App.LogFormat != "text" {
		t.Fatalf("app = %+v", cfg.App)
	}
	if !cfg.Network.Discovery.ARP || !cfg.Network.Discovery.ICMP || !cfg.Network.Discovery.MDNS || !cfg.Network.Discovery.IPv6 || cfg.Network.Discovery.DHCP {
		t.Fatalf("mechanisms = %+v", cfg.Network.Discovery)
	}
	if cfg.Network.Discovery.ScanInterval != 30*time.Second || cfg.Network.Discovery.InterfaceRefresh != time.Minute {
		t.Fatalf("schedule = %s %s", cfg.Network.Discovery.ScanInterval, cfg.Network.Discovery.InterfaceRefresh)
	}
	if cfg.Network.Discovery.MaxSubnetSize != 1024 {
		t.Fatalf("max subnet = %d", cfg.Network.Discovery.MaxSubnetSize)
	}
	if strings.Join(cfg.Network.Interfaces.Include, ",") != "auto" {
		t.Fatalf("include = %v", cfg.Network.Interfaces.Include)
	}
	if strings.Join(cfg.Network.Interfaces.Exclude, ",") != "lo" {
		t.Fatalf("exclude = %v", cfg.Network.Interfaces.Exclude)
	}
	if cfg.API.Enabled || cfg.API.Host != "127.0.0.1" || cfg.API.Port != 8787 {
		t.Fatalf("api = %+v", cfg.API)
	}
	if cfg.APIAddress() != "127.0.0.1:8787" {
		t.Fatalf("api address = %s", cfg.APIAddress())
	}
	if cfg.Daemon.PidFile != "/run/user/test/nethra/nethrad.pid" {
		t.Fatalf("pid file = %s", cfg.Daemon.PidFile)
	}
	if cfg.Control.Socket != "/run/user/test/nethra/nethra.sock" {
		t.Fatalf("socket = %s", cfg.Control.Socket)
	}
	if cfg.Uplink.Enabled || cfg.Uplink.URL != "" {
		t.Fatalf("uplink = %+v", cfg.Uplink)
	}
	if !cfg.Identification.Enabled || cfg.Identification.OUIDatabase != "" || cfg.Identification.MinimumConfidence != 0.40 {
		t.Fatalf("identification = %+v", cfg.Identification)
	}
	if cfg.Presence.SuspectedAfter != 60*time.Second || cfg.Presence.OfflineAfter != 90*time.Second {
		t.Fatalf("presence = %+v", cfg.Presence)
	}
	if cfg.Storage.Path != "" {
		t.Fatalf("storage = %+v", cfg.Storage)
	}
}

func TestLoadPartialFileKeepsSiblingDefaults(t *testing.T) {
	hideEnv(t)
	path := writeConfig(t, `
app:
  log_level: warning
network:
  interfaces:
    include:
      - eth0
      - wlan0
    exclude: []
  discovery:
    icmp:
      enabled: false
    scan_interval: 45s
api:
  enabled: true
`)
	cfg, _, err := Load(path, Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App.LogLevel != "warn" {
		t.Fatalf("log level = %s", cfg.App.LogLevel)
	}
	if !cfg.Network.Discovery.ARP || cfg.Network.Discovery.ICMP || !cfg.Network.Discovery.MDNS || cfg.Network.Discovery.DHCP {
		t.Fatalf("mechanisms = %+v", cfg.Network.Discovery)
	}
	if cfg.Network.Discovery.ScanInterval != 45*time.Second {
		t.Fatalf("scan interval = %s", cfg.Network.Discovery.ScanInterval)
	}
	if cfg.Network.Discovery.InterfaceRefresh != time.Minute {
		t.Fatalf("refresh = %s", cfg.Network.Discovery.InterfaceRefresh)
	}
	if strings.Join(cfg.Network.Interfaces.Include, ",") != "eth0,wlan0" {
		t.Fatalf("include = %v", cfg.Network.Interfaces.Include)
	}
	if len(cfg.Network.Interfaces.Exclude) != 0 {
		t.Fatalf("exclude = %v", cfg.Network.Interfaces.Exclude)
	}
	if !cfg.API.Enabled {
		t.Fatal("expected api to be enabled")
	}
}

func TestEnvironmentOverridesFileAndFlagsWin(t *testing.T) {
	hideEnv(t)
	path := writeConfig(t, `
app:
  log_level: info
api:
  enabled: false
network:
  discovery:
    max_subnet_size: 1024
`)
	t.Setenv("NETHRA_APP_LOG_LEVEL", "debug")
	t.Setenv("NETHRA_API_ENABLED", "true")
	t.Setenv("NETHRA_NETWORK_DISCOVERY_MAX_SUBNET_SIZE", "2048")
	t.Setenv("NETHRA_UPLINK_ENABLED", "true")
	t.Setenv("NETHRA_UPLINK_URL", "https://hub.example/agents")
	t.Setenv("NETHRA_UPLINK_TOKEN", "push-key")
	cfg, _, err := Load(path, Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App.LogLevel != "debug" || !cfg.API.Enabled || cfg.Network.Discovery.MaxSubnetSize != 2048 {
		t.Fatalf("cfg = %+v api=%+v discovery=%+v", cfg.App, cfg.API, cfg.Network.Discovery)
	}
	if !cfg.Uplink.Enabled || cfg.Uplink.URL != "https://hub.example/agents" || cfg.Uplink.Token != "push-key" {
		t.Fatalf("uplink = %+v", cfg.Uplink)
	}

	disabled := false
	cfg, _, err = Load(path, Overrides{LogLevel: "warn", APIEnabled: &disabled})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App.LogLevel != "warn" || cfg.API.Enabled {
		t.Fatalf("overrides lost: level=%s api=%v", cfg.App.LogLevel, cfg.API.Enabled)
	}
	if cfg.Network.Discovery.MaxSubnetSize != 2048 {
		t.Fatalf("max subnet = %d", cfg.Network.Discovery.MaxSubnetSize)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	hideEnv(t)
	tests := []struct {
		name string
		yaml string
		env  map[string]string
	}{
		{name: "log level", yaml: "app:\n  log_level: loud\n"},
		{name: "mixed include", yaml: "network:\n  interfaces:\n    include: [auto, eth0]\n"},
		{name: "huge subnet", yaml: "network:\n  discovery:\n    max_subnet_size: 99999999\n"},
		{name: "uplink without url", yaml: "uplink:\n  enabled: true\n"},
		{name: "uplink without token", yaml: "uplink:\n  enabled: true\n  url: https://hub.example\n"},
		{name: "bad uplink scheme", yaml: "uplink:\n  url: ftp://hub.example\n"},
		{name: "bad duration", yaml: "network:\n  discovery:\n    scan_interval: yesterday\n"},
		{name: "zero duration", yaml: "network:\n  discovery:\n    scan_interval: 0s\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hideEnv(t)
			for key, value := range tt.env {
				t.Setenv(key, value)
			}
			_, _, err := Load(writeConfig(t, tt.yaml), Overrides{})
			if err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	hideEnv(t)
	_, _, err := Load(filepath.Join(t.TempDir(), "missing.yaml"), Overrides{})
	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestLoopbackHost(t *testing.T) {
	if !LoopbackHost("127.0.0.1") || !LoopbackHost("::1") || !LoopbackHost("localhost") {
		t.Fatal("expected loopback hosts")
	}
	if LoopbackHost("192.168.1.1") || LoopbackHost("0.0.0.0") {
		t.Fatal("expected non-loopback hosts")
	}
}

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func hideEnv(t *testing.T) {
	t.Helper()
	for _, key := range EnvironKeys() {
		value, ok := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
		if ok {
			t.Cleanup(func() {
				_ = os.Setenv(key, value)
			})
		}
	}
}
