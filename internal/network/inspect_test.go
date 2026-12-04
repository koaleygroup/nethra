package network

import (
	"net"
	"strings"
	"testing"
)

func TestInspectSelectsAndClassifies(t *testing.T) {
	links := []link{
		{Name: "lo", Flags: net.FlagUp | net.FlagLoopback, Addrs: []net.IPNet{hostNet(t, "127.0.0.1/8")}},
		{Name: "eth0", Index: 2, MAC: "aa:bb:cc:dd:ee:ff", Flags: net.FlagUp, Addrs: []net.IPNet{
			hostNet(t, "192.168.1.25/24"),
			hostNet(t, "fe80::1/64"),
		}},
		{Name: "eth1", Flags: 0, Addrs: []net.IPNet{hostNet(t, "10.0.0.5/24")}},
		{Name: "docker0", Flags: net.FlagUp, Addrs: []net.IPNet{hostNet(t, "172.17.0.1/16")}},
		{Name: "wlan1", Flags: net.FlagUp, Addrs: []net.IPNet{hostNet(t, "10.1.0.4/22")}},
	}
	gateways := map[string]net.IP{"eth0": net.ParseIP("192.168.1.1")}
	policy := Policy{Include: []string{"auto"}, Exclude: []string{"lo"}, MaxSubnetSize: 1024}

	ifaces, ignored := Inspect(links, gateways, policy)
	if len(ifaces) != 3 {
		t.Fatalf("selected %d interfaces: %+v", len(ifaces), ifaces)
	}
	eth0 := ifaces[0]
	if eth0.Name != "eth0" || eth0.MAC != "aa:bb:cc:dd:ee:ff" || eth0.Index != 2 {
		t.Fatalf("eth0 = %+v", eth0)
	}
	if len(eth0.Addresses) != 2 {
		t.Fatalf("eth0 addresses = %+v", eth0.Addresses)
	}
	v4 := eth0.Addresses[0]
	if v4.Subnet != "192.168.1.0/24" || v4.IP != "192.168.1.25" || v4.Prefix != 24 || !v4.Scannable || v4.Gateway != "192.168.1.1" || v4.AddressCount != 256 {
		t.Fatalf("ipv4 = %+v", v4)
	}
	v6 := eth0.Addresses[1]
	if v6.Family != "ipv6" || v6.Scannable || !strings.Contains(v6.SkipReason, "IPv6") {
		t.Fatalf("ipv6 = %+v", v6)
	}
	if ifaces[1].Addresses[0].Scannable || ifaces[1].Addresses[0].AddressCount != 65536 {
		t.Fatalf("docker0 = %+v", ifaces[1].Addresses[0])
	}
	if !strings.Contains(ifaces[1].Addresses[0].SkipReason, "exceeds limit 1024") {
		t.Fatalf("docker0 reason = %s", ifaces[1].Addresses[0].SkipReason)
	}
	if !ifaces[2].Addresses[0].Scannable || ifaces[2].Addresses[0].AddressCount != 1024 || ifaces[2].Addresses[0].Subnet != "10.1.0.0/22" {
		t.Fatalf("/22 = %+v", ifaces[2].Addresses[0])
	}

	reasons := map[string]string{}
	for _, item := range ignored {
		reasons[item.Name] = item.Reason
	}
	if reasons["lo"] != "loopback" || reasons["eth1"] != "down" {
		t.Fatalf("ignored = %+v", ignored)
	}
}

