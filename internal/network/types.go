package network

import (
	"fmt"
	"strings"
	"time"
)

// Snapshot is one look at the machine's eligible networks.
type Snapshot struct {
	TakenAt    time.Time   `json:"taken_at"`
	Host       string      `json:"host,omitempty"`
	Interfaces []Interface `json:"interfaces"`
	Ignored    []Ignored   `json:"ignored,omitempty"`
	Warnings   []string    `json:"warnings,omitempty"`
}

// Interface is a selected network interface and its addresses.
type Interface struct {
	Name      string    `json:"name"`
	Index     int       `json:"index"`
	MAC       string    `json:"mac,omitempty"`
	Addresses []Address `json:"addresses"`
}

// Address is one configured prefix on an interface.
type Address struct {
	IP           string `json:"ip"`
	Prefix       int    `json:"prefix,omitempty"`
	Subnet       string `json:"subnet,omitempty"`
	Gateway      string `json:"gateway,omitempty"`
	Family       string `json:"family"`
	AddressCount uint64 `json:"address_count,omitempty"`
	Scannable    bool   `json:"scannable"`
	SkipReason   string `json:"skip_reason,omitempty"`
}

// Ignored explains why an interface was left out of the snapshot.
type Ignored struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// ScannableSubnets lists IPv4 prefixes an address sweep is allowed to cover.
func (s Snapshot) ScannableSubnets() []string {
	var lines []string
	for _, iface := range s.Interfaces {
		for _, addr := range iface.Addresses {
			if !addr.Scannable {
				continue
			}
			gw := addr.Gateway
			if gw == "" {
				gw = "none"
			}
			lines = append(lines, fmt.Sprintf("%s %s via %s", iface.Name, addr.Subnet, gw))
		}
	}
	return lines
}

// Fingerprint identifies the selected and ignored set so a watcher can
// log a change once instead of repeating the same snapshot.
func (s Snapshot) Fingerprint() string {
	var b strings.Builder
	for _, iface := range s.Interfaces {
		fmt.Fprintf(&b, "up %s %s %d\n", iface.Name, iface.MAC, iface.Index)
		for _, addr := range iface.Addresses {
			fmt.Fprintf(&b, "  %s %s %s %s %t\n", addr.Family, addr.IP, addr.Subnet, addr.Gateway, addr.Scannable)
		}
	}
	for _, item := range s.Ignored {
		fmt.Fprintf(&b, "ign %s %s\n", item.Name, item.Reason)
	}
	return b.String()
}
