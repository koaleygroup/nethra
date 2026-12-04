package network

import (
	"os"
	"testing"
)

func TestParseIPv4RouteTable(t *testing.T) {
	text := `
Iface Destination Gateway Flags RefCnt Use Metric Mask MTU Window IRTT
eth0 00000000 0201A8C0 0003 0 0 100 00000000 0 0 0
eth0 00000000 0101A8C0 0003 0 0 50 00000000 0 0 0
eth1 00000000 0100000A 0001 0 0 10 00000000 0 0 0
wlan0 0028A8C0 00000000 0001 0 0 600 00FFFFFF 0 0 0
`
	got, err := ParseIPv4RouteTable(text)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("gateways = %v", got)
	}
	if got["eth0"].String() != "192.168.1.1" {
		t.Fatalf("eth0 gateway = %s", got["eth0"])
	}
}

func TestParseIPv4RouteTableRejectsShortLine(t *testing.T) {
	if _, err := ParseIPv4RouteTable("eth0 00000000\n"); err == nil {
		t.Fatal("expected an error")
	}
}

func TestReadLiveIPv4Gateways(t *testing.T) {
	if _, err := os.Stat("/proc/net/route"); err != nil {
		t.Skip(err)
	}
	got, err := ReadIPv4Gateways()
	if err != nil {
		t.Fatal(err)
	}
	for name, ip := range got {
		if ip.To4() == nil {
			t.Fatalf("%s gateway = %v", name, ip)
		}
	}
}
