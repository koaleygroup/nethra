// Package discovery collects device observations and delivers them on a
// bounded bus. Workers publish observations. They do not write inventory.
package discovery

import (
	"net"
	"time"
)

const (
	SourceLocal    = "local"
	SourceNeighbor = "neighbor"
	SourceARP      = "arp"
	SourceICMP     = "icmp"
	SourceMDNS     = "mdns"
	SourceDHCP     = "dhcp"
	SourceNDP      = "ndp"
)

// Observation is one normalized sighting of a device.
type Observation struct {
	Interface string
	IP        net.IP
	MAC       net.HardwareAddr
	Source    string
	Hostname  string
	Services  []string
	SeenAt    time.Time
}

// Publisher accepts observations. Publish returns false when the bus drops
// the observation instead of blocking the caller.
type Publisher interface {
	Publish(Observation) bool
}
