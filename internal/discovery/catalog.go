package discovery

import (
	"net"
	"sync"
)

// Catalog remembers the latest observation for each IP. ICMP uses it to
// probe addresses that ARP or the neighbor table already saw.
type Catalog struct {
	mu   sync.Mutex
	byIP map[string]Observation
}

// NewCatalog returns an empty catalog.
func NewCatalog() *Catalog {
	return &Catalog{byIP: map[string]Observation{}}
}

// Note stores a copy of obs. Observations without an IP are ignored.
func (c *Catalog) Note(obs Observation) {
	if c == nil || obs.IP == nil {
		return
	}
	obs.IP = append(net.IP(nil), obs.IP...)
	if obs.MAC != nil {
		obs.MAC = append(net.HardwareAddr(nil), obs.MAC...)
	}
	obs.Services = append([]string(nil), obs.Services...)
	c.mu.Lock()
	c.byIP[obs.IP.String()] = obs
	c.mu.Unlock()
}

// Targets returns a copy of the latest observation for each IP.
func (c *Catalog) Targets() []Observation {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Observation, 0, len(c.byIP))
	for _, obs := range c.byIP {
		out = append(out, obs)
	}
	return out
}
