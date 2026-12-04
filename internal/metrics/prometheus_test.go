package metrics

import (
	"strings"
	"testing"
	"time"
)

func TestPromText(t *testing.T) {
	text := PromText("daemon", 3, 2, 1, 4, 5, 6, 0, 1, 1500*time.Millisecond, 7)
	if !strings.Contains(text, "nethra_devices{role=\"daemon\"} 3\n") {
		t.Fatalf("devices missing: %s", text)
	}
	if !strings.Contains(text, "nethra_discovery_last_cycle_seconds{role=\"daemon\"} 1.5\n") {
		t.Fatalf("cycle missing: %s", text)
	}
	if !strings.Contains(text, "nethra_queue_dropped{role=\"daemon\"} 7\n") {
		t.Fatalf("queue missing: %s", text)
	}
	if strings.Contains(PromText("Daemon!", 0, 0, 0, 0, 0, 0, 0, 0, 0, 0), "Daemon") {
		t.Fatal("unsafe role label")
	}
}
