package metrics

import (
	"testing"
	"time"
)

func TestCounters(t *testing.T) {
	var c Counters
	c.Cycle(20 * time.Millisecond)
	c.Observation()
	c.Event(2)
	c.DatabaseError()
	c.SSEClient(1)
	c.SSEClient(-1)
	got := c.Snapshot()
	if got.Cycles != 1 || got.LastCycle != 20*time.Millisecond || got.Observations != 1 || got.Events != 2 || got.DatabaseErrors != 1 || got.SSEClients != 0 {
		t.Fatalf("snapshot = %+v", got)
	}
}
