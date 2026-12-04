package network

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

const (
	rtfUp      = 0x1
	rtfGateway = 0x2
)

// ParseIPv4RouteTable reads an IPv4 route table in /proc/net/route form.
// The returned map holds each interface's default gateway. When an interface
// has several default routes, the lowest metric wins.
func ParseIPv4RouteTable(text string) (map[string]net.IP, error) {
	bestMetric := map[string]int{}
	out := map[string]net.IP{}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if strings.EqualFold(fields[0], "Iface") {
			continue
		}
		if len(fields) < 7 {
			return nil, fmt.Errorf("route table line %d is incomplete", i+1)
		}
		flags, err := strconv.ParseUint(fields[3], 16, 32)
		if err != nil {
			return nil, fmt.Errorf("route flags on line %d: %w", i+1, err)
		}
		metric, err := strconv.Atoi(fields[6])
		if err != nil {
			return nil, fmt.Errorf("route metric on line %d: %w", i+1, err)
		}
		if fields[1] != "00000000" || flags&rtfUp == 0 || flags&rtfGateway == 0 || fields[2] == "00000000" {
			continue
		}
		ip, err := parseLittleEndianIPv4(fields[2])
		if err != nil {
			return nil, fmt.Errorf("route gateway on line %d: %w", i+1, err)
		}
		iface := fields[0]
		if prev, ok := bestMetric[iface]; ok && prev <= metric {
			continue
		}
		bestMetric[iface] = metric
		out[iface] = ip
	}
	return out, nil
}

func parseLittleEndianIPv4(hex string) (net.IP, error) {
	if len(hex) != 8 {
		return nil, fmt.Errorf("gateway %q is not 8 hex digits", hex)
	}
	value, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return nil, err
	}
	return net.IPv4(byte(value), byte(value>>8), byte(value>>16), byte(value>>24)).To4(), nil
}

// ReadIPv4Gateways returns default gateways keyed by interface name.
// A missing route table on non-Linux builds returns an empty map.
func ReadIPv4Gateways() (map[string]net.IP, error) {
	text, err := readRouteTable()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" {
		return map[string]net.IP{}, nil
	}
	return ParseIPv4RouteTable(text)
}
