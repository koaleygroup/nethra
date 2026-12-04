//go:build linux

package discovery

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

func init() {
	subscribeNeighbors = subscribeNetlinkNeighbors
	readIPv6Neighbors = readNetlinkIPv6Neighbors
	subscribeIPv6Neighbors = subscribeNetlinkIPv6Neighbors
}

func subscribeNetlinkNeighbors(ctx context.Context, pub Publisher) {
	updates := make(chan netlink.NeighUpdate, 64)
	done := make(chan struct{})
	if err := netlink.NeighSubscribe(updates, done); err != nil {
		return
	}
	defer close(done)
	for {
		select {
		case <-ctx.Done():
			return
		case update, ok := <-updates:
			if !ok {
				return
			}
			obs, ok := observationFromNeigh(update.Neigh)
			if !ok {
				continue
			}
			pub.Publish(obs)
		}
	}
}

func observationFromNeigh(neigh netlink.Neigh) (Observation, bool) {
	if neigh.IP == nil || neigh.IP.To4() == nil || len(neigh.HardwareAddr) != 6 || isZeroMAC(neigh.HardwareAddr) {
		return Observation{}, false
	}
	iface := ""
	if link, err := net.InterfaceByIndex(neigh.LinkIndex); err == nil {
		iface = link.Name
	}
	return Observation{
		Interface: iface,
		IP:        append(net.IP(nil), neigh.IP.To4()...),
		MAC:       append(net.HardwareAddr(nil), neigh.HardwareAddr...),
		Source:    SourceNeighbor,
		SeenAt:    time.Now().UTC(),
	}, true
}

func readNetlinkIPv6Neighbors() (string, error) {
	neighs, err := netlink.NeighList(0, unix.AF_INET6)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, neigh := range neighs {
		if neigh.IP == nil || neigh.IP.To4() != nil || len(neigh.HardwareAddr) != 6 {
			continue
		}
		iface := ""
		if link, err := net.InterfaceByIndex(neigh.LinkIndex); err == nil {
			iface = link.Name
		}
		fmt.Fprintf(&b, "%s dev %s lladdr %s %s\n", neigh.IP, iface, neigh.HardwareAddr, ipv6NeighState(neigh.State))
	}
	return b.String(), nil
}

func ipv6NeighState(state int) string {
	switch state {
	case unix.NUD_FAILED:
		return "FAILED"
	case unix.NUD_INCOMPLETE:
		return "INCOMPLETE"
	case unix.NUD_NONE:
		return "NONE"
	default:
		return "REACHABLE"
	}
}

func subscribeNetlinkIPv6Neighbors(ctx context.Context, pub Publisher) {
	updates := make(chan netlink.NeighUpdate, 64)
	done := make(chan struct{})
	if err := netlink.NeighSubscribe(updates, done); err != nil {
		return
	}
	defer close(done)
	for {
		select {
		case <-ctx.Done():
			return
		case update, ok := <-updates:
			if !ok {
				return
			}
			obs, ok := observationFromIPv6Neigh(update.Neigh)
			if !ok {
				continue
			}
			pub.Publish(obs)
		}
	}
}

func observationFromIPv6Neigh(neigh netlink.Neigh) (Observation, bool) {
	if neigh.IP == nil || neigh.IP.To4() != nil || len(neigh.HardwareAddr) != 6 || isZeroMAC(neigh.HardwareAddr) {
		return Observation{}, false
	}
	state := ipv6NeighState(neigh.State)
	if state == "FAILED" || state == "INCOMPLETE" || state == "NONE" {
		return Observation{}, false
	}
	iface := ""
	if link, err := net.InterfaceByIndex(neigh.LinkIndex); err == nil {
		iface = link.Name
	}
	return Observation{
		Interface: iface,
		IP:        append(net.IP(nil), neigh.IP...),
		MAC:       append(net.HardwareAddr(nil), neigh.HardwareAddr...),
		Source:    SourceNDP,
		SeenAt:    time.Now().UTC(),
	}, true
}
