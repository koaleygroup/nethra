//go:build linux

package discovery

import (
	"context"
	"net"
	"time"

	"github.com/vishvananda/netlink"
)

func init() {
	subscribeNeighbors = subscribeNetlinkNeighbors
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
