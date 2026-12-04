package network

import (
	"fmt"
	"net"
	"strings"
)

// Policy selects which interfaces and prefixes are worth an address sweep.
type Policy struct {
	Include       []string
	Exclude       []string
	MaxSubnetSize int
}

type link struct {
	Name  string
	Index int
	MAC   string
	Flags net.Flags
	Addrs []net.IPNet
}

// Inspect classifies observed interfaces. Exclude wins over include.
// Loopback and down interfaces are ignored unless a loopback interface is
// named explicitly and is up. IPv4 prefixes within MaxSubnetSize are scannable.
// IPv6 prefixes are reported and are not address-swept.
func Inspect(links []link, gateways map[string]net.IP, policy Policy) ([]Interface, []Ignored) {
	selected := []Interface{}
	ignored := []Ignored{}
	explicit := !autoMode(policy.Include)
	include := nameSet(policy.Include)
	exclude := nameSet(policy.Exclude)
	limit := policy.MaxSubnetSize
	if limit < 0 {
		limit = 0
	}

	for _, item := range links {
		if reason, skip := skipLink(item, explicit, include, exclude); skip {
			ignored = append(ignored, Ignored{Name: item.Name, Reason: reason})
			continue
		}
		iface := Interface{
			Name:      item.Name,
			Index:     item.Index,
			MAC:       item.MAC,
			Addresses: []Address{},
		}
		networks := make([]net.IPNet, 0, len(item.Addrs))
		for _, raw := range item.Addrs {
			addr, network, ok := buildAddress(raw, limit)
			if !ok {
				continue
			}
			iface.Addresses = append(iface.Addresses, addr)
			networks = append(networks, network)
		}
		if gw := gatewayFor(gateways, item.Name); gw != nil {
			applyGateway(iface.Addresses, networks, gw)
		}
		selected = append(selected, iface)
	}
	return selected, ignored
}

func autoMode(include []string) bool {
	if len(include) == 0 {
		return true
	}
	for _, name := range include {
		if strings.EqualFold(strings.TrimSpace(name), "auto") {
			return true
		}
	}
	return false
}

func nameSet(names []string) map[string]struct{} {
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" || strings.EqualFold(name, "auto") {
			continue
		}
		set[name] = struct{}{}
	}
	return set
}

func skipLink(item link, explicit bool, include, exclude map[string]struct{}) (string, bool) {
	_, named := include[item.Name]
	if item.Flags&net.FlagLoopback != 0 && !named {
		return "loopback", true
	}
	if item.Flags&net.FlagUp == 0 {
		return "down", true
	}
	if _, ok := exclude[item.Name]; ok {
		return "excluded", true
	}
	if explicit && !named {
		return "not included", true
	}
	return "", false
}

func buildAddress(ipnet net.IPNet, limit int) (Address, net.IPNet, bool) {
	if len(ipnet.IP) == 0 {
		return Address{}, net.IPNet{}, false
	}
	ip := ipnet.IP
	mask := append(net.IPMask(nil), ipnet.Mask...)
	family := "ipv6"
	if v4 := ip.To4(); v4 != nil {
		family = "ipv4"
		ip = append(net.IP(nil), v4...)
		if len(mask) == 16 {
			mask = append(net.IPMask(nil), mask[12:]...)
		}
	} else if v6 := ip.To16(); v6 != nil {
		ip = append(net.IP(nil), v6...)
	} else {
		return Address{}, net.IPNet{}, false
	}

	addr := Address{IP: ip.String(), Family: family}
	ones, bits := mask.Size()
	expectedBits := 128
	if family == "ipv4" {
		expectedBits = 32
	}
	if ones < 0 || bits != expectedBits {
		addr.SkipReason = "network mask is unknown"
		return addr, net.IPNet{}, true
	}

	networkIP := ip.Mask(mask)
	network := net.IPNet{IP: networkIP, Mask: append(net.IPMask(nil), mask...)}
	addr.Prefix = ones
	addr.Subnet = fmt.Sprintf("%s/%d", networkIP.String(), ones)
	count, known := hostCount(ones, bits)
	if known {
		addr.AddressCount = count
	}
	switch {
	case family != "ipv4":
		addr.SkipReason = "IPv6 prefixes are not address-swept"
	case !known:
		addr.SkipReason = "prefix is too large to sweep"
	case count > uint64(limit):
		addr.SkipReason = fmt.Sprintf("%d addresses exceeds limit %d", count, limit)
	default:
		addr.Scannable = true
	}
	return addr, network, true
}

func hostCount(ones, bits int) (uint64, bool) {
	hostBits := bits - ones
	if hostBits < 0 || hostBits >= 63 {
		return 0, false
	}
	return uint64(1) << uint(hostBits), true
}

func gatewayFor(gateways map[string]net.IP, name string) net.IP {
	if gateways == nil {
		return nil
	}
	return gateways[name]
}

func applyGateway(addrs []Address, networks []net.IPNet, gateway net.IP) {
	gw := gateway.To4()
	if gw == nil {
		return
	}
	matched := false
	for i := range addrs {
		if addrs[i].Family != "ipv4" || i >= len(networks) || networks[i].IP == nil || networks[i].Mask == nil {
			continue
		}
		if networks[i].Contains(gw) {
			addrs[i].Gateway = gw.String()
			matched = true
		}
	}
	if matched {
		return
	}
	for i := range addrs {
		if addrs[i].Family == "ipv4" {
			addrs[i].Gateway = gw.String()
			return
		}
	}
}
