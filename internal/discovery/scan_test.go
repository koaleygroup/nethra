package discovery

import (
	"bytes"
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/koaleygroup/nethra/internal/network"
)

func TestParseARPTable(t *testing.T) {
	text := `
IP address       HW type     Flags       HW address            Mask     Device
192.168.1.1      0x1         0x2         aa:bb:cc:dd:ee:ff     *        eth0
192.168.1.2      0x1         0x0         00:00:00:00:00:00     *        eth0
10.0.0.9         0x1         0x2         11:22:33:44:55:66     *        wlan0
`
	got := ParseARPTable(text, time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC))
	if len(got) != 2 {
		t.Fatalf("rows = %+v", got)
	}
	if got[0].IP.String() != "192.168.1.1" || got[0].MAC.String() != "aa:bb:cc:dd:ee:ff" || got[0].Source != SourceNeighbor {
		t.Fatalf("first = %+v", got[0])
	}
	if got[1].Interface != "wlan0" {
		t.Fatalf("second = %+v", got[1])
	}
}

func TestIPv4Hosts(t *testing.T) {
	hosts, err := IPv4Hosts("192.168.1.0/24", net.ParseIP("192.168.1.25"))
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 253 {
		t.Fatalf("len = %d", len(hosts))
	}
	if hosts[0].String() == "192.168.1.0" || hosts[len(hosts)-1].String() == "192.168.1.255" {
		t.Fatalf("ends = %s %s", hosts[0], hosts[len(hosts)-1])
	}
	for _, host := range hosts {
		if host.String() == "192.168.1.25" {
			t.Fatal("local address was included")
		}
	}
	pair, err := IPv4Hosts("10.0.0.0/31", nil)
	if err != nil || len(pair) != 2 {
		t.Fatalf("pair = %v %v", pair, err)
	}
	one, err := IPv4Hosts("10.1.1.1/32", nil)
	if err != nil || len(one) != 1 || one[0].String() != "10.1.1.1" {
		t.Fatalf("one = %v %v", one, err)
	}
}

func TestTargetsFromSnapshotSkipsUnscannable(t *testing.T) {
	snap := network.Snapshot{Interfaces: []network.Interface{{
		Name: "eth0",
		MAC:  "aa:bb:cc:dd:ee:ff",
		Addresses: []network.Address{
			{IP: "192.168.1.25", Family: "ipv4", Subnet: "192.168.1.24/30", Scannable: true},
			{IP: "172.17.0.1", Family: "ipv4", Subnet: "172.17.0.0/16", Scannable: false},
		},
	}}}
	got := TargetsFromSnapshot(snap)
	if len(got) != 1 || got[0].Subnet != "192.168.1.24/30" {
		t.Fatalf("targets = %+v", got)
	}
	if len(got[0].Hosts) != 1 || got[0].Hosts[0].String() != "192.168.1.26" {
		t.Fatalf("hosts = %v", got[0].Hosts)
	}
}

