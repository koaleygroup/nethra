package discovery

import (
	"testing"
	"time"
)

func TestParseIPv6Neighbors(t *testing.T) {
	text := "" +
		"fe80::1 dev eth0 lladdr aa:bb:cc:dd:ee:01 router REACHABLE\n" +
		"2001:db8::10 dev eth0 lladdr aa:bb:cc:dd:ee:02 STALE\n" +
		"2001:db8::11 dev eth0 FAILED\n" +
		"2001:db8::12 dev eth0 lladdr 00:00:00:00:00:00 REACHABLE\n" +
		"192.168.1.1 dev eth0 lladdr aa:bb:cc:dd:ee:09 REACHABLE\n"
	got := ParseIPv6Neighbors(text, time.Unix(1_700_000_000, 0))
	if len(got) != 2 {
		t.Fatalf("neighbors = %d %+v", len(got), got)
	}
	if got[0].IP.String() != "fe80::1" || got[0].Interface != "eth0" || got[0].Source != SourceNDP {
		t.Fatalf("first = %+v", got[0])
	}
	if got[1].MAC.String() != "aa:bb:cc:dd:ee:02" {
		t.Fatalf("second = %+v", got[1])
	}
}
