package discovery

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"

	"github.com/koaleygroup/nethra/internal/network"
)

const (
	arpBurst   = 32
	arpTimeout = 800 * time.Millisecond
)

// SweepTarget is one interface prefix an ARP sweep may cover.
type SweepTarget struct {
	Interface string
	MAC       net.HardwareAddr
	LocalIP   net.IP
	Subnet    string
	Hosts     []net.IP
}

// ARPSweeper sends requests and returns replies for one prefix.
type ARPSweeper interface {
	Sweep(ctx context.Context, target SweepTarget) ([]Observation, error)
}

// ARPWorker sweeps scannable IPv4 prefixes on each interval.
type ARPWorker struct {
	Source   network.Source
	Interval time.Duration
	Sweeper  ARPSweeper
	Log      func(error)
}

// Name identifies the worker in logs.
func (w ARPWorker) Name() string { return "arp" }

// Run sweeps until ctx is cancelled. A sweep error is reported and the
// worker keeps its schedule.
func (w ARPWorker) Run(ctx context.Context, pub Publisher) error {
	if w.Source == nil || pub == nil {
		return nil
	}
	sweeper := w.Sweeper
	if sweeper == nil {
		sweeper = NewSweeper()
	}
	sweep := func() {
		snap, err := w.Source.Snapshot(ctx)
		if err != nil {
			w.report(err)
			return
		}
		for _, target := range TargetsFromSnapshot(snap) {
			found, err := sweeper.Sweep(ctx, target)
			if err != nil {
				w.report(err)
				continue
			}
			for _, obs := range found {
				pub.Publish(obs)
			}
		}
	}
	sweep()
	interval := w.Interval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			sweep()
		}
	}
}

func (w ARPWorker) report(err error) {
	if err == nil || w.Log == nil {
		return
	}
	w.Log(err)
}

// TargetsFromSnapshot lists hosts on scannable IPv4 prefixes, skipping the
// address configured on the interface itself.
func TargetsFromSnapshot(snap network.Snapshot) []SweepTarget {
	var out []SweepTarget
	for _, iface := range snap.Interfaces {
		mac, err := net.ParseMAC(iface.MAC)
		if err != nil || len(mac) != 6 {
			continue
		}
		for _, addr := range iface.Addresses {
			if !addr.Scannable || addr.Family != "ipv4" || addr.Subnet == "" {
				continue
			}
			local := net.ParseIP(addr.IP).To4()
			hosts, err := IPv4Hosts(addr.Subnet, local)
			if err != nil || len(hosts) == 0 {
				continue
			}
			out = append(out, SweepTarget{
				Interface: iface.Name,
				MAC:       mac,
				LocalIP:   local,
				Subnet:    addr.Subnet,
				Hosts:     hosts,
			})
		}
	}
	return out
}

// IPv4Hosts returns host addresses in cidr. Prefixes shorter than 31 omit
// the network and broadcast addresses. skip is omitted when it falls inside.
func IPv4Hosts(cidr string, skip net.IP) ([]net.IP, error) {
	ip, ipnet, err := net.ParseCIDR(cidr)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", cidr, err)
	}
	ones, bits := ipnet.Mask.Size()
	if bits != 32 || ones < 0 {
		return nil, fmt.Errorf("%s is not an ipv4 prefix", cidr)
	}
	hostBits := bits - ones
	if hostBits > 20 {
		return nil, fmt.Errorf("%s is too large to sweep", cidr)
	}
	count := uint32(1) << uint(hostBits)
	start := binary.BigEndian.Uint32(ip.To4())
	var skip4 net.IP
	if skip != nil {
		skip4 = skip.To4()
	}
	out := make([]net.IP, 0, count)
	for i := uint32(0); i < count; i++ {
		if hostBits >= 2 && (i == 0 || i+1 == count) {
			continue
		}
		addr := make(net.IP, 4)
		binary.BigEndian.PutUint32(addr, start+i)
		if skip4 != nil && skip4.Equal(addr) {
			continue
		}
		out = append(out, addr)
	}
	return out, nil
}

func arpRequest(srcMAC net.HardwareAddr, srcIP, dstIP net.IP) ([]byte, error) {
	src4 := srcIP.To4()
	dst4 := dstIP.To4()
	if src4 == nil || dst4 == nil || len(srcMAC) != 6 {
		return nil, fmt.Errorf("arp request needs ipv4 addresses and a 6 byte mac")
	}
	eth := layers.Ethernet{
		SrcMAC:       srcMAC,
		DstMAC:       net.HardwareAddr{0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
		EthernetType: layers.EthernetTypeARP,
	}
	arp := layers.ARP{
		AddrType:          layers.LinkTypeEthernet,
		Protocol:          layers.EthernetTypeIPv4,
		HwAddressSize:     6,
		ProtAddressSize:   4,
		Operation:         layers.ARPRequest,
		SourceHwAddress:   srcMAC,
		SourceProtAddress: src4,
		DstHwAddress:      net.HardwareAddr{0, 0, 0, 0, 0, 0},
		DstProtAddress:    dst4,
	}
	buf := gopacket.NewSerializeBuffer()
	if err := gopacket.SerializeLayers(buf, gopacket.SerializeOptions{FixLengths: true}, &eth, &arp); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func parseARPReply(frame []byte, iface string, seenAt time.Time) (Observation, bool) {
	packet := gopacket.NewPacket(frame, layers.LayerTypeEthernet, gopacket.Default)
	layer := packet.Layer(layers.LayerTypeARP)
	if layer == nil {
		return Observation{}, false
	}
	arp, ok := layer.(*layers.ARP)
	if !ok || arp.Operation != layers.ARPReply || len(arp.SourceHwAddress) != 6 || len(arp.SourceProtAddress) != 4 {
		return Observation{}, false
	}
	if isZeroMAC(arp.SourceHwAddress) {
		return Observation{}, false
	}
	if seenAt.IsZero() {
		seenAt = time.Now().UTC()
	}
	return Observation{
		Interface: iface,
		IP:        net.IP(arp.SourceProtAddress).To4(),
		MAC:       append(net.HardwareAddr(nil), arp.SourceHwAddress...),
		Source:    SourceARP,
		SeenAt:    seenAt,
	}, true
}