func TestParseARPReply(t *testing.T) {
	frame, err := arpRequest(mustMAC("aa:bb:cc:dd:ee:ff"), net.ParseIP("192.168.1.25"), net.ParseIP("192.168.1.1"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := parseARPReply(frame, "eth0", time.Now()); ok {
		t.Fatal("a request is not a reply")
	}
}

type fakeSweeper struct {
	err error
	obs []Observation
}

func (f fakeSweeper) Sweep(context.Context, SweepTarget) ([]Observation, error) {
	return f.obs, f.err
}

func TestCollectKeepsSweepFailureAsWarning(t *testing.T) {
	src := scriptSource{snap: network.Snapshot{Interfaces: []network.Interface{{
		Name: "eth0", MAC: "aa:bb:cc:dd:ee:ff",
		Addresses: []network.Address{{
			IP: "192.168.1.25", Family: "ipv4", Subnet: "192.168.1.0/30", Scannable: true,
		}},
	}}}}
	out, err := Collect(context.Background(), CollectOptions{
		Source:        src,
		Neighbors:     func() (string, error) { return "", nil },
		IPv6Neighbors: func() (string, error) { return "", nil },
		Sweeper:       fakeSweeper{err: errSweep},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "arp sweep") {
		t.Fatalf("warnings = %v", out.Warnings)
	}
	if len(out.Devices) != 1 || out.Devices[0].MAC != "aa:bb:cc:dd:ee:ff" {
		t.Fatalf("devices = %+v", out.Devices)
	}
}

func TestICMPSuccessPublishesAndFailureDoesNot(t *testing.T) {
	cat := NewCatalog()
	cat.Note(Observation{IP: net.ParseIP("192.168.1.9"), MAC: mustMAC("aa:bb:cc:dd:ee:01"), Interface: "eth0", Source: SourceNeighbor})
	cat.Note(Observation{IP: net.ParseIP("192.168.1.10"), MAC: mustMAC("aa:bb:cc:dd:ee:02"), Interface: "eth0", Source: SourceNeighbor})
	bus := NewBus(8)
	worker := ICMPWorker{
		Catalog:  cat,
		Interval: time.Hour,
		Ping: pingerFunc(func(ip net.IP) error {
			if ip.String() == "192.168.1.10" {
				return errSweep
			}
			return nil
		}),
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx, bus) }()
	var got []Observation
	timeout := time.After(time.Second)
	for len(got) < 1 {
		select {
		case obs := <-bus.C():
			got = append(got, obs)
		case <-timeout:
			t.Fatal("icmp did not publish")
		}
	}
	if len(got) != 1 || got[0].IP.String() != "192.168.1.9" || got[0].Source != SourceICMP {
		t.Fatalf("published = %+v", got)
	}
	cancel()
	<-done
}

func TestFormatTextIncludesDevices(t *testing.T) {
	var buf bytes.Buffer
	err := FormatText(&buf, ScanOutput{
		Snapshot: network.Snapshot{Host: "lab", TakenAt: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)},
		Devices:  []Device{{MAC: "aa:bb:cc:dd:ee:ff", IPs: []string{"192.168.1.9"}, Interface: "eth0", Sources: []string{SourceARP}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "DEVICES") || !strings.Contains(buf.String(), "192.168.1.9") {
		t.Fatalf("output = %s", buf.String())
	}
}

func TestCatalogKeepsMACAndServices(t *testing.T) {
	cat := NewCatalog()
	cat.Note(Observation{IP: net.ParseIP("192.168.1.9"), MAC: mustMAC("aa:bb:cc:dd:ee:01"), Interface: "eth0"})
	cat.Note(Observation{IP: net.ParseIP("192.168.1.9"), Hostname: "printer", Services: []string{"_ipp._tcp"}, Source: SourceMDNS})
	got, ok := cat.Get(net.ParseIP("192.168.1.9"))
	if !ok || got.MAC.String() != "aa:bb:cc:dd:ee:01" || got.Hostname != "printer" || len(got.Services) != 1 {
		t.Fatalf("merged = %+v ok=%v", got, ok)
	}
	cat.Note(Observation{IP: net.ParseIP("192.168.1.9"), Services: []string{"_ipp._tcp", "_http._tcp"}})
	got, _ = cat.Get(net.ParseIP("192.168.1.9"))
	if len(got.Services) != 2 || got.Hostname != "printer" {
		t.Fatalf("services = %+v", got)
	}
}

func mustMAC(s string) net.HardwareAddr {
	mac, err := net.ParseMAC(s)
	if err != nil {
		panic(err)
	}
	return mac
}

var errSweep = errString("sweep failed")

type errString string

func (e errString) Error() string { return string(e) }

type pingerFunc func(net.IP) error

func (f pingerFunc) Ping(_ context.Context, ip net.IP) error { return f(ip) }
