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
// A later sighting keeps a known MAC, hostname, and service list when the
// new observation does not repeat them.
func (c *Catalog) Note(obs Observation) {
	if c == nil || obs.IP == nil {
		return
	}
	obs = copyObservation(obs)
	c.mu.Lock()
	if prev, ok := c.byIP[obs.IP.String()]; ok {
		if len(obs.MAC) == 0 {
			obs.MAC = prev.MAC
		}
		if obs.Hostname == "" {
			obs.Hostname = prev.Hostname
		}
		if obs.Interface == "" {
			obs.Interface = prev.Interface
		}
		obs.Services = unionStrings(prev.Services, obs.Services)
	}
	c.byIP[obs.IP.String()] = obs
	c.mu.Unlock()
}

// Get returns the latest merged observation for ip.
func (c *Catalog) Get(ip net.IP) (Observation, bool) {
	if c == nil || ip == nil {
		return Observation{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	obs, ok := c.byIP[ip.String()]
	return obs, ok
}

func copyObservation(obs Observation) Observation {
	obs.IP = append(net.IP(nil), obs.IP...)
	if obs.MAC != nil {
		obs.MAC = append(net.HardwareAddr(nil), obs.MAC...)
	}
	obs.Services = append([]string(nil), obs.Services...)
	return obs
}

func unionStrings(left, right []string) []string {
	if len(left) == 0 {
		return right
	}
	if len(right) == 0 {
		return append([]string(nil), left...)
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(left)+len(right))
	for _, value := range append(append([]string{}, left...), right...) {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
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
