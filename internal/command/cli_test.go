package command

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/koaleygroup/nethra/internal/config"
	"github.com/koaleygroup/nethra/internal/network"
)

func TestCLIHelpAndVersion(t *testing.T) {
	var out bytes.Buffer
	cmd := NewCLI()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "scan") {
		t.Fatalf("help = %s", out.String())
	}

	out.Reset()
	cmd = NewCLI()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"version"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "nethra ") {
		t.Fatalf("version = %s", out.String())
	}
}

func TestScanJSON(t *testing.T) {
	hideEnv(t)
	path := writeConfig(t, "app:\n  log_level: warn\n")
	var out bytes.Buffer
	cmd := NewCLI()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"scan", "--config", path, "--output", "json"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var snap network.Snapshot
	if err := json.Unmarshal(out.Bytes(), &snap); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, out.String())
	}
	if snap.TakenAt.IsZero() {
		t.Fatal("missing taken_at")
	}
}

func TestScanRepeat(t *testing.T) {
	hideEnv(t)
	cfg, _, err := config.Load(writeConfig(t, "{}\n"), config.Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = runScan(context.Background(), cfg, 2, time.Millisecond, "text", &out)
	if err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if strings.Count(text, "snapshot ") != 2 || strings.Count(text, "taken_at:") != 2 {
		t.Fatalf("output = %s", text)
	}
}

func TestConfigValidate(t *testing.T) {
	hideEnv(t)
	path := writeConfig(t, "app:\n  log_level: debug\n")
	var out bytes.Buffer
	cmd := NewCLI()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"config", "validate", "--config", path})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "config ok") || !strings.Contains(out.String(), "debug") {
		t.Fatalf("validate = %s", out.String())
	}
}

func TestServeAndAgentHelp(t *testing.T) {
	var out bytes.Buffer
	cmd := NewCLI()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"serve", "--help"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "admin UI") {
		t.Fatalf("serve help = %s", out.String())
	}

	out.Reset()
	cmd = NewCLI()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"agent", "--help"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "does not serve HTTP") {
		t.Fatalf("agent help = %s", out.String())
	}

	out.Reset()
	cmd = NewCLI()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"hub", "--help"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "stores a copy") {
		t.Fatalf("hub help = %s", out.String())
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
	for _, key := range config.EnvironKeys() {
		value, ok := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
		if ok {
			key, value := key, value
			t.Cleanup(func() { _ = os.Setenv(key, value) })
		}
	}
}
