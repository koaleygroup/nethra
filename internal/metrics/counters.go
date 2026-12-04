// Package metrics counts discovery and API activity for status output.
package metrics

import (
	"sync"
	"time"
)

// Counters is safe for concurrent updates.
type Counters struct {
	mu           sync.Mutex
	cycles       int
	lastCycle    time.Duration
	observations int
	events       int
	dbErrors     int
	sseClients   int
}

// Cycle records one completed interface snapshot.
func (c *Counters) Cycle(d time.Duration) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.cycles++
	c.lastCycle = d
	c.mu.Unlock()
}

// Observation records one accepted sighting.
func (c *Counters) Observation() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.observations++
	c.mu.Unlock()
}

// Event records one persisted event.
func (c *Counters) Event(n int) {
	if c == nil || n == 0 {
		return
	}
	c.mu.Lock()
	c.events += n
	c.mu.Unlock()
}

// DatabaseError records a failed write.
func (c *Counters) DatabaseError() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.dbErrors++
	c.mu.Unlock()
}

// SSEClient tracks a connected event stream.
func (c *Counters) SSEClient(delta int) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.sseClients += delta
	if c.sseClients < 0 {
		c.sseClients = 0
	}
	c.mu.Unlock()
}

// Snapshot is a point-in-time copy.
type Snapshot struct {
	Cycles         int
	LastCycle      time.Duration
	Observations   int
	Events         int
	DatabaseErrors int
	SSEClients     int
}

// Snapshot copies the counters.
func (c *Counters) Snapshot() Snapshot {
	if c == nil {
		return Snapshot{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return Snapshot{
		Cycles: c.cycles, LastCycle: c.lastCycle, Observations: c.observations,
		Events: c.events, DatabaseErrors: c.dbErrors, SSEClients: c.sseClients,
	}
}
