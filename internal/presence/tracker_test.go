package presence

import (
	"net"
	"testing"
	"time"

	"github.com/koaleygroup/nethra/internal/discovery"
)

func TestFirstObservationOpensOneSession(t *testing.T) {
	tr := NewTracker(time.Minute, 90*time.Second)
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	events := tr.Observe(obs("aa:bb:cc:dd:ee:ff", "192.168.1.9", "", at))
	if !hasEvent(events, EventDiscovered) || !hasEvent(events, EventJoined) {
		t.Fatalf("events = %+v", events)
	}
	again := tr.Observe(obs("aa:bb:cc:dd:ee:ff", "192.168.1.9", "", at.Add(time.Second)))
	if len(again) != 0 {
		t.Fatalf("repeat events = %+v", again)
	}
	if sessions := tr.Sessions(); len(sessions) != 1 || !sessions[0].DisconnectedAt.IsZero() {
		t.Fatalf("sessions = %+v", sessions)
	}
	if got := tr.Devices(); len(got) != 1 || got[0].State != StateOnline {
		t.Fatalf("devices = %+v", got)
	}
}

func TestIPAndHostnameChanges(t *testing.T) {
	tr := NewTracker(time.Minute, 90*time.Second)
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	tr.Observe(obs("aa:bb:cc:dd:ee:ff", "192.168.1.9", "tv", at))
	events := tr.Observe(obs("aa:bb:cc:dd:ee:ff", "192.168.1.10", "living-room-tv", at.Add(time.Second)))
	if !hasEvent(events, EventIPChanged) || !hasEvent(events, EventHostnameChanged) {
		t.Fatalf("events = %+v", events)
	}
}

func TestSuspectedThenOfflineClosesSession(t *testing.T) {
	tr := NewTracker(time.Minute, 90*time.Second)
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	tr.Observe(obs("aa:bb:cc:dd:ee:ff", "192.168.1.9", "", at))
	if events := tr.Advance(at.Add(time.Minute)); len(events) != 0 {
		t.Fatalf("suspected should be quiet, got %+v", events)
	}
	if tr.Devices()[0].State != StateSuspected {
		t.Fatalf("state = %s", tr.Devices()[0].State)
	}
	events := tr.Advance(at.Add(90 * time.Second))
	if !hasEvent(events, EventLeft) {
		t.Fatalf("events = %+v", events)
	}
	sessions := tr.Sessions()
	if len(sessions) != 1 || sessions[0].DisconnectedAt.IsZero() {
		t.Fatalf("sessions = %+v", sessions)
	}
}

func TestReturnFromSuspectedKeepsSession(t *testing.T) {
	tr := NewTracker(time.Minute, 90*time.Second)
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	tr.Observe(obs("aa:bb:cc:dd:ee:ff", "192.168.1.9", "", at))
	tr.Advance(at.Add(time.Minute))
	events := tr.Observe(obs("aa:bb:cc:dd:ee:ff", "192.168.1.9", "", at.Add(70*time.Second)))
	if hasEvent(events, EventJoined) || hasEvent(events, EventReturned) {
		t.Fatalf("events = %+v", events)
	}
	if len(tr.Sessions()) != 1 || tr.Devices()[0].State != StateOnline {
		t.Fatalf("devices = %+v sessions = %+v", tr.Devices(), tr.Sessions())
	}
}

func TestReturnFromOfflineOpensNewSession(t *testing.T) {
	tr := NewTracker(time.Minute, 90*time.Second)
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	tr.Observe(obs("aa:bb:cc:dd:ee:ff", "192.168.1.9", "", at))
	tr.Advance(at.Add(90 * time.Second))
	events := tr.Observe(obs("aa:bb:cc:dd:ee:ff", "192.168.1.9", "", at.Add(2*time.Minute)))
	if !hasEvent(events, EventReturned) || !hasEvent(events, EventJoined) {
		t.Fatalf("events = %+v", events)
	}
	if len(tr.Sessions()) != 2 {
		t.Fatalf("sessions = %+v", tr.Sessions())
	}
}

func TestICMPRefreshesByIPAndDoesNotCreateDevice(t *testing.T) {
	tr := NewTracker(time.Minute, 90*time.Second)
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	tr.Observe(obs("aa:bb:cc:dd:ee:ff", "192.168.1.9", "", at))
	tr.Advance(at.Add(time.Minute))
	events := tr.Observe(discovery.Observation{
		IP: net.ParseIP("192.168.1.9"), Source: discovery.SourceICMP, SeenAt: at.Add(70 * time.Second),
	})
	if len(events) != 0 || tr.Devices()[0].State != StateOnline {
		t.Fatalf("events=%+v state=%s", events, tr.Devices()[0].State)
	}
	if extra := tr.Observe(discovery.Observation{IP: net.ParseIP("10.9.9.9"), SeenAt: at}); len(extra) != 0 || len(tr.Devices()) != 1 {
		t.Fatal("icmp without a known mac created a device")
	}
}

func TestRestoreHoldsOpenSession(t *testing.T) {
	tr := NewTracker(time.Minute, 90*time.Second)
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	tr.Restore([]Device{{
		ID: "aa:bb:cc:dd:ee:ff", MAC: "aa:bb:cc:dd:ee:ff", State: StateOnline,
		FirstSeen: at.Add(-time.Hour), LastSeen: at.Add(-time.Hour), IPs: []string{"192.168.1.9"},
	}}, []Session{{
		ID: "ses_old", DeviceID: "aa:bb:cc:dd:ee:ff", ConnectedAt: at.Add(-time.Hour),
	}}, at)
	if events := tr.Advance(at.Add(time.Second)); len(events) != 0 {
		t.Fatalf("restart closed a session: %+v", events)
	}
	if len(tr.Sessions()) != 1 || !tr.Sessions()[0].DisconnectedAt.IsZero() {
		t.Fatalf("sessions = %+v", tr.Sessions())
	}
	events := tr.Advance(at.Add(91 * time.Second))
	if !hasEvent(events, EventLeft) {
		t.Fatalf("events = %+v", events)
	}
}

func TestRestoreKeepsSessionNumbers(t *testing.T) {
	tr := NewTracker(time.Minute, 90*time.Second)
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	tr.Restore(nil, []Session{{ID: "ses_4", DeviceID: "gone", ConnectedAt: at, DisconnectedAt: at}}, at)
	tr.Observe(obs("aa:bb:cc:dd:ee:10", "192.168.1.10", "", at))
	sessions := tr.Sessions()
	if len(sessions) != 2 || sessions[1].ID != "ses_5" {
		t.Fatalf("sessions = %+v", sessions)
	}
}

func obs(mac, ip, host string, at time.Time) discovery.Observation {
	hw, _ := net.ParseMAC(mac)
	return discovery.Observation{MAC: hw, IP: net.ParseIP(ip), Hostname: host, SeenAt: at, Source: discovery.SourceARP}
}

func hasEvent(events []Event, kind string) bool {
	for _, event := range events {
		if event.Type == kind {
			return true
		}
	}
	return false
}
