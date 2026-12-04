package integration

import (
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/koaleygroup/nethra/internal/discovery"
	"github.com/koaleygroup/nethra/internal/presence"
	"github.com/koaleygroup/nethra/internal/storage"
)

func TestSessionSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nethra.db")
	store, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	tracker := presence.NewTracker(time.Minute, 90*time.Second)
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	events := tracker.Observe(discovery.Observation{
		MAC: mustMAC(t, "aa:bb:cc:dd:ee:ff"), IP: net.ParseIP("192.168.1.9"),
		SeenAt: at, Source: discovery.SourceARP,
	})
	if _, err := store.SaveDevice(tracker.Devices()[0], tracker.Sessions(), events, storage.Classification{}); err != nil {
		t.Fatal(err)
	}
	store.Close()

	reopened, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	devices, sessions, err := reopened.Load()
	if err != nil {
		t.Fatal(err)
	}
	next := presence.NewTracker(time.Minute, 90*time.Second)
	next.Restore(devices, sessions, at.Add(time.Second))
	if got := next.Advance(at.Add(2 * time.Second)); len(got) != 0 {
		t.Fatalf("restart closed a session: %+v", got)
	}
	if len(next.Sessions()) != 1 || !next.Sessions()[0].DisconnectedAt.IsZero() {
		t.Fatalf("sessions = %+v", next.Sessions())
	}
}

func TestTwoWorkersOneDevice(t *testing.T) {
	tracker := presence.NewTracker(time.Minute, 90*time.Second)
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	mac := mustMAC(t, "aa:bb:cc:dd:ee:ff")
	tracker.Observe(discovery.Observation{MAC: mac, IP: net.ParseIP("192.168.1.9"), SeenAt: at, Source: discovery.SourceARP})
	again := tracker.Observe(discovery.Observation{
		MAC: mac, IP: net.ParseIP("192.168.1.9"), Hostname: "printer",
		SeenAt: at.Add(time.Second), Source: discovery.SourceMDNS, Services: []string{"_ipp._tcp"},
	})
	if len(tracker.Devices()) != 1 || len(tracker.Sessions()) != 1 {
		t.Fatalf("devices=%d sessions=%d", len(tracker.Devices()), len(tracker.Sessions()))
	}
	for _, event := range again {
		if event.Type == presence.EventJoined {
			t.Fatalf("second worker opened a session: %+v", again)
		}
	}
}

func mustMAC(t *testing.T, value string) net.HardwareAddr {
	t.Helper()
	mac, err := net.ParseMAC(value)
	if err != nil {
		t.Fatal(err)
	}
	return mac
}
