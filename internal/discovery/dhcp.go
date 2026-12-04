package discovery

import (
	"context"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// DHCPWorker reads a DHCP lease file. It does not sniff DHCP packets.
// The path is usually a dnsmasq lease file or an ISC dhcpd.leases file.
type DHCPWorker struct {
	Path     string
	Interval time.Duration
	Now      func() time.Time
	Read     func(path string) (string, error)
}

// Name identifies the worker in logs.
func (w DHCPWorker) Name() string { return "dhcp" }

// Run publishes one observation per active lease until ctx is cancelled.
// A missing file is logged and retried. Discovery continues either way.
func (w DHCPWorker) Run(ctx context.Context, pub Publisher) error {
	if w.Path == "" || pub == nil {
		return nil
	}
	interval := w.Interval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	read := w.Read
	if read == nil {
		read = readLeaseFile
	}
	now := w.Now
	if now == nil {
		now = time.Now
	}
	warned := false
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		text, err := read(w.Path)
		if err != nil {
			if !warned {
				slog.Warn("dhcp lease file", "path", w.Path, "err", err)
				warned = true
			}
		} else {
			warned = false
			for _, obs := range ParseLeases(text, now()) {
				pub.Publish(obs)
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func readLeaseFile(path string) (string, error) {
	body, err := os.ReadFile(path)
	return string(body), err
}

// ParseLeases reads dnsmasq lease lines and ISC dhcpd lease blocks.
// Expired dnsmasq rows are skipped. A zero expiry is kept.
func ParseLeases(text string, now time.Time) []Observation {
	if now.IsZero() {
		now = time.Now()
	}
	var out []Observation
	var ip net.IP
	var mac net.HardwareAddr
	var host string
	inLease := false
	flush := func() {
		if ip != nil && len(mac) == 6 && !isZeroMAC(mac) {
			out = append(out, Observation{
				IP: ip, MAC: append(net.HardwareAddr(nil), mac...), Hostname: host,
				Source: SourceDHCP, SeenAt: now.UTC(),
			})
		}
		ip, mac, host = nil, nil, ""
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "lease ") && strings.HasSuffix(line, "{") {
			flush()
			inLease = true
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				ip = net.ParseIP(fields[1])
			}
			continue
		}
		if inLease && line == "}" {
			flush()
			inLease = false
			continue
		}
		if inLease {
			if rest, ok := strings.CutPrefix(line, "hardware ethernet "); ok {
				parsed, err := net.ParseMAC(strings.TrimSuffix(strings.TrimSpace(rest), ";"))
				if err == nil {
					mac = parsed
				}
			}
			if rest, ok := strings.CutPrefix(line, "client-hostname "); ok {
				host = strings.Trim(strings.TrimSuffix(strings.TrimSpace(rest), ";"), `"`)
			}
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		parsedMAC, err := net.ParseMAC(fields[1])
		if err != nil || len(parsedMAC) != 6 || isZeroMAC(parsedMAC) {
			continue
		}
		parsedIP := net.ParseIP(fields[2])
		if parsedIP == nil {
			continue
		}
		expiry, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			continue
		}
		if expiry > 0 && time.Unix(expiry, 0).Before(now) {
			continue
		}
		hostname := fields[3]
		if hostname == "*" {
			hostname = ""
		}
		out = append(out, Observation{
			IP: parsedIP, MAC: parsedMAC, Hostname: hostname,
			Source: SourceDHCP, SeenAt: now.UTC(),
		})
	}
	if inLease {
		flush()
	}
	return out
}
