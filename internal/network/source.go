package network

import (
	"context"
	"fmt"
	"net"
	"os"
	"time"
)

// Source produces network snapshots.
type Source interface {
	Snapshot(ctx context.Context) (Snapshot, error)
}

// LiveSource reads interfaces and the IPv4 route table from the host.
type LiveSource struct {
	Policy Policy
	Host   string
	Now    func() time.Time
}

// Snapshot lists the current interfaces. A route-table failure is returned
// as a warning so discovery still reports addresses.
func (s LiveSource) Snapshot(ctx context.Context) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	links, err := readLinks()
	if err != nil {
		return Snapshot{}, err
	}
	var warnings []string
	gateways, err := ReadIPv4Gateways()
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("ipv4 gateway lookup: %s", err.Error()))
		gateways = map[string]net.IP{}
	}
	ifaces, ignored := Inspect(links, gateways, s.Policy)
	host := s.Host
	if host == "" {
		host, _ = os.Hostname()
	}
	now := s.Now
	if now == nil {
		now = time.Now
	}
	return Snapshot{
		TakenAt:    now().UTC(),
		Host:       host,
		Interfaces: ifaces,
		Ignored:    ignored,
		Warnings:   warnings,
	}, nil
}

func readLinks() ([]link, error) {
	list, err := net.Interfaces()
	if err != nil {
		return nil, fmt.Errorf("list interfaces: %w", err)
	}
	links := make([]link, 0, len(list))
	for _, iface := range list {
		addrs, err := iface.Addrs()
		if err != nil {
			return nil, fmt.Errorf("addresses for %s: %w", iface.Name, err)
		}
		item := link{
			Name:  iface.Name,
			Index: iface.Index,
			MAC:   iface.HardwareAddr.String(),
			Flags: iface.Flags,
		}
		for _, addr := range addrs {
			ipnet, ok := addr.(*net.IPNet)
			if !ok || ipnet == nil || len(ipnet.IP) == 0 {
				continue
			}
			item.Addrs = append(item.Addrs, *ipnet)
		}
		links = append(links, item)
	}
	return links, nil
}
