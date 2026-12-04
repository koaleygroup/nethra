package classifier

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/koaleygroup/nethra/internal/discovery"
)

func TestOUIFileOverridesBuiltin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "oui.txt")
	body := "AA-BB-CC   (hex)		Example Vendor\n# comment\n11:22:33 Other Vendor\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := NewOUI(path)
	if err != nil {
		t.Fatal(err)
	}
	vendor, ok := db.Lookup(mustMAC("aa:bb:cc:00:00:01"))
	if !ok || vendor != "Example Vendor" {
		t.Fatalf("vendor = %q %v", vendor, ok)
	}
	vendor, ok = db.Lookup(mustMAC("b8:27:eb:00:00:01"))
	if !ok || vendor != "Raspberry Pi" {
		t.Fatalf("builtin vendor = %q %v", vendor, ok)
	}
}

func TestHostnameAndServiceClassification(t *testing.T) {
	class := New(mustOUI(t), 0.40)
	result, vendor, changed := class.Note(discovery.Observation{
		MAC:      mustMAC("b8:27:eb:10:20:30"),
		Hostname: "living-room-tv",
		Services: []string{"_googlecast._tcp"},
		SeenAt:   time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC),
	})
	if !changed || result.Type != "television" || result.Confidence < 0.70 {
		t.Fatalf("result = %+v", result)
	}
	if vendor != "Raspberry Pi" {
		t.Fatalf("vendor = %s", vendor)
	}
	if _, _, changed := class.Note(discovery.Observation{
		MAC: mustMAC("b8:27:eb:10:20:30"), Hostname: "living-room-tv", Services: []string{"_googlecast._tcp"},
	}); changed {
		t.Fatal("expected an unchanged classification")
	}
}

func TestVendorAloneStaysUnknown(t *testing.T) {
	class := New(mustOUI(t), 0.40)
	result, _, _ := class.Note(discovery.Observation{MAC: mustMAC("3c:22:fb:00:00:01")})
	if result.Type != "unknown" {
		t.Fatalf("type = %s evidence=%+v", result.Type, result.Evidence)
	}
}

func TestManualOverrideSticks(t *testing.T) {
	class := New(mustOUI(t), 0.40)
	mac := mustMAC("b8:27:eb:10:20:30")
	class.Override(mac, "server")
	result, _, changed := class.Note(discovery.Observation{MAC: mac, Hostname: "living-room-tv", Services: []string{"_googlecast._tcp"}})
	if changed || !result.Manual || result.Type != "server" || result.Confidence != 1 {
		t.Fatalf("result = %+v changed=%v", result, changed)
	}
}

func TestEspressifHintsIOT(t *testing.T) {
	class := New(mustOUI(t), 0.40)
	result, _, _ := class.Note(discovery.Observation{MAC: mustMAC("18:fe:34:aa:bb:cc"), Hostname: "esp-light"})
	if result.Type != "iot" {
		t.Fatalf("type = %s confidence=%v", result.Type, result.Confidence)
	}
}

func TestMDNSWorkerPublishesAds(t *testing.T) {
	bus := discovery.NewBus(4)
	worker := MDNSWorker{Browser: fakeBrowser{ads: []ServiceAd{{
		Name: "Office",
		Type: "_ipp._tcp",
		Host: "office.local",
		IPs:  []net.IP{net.ParseIP("192.168.1.20")},
	}}}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx, bus) }()
	select {
	case obs := <-bus.C():
		if obs.Source != discovery.SourceMDNS || obs.Hostname != "office.local" || obs.Services[0] != "_ipp._tcp" {
			t.Fatalf("obs = %+v", obs)
		}
	case <-time.After(time.Second):
		t.Fatal("mdns did not publish")
	}
	cancel()
	<-done
}

type fakeBrowser struct{ ads []ServiceAd }

func (b fakeBrowser) Browse(ctx context.Context, found func(ServiceAd)) error {
	for _, ad := range b.ads {
		found(ad)
	}
	<-ctx.Done()
	return nil
}

func mustOUI(t *testing.T) *OUI {
	t.Helper()
	db, err := NewOUI("")
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func mustMAC(s string) net.HardwareAddr {
	mac, err := net.ParseMAC(s)
	if err != nil {
		panic(err)
	}
	return mac
}
