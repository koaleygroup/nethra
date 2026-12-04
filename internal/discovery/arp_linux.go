//go:build linux

package discovery

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"time"

	"golang.org/x/sys/unix"
)

func init() {
	newPlatformSweeper = func() ARPSweeper {
		return packetSweeper{Timeout: arpTimeout}
	}
}

type packetSweeper struct {
	Timeout time.Duration
}

func (s packetSweeper) Sweep(ctx context.Context, target SweepTarget) ([]Observation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(target.Hosts) == 0 {
		return nil, nil
	}
	ifi, err := net.InterfaceByName(target.Interface)
	if err != nil {
		return nil, fmt.Errorf("arp interface %s: %w", target.Interface, err)
	}
	fd, err := unix.Socket(unix.AF_PACKET, unix.SOCK_RAW, int(htons(unix.ETH_P_ARP)))
	if err != nil {
		return nil, fmt.Errorf("arp socket: %w", err)
	}
	defer unix.Close(fd)
	addr := &unix.SockaddrLinklayer{Protocol: htons(unix.ETH_P_ARP), Ifindex: ifi.Index}
	if err := unix.Bind(fd, addr); err != nil {
		return nil, fmt.Errorf("arp bind %s: %w", target.Interface, err)
	}
	for i, host := range target.Hosts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		frame, err := arpRequest(target.MAC, target.LocalIP, host)
		if err != nil {
			return nil, err
		}
		if err := unix.Sendto(fd, frame, 0, addr); err != nil {
			return nil, fmt.Errorf("arp send on %s: %w", target.Interface, err)
		}
		if (i+1)%arpBurst == 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Millisecond):
			}
		}
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = arpTimeout
	}
	tv := unix.Timeval{Usec: 100000}
	_ = unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &tv)
	deadline := time.Now().Add(timeout)
	seen := map[string]struct{}{}
	var out []Observation
	buf := make([]byte, 1500)
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		n, _, err := unix.Recvfrom(fd, buf, 0)
		if err != nil {
			break
		}
		obs, ok := parseARPReply(buf[:n], target.Interface, time.Now().UTC())
		if !ok {
			continue
		}
		key := obs.MAC.String() + obs.IP.String()
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, obs)
	}
	return out, nil
}

func htons(n uint16) uint16 {
	var buf [2]byte
	binary.BigEndian.PutUint16(buf[:], n)
	return binary.NativeEndian.Uint16(buf[:])
}
