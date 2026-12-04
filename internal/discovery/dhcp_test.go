package discovery

import (
	"context"
	"testing"
	"time"
)

func TestParseLeases(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	text := "" +
		"1700001000 aa:bb:cc:dd:ee:01 192.168.1.10 printer 01:aa:bb:cc:dd:ee:01\n" +
		"1690000000 aa:bb:cc:dd:ee:02 192.168.1.11 old *\n" +
		"0 aa:bb:cc:dd:ee:03 192.168.1.12 camera *\n" +
		"lease 192.168.1.20 {\n" +
		"  hardware ethernet aa:bb:cc:dd:ee:04;\n" +
		"  client-hostname \"lounge\";\n" +
		"}\n"
	got := ParseLeases(text, now)
	if len(got) != 3 {
		t.Fatalf("leases = %d %+v", len(got), got)
	}
	if got[0].Hostname != "printer" || got[0].IP.String() != "192.168.1.10" || got[0].Source != SourceDHCP {
		t.Fatalf("first = %+v", got[0])
	}
	if got[1].Hostname != "camera" || got[1].MAC.String() != "aa:bb:cc:dd:ee:03" {
		t.Fatalf("second = %+v", got[1])
	}
	if got[2].Hostname != "lounge" || got[2].IP.String() != "192.168.1.20" {
		t.Fatalf("isc = %+v", got[2])
	}
}

func TestDHCPWorkerPublishes(t *testing.T) {
	bus := NewBus(4)
	worker := DHCPWorker{
		Path: "leases",
		Now:  func() time.Time { return time.Unix(1_700_000_000, 0) },
		Read: func(string) (string, error) {
			return "1700001000 aa:bb:cc:dd:ee:01 192.168.1.10 printer *\n", nil
		},
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go worker.Run(ctx, bus)
	select {
	case obs := <-bus.C():
		if obs.Hostname != "printer" || obs.Source != SourceDHCP {
			t.Fatalf("obs = %+v", obs)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out")
	}
}
