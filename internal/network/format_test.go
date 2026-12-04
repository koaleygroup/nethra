package network

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestFormatTextAndJSON(t *testing.T) {
	snap := Snapshot{
		TakenAt: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC),
		Host:    "lab",
		Interfaces: []Interface{{
			Name: "eth0",
			MAC:  "aa:bb:cc:dd:ee:ff",
			Addresses: []Address{
				{IP: "192.168.1.25", Prefix: 24, Subnet: "192.168.1.0/24", Gateway: "192.168.1.1", Family: "ipv4", AddressCount: 256, Scannable: true},
				{IP: "fe80::1", Prefix: 64, Subnet: "fe80::/64", Family: "ipv6", SkipReason: "IPv6 prefixes are not address-swept"},
			},
		}},
		Ignored:  []Ignored{{Name: "lo", Reason: "loopback"}},
		Warnings: []string{"ipv4 gateway lookup: unavailable"},
	}
	var text bytes.Buffer
	if err := FormatText(&text, snap); err != nil {
		t.Fatal(err)
	}
	got := text.String()
	for _, want := range []string{"host: lab", "192.168.1.0/24", "192.168.1.1", "yes", "IPv6 prefixes are not address-swept", "lo (loopback)", "warning: ipv4 gateway lookup: unavailable"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}

	var jsonOut bytes.Buffer
	if err := FormatJSON(&jsonOut, snap); err != nil {
		t.Fatal(err)
	}
	var decoded Snapshot
	if err := json.Unmarshal(jsonOut.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Host != "lab" || len(decoded.Interfaces) != 1 || !decoded.Interfaces[0].Addresses[0].Scannable {
		t.Fatalf("decoded = %+v", decoded)
	}
}