func TestInspectExplicitIncludeAndExclude(t *testing.T) {
	links := []link{
		{Name: "lo", Flags: net.FlagUp | net.FlagLoopback},
		{Name: "eth0", Flags: net.FlagUp, Addrs: []net.IPNet{hostNet(t, "192.168.0.8/24")}},
		{Name: "wlan0", Flags: net.FlagUp, Addrs: []net.IPNet{hostNet(t, "192.168.1.8/24")}},
	}
	ifaces, ignored := Inspect(links, nil, Policy{
		Include:       []string{"lo", "eth0"},
		Exclude:       nil,
		MaxSubnetSize: 1024,
	})
	names := make([]string, len(ifaces))
	for i, iface := range ifaces {
		names[i] = iface.Name
	}
	if strings.Join(names, ",") != "lo,eth0" {
		t.Fatalf("selected = %v ignored = %+v", names, ignored)
	}
	if len(ignored) != 1 || ignored[0].Name != "wlan0" || ignored[0].Reason != "not included" {
		t.Fatalf("ignored = %+v", ignored)
	}

	ifaces, ignored = Inspect(links, nil, Policy{
		Include:       []string{"eth0", "wlan0"},
		Exclude:       []string{"eth0"},
		MaxSubnetSize: 1024,
	})
	if len(ifaces) != 1 || ifaces[0].Name != "wlan0" {
		t.Fatalf("selected = %+v", ifaces)
	}
	if len(ignored) != 2 {
		t.Fatalf("ignored = %+v", ignored)
	}
}

func TestInspectGatewayOutsidePrefixAttachesToFirstIPv4(t *testing.T) {
	links := []link{{
		Name:  "wg0",
		Flags: net.FlagUp,
		Addrs: []net.IPNet{hostNet(t, "10.8.0.2/32")},
	}}
	ifaces, _ := Inspect(links, map[string]net.IP{"wg0": net.ParseIP("10.8.0.1")}, Policy{MaxSubnetSize: 1024})
	if len(ifaces) != 1 || ifaces[0].Addresses[0].Gateway != "10.8.0.1" {
		t.Fatalf("address = %+v", ifaces[0].Addresses)
	}
}

func TestInspectMappedIPv4Mask(t *testing.T) {
	ip := net.ParseIP("192.168.1.25")
	mask := net.CIDRMask(24, 32)
	wide := make(net.IPMask, 16)
	copy(wide[12:], mask)
	links := []link{{
		Name:  "eth0",
		Flags: net.FlagUp,
		Addrs: []net.IPNet{{IP: ip, Mask: wide}},
	}}
	ifaces, _ := Inspect(links, nil, Policy{Include: []string{"auto"}, MaxSubnetSize: 1024})
	addr := ifaces[0].Addresses[0]
	if addr.Family != "ipv4" || addr.Subnet != "192.168.1.0/24" || !addr.Scannable {
		t.Fatalf("address = %+v", addr)
	}
}

func TestFingerprintChangesWhenSubnetChanges(t *testing.T) {
	base := Snapshot{Interfaces: []Interface{{
		Name: "eth0",
		Addresses: []Address{{
			IP: "192.168.1.25", Family: "ipv4", Subnet: "192.168.1.0/24", Scannable: true,
		}},
	}}}
	other := base
	other.Interfaces = []Interface{{
		Name: "eth0",
		Addresses: []Address{{
			IP: "192.168.1.40", Family: "ipv4", Subnet: "192.168.1.0/24", Scannable: true,
		}},
	}}
	if base.Fingerprint() == other.Fingerprint() {
		t.Fatal("expected fingerprints to differ")
	}
	if len(base.ScannableSubnets()) != 1 || !strings.Contains(base.ScannableSubnets()[0], "192.168.1.0/24") {
		t.Fatalf("subnets = %v", base.ScannableSubnets())
	}
}

func TestInspectKeepsOverlappingInterfaces(t *testing.T) {
	links := []link{
		{Name: "eth0", Index: 2, Flags: net.FlagUp, Addrs: []net.IPNet{hostNet(t, "192.168.1.10/24")}},
		{Name: "eth1", Index: 3, Flags: net.FlagUp, Addrs: []net.IPNet{hostNet(t, "192.168.1.20/24")}},
	}
	ifaces, _ := Inspect(links, nil, Policy{Include: []string{"auto"}, MaxSubnetSize: 1024})
	if len(ifaces) != 2 || ifaces[0].Addresses[0].Subnet != ifaces[1].Addresses[0].Subnet {
		t.Fatalf("interfaces = %+v", ifaces)
	}
}

func hostNet(t *testing.T, cidr string) net.IPNet {
	t.Helper()
	ip, network, err := net.ParseCIDR(cidr)
	if err != nil {
		t.Fatal(err)
	}
	return net.IPNet{IP: ip, Mask: network.Mask}
}
